package mdsnap

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"o/internal/platform/writefail"
)

// emitEvent ops_event 证据行（ev=nil=证据面停摆不装死；自带 10s 期界
// ——PG 挂不冻结拍环，同 writefail 律）。
func (c *Collector) emitEvent(ctx context.Context, event, note string) {
	if c.ev == nil {
		return
	}
	rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := c.ev.Exec(rctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES($1,$2,$3,$4)`,
		seat, event, ticket, note); err != nil {
		c.rej.Inc("write_err")
		log.Printf("[mdsnap] ops_event 落败(%s): %v", event, err)
	}
}

// minuteLoop 30s 拍：过期聚合桶冲刷 + books5 每分钟快照蒸馏落队
// （最新帧取快照——同 snap_minute 只写一行防重；超鲜度窗=覆盖缺口
// 如实计 snapMiss 不冒充覆盖）。
func (c *Collector) minuteLoop(ctx context.Context) {
	tick := time.NewTicker(30 * time.Second) // sched-exempt-ok：分钟聚合冲刷+快照拍（半分钟粒度非业务轮询）
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			c.flushAllAggs()
			return
		case <-tick.C:
			c.flushStaleAggs()
			c.snapBeat()
		}
	}
}

// snapBeat books5 分钟快照蒸馏（读环零 DB 写——帧缓存→队列→writer 批
// 落；venue ts 分钟桶去重，每桶至多一行）。
func (c *Collector) snapBeat() {
	now := c.now()
	co := c.memberSet()
	c.snapMu.Lock()
	defer c.snapMu.Unlock()
	for id := range co {
		e, ok := c.snaps[id]
		if !ok {
			continue
		}
		if now.Sub(e.recvTs) > snapFresh {
			c.stats.Lock()
			c.stats.snapMiss++
			c.stats.Unlock()
			continue
		}
		b := e.venueTs.Truncate(time.Minute)
		if c.snapWrote[id].Equal(b) {
			continue
		}
		c.snapWrote[id] = b
		c.stats.Lock()
		c.stats.snaps++
		c.stats.Unlock()
		c.enqueue(writeItem{kind: wiSnap, snap: bookSnapRow{
			instID: id, venueTs: e.venueTs, snapMinute: b,
			bids: e.bids, asks: e.asks,
		}})
	}
}

// statsLoop 10min 量表拍：帧速/落队行数/队列深度/拒因/覆盖缺口——
// 「行速/体积速率落 ops_event」spec 验收面（体积=行数×行宽近似——
// raw 行最宽，按行数口径如实记不虚构字节）。
func (c *Collector) statsLoop(ctx context.Context) {
	tick := time.NewTicker(statsEvery) // sched-exempt-ok：量表拍距（10min 低频）
	defer tick.Stop()
	var lastFrames int64
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			fr := c.frames.Load()
			fps := float64(fr-lastFrames) / statsEvery.Seconds()
			lastFrames = fr
			c.stats.Lock()
			snaps, raws, aggs, miss := c.stats.snaps, c.stats.raws, c.stats.aggs, c.stats.snapMiss
			c.stats.Unlock()
			// raws 计数在 handle 落队点累——见 handle.go enqueue 旁路
			rej := c.rej.Snapshot()
			var rk []string
			for k, v := range rej {
				if v > 0 {
					rk = append(rk, fmt.Sprintf("%s=%d", k, v))
				}
			}
			sort.Strings(rk)
			note := fmt.Sprintf("帧=%d(%.1f/s) 队列=%d 落队 snap=%d raw=%d agg=%d 快照缺口=%d 拒因[%s]",
				fr, fps, len(c.queue), snaps, raws, aggs, miss, strings.Join(rk, ","))
			c.emitEvent(ctx, eventStat, note)
		}
	}
}

// feedBreak 断流事件（dialLoop 终因→Run 调用——去重窗内至多一报；
// 连续 outage>feedEscalate 走 writefail 升件——「持续断流升件」spec
// 验收面；恢复=下次稳定连接清零重计）。
func (c *Collector) feedBreak(ctx context.Context, reason string, downFor time.Duration) {
	now := c.now()
	last := time.Unix(0, c.lastFeedBrk.Load())
	if now.Sub(last) > 10*time.Minute {
		c.lastFeedBrk.Store(now.UnixNano())
		c.emitEvent(ctx, eventBrk, fmt.Sprintf("断流重连: %s（已断 %s）", reason, downFor.Round(time.Second)))
	}
	if downFor > feedEscalate && c.feedEsc.CompareAndSwap(0, 1) {
		writefail.Report(ctx, seat, ticket, "mdsnap_feed",
			fmt.Sprintf("books5/trades feed 持续断流> %s（最近因: %s）", feedEscalate, reason))
	}
}

// feedRecovered 稳定连接恢复（downSince 清零+升件闩复位——新 outage
// 重新计龄重新可升）。
func (c *Collector) feedRecovered() {
	c.downSince.Store(0)
	c.feedEsc.Store(0)
}
