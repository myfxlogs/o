package mdsnap

import (
	"time"
)

// minuteAgg 墙钟分钟聚合件（bucket=recv 对齐分钟——venue ts 精度见
// md_trades_raw；baseSz 缺席=量字段按 0 累计但 count 照记不虚构量）。
type minuteAgg struct {
	bucket                 time.Time
	open, high, low, close float64
	vol, quoteVol          float64
	buyVol, sellVol        float64
	count                  int
}

// aggAdd trades 笔入当前墙钟分钟聚合（跨分钟界=旧桶落队换新桶——
// out-of-order 跨分钟笔开新桶如实不串桶）。
func (c *Collector) aggAdd(instID string, px float64, baseSz *float64, side string) {
	b := c.now().Truncate(time.Minute)
	bs := 0.0
	if baseSz != nil {
		bs = *baseSz
	}
	c.aggMu.Lock()
	defer c.aggMu.Unlock()
	a := c.aggs[instID]
	if a == nil || !a.bucket.Equal(b) {
		if a != nil {
			c.enqueueAgg(instID, a)
		}
		a = &minuteAgg{bucket: b, open: px, high: px, low: px, close: px}
		c.aggs[instID] = a
	}
	if px > a.high {
		a.high = px
	}
	if px < a.low {
		a.low = px
	}
	a.close = px
	a.vol += bs
	a.quoteVol += px * bs
	a.count++
	if side == "buy" {
		a.buyVol += bs
	} else {
		a.sellVol += bs
	}
}

// enqueueAgg 聚合件落队（vwap=quoteVol/vol，vol=0 时 vwap=0 如实非 NaN）。
func (c *Collector) enqueueAgg(instID string, a *minuteAgg) {
	vwap := 0.0
	if a.vol > 0 {
		vwap = a.quoteVol / a.vol
	}
	c.stats.Lock()
	c.stats.aggs++
	c.stats.Unlock()
	c.enqueue(writeItem{kind: wiAgg, agg: minAggRow{
		instID: instID, bucket: a.bucket, open: a.open, high: a.high,
		low: a.low, close: a.close, volume: a.vol, quoteVol: a.quoteVol,
		tradeCount: a.count, vwap: vwap, buyVol: a.buyVol, sellVol: a.sellVol,
	}})
}

// flushStaleAggs 分钟拍冲刷过期桶（bucket<当前墙钟分钟才落——当前分钟
// 桶继续累积防同 PK 拆桶覆写丢量；tick 30s 节拍=落账滞后≤30s）。
func (c *Collector) flushStaleAggs() {
	cur := c.now().Truncate(time.Minute)
	c.aggMu.Lock()
	defer c.aggMu.Unlock()
	for id, a := range c.aggs {
		if a.bucket.Before(cur) {
			c.enqueueAgg(id, a)
			delete(c.aggs, id)
		}
	}
}

// flushAllAggs 终了冲刷（ctx 取消/关停——全桶含当前分钟如实落账）。
func (c *Collector) flushAllAggs() {
	c.aggMu.Lock()
	defer c.aggMu.Unlock()
	for id, a := range c.aggs {
		c.enqueueAgg(id, a)
		delete(c.aggs, id)
	}
}
