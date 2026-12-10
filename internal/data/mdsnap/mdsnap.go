// Package mdsnap —— O-100006 CN-005 T0 易腐公开数据面采集器：OKX 公共 WS
// books5 1min 五档快照 + trades 事件级原始（top 流动性集）/1min 聚合
// （全 cohort）→ PG-md 三超表（md_1121）。cohort=BTC/ETH 现货钉定+
// OKIP instruments+tickers 24h quote volume 实证 top-20 USDT 永续，
// 机器证据落 app_config(md.t0.cohort)+ops_event(观测/量表/feed断更)。
// 只读公开端点零凭据；写径全走异步批通道（读循环零同步 DB 写）。
package mdsnap

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/rejects"
)

const (
	PublicURL  = "wss://ws.okx.com:443/ws/v5/public"
	pingEvery  = 20 * time.Second
	dataIdle   = 75 * time.Second // 全局业务帧看门狗（ack≠存活——帧时戳前移才证活）
	chanIdle   = 90 * time.Second // 分频道看门狗（trades/books5 顶流动集频道级静默=死）
	stableConn = 2 * time.Minute
	backoffMin = 2 * time.Second
	backoffMax = 60 * time.Second

	cohortKey    = "md.t0.cohort"   // app_config 证据册键（cohort 快照 JSON）
	cohortPerps  = 20               // USDT 永续帽
	cohortRawTop = 10               // 事件级原始成交标的帽（cohort 内 quote24h 榜）
	cohortTTL    = 6 * time.Hour    // cohort 重算拍距
	snapFresh    = 90 * time.Second // books5 帧鲜度窗（超龄不快照=覆盖缺口如实）
	statsEvery   = 10 * time.Minute // 行速/体积量表拍距
	feedEscalate = 30 * time.Minute // 持续断流升件阈（spec「持续断流升件」）

	seat      = "探测席"
	ticket    = "O-100006"
	eventStat = "量表"
	eventObs  = "观测"
	eventBrk  = "feed断更"
)

// GetFn REST 公开读件签名（okxexec.Client.PublicGet 同形——测试桩注）。
type GetFn func(ctx context.Context, pathWithQuery string) (json.RawMessage, error)

// Collector T0 采集器（连接+订阅+读循环+分钟快照/聚合拍+断线重连）。
type Collector struct {
	pool *pgxpool.Pool // PG-md（md_* 写+app_config 证据册）
	ev   *pgxpool.Pool // ops_event 证据面（nil=证据停摆——拒因记账不装死）
	get  GetFn
	url  string // 测试覆写指向 fake server
	now  func() time.Time

	rej *rejects.Door

	cohort atomic.Value // *Cohort（成员+raw 集+ctVal——读环/分钟拍共享）

	queue    chan writeItem
	frames   atomic.Int64
	lastFr   atomic.Int64    // 最近业务帧 UnixNano
	chanLast [2]atomic.Int64 // [0]=books5 [1]=trades 末业务帧

	snapMu    sync.Mutex
	snaps     map[string]snapEntry // inst→最新 books5 帧（分钟拍取快照）
	snapWrote map[string]time.Time // inst→已写 snap_minute 桶（每桶一行去重）
	aggMu     sync.Mutex
	aggs      map[string]*minuteAgg // inst→当前墙钟分钟聚合

	lastFeedBrk atomic.Int64 // feed断更事件去重窗锚（UnixNano）
	downSince   atomic.Int64 // 当前连续 outage 起点（0=连接面健康）
	feedEsc     atomic.Int64 // 升件闩（0/1——outage 新计重置）

	stats struct {
		sync.Mutex
		snaps, raws, aggs int64 // 累计落队行数（量表拍读）
		snapMiss          int64 // 超鲜度窗未快照数（覆盖缺口面）
	}
}

// New 装配（ev=nil 证据面停摆——md 写照走如实记）。
func New(pool, ev *pgxpool.Pool, get GetFn) *Collector {
	return &Collector{
		pool: pool, ev: ev, get: get, url: PublicURL,
		now:       time.Now,
		rej:       rejects.New("mdsnap", "parse_fail", "write_err", "cohort_fail", "dial_fail", "non_member"),
		queue:     make(chan writeItem, 8192),
		snaps:     map[string]snapEntry{},
		snapWrote: map[string]time.Time{},
		aggs:      map[string]*minuteAgg{},
	}
}

// Run 主循环：cohort 首载→写协程+分钟拍+量表拍+cohort 刷新环→拨号循环
// （重连=全量重订阅；cohort 变更→断流重连换订阅面=热启生效）。
func (c *Collector) Run(ctx context.Context, errc chan<- error) {
	go c.writer(ctx)
	go c.minuteLoop(ctx)
	go c.statsLoop(ctx)
	go c.cohortLoop(ctx, errc)

	backoff := backoffMin
	for ctx.Err() == nil {
		co, ok := c.cohort.Load().(*Cohort)
		if !ok || co == nil || len(co.Members) == 0 {
			c.rej.Inc("cohort_fail")
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff): // sched-exempt-ok：cohort 未载退避等待（非业务轮询）
			}
			backoff = min(backoff*2, backoffMax)
			continue
		}
		dialAt := time.Now()
		err := c.dialLoop(ctx, co)
		if ctx.Err() != nil {
			return
		}
		alive := time.Since(dialAt)
		backoff = retryBackoff(backoff, alive)
		if alive >= stableConn {
			c.feedRecovered() // 稳连=outage 闭环——断流账清零
		} else {
			down := c.downSince.Load()
			if down == 0 {
				down = c.now().UnixNano()
				c.downSince.Store(down)
			}
			c.feedBreak(ctx, err.Error(), c.now().Sub(time.Unix(0, down)))
		}
		log.Printf("[mdsnap] 连接终：%v——%s 后重连", err, backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff): // sched-exempt-ok：断线重连退避（非业务轮询）
		}
		backoff = min(backoff*2, backoffMax)
	}
}

func retryBackoff(cur time.Duration, alive time.Duration) time.Duration {
	if alive >= stableConn {
		return backoffMin
	}
	return cur
}

// memberSet 当前 cohort 成员集（inst→*Member；空集=cohort 未载）。
func (c *Collector) memberSet() map[string]*Member {
	co, _ := c.cohort.Load().(*Cohort)
	if co == nil {
		return nil
	}
	return co.ByInst
}

// isMember inst 是否在 cohort（订阅面外帧=防御拒）。
func (c *Collector) isMember(inst string) bool {
	m := c.memberSet()
	_, ok := m[inst]
	return ok
}

// snapEntry 最新 books5 帧快照件。
type snapEntry struct {
	venueTs time.Time
	recvTs  time.Time
	bids    json.RawMessage
	asks    json.RawMessage
}
