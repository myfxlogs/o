package okxws

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// batchStmt 批内单句（sql+参+hist 落账键——快径拼 pgx.Batch 单批
// 隐式事务；隔离兜底径逐句 Exec。hist 非空=T1 回填臂落账计数候选，
// 句成才入账——批成/句成两径同律）。
type batchStmt struct {
	sql  string
	args []any
	hist string
}

// insertBatch 分桶批量插（快径=pgx.Batch 单批隐式事务一次往返，venue 列
// 默认 'okx'；T-0123 状态表化：ticks/mark 改 upsert 末帧覆盖，books5 零读者
// 停写撤订阅，funding 有窗口消费者仍追加+30d 保留期）。
// O-100021 防御副件：批内坏句隔离不连坐——pgx Batch=隐式事务一句坏
// 全批弃（42P01 缺表/42601 列错两连实证同病毒杀 ticks/funding）。快径
// 单批不变；批败→逐句 Exec 兜底，败句弃计（batch_stmt_drop 闸）、兄弟
// 句照落，返 err 仍触发 writer funding 缓重试+write_err——部分成不
// 等于全成，静默吞败=假进展同型病。
func (c *Collector) insertBatch(ctx context.Context, rows []rowItem) error {
	stmts := make([]batchStmt, 0, len(rows))
	for _, it := range rows {
		switch {
		case it.tick != nil:
			r := it.tick
			stmts = append(stmts, batchStmt{sql: `INSERT INTO md_ticks(ts,inst_id,last,bid,ask,vol_24h) VALUES($1,$2,$3,$4,$5,$6)
				ON CONFLICT (venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,last=EXCLUDED.last,
				bid=EXCLUDED.bid,ask=EXCLUDED.ask,vol_24h=EXCLUDED.vol_24h,recv_ts=now()`,
				args: []any{r.ts, r.instID, r.last, r.bid, r.ask, r.vol24h}})
		case it.funding != nil:
			r := it.funding
			// T-0169：md_funding UNIQUE(venue,inst_id,ts)（fin_0066 双链同加）——
			// funding-rate 帧 ts=结算拍（结算前恒值），逐拍裸 INSERT 必撞键；
			// 同键同拍即同值 DO NOTHING（D-0030 §六 per-table 键表）。
			stmts = append(stmts, batchStmt{sql: `INSERT INTO md_funding(ts,inst_id,funding_rate,next_funding_ts,next_funding_rate) VALUES($1,$2,$3,$4,$5)
				ON CONFLICT (venue,inst_id,ts) DO UPDATE SET recv_ts=now()
			WHERE md_funding.funding_rate IS DISTINCT FROM EXCLUDED.funding_rate
			   OR md_funding.recv_ts < now()-interval '60 seconds' -- T-0199：末次确认口径（阶梯序列 recv_ts 随确认帧鲜——funding_view 血统戳回分钟级）`,
				args: []any{r.ts, r.instID, r.fundingRate, r.nextFundingTs, r.nextFundingRate}})
		case it.mark != nil:
			r := it.mark
			stmts = append(stmts, batchStmt{sql: `INSERT INTO md_mark_index(ts,inst_id,channel,px) VALUES($1,$2,$3,$4)
				ON CONFLICT (venue,inst_id,channel) DO UPDATE SET ts=EXCLUDED.ts,
				px=EXCLUDED.px,recv_ts=now()`,
				args: []any{r.ts, r.instID, r.channel, r.px}})
		case it.kline != nil: // 工单#13065：md_klines upsert——形成中帧同键覆写至收线
			r := it.kline
			if r.bar == "1m" || r.bar == "5m" { // O-100007：T1 超表路由（无 bar 列——表名即周期）
				st := batchStmt{sql: fmt.Sprintf(`INSERT INTO %s(inst_id,ts,o,h,l,c,vol,vol_ccy,confirm) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
					ON CONFLICT (venue,inst_id,ts) DO UPDATE SET o=EXCLUDED.o,h=EXCLUDED.h,l=EXCLUDED.l,
					c=EXCLUDED.c,vol=EXCLUDED.vol,vol_ccy=EXCLUDED.vol_ccy,confirm=EXCLUDED.confirm,recv_ts=now()`,
					t1Table(r.bar)),
					args: []any{r.instID, r.ts, r.o, r.h, r.l, r.c, r.vol, r.volCcy, r.confirm}}
				if r.hist {
					st.hist = t1SeriesKey(r.instID, r.bar)
				}
				stmts = append(stmts, st)
				break
			}
			if r.bar != "1D" {
				break // 未知 bar=不入库（防域污染——词表外静默丢）
			}
			stmts = append(stmts, batchStmt{sql: `INSERT INTO md_klines(inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
				ON CONFLICT (venue,inst_id,bar,ts) DO UPDATE SET o=EXCLUDED.o,h=EXCLUDED.h,l=EXCLUDED.l,
				c=EXCLUDED.c,vol=EXCLUDED.vol,vol_ccy=EXCLUDED.vol_ccy,confirm=EXCLUDED.confirm,recv_ts=now()`,
				args: []any{r.instID, r.bar, r.ts, r.o, r.h, r.l, r.c, r.vol, r.volCcy, r.confirm}})
		case it.optSum != nil: // O-32540：md_opt_summary 最新态 upsert（全字段覆盖——最新赢同 md_ticks 律）
			r := it.optSum
			stmts = append(stmts, batchStmt{sql: `INSERT INTO md_opt_summary(ts,inst_id,delta,gamma,theta,vega,
				mark_vol,bid_vol,ask_vol,vol_lv,fwd_px,distance,buy_apr,sell_apr,lever)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
				ON CONFLICT (venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,
				delta=EXCLUDED.delta,gamma=EXCLUDED.gamma,theta=EXCLUDED.theta,
				vega=EXCLUDED.vega,mark_vol=EXCLUDED.mark_vol,bid_vol=EXCLUDED.bid_vol,
				ask_vol=EXCLUDED.ask_vol,vol_lv=EXCLUDED.vol_lv,fwd_px=EXCLUDED.fwd_px,
				distance=EXCLUDED.distance,buy_apr=EXCLUDED.buy_apr,
				sell_apr=EXCLUDED.sell_apr,lever=EXCLUDED.lever,recv_ts=now()`,
				args: []any{r.ts, r.instID, r.delta, r.gamma, r.theta, r.vega, r.markVol,
					r.bidVol, r.askVol, r.volLv, r.fwdPx, r.distance, r.buyApr,
					r.sellApr, r.lever}})
		case it.optTick != nil: // O-32540：md_opt_ticker 最新态 upsert
			r := it.optTick
			stmts = append(stmts, batchStmt{sql: `INSERT INTO md_opt_ticker(ts,inst_id,last,last_sz,bid_px,bid_sz,
				ask_px,ask_sz,vol_24h) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
				ON CONFLICT (venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,
				last=EXCLUDED.last,last_sz=EXCLUDED.last_sz,bid_px=EXCLUDED.bid_px,
				bid_sz=EXCLUDED.bid_sz,ask_px=EXCLUDED.ask_px,ask_sz=EXCLUDED.ask_sz,
				vol_24h=EXCLUDED.vol_24h,recv_ts=now()`,
				args: []any{r.ts, r.instID, r.last, r.lastSz, r.bidPx, r.bidSz, r.askPx,
					r.askSz, r.vol24h}})
		case len(it.liqs) > 0: // O-35587②：md_liquidation 事件流水——天然键去重 DO NOTHING（重试/重连重推幂等）
			for _, r := range it.liqs {
				stmts = append(stmts, batchStmt{sql: `INSERT INTO md_liquidation(ts,inst_id,inst_family,uly,pos_side,side,sz,bk_px,bk_loss,ccy)
					VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
					ON CONFLICT (venue,inst_id,ts,pos_side,side,sz,bk_px) DO NOTHING`,
					args: []any{r.ts, r.instID, r.instFam, r.uly, r.posSide, r.side, r.sz, r.bkPx, r.bkLoss, r.ccy}})
			}
		case it.depth5 != nil: // T-0139：md_signal kind='depth5'——特征值 upsert（有界状态表）
			r := it.depth5
			meta, _ := json.Marshal(map[string]any{
				"bid_usd": r.bidUSD, "ask_usd": r.askUSD,
				"best_bid": r.bestBid, "best_ask": r.bestAsk})
			stmts = append(stmts, batchStmt{sql: `INSERT INTO md_signal(kind,key,val,meta,ts) VALUES('depth5',$1,$2,$3::jsonb,$4)
				ON CONFLICT (kind,key) DO UPDATE SET val=EXCLUDED.val,
				meta=EXCLUDED.meta, ts=EXCLUDED.ts`,
				args: []any{r.instID, r.spreadBP, string(meta), r.ts}})
		}
	}
	if len(stmts) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for _, s := range stmts {
		b.Queue(s.sql, s.args...)
	}
	br := c.pool.SendBatch(ctx, b)
	err := br.Close()
	if err == nil {
		for _, s := range stmts {
			if s.hist != "" {
				c.t1LandedAdd(s.hist, 1)
			}
		}
		return nil
	}
	// 隔离兜底：逐句 Exec——败句弃计、兄弟句照落。
	var firstErr error
	fails := 0
	for _, s := range stmts {
		if _, e := c.pool.Exec(ctx, s.sql, s.args...); e != nil {
			fails++
			if firstErr == nil {
				firstErr = e
			}
			continue
		}
		if s.hist != "" {
			c.t1LandedAdd(s.hist, 1)
		}
	}
	if fails > 0 {
		c.rej.Inc("batch_stmt_drop")
		return fmt.Errorf("批隔离：%d/%d 句败（首因 %v）", fails, len(stmts), firstErr)
	}
	return nil
}
