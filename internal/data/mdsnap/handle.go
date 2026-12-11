package mdsnap

import (
	"encoding/json"
	"log"
	"time"
)

// handle 帧分流：books5→最新快照槽（分钟拍取）；trades→raw 队列（raw
// 集标的）+1m 聚合（全 cohort）。帧到即证频道活（先于解析拒/写节流）。
// event=error 帧（订阅拒/限速/符号无效）=venue 显式告警——journal 留痕
// 可观测（spec「符号无效/限速必须可观测」）。
func (c *Collector) handle(data []byte) {
	var msg frameMsg
	if err := json.Unmarshal(data, &msg); err != nil {
		c.rej.Inc("parse_fail")
		return
	}
	if msg.Event == "error" {
		log.Printf("[mdsnap] venue error 帧: %s", string(data))
		return
	}
	if msg.Event != "" {
		return // subscribe ack 事件帧非业务
	}
	if len(msg.Data) == 0 {
		return
	}
	instID := msg.Arg.InstID
	if instID == "" || !c.isMember(instID) {
		if instID != "" {
			c.rej.Inc("non_member")
		}
		return
	}
	switch msg.Arg.Channel {
	case "books5":
		c.chanLast[0].Store(time.Now().UnixNano())
		c.frames.Add(1)
		c.lastFr.Store(time.Now().UnixNano())
		for _, raw := range msg.Data {
			row, ok := parseBooks5Frame(instID, raw)
			if !ok {
				c.rej.Inc("parse_fail")
				continue
			}
			c.snapMu.Lock()
			c.snaps[instID] = snapEntry{venueTs: row.ts, recvTs: c.now(), bids: row.bids, asks: row.asks}
			c.snapMu.Unlock()
		}
	case "trades":
		c.chanLast[1].Store(time.Now().UnixNano())
		c.frames.Add(1)
		c.lastFr.Store(time.Now().UnixNano())
		rows, bad := parseTradesFrame(msg.Data)
		if bad > 0 {
			for i := 0; i < bad; i++ {
				c.rej.Inc("parse_fail")
			}
		}
		for _, r := range rows {
			if r.instID != instID { // arg.instId 与行内 instId 不一致=异常帧拒
				c.rej.Inc("non_member")
				continue
			}
			m := c.memberSet()[r.instID]
			if m == nil {
				continue
			}
			// base_sz 折算：SWAP=sz×ctVal；SPOT=sz 同值；ctVal 缺席=NULL 如实
			var baseSz *float64
			if bs := r.sz * m.CtVal; m.CtVal > 0 && bs > 0 {
				baseSz = &bs
			}
			if m.Raw {
				c.stats.Lock()
				c.stats.raws++
				c.stats.Unlock()
				c.enqueue(writeItem{kind: wiRaw, raw: rawTrade{
					instID: r.instID, tradeID: r.tradeID, ts: r.ts,
					px: r.px, sz: r.sz, baseSz: baseSz, side: r.side}})
			}
			c.aggAdd(r.instID, r.px, baseSz, r.side)
		}
	}
}

// enqueue 写队列（满=丢+计 write_err——背压不连坐读环，同 okxws 律）。
func (c *Collector) enqueue(it writeItem) {
	select {
	case c.queue <- it:
	default:
		c.rej.Inc("write_err")
	}
}
