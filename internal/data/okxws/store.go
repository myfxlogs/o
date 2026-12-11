package okxws

import (
	"context"
	"log"
	"sort"
	"time"
)

// writer 异步批量落库协程：行队列→500ms/128 行触发 SendBatch（读循环零同步 DB 写——
// 背压不连坐 WS 读径，满丢弃已计 write_err 闸）。
func (c *Collector) writer(ctx context.Context) {
	buf := make([]rowItem, 0, 128)
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	var lastFlushFunding []rowItem // T-0197②：funding 行败后入缓重试一拍（幂等键同名无害）
	flush := func() {
		if len(buf) == 0 {
			return
		}
		// T-0197②：败弃全批静默根治——WARN 批大小/桶分布落行；
		// funding 行败后重试一拍（窗口消费幂等键同拍同值无害）。
		if fset := append(lastFlushFunding, fundingOnly(buf)...); len(fset) > 0 {
			buf2 := append(fset, buf...)
			lastFlushFunding = nil
			buf = buf2 // funding 缓行重试一拍再入批
		}
		sort.SliceStable(buf, func(i, j int) bool { // T-0198：锁序归一（键序与 projector 镜像批同律——同键集恒序死锁根修）
			ki, kj := rowKey(buf[i]), rowKey(buf[j])
			return ki < kj
		})
		if err := c.insertBatch(ctx, buf); err != nil {
			c.rej.Inc("write_err")
			lastFlushFunding = fundingOnly(buf) // funding 行入缓待下拍重试
			log.Printf("[okxws] insertBatch 败：批=%d 行（ticks=%d funding=%d mark=%d depth5=%d optsum=%d opttick=%d liq=%d）: %v",
				len(buf), countKind(buf, "tick"), countKind(buf, "funding"), countKind(buf, "mark"), countKind(buf, "depth5"), countKind(buf, "optsum"), countKind(buf, "opttick"), countKind(buf, "liq"), err)
		}
		buf = buf[:0]
	}
	for {
		select {
		case <-ctx.Done():
			flush()
			return
		case it := <-c.queue:
			buf = append(buf, it)
			if len(buf) >= 128 {
				flush()
			}
		case <-tick.C:
			flush()
		}
	}
}

// rowKey 批行冲突键序件（锁序归一判键——venue 恒 'okx' 不入键；
// inst_id 主键+channel/桶类次键）。
func rowKey(it rowItem) string {
	switch {
	case it.tick != nil:
		return "1:" + it.tick.instID
	case it.funding != nil:
		return "2:" + it.funding.instID
	case it.mark != nil:
		return "3:" + it.mark.instID + ":" + it.mark.channel
	case it.depth5 != nil:
		return "4:" + it.depth5.instID
	case it.kline != nil:
		return "5:" + it.kline.instID + ":" + it.kline.bar + ":" + it.kline.ts.UTC().Format("20060102150405")
	case it.optSum != nil:
		return "6:" + it.optSum.instID
	case it.optTick != nil:
		return "7:" + it.optTick.instID
	case len(it.liqs) > 0:
		return "8:" + it.liqs[0].instID + ":" + it.liqs[0].ts.UTC().Format("20060102150405.000")
	}
	return "9:"
}

// fundingOnly 批内 funding 行过滤件（T-0197②——重试一拍缓行径）。
func fundingOnly(buf []rowItem) []rowItem {
	out := make([]rowItem, 0, len(buf))
	for _, it := range buf {
		if it.funding != nil {
			out = append(out, it)
		}
	}
	return out
}

// countKind 桶分布计数（WARN 日志断点诊断件）。
func countKind(buf []rowItem, kind string) int {
	n := 0
	for _, it := range buf {
		switch kind {
		case "tick":
			if it.tick != nil {
				n++
			}
		case "funding":
			if it.funding != nil {
				n++
			}
		case "mark":
			if it.mark != nil {
				n++
			}
		case "depth5":
			if it.depth5 != nil {
				n++
			}
		case "kline":
			if it.kline != nil {
				n++
			}
		case "optsum":
			if it.optSum != nil {
				n++
			}
		case "opttick":
			if it.optTick != nil {
				n++
			}
		case "liq":
			if len(it.liqs) > 0 {
				n++
			}
		}
	}
	return n
}

// passThrottle T-0209②：per-inst 3s 最小写间隔（tickers/funding 同拍——
// T-0193 过拍闸量级沿；写洪防）。间隔内跳帧=不落行。收线帧必落——
// 终态不可被节流丢（工单#13065 candle 面）。
func (c *Collector) passThrottle(it rowItem) bool {
	var kind, inst string
	gap := 3 * time.Second
	switch {
	case it.tick != nil:
		kind, inst = "ticks", it.tick.instID
	case it.funding != nil:
		kind, inst = "funding", it.funding.instID
	case it.kline != nil && !it.kline.confirm:
		kind, inst = "klines", it.kline.instID+":"+it.kline.bar
	case it.optTick != nil: // O-32540：期权 ticker 同 3s 律（活跃子集有界）
		kind, inst = "opttick", it.optTick.instID
	case it.optSum != nil: // O-32540：opt-summary 增量洪——60s/inst 最新态节流
		kind, inst, gap = "optsum", it.optSum.instID, optSumMinInterval
	default:
		return true // mark/depth5/收线帧面不限
	}
	c.passMu.Lock()
	defer c.passMu.Unlock()
	if last, ok := c.passAt[kind+":"+inst]; ok && time.Since(last) < gap {
		return false
	}
	c.passAt[kind+":"+inst] = time.Now()
	return true
}
