package okxws

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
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

// insertBatch 单事务三表分桶批量插（pgx.Batch——一次往返，venue 列默认 'okx'；
// T-0123 状态表化：ticks/mark 改 upsert 末帧覆盖，books5 零读者停写撤订阅，
// funding 有窗口消费者仍追加+30d 保留期）。
func (c *Collector) insertBatch(ctx context.Context, rows []rowItem) error {
	b := &pgx.Batch{}
	landed := map[string]int64{} // O-100007：T1 回填臂 hist 行按序列预统——批成才入真账（prepare 败=整批弃不计）
	n := 0
	for _, it := range rows {
		switch {
		case it.tick != nil:
			r := it.tick
			b.Queue(`INSERT INTO md_ticks(ts,inst_id,last,bid,ask,vol_24h) VALUES($1,$2,$3,$4,$5,$6)
				ON CONFLICT (venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,last=EXCLUDED.last,
				bid=EXCLUDED.bid,ask=EXCLUDED.ask,vol_24h=EXCLUDED.vol_24h,recv_ts=now()`,
				r.ts, r.instID, r.last, r.bid, r.ask, r.vol24h)
			n++
		case it.funding != nil:
			r := it.funding
			// T-0169：md_funding UNIQUE(venue,inst_id,ts)（fin_0066 双链同加）——
			// funding-rate 帧 ts=结算拍（结算前恒值），逐拍裸 INSERT 必撞键；
			// 同键同拍即同值 DO NOTHING（D-0030 §六 per-table 键表）。
			b.Queue(`INSERT INTO md_funding(ts,inst_id,funding_rate,next_funding_ts,next_funding_rate) VALUES($1,$2,$3,$4,$5)
				ON CONFLICT (venue,inst_id,ts) DO UPDATE SET recv_ts=now()
			WHERE md_funding.funding_rate IS DISTINCT FROM EXCLUDED.funding_rate
			   OR md_funding.recv_ts < now()-interval '60 seconds' -- T-0199：末次确认口径（阶梯序列 recv_ts 随确认帧鲜——funding_view 血统戳回分钟级）`,
				r.ts, r.instID, r.fundingRate, r.nextFundingTs, r.nextFundingRate)
			n++
		case it.mark != nil:
			r := it.mark
			b.Queue(`INSERT INTO md_mark_index(ts,inst_id,channel,px) VALUES($1,$2,$3,$4)
				ON CONFLICT (venue,inst_id,channel) DO UPDATE SET ts=EXCLUDED.ts,
				px=EXCLUDED.px,recv_ts=now()`,
				r.ts, r.instID, r.channel, r.px)
			n++
		case it.kline != nil: // 工单#13065：md_klines upsert——形成中帧同键覆写至收线
			r := it.kline
			if r.bar == "1m" || r.bar == "5m" { // O-100007：T1 超表路由（无 bar 列——表名即周期）
				b.Queue(fmt.Sprintf(`INSERT INTO %s(inst_id,ts,o,h,l,c,vol,vol_ccy,confirm) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
					ON CONFLICT (venue,inst_id,ts) DO UPDATE SET o=EXCLUDED.o,h=EXCLUDED.h,l=EXCLUDED.l,
					c=EXCLUDED.c,vol=EXCLUDED.vol,vol_ccy=EXCLUDED.vol_ccy,confirm=EXCLUDED.confirm,recv_ts=now()`,
					t1Table(r.bar)),
					r.instID, r.ts, r.o, r.h, r.l, r.c, r.vol, r.volCcy, r.confirm)
				if r.hist {
					landed[t1SeriesKey(r.instID, r.bar)]++
				}
				n++
				break
			}
			if r.bar != "1D" {
				break // 未知 bar=不入库（防域污染——词表外静默丢）
			}
			b.Queue(`INSERT INTO md_klines(inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
				ON CONFLICT (venue,inst_id,bar,ts) DO UPDATE SET o=EXCLUDED.o,h=EXCLUDED.h,l=EXCLUDED.l,
				c=EXCLUDED.c,vol=EXCLUDED.vol,vol_ccy=EXCLUDED.vol_ccy,confirm=EXCLUDED.confirm,recv_ts=now()`,
				r.instID, r.bar, r.ts, r.o, r.h, r.l, r.c, r.vol, r.volCcy, r.confirm)
			n++
		case it.optSum != nil: // O-32540：md_opt_summary 最新态 upsert（全字段覆盖——最新赢同 md_ticks 律）
			r := it.optSum
			b.Queue(`INSERT INTO md_opt_summary(ts,inst_id,delta,gamma,theta,vega,
				mark_vol,bid_vol,ask_vol,vol_lv,fwd_px,distance,buy_apr,sell_apr,lever)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
				ON CONFLICT (venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,
				delta=EXCLUDED.delta,gamma=EXCLUDED.gamma,theta=EXCLUDED.theta,
				vega=EXCLUDED.vega,mark_vol=EXCLUDED.mark_vol,bid_vol=EXCLUDED.bid_vol,
				ask_vol=EXCLUDED.ask_vol,vol_lv=EXCLUDED.vol_lv,fwd_px=EXCLUDED.fwd_px,
				distance=EXCLUDED.distance,buy_apr=EXCLUDED.buy_apr,
				sell_apr=EXCLUDED.sell_apr,lever=EXCLUDED.lever,recv_ts=now()`,
				r.ts, r.instID, r.delta, r.gamma, r.theta, r.vega, r.markVol,
				r.bidVol, r.askVol, r.volLv, r.fwdPx, r.distance, r.buyApr,
				r.sellApr, r.lever)
			n++
		case it.optTick != nil: // O-32540：md_opt_ticker 最新态 upsert
			r := it.optTick
			b.Queue(`INSERT INTO md_opt_ticker(ts,inst_id,last,last_sz,bid_px,bid_sz,
				ask_px,ask_sz,vol_24h) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
				ON CONFLICT (venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,
				last=EXCLUDED.last,last_sz=EXCLUDED.last_sz,bid_px=EXCLUDED.bid_px,
				bid_sz=EXCLUDED.bid_sz,ask_px=EXCLUDED.ask_px,ask_sz=EXCLUDED.ask_sz,
				vol_24h=EXCLUDED.vol_24h,recv_ts=now()`,
				r.ts, r.instID, r.last, r.lastSz, r.bidPx, r.bidSz, r.askPx,
				r.askSz, r.vol24h)
			n++
		case len(it.liqs) > 0: // O-35587②：md_liquidation 事件流水——天然键去重 DO NOTHING（重试/重连重推幂等）
			for _, r := range it.liqs {
				b.Queue(`INSERT INTO md_liquidation(ts,inst_id,inst_family,uly,pos_side,side,sz,bk_px,bk_loss,ccy)
					VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
					ON CONFLICT (venue,inst_id,ts,pos_side,side,sz,bk_px) DO NOTHING`,
					r.ts, r.instID, r.instFam, r.uly, r.posSide, r.side, r.sz, r.bkPx, r.bkLoss, r.ccy)
				n++
			}
		case it.depth5 != nil: // T-0139：md_signal kind='depth5'——特征值 upsert（有界状态表）
			r := it.depth5
			meta, _ := json.Marshal(map[string]any{
				"bid_usd": r.bidUSD, "ask_usd": r.askUSD,
				"best_bid": r.bestBid, "best_ask": r.bestAsk})
			b.Queue(`INSERT INTO md_signal(kind,key,val,meta,ts) VALUES('depth5',$1,$2,$3::jsonb,$4)
				ON CONFLICT (kind,key) DO UPDATE SET val=EXCLUDED.val,
				meta=EXCLUDED.meta, ts=EXCLUDED.ts`,
				r.instID, r.spreadBP, string(meta), r.ts)
			n++
		}
	}
	if n == 0 {
		return nil
	}
	br := c.pool.SendBatch(ctx, b)
	err := br.Close()
	if err == nil {
		for k, v := range landed {
			c.t1LandedAdd(k, v)
		}
	}
	return err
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
