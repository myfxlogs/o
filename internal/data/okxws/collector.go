package okxws

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/netmeter"
	"o/internal/platform/notify"
	"o/internal/platform/rejects"
	"o/internal/platform/roster"
)

// 端点/节流钉（skill okx-market-ws：WS=h1 Upgrade 非 h2；ping 帧=文本 "ping"）。
const (
	PublicURL  = "wss://ws.okx.com:443/ws/v5/public"
	pingEvery  = 20 * time.Second
	dataIdle   = 75 * time.Second // 业务帧看门狗（ack≠存活——帧时戳前移才证活）
	chanIdle   = 45 * time.Second // O-78593：分频道看门狗须给 60s 鲜度验收留重连余量
	stableConn = 2 * time.Minute  // O-78593：稳定连接存活阈——过线后重连退避归零防陈退避造盲窗
	backoffMin = 2 * time.Second
	backoffMax = 60 * time.Second
	symbolsKey = "okx.symbols"

	employeeName, employeeDept, employeeTitle = "行情巡", "data", "OKX 公开行情采集岗"
)

// Collector OKX 公开 WS 采集器（连接+订阅+读循环+断线重连）。
type Collector struct {
	pool    *pgxpool.Pool
	cfg     *config.Client
	rej     *rejects.Door
	url     string  // 测试覆写指向 fake server
	bizURL  string  // business 端点（测试覆写指 fake——klineLoop 用）
	restGet ScanGet // REST 公开读件（AttachRestGet 注——回填臂用,nil=臂停）
	queue   chan rowItem

	frames                     atomic.Int64 // 业务帧计数（观测面）
	lastFrame                  atomic.Int64 // 最近业务帧 UnixNano（status 端点/看门狗同读）
	lastKline                  atomic.Int64 // 最近 candle 业务帧 UnixNano（business 臂看门狗——工单#22844）
	Stats                      *Door        // 别名 rej（对外观测名）
	meter                      *netmeter.Meter
	al                         *notify.Alerter
	refuseSub                  map[string]bool // 60018 拒收集（本连接内生效——T-0133 ③；public/business 双臂共表+refuseMu 互斥）
	refuseMu                   sync.Mutex
	lastCensus, lastSpotCensus time.Time // SWAP/现货普查最近跑点（#18314/O-41366——仅 backfillLoop 单写者读写,免锁）
	t1Mu                       sync.Mutex
	t1CohortCache              map[string]string // O-100007：cohort 册缓存（inst→mkt，60s TTL）
	t1CohortAt                 time.Time
	t1TablesOK                 *bool // O-100021：md_1122 表存在实证缓存（60s TTL）
	t1TablesAt                 time.Time
	t1LandedMu                 sync.Mutex
	t1Landed                   map[string]int64 // O-100007：T1 K线臂真落账计数（inst|bar→行数——rows_written 唯一真源，enqueue 不计）
	FullSub                    bool             // T-0137 桥面全量 WS 订阅（index-tickers/mark-price 同订——dev 蒸馏面）
	// T1Surface T1 写面宿主标记（O-100021——cmd/collector OCI 装配置真；
	// cmd/core SG 瘦件缺席=订阅/回填双臂结构性归零。restGet 注入曾被
	// 当面归属判据=假前提实证：SG attachLocalWritePred 注 restGet 后
	// cohort 册镜像非空→误订 T1 写无表库，insertBatch 42P01 批毒连丢
	// ticks/funding。双判闸=本标记∧md_1122 表存在实证，缺一面闲）。
	T1Surface bool
	AlertKind string // 面死告警 kind 覆写（桥=bridge_stale；缺省 okxws_face_dead）
	// mark-price REST 轮询读件已随 T-0171 快照价格全面退役全撤——mark/index
	// 行唯一来源=WS（桥全量订阅+SG 活跃集 tickers），REST 只准条款/目录注册面。
	// ExpandSymbols 宇宙扩件（T-0122：okx.symbols 含 "*"=放开全 SWAP+季度
	// 期货——装配层挂 instruments 实读闭包，未挂=键面拒签 fail-closed）。
	ExpandSymbols func(ctx context.Context) ([]string, error)

	// T-0139 桥二期信号面：books5 复活（D-0022——特征值非原始盘口；标的集
	// 可配置域 okx.depth5.symbols，非全宇宙防桥自造洪泛）。
	depth5Syms []string
	// T-0209：SG 开仓闸行情自供谓词——inst∈活跃集（fin_position 未平仓
	// ∪fin_strategy 非 retired）才落表；nil=全写（dev 全宇宙径不动）。
	LocalWritePred func(kind, instID string) bool
	passAt         map[string]time.Time // T-0209②：per-inst 末写戳
	passMu         sync.Mutex

	ctvFeed      func(ctx context.Context) (map[string]float64, error) // SWAP ctVal 读件（USD 额换算）
	ctvMu        sync.Mutex                                            // T-0191：ctv 字段读写互斥（reload 协程×读环并发）
	ctvCache     map[string]float64
	ctvAt        time.Time
	ctvReloading bool                 // T-0191：后台重载飞行中闸（≤1 次/60s 节流——帧频防 venue 打爆）
	depth5At     map[string]time.Time // per-inst 蒸馏写节流（特征值 5s 鲜度足够）
	chanMu       sync.Mutex           // O-78593：分频道活性戳互斥（读环×看门狗）
	chanLast     map[string]time.Time // 分频道末业务帧——全局帧戳不掩单频道死

	// O-32540 期权链采集面（covered-call 研究数据前置——加法件：
	// nil=期权面缺席既有径零扰；opt-summary 族键订阅+活跃子集
	// tickers+周期快照臂）。
	Opt *OptChain
}

// AttachMeter 挂带宽计量件（T-0057：nil=不计量）。
func (c *Collector) AttachMeter(m *netmeter.Meter) { c.meter = m }

// AttachOptChain 挂期权链目录供给件（O-32540——nil=期权面缺席；
// 装配层 cmd/collector 挂 okxexec.PublicGet 实读闭包）。
func (c *Collector) AttachOptChain(oc *OptChain) { c.Opt = oc }

// AttachAlerter 挂业主告警通道（T-0128 返修②——面死告警走 humanize kind
// 非 log 前缀；nil=测试/无装配 log 退路）。
func (c *Collector) AttachAlerter(a *notify.Alerter) { c.al = a }

type Door = rejects.Door

// NewCollector 默认参数版（生产径）。
func NewCollector(pool *pgxpool.Pool, cfg *config.Client) *Collector {
	return &Collector{
		pool: pool, cfg: cfg, url: PublicURL, bizURL: BusinessURL,
		rej: rejects.New("okxws", "non_usdt_instid", "seq_gap", "parse_fail", "write_err", "symbols_missing",
			"activeset_read_failed", "depth5_no_ctval", "klineback_err", "univ_expand_err",
			"t1_state_err", "t1_backfill_err", "t1_gap_err", "batch_stmt_drop"),
		queue:     make(chan rowItem, 1024),
		refuseSub: map[string]bool{},
		passAt:    make(map[string]time.Time),
		chanLast:  make(map[string]time.Time),
		Stats:     nil,
	}
}

// Run 采集主循环：Register「行情巡」→Beat→写协程→拨号循环（重连=全量重订阅；
// symbols 代次变化→断流重连换新订阅面=热启生效）。阻塞至 ctx 取消。
func (c *Collector) Run(ctx context.Context, errc chan<- error) {
	c.Stats = c.rej
	if err := roster.Register(ctx, c.pool, employeeName, employeeDept, employeeTitle, nil); err != nil {
		if ctx.Err() == nil {
			errc <- fmt.Errorf("行情巡 register: %w", err)
		}
		return
	}
	go roster.BeatLoop(ctx, c.pool, employeeName, 30*time.Second, errc)
	go c.writer(ctx)
	go c.staleWatch(ctx)      // T-0129 面级断流告警（全订阅标的齐冻=面死显形）
	go c.klineLoop(ctx)       // 工单#13065：business 端点 candle1D 日K臂（独立连接）
	go c.backfillLoop(ctx)    // 工单#13065 切片③：日K史面自举回填臂
	go c.t1BackfillLoop(ctx)  // O-100007：T1 cohort 分钟级回填臂（cohort 缺席自闲）
	go c.optSnapshotLoop(ctx) // O-32540：期权活跃链周期快照臂（Opt nil=自停）

	backoff := backoffMin
	for ctx.Err() == nil {
		syms, err := c.symbols(ctx)
		if err != nil {
			c.rej.Inc("symbols_missing")
			log.Printf("[okxws] %s 读败/缺席：%v——%ss 后重试（fail-closed 不虚构标的集）", symbolsKey, err, backoff)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, backoffMax)
			continue
		}
		c.depth5Syms = c.depth5Symbols(ctx) // 桥面深度集热启（重连拍刷新）
		fp := subscriptionFingerprint(syms, c.depth5Syms)
		dialAt := time.Now()
		err = c.dialLoop(ctx, syms, fp)
		if ctx.Err() != nil {
			return
		}
		backoff = retryBackoff(backoff, time.Since(dialAt))
		log.Printf("[okxws] 连接终：%v——%s 后重连", err, backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, backoffMax)
	}
}

// retryBackoff O-78593：退避只对连败/连败式重订风暴收缩；连接已稳定
// 存活过阈即证明 venue/链路恢复，旧退避必须归零——否则一次历史连败
// 会把数日后的普通断线也拖进 60s 盲窗。
func retryBackoff(cur time.Duration, alive time.Duration) time.Duration {
	if alive >= stableConn {
		return backoffMin
	}
	return cur
}

// dialLoop 单连接生命周期：dial→订阅→读循环+ping+看门狗+订阅面指纹探针。
// 返回终因（错误/订阅面变）——外层退避重连。
func (c *Collector) dialLoop(ctx context.Context, syms []string, fp string) error {
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, c.url, http.Header{})
	if err != nil {
		return fmt.Errorf("dial: %w", err)
	}
	defer conn.Close()
	// T-0122 返修②：OKX WS 单帧订阅 ≤100 args（全宇宙 ~500 arg 单帧被拍
	// 死——分帧多 op 续发，订阅节流件在 subscribeAll 内）。
	if err := subscribeAll(conn, c.subscribeSet(syms)); err != nil {
		return err
	}
	// T-0139 books5 复活订阅（D-0022 桥面信号域——标的集可配置非全宇宙）。
	// T-0191 二巡：无 ctv 读件不订（SG 瘦件 AttachCTV 零挂=c.ctvFeed==nil——
	// 订了也只能全拒=venue 带宽白烧+拒因假病；禁反向挂 feed=双产白烧）。
	if len(c.depth5Syms) > 0 && c.ctvFeed == nil {
		log.Printf("[okxws] 无 ctv 读件不订 books5（depth5=桥域产出面——SG 瘦件不产）")
	}
	if len(c.depth5Syms) > 0 && c.ctvFeed != nil {
		if c.ctvFeed != nil { // ctv 预载（读循环零同步外呼——帧径只查缓存）
			if m, err := c.ctvFeed(ctx); err == nil {
				c.ctvMu.Lock()
				c.ctvCache = m
				c.ctvAt = time.Now()
				c.ctvMu.Unlock()
			} else {
				c.rej.Inc("depth5_no_ctval")
			}
		}
		args := make([]map[string]string, 0, len(c.depth5Syms))
		for _, s := range c.depth5Syms {
			args = append(args, map[string]string{"channel": "books5", "instId": s})
		}
		if err := subscribeAll(conn, args); err != nil {
			return fmt.Errorf("books5 subscribe: %w", err)
		}
		c.depth5At = map[string]time.Time{}
		log.Printf("[okxws] books5 桥面订阅 syms=%d（信号蒸馏域）", len(c.depth5Syms))
	}
	c.optSubscribe(ctx, conn)                            // O-32540：期权链订阅（加法件 fail-open——读败跳过不炸主连接）
	if err := c.subscribeLiquidation(conn); err != nil { // O-35587②：清算事件流频道级订阅
		return err
	}
	log.Printf("[okxws] subscribed syms=%d url=%s", len(syms), c.url)
	// T-0132 活跃集 tickers 动态重订（增删订阅帧不重建连接——fin_position
	// 在仓+fin_proposal 在途+fin_strategy 非退役的 inst_id 才配成交价级实时性）。
	// T-0133 幽灵标的滤除+分帧加订+60018 拒收集（件在 subscribe.go——棘轮）。
	subTick := map[string]bool{}
	c.refuseReset() // 重连清表（business 臂拒项随表换清=重试自然放行）
	syncActive := func() { c.syncActiveSet(ctx, conn, syms, subTick) }
	syncActive() // 连接建立即加订当前活跃集
	// 看门狗起表（T-0050 根修——订阅成功即起表消盲区：75s 无帧判死重连）。
	c.lastFrame.Store(time.Now().UnixNano())
	for _, ch := range c.expectedFastChannels(syms, subTick) {
		c.armChannel(ch)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		for {
			mt, data, err := conn.ReadMessage()
			if err != nil {
				errCh <- err
				return
			}
			if mt == websocket.TextMessage && string(data) == "pong" {
				continue
			}
			c.handle(data)
		}
	}()
	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	watch := time.NewTicker(10 * time.Second)
	defer watch.Stop()
	actTick := time.NewTicker(30 * time.Second) // sched-exempt-ok 活跃集轮询
	defer actTick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-errCh:
			return fmt.Errorf("read: %w", err)
		case <-ping.C:
			if err := conn.WriteMessage(websocket.TextMessage, []byte("ping")); err != nil {
				return fmt.Errorf("ping: %w", err)
			}
		case <-actTick.C:
			syncActive() // 活跃集变化→增删订阅帧
		case <-watch.C:
			if dead := c.deadFastChannels(syms, subTick, chanIdle); len(dead) > 0 {
				return fmt.Errorf("频道帧静默 %v > %s（部分订阅死≠连接死——分频道看门狗重连）", dead, chanIdle)
			}
			if idle := time.Since(time.Unix(0, c.lastFrame.Load())); c.lastFrame.Load() != 0 && idle > dataIdle {
				return fmt.Errorf("业务帧静默 %s > %s（ack≠存活——看门狗判死重连）", idle.Round(time.Second), dataIdle)
			}
			if nfp, err := c.subscriptionFingerprintNow(ctx); err == nil && nfp != fp {
				return fmt.Errorf("订阅面指纹变（%s/depth5/目录热启——重连换订阅面）", symbolsKey)
			}
		}
	}
}

// FrameCount 业务帧累计（status 观测面）。
func (c *Collector) FrameCount() int64 { return c.frames.Load() }

// LastFrame 最近业务帧时刻（status/看门狗观测面）。
func (c *Collector) LastFrame() time.Time { return time.Unix(0, c.lastFrame.Load()) }

// passThrottle 已迁 store.go（写径节流同域件——棘轮行数归位）。
