// t1heal.go —— O-100007 T1 尾愈+空洞扫描臂。
// 尾愈=done 序列每扫拉最新页 have-check 补断连窗缺齿（klineback 1D
// 同律）；空洞扫描=confirm=1 相邻间隔>周期且双端老于宽限→md_t1_gap
// 记档（缺=缺——forward-fill 禁令落地处，研究消费按空洞清单剔除）。
package okxws

import (
	"context"
	"sort"
	"time"
)

// t1TailHeal 尾愈：最新页 confirm=1 行 have-check 补缺（断连窗缺齿回补
// ——klineback 1D 同律；全窗行幂等 upsert 由 writer ON CONFLICT 兜底）。
func (c *Collector) t1TailHeal(ctx context.Context, inst, bar string, st *t1State, candles []*klineRow) {
	if len(candles) == 0 {
		return
	}
	tbl := t1Table(bar)
	lo, hi := candles[0].ts, candles[len(candles)-1].ts
	qrows, err := c.pool.Query(ctx,
		`SELECT ts FROM `+tbl+` WHERE venue='okx' AND inst_id=$1 AND ts>=$2 AND ts<=$3`,
		inst, lo, hi)
	if err != nil {
		st.lastErr = err.Error()
		c.t1SaveState(ctx, inst, bar, st)
		return
	}
	have := map[int64]bool{}
	for qrows.Next() {
		var ts time.Time
		if qrows.Scan(&ts) == nil {
			have[ts.UnixMilli()] = true
		}
	}
	qrows.Close()
	for _, k := range candles {
		if have[k.ts.UnixMilli()] || k.ts.Before(st.windowStart) {
			continue
		}
		select {
		case c.queue <- rowItem{kline: k}:
			st.rowsWritten++
		case <-ctx.Done():
			return
		}
	}
	c.t1SaveState(ctx, inst, bar, st)
}

// t1ScanGaps 空洞扫描（纯判据可测面）：confirm=1 升序相邻对，间隔>
// 周期且两端 ts 均老于宽限→md_t1_gap 记档（ON CONFLICT 幂等——重扫
// 同洞不重复行；缺=缺不补——forward-fill 禁令在此落地）。
func (c *Collector) t1ScanGaps(ctx context.Context, inst, bar string, candles []*klineRow) {
	asc := make([]*klineRow, len(candles))
	copy(asc, candles)
	sort.Slice(asc, func(i, j int) bool { return asc[i].ts.Before(asc[j].ts) })
	graceBefore := time.Now().UTC().Add(-t1GapGrace)
	interval := time.Duration(t1BarMs(bar)) * time.Millisecond
	for i := 1; i < len(asc); i++ {
		c.t1ScanGapPairAt(ctx, inst, bar, asc[i].ts, asc[i-1].ts, interval, graceBefore)
	}
}

// t1ScanGapPair 跨页边界单对判据（newerTs=较新行/olderTs=较老行）。
func (c *Collector) t1ScanGapPair(ctx context.Context, inst, bar string, newerTs, olderTs time.Time) {
	c.t1ScanGapPairAt(ctx, inst, bar, newerTs, olderTs,
		time.Duration(t1BarMs(bar))*time.Millisecond,
		time.Now().UTC().Add(-t1GapGrace))
}

// t1ScanGapPairAt 单对空洞判+记档（间隔>周期且双端老于宽限→md_t1_gap
// ON CONFLICT 幂等——重扫同洞不重复行）。
func (c *Collector) t1ScanGapPairAt(ctx context.Context, inst, bar string,
	newerTs, olderTs time.Time, interval time.Duration, graceBefore time.Time) {
	if newerTs.After(graceBefore) || olderTs.After(graceBefore) {
		return // 近端未收线簇不判（confirm 过滤残余假缺）
	}
	d := newerTs.Sub(olderTs)
	if d <= interval {
		return
	}
	missing := int(d/interval) - 1
	if missing <= 0 {
		return
	}
	if _, err := c.pool.Exec(ctx, `INSERT INTO md_t1_gap
		(venue,inst_id,bar,gap_start,gap_end,missing_bars,src,recv_ts)
		VALUES('okx',$1,$2,$3,$4,$5,'backfill_scan',now())
		ON CONFLICT (venue,inst_id,bar,gap_start) DO NOTHING`,
		inst, bar, newerTs, olderTs, missing); err != nil {
		c.rej.Inc("t1_gap_err")
	}
}
