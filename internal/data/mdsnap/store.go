package mdsnap

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
)

// writeItem 队列行型（kind 分派——raw=事件级/agg=1m 聚合/snap=books5
// 分钟快照；三者同批次事务面）。
type writeItemKind byte

const (
	wiRaw writeItemKind = iota + 1
	wiAgg
	wiSnap
)

type writeItem struct {
	kind writeItemKind
	raw  rawTrade
	agg  minAggRow
	snap bookSnapRow
}

// rawTrade md_trades_raw 行件。
type rawTrade struct {
	instID  string
	tradeID string
	ts      time.Time
	px      float64
	sz      float64
	baseSz  *float64
	side    string
}

// minAggRow md_trades_1m 行件。
type minAggRow struct {
	instID     string
	bucket     time.Time
	open       float64
	high       float64
	low        float64
	close      float64
	volume     float64
	quoteVol   float64
	tradeCount int
	vwap       float64
	buyVol     float64
	sellVol    float64
}

// bookSnapRow md_books5_snap 行件（bids/asks=jsonb 原文数组）。
type bookSnapRow struct {
	instID     string
	venueTs    time.Time
	snapMinute time.Time
	bids       json.RawMessage
	asks       json.RawMessage
}

// writer 异步批量落库协程（队列→500ms/256 行 SendBatch——读环/分钟拍
// 零同步 DB 写，背压=队列满丢+write_err 计，不连坐）。
func (c *Collector) writer(ctx context.Context) {
	buf := make([]writeItem, 0, 256)
	tick := time.NewTicker(500 * time.Millisecond) // sched-exempt-ok：写批冲刷期界（批量落库节拍非业务轮询）
	defer tick.Stop()
	flush := func() {
		if len(buf) == 0 {
			return
		}
		if err := c.insertBatch(ctx, buf); err != nil {
			c.rej.Inc("write_err")
			log.Printf("[mdsnap] insertBatch 败：批=%d 行: %v", len(buf), err)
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
			if len(buf) >= 256 {
				flush()
			}
		case <-tick.C:
			flush()
		}
	}
}

// insertBatch 单事务三表分桶批量插（pgx.Batch 一次往返；venue 恒 'okx'，
// recv_ts 走列默认 now()）。
func (c *Collector) insertBatch(ctx context.Context, rows []writeItem) error {
	b := &pgx.Batch{}
	n := 0
	for _, it := range rows {
		switch it.kind {
		case wiRaw:
			r := it.raw
			b.Queue(`INSERT INTO md_trades_raw(ts,venue,inst_id,trade_id,px,sz,base_sz,side)
				VALUES($1,'okx',$2,$3,$4,$5,$6,$7)`,
				r.ts, r.instID, r.tradeID, r.px, r.sz, r.baseSz, r.side)
			n++
		case wiAgg:
			r := it.agg
			b.Queue(`INSERT INTO md_trades_1m(bucket,venue,inst_id,open,high,low,close,
				volume,quote_vol,trade_count,vwap,buy_vol,sell_vol)
				VALUES($1,'okx',$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
				ON CONFLICT (venue,inst_id,bucket) DO UPDATE SET
				open=EXCLUDED.open,high=EXCLUDED.high,low=EXCLUDED.low,close=EXCLUDED.close,
				volume=EXCLUDED.volume,quote_vol=EXCLUDED.quote_vol,trade_count=EXCLUDED.trade_count,
				vwap=EXCLUDED.vwap,buy_vol=EXCLUDED.buy_vol,sell_vol=EXCLUDED.sell_vol,recv_ts=now()`,
				r.bucket, r.instID, r.open, r.high, r.low, r.close,
				r.volume, r.quoteVol, r.tradeCount, r.vwap, r.buyVol, r.sellVol)
			n++
		case wiSnap:
			r := it.snap
			b.Queue(`INSERT INTO md_books5_snap(ts,venue,inst_id,bids,asks,snap_minute)
				VALUES($1,'okx',$2,$3::jsonb,$4::jsonb,$5)`,
				r.venueTs, r.instID, string(r.bids), string(r.asks), r.snapMinute)
			n++
		}
	}
	if n == 0 {
		return nil
	}
	br := c.pool.SendBatch(ctx, b)
	return br.Close()
}
