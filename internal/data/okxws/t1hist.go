// t1hist.go —— O-100007 T1 史臂二：OI 5m 历史+资金费历史回填。
// OI：/api/v5/rubik/stat/contracts/open-interest-history?period=5m——
//
//	venue 实测公开零凭据（2026-12-10 探针 200）；行=[ts_ms,oi,oiCcy,
//	oiUsd] 字符串数组；只收已闭桶（ts+5m<=now——在成形桶禁落防半值
//	冻结）；缺值 NULL 不落 0（spec 硬验收）。写=md_oi_hist 超表
//	ON CONFLICT DO NOTHING（闭桶不可变——重扫幂等）。
//
// 资金费：/api/v5/public/funding-rate-history——对象行 fundingTime ms
//
//	+realizedRate（缺省回退 fundingRate）；写=md_funding 正表复用
//	（bridge UQ(venue,inst_id,ts) 在册）ON CONFLICT DO UPDATE
//	funding_rate=realized——结算实收率权威覆写预测同键值（T-0199
//	阶梯序列语义：结算拍后 realized 为真）。next_funding_* 史行
//	恒 NULL（历史无前瞻字段）。
//
// 两臂共用 md_t1_backfill 游标册（bar='oi5m'/'fund'）+同分页守卫
// （空页/最老 ts 不动=触底——before 参未被 venue 认防死循环）。
package okxws

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"
)

// t1OiStep/t1FundStep 史臂入口（bar='oi5m'/'fund'——游标册同 md_t1_backfill）。
func (c *Collector) t1OiStep(ctx context.Context, inst string, st *t1State) {
	c.t1HistStep(ctx, inst, "oi5m", st)
}
func (c *Collector) t1FundStep(ctx context.Context, inst string, st *t1State) {
	c.t1HistStep(ctx, inst, "fund", st)
}

func (c *Collector) t1HistStep(ctx context.Context, inst, bar string, st *t1State) {
	var path string
	switch bar {
	case "oi5m":
		path = fmt.Sprintf("/api/v5/rubik/stat/contracts/open-interest-history?instId=%s&period=5m&limit=%d",
			inst, t1PageLimit)
	case "fund":
		path = fmt.Sprintf("/api/v5/public/funding-rate-history?instId=%s&limit=%d",
			inst, t1PageLimit)
	default:
		return
	}
	if !st.done && st.cursorMs != nil {
		path += "&before=" + strconv.FormatInt(*st.cursorMs, 10)
	}
	raw, err := c.restGet(ctx, path)
	if err != nil {
		st.lastErr = err.Error()
		c.rej.Inc("t1_backfill_err")
		c.t1SaveState(ctx, inst, bar, st)
		return
	}
	st.lastErr = ""
	switch bar {
	case "oi5m":
		c.t1OiPage(ctx, inst, st, raw)
	case "fund":
		c.t1FundPage(ctx, inst, st, raw)
	}
}

// t1RawRows 史臂页解码：oi=数组的数组 / fund=对象数组——统一取 []json.RawMessage。
func t1RawRows(raw json.RawMessage) []json.RawMessage {
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil
	}
	return rows
}

// t1OiPage OI 页落账：闭桶守卫+NULL 不落 0+触底判定。
func (c *Collector) t1OiPage(ctx context.Context, inst string, st *t1State, raw json.RawMessage) {
	rows := t1RawRows(raw)
	if len(rows) == 0 {
		st.done = true
		c.t1SaveState(ctx, inst, "oi5m", st)
		return
	}
	now := time.Now().UTC()
	minMs := int64(1<<62 - 1)
	n := 0
	for _, e := range rows {
		var a []string
		if err := json.Unmarshal(e, &a); err != nil || len(a) < 2 {
			continue
		}
		ms, err := strconv.ParseInt(a[0], 10, 64)
		if err != nil || ms <= 0 {
			continue
		}
		if ms < minMs {
			minMs = ms
		}
		ts := time.UnixMilli(ms).UTC()
		if ts.Add(5 * time.Minute).After(now) {
			continue // 在成形桶禁落（半值冻结防——闭桶才真）
		}
		f := func(i int) *float64 {
			if i >= len(a) {
				return nil
			}
			v, err := strconv.ParseFloat(a[i], 64)
			if err != nil {
				return nil // 缺值 NULL 不落 0
			}
			return &v
		}
		oi, oiccy, oiusd := f(1), f(2), f(3)
		if _, err := c.pool.Exec(ctx, `INSERT INTO md_oi_hist
			(venue,inst_id,ts,oi,oi_ccy,oi_usd,recv_ts)
			VALUES('okx',$1,$2,$3,$4,$5,now())
			ON CONFLICT (venue,inst_id,ts) DO NOTHING`,
			inst, ts, oi, oiccy, oiusd); err != nil {
			st.lastErr = err.Error()
			c.rej.Inc("t1_backfill_err")
			c.t1SaveState(ctx, inst, "oi5m", st)
			return
		}
		n++
	}
	st.pages++
	st.rowsWritten += int64(n)
	c.t1HistAdvance(ctx, inst, "oi5m", st, minMs)
}

// t1FundPage 资金费页落账：realizedRate 权威（缺省回退 fundingRate）。
func (c *Collector) t1FundPage(ctx context.Context, inst string, st *t1State, raw json.RawMessage) {
	rows := t1RawRows(raw)
	if len(rows) == 0 {
		st.done = true
		c.t1SaveState(ctx, inst, "fund", st)
		return
	}
	minMs := int64(1<<62 - 1)
	n := 0
	for _, e := range rows {
		var m struct {
			FundingTime  string `json:"fundingTime"`
			FundingRate  string `json:"fundingRate"`
			RealizedRate string `json:"realizedRate"`
		}
		if err := json.Unmarshal(e, &m); err != nil {
			continue
		}
		ms, err := strconv.ParseInt(m.FundingTime, 10, 64)
		if err != nil || ms <= 0 {
			continue
		}
		if ms < minMs {
			minMs = ms
		}
		rateStr := m.RealizedRate
		if rateStr == "" {
			rateStr = m.FundingRate
		}
		rate, err := strconv.ParseFloat(rateStr, 64)
		if err != nil {
			continue // 费率不可解析=该行无事实——跳过不落 0
		}
		if _, err := c.pool.Exec(ctx, `INSERT INTO md_funding
			(ts,inst_id,funding_rate,next_funding_ts,next_funding_rate,recv_ts)
			VALUES($1,$2,$3,NULL,NULL,now())
			ON CONFLICT (venue,inst_id,ts) DO UPDATE SET
			funding_rate=EXCLUDED.funding_rate, recv_ts=now()
			WHERE md_funding.funding_rate IS DISTINCT FROM EXCLUDED.funding_rate`,
			time.UnixMilli(ms).UTC(), inst, rate); err != nil {
			st.lastErr = err.Error()
			c.rej.Inc("t1_backfill_err")
			c.t1SaveState(ctx, inst, "fund", st)
			return
		}
		n++
	}
	st.pages++
	st.rowsWritten += int64(n)
	c.t1HistAdvance(ctx, inst, "fund", st, minMs)
}

// t1HistAdvance 史臂游标推进+触底判定（空页/no_progress/窗底三路）。
func (c *Collector) t1HistAdvance(ctx context.Context, inst, bar string, st *t1State, minMs int64) {
	if minMs == int64(1<<62-1) {
		st.done = true // 页全坏=触底
		c.t1SaveState(ctx, inst, bar, st)
		return
	}
	if st.cursorMs != nil && minMs >= *st.cursorMs {
		st.done = true
		st.lastErr = "no_progress"
		c.t1SaveState(ctx, inst, bar, st)
		return
	}
	st.cursorMs = &minMs
	if !time.UnixMilli(minMs).UTC().After(st.windowStart) {
		st.done = true
	}
	c.t1SaveState(ctx, inst, bar, st)
}
