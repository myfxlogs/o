package okxpriv

import (
	"context"
	"encoding/json"
	"log"
	"sort"
	"strconv"
	"time"
)

// privMsg 私有帧（arg.channel 分流；data[]=载荷行族）。
// eventType=snapshot（权威全量非零币种）/event_update（只载变动币种——
// O-97743 部分推送实证：SATS 39.4 亿缺席被读面误作真零 phantom
// ledger_diff）；curPage=snapshot 分页游标（首页=1 重置累计面，续页并入）。
type privMsg struct {
	Event string `json:"event"`
	Arg   struct {
		Channel string `json:"channel"`
	} `json:"arg"`
	Code      string                       `json:"code"`
	Msg       string                       `json:"msg"`
	EventType string                       `json:"eventType"`
	CurPage   int                          `json:"curPage"`
	Data      []map[string]json.RawMessage `json:"data"`
}

func str(d map[string]json.RawMessage, k string) string {
	var s string
	if v, ok := d[k]; ok {
		_ = json.Unmarshal(v, &s)
	}
	return s
}
func num(d map[string]json.RawMessage, k string) float64 {
	s := str(d, k)
	if s == "" {
		return 0
	}
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// handle 帧分流：login ack 验败=fail-loud 关连（外层重连）；事件→事实行+末帧缓存+快照刷写。
func (c *Collector) handle(ctx context.Context, data []byte) {
	var msg privMsg
	if err := json.Unmarshal(data, &msg); err != nil {
		c.rej.Inc("parse_fail")
		return
	}
	if msg.Event != "" {
		if msg.Event == "error" || (msg.Event == "login" && msg.Code != "0") {
			c.rej.Inc("login_fail")
			log.Printf("[okxpriv] 服务端 error/login 帧: %s", data)
		}
		return
	}
	c.frames.Add(1)
	c.lastFrm.Store(time.Now().UnixNano())
	ch := msg.Arg.Channel
	acctChan := ch == "account" || ch == "balance_and_position"
	// O-97743：snapshot 首页=权威全量重置累计面（缺席币种=真零出册）；
	// event_update/续页/无 eventType 帧只并入不重置（缺席=未变非归零）。
	if acctChan && msg.EventType == "snapshot" && msg.CurPage <= 1 {
		delete(c.acctDetails, ch)
	}
	for _, d := range msg.Data {
		// details[]（account 频道实拍形状——per-ccy eq/avail 行，生产库 md_account_events
		// 亲证 2026-10-23）：逐 ccy 拆行进末帧缓存，快照行才有 per-ccy equity/avail 双值。
		if raw, ok := d["details"]; ok {
			var rows []map[string]json.RawMessage
			if err := json.Unmarshal(raw, &rows); err != nil {
				c.rej.Inc("parse_fail")
			} else {
				var acc map[string]json.RawMessage
				if acctChan {
					if c.acctDetails == nil {
						c.acctDetails = map[string]map[string]json.RawMessage{}
					}
					acc = c.acctDetails[ch]
					if acc == nil {
						acc = map[string]json.RawMessage{}
						c.acctDetails[ch] = acc
					}
				}
				for _, dr := range rows {
					dc := str(dr, "ccy")
					if dc == "" {
						continue
					}
					// O-97743：按 ccy 合并累计（含零值行——真零须覆写旧值，
					// 下游「缺席=0」读径才不把真零币种读成旧余额）。
					if acc != nil {
						if rb, merr := json.Marshal(dr); merr == nil {
							acc[dc] = rb
						}
					}
					deq := num(dr, "eq") // ccy 本位口径（快照行 ccy 键=行本位——USDT 行对账自洽）
					if deq == 0 {
						deq = num(dr, "eqUsd")
					}
					if deq != 0 {
						c.lastEq[dc] = deq
					}
					av := num(dr, "availEq") // unified 可用权益（扣保证金占用——闲余判据取值源）
					if av == 0 {
						av = num(dr, "availBal")
					}
					if av != 0 {
						c.setAvail(dc, av)
					}
				}
				// 落行载荷=累计全集（非本帧原文）+frameEventType 留痕
				// 全量/部分帧语义——对账 REST 兜底取证判据面。
				if acc != nil {
					if merged := mergedDetailsJSON(acc); merged != nil {
						d["details"] = merged
					}
					et, _ := json.Marshal(msg.EventType)
					d["frameEventType"] = et
				}
			}
		}
		ccy := str(d, "ccy")
		if ccy == "" {
			ccy = "USDT" // balance_and_position 账户行币种归一（快照行 Currency=USDT 口径）
		}
		eq := num(d, "eqUsd")
		if eq == 0 {
			eq = num(d, "eq")
		}
		instID := str(d, "instId")
		blob, _ := json.Marshal(d)
		if _, err := c.pool.Exec(ctx, `INSERT INTO md_account_events(ts,venue,channel,ccy,inst_id,data)
			VALUES(now(),$1,$2,$3,$4,$5)
			ON CONFLICT (venue,channel,ccy,inst_id) DO UPDATE SET ts=EXCLUDED.ts,
			data=EXCLUDED.data,recv_ts=now()`, c.venueOr(), msg.Arg.Channel, ccy, instID, blob); err != nil {
			c.rej.Inc("write_err")
		}
		if eq != 0 {
			c.lastEq[ccy] = eq
		}
	}
	// T-0048：快照写面拆除——md_account_events append-only 行已是同源真源。
	// 余额/持仓变动=一切到账事件（funding 结算/手续费/成交）——触发 bills 记账拉取。
	if msg.Arg.Channel == "account" || msg.Arg.Channel == "balance_and_position" {
		c.tryBills(ctx)
	}
}

// mergedDetailsJSON 累计 details 行→按 ccy 序稳定载荷（空集=nil 保原帧
// 不替换——不替换优于写空数组误清读面）。
func mergedDetailsJSON(acc map[string]json.RawMessage) json.RawMessage {
	if len(acc) == 0 {
		return nil
	}
	ccys := make([]string, 0, len(acc))
	for k := range acc {
		ccys = append(ccys, k)
	}
	sort.Strings(ccys)
	rows := make([]json.RawMessage, 0, len(ccys))
	for _, k := range ccys {
		rows = append(rows, acc[k])
	}
	b, err := json.Marshal(rows)
	if err != nil {
		return nil
	}
	return b
}

// setAvail 末帧 avail 缓存写（懒初始化——测试直构 Collector 无 map 场景不炸）。
func (c *Collector) setAvail(ccy string, v float64) {
	if c.lastAvail == nil {
		c.lastAvail = map[string]float64{}
	}
	c.lastAvail[ccy] = v
}

// bootstrapEquity 一次性账户首读播种末帧 equity（boot 锚定——非轮询面；
// 拉取件=装配层注入 bootFn）。读败=warn 不炸（流事件续源仍可成立）。
func (c *Collector) bootstrapEquity(ctx context.Context) {
	if c.bootFn == nil {
		return
	}
	eqs, err := c.bootFn(ctx)
	if err != nil {
		log.Printf("[okxpriv] boot 首读败（流事件续源仍成立）: %v", err)
		return
	}
	for ccy, v := range eqs {
		c.lastEq[ccy] = v
	}
}
