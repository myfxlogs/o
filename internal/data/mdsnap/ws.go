package mdsnap

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

// dialLoop 单连接生命周期：dial→订阅（books5+trades×cohort）→读循环+
// ping+看门狗（全局帧龄+分频道帧龄+cohort 指纹变更）。返回终因——
// 外层退避重连；cohort 变更=订阅面换指纹判死重连热启。
func (c *Collector) dialLoop(ctx context.Context, co *Cohort) error {
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, c.url, http.Header{})
	if err != nil {
		c.rej.Inc("dial_fail")
		return fmt.Errorf("dial: %w", err)
	}
	defer conn.Close()
	if err := c.subscribeCohort(conn, co); err != nil {
		return err
	}
	fp := fingerprint(co.ByInst)
	c.chanLast[0].Store(time.Now().UnixNano())
	c.chanLast[1].Store(time.Now().UnixNano())
	c.lastFr.Store(time.Now().UnixNano())
	log.Printf("[mdsnap] subscribed cohort=%d books5+trades url=%s", len(co.Members), c.url)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				errCh <- err
				return
			}
			if string(data) == "pong" {
				continue
			}
			c.handle(data)
		}
	}()
	ping := time.NewTicker(pingEvery) // sched-exempt-ok：WS 协议保活 ping（venue 要求 30s 内 ping——连接期界非业务轮询）
	defer ping.Stop()
	watch := time.NewTicker(10 * time.Second) // sched-exempt-ok：看门狗节拍（活性探针非业务轮询）
	defer watch.Stop()
	cohortTick := time.NewTicker(30 * time.Second) // sched-exempt-ok：cohort 变更指纹探针拍
	defer cohortTick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-errCh:
			return fmt.Errorf("read: %w", err)
		case <-ping.C:
			if err := conn.WriteMessage(websocket.TextMessage, []byte("ping")); err != nil {
				return fmt.Errorf("ping: %w", err)
			}
		case <-cohortTick.C:
			if fingerprint(c.memberSet()) != fp {
				return fmt.Errorf("cohort 指纹变（订阅面换——重连重订）")
			}
		case <-watch.C:
			if c.chanLast[0].Load() != 0 && time.Since(time.Unix(0, c.chanLast[0].Load())) > chanIdle {
				return fmt.Errorf("books5 频道帧静默 > %s（分频道看门狗重连）", chanIdle)
			}
			if c.chanLast[1].Load() != 0 && time.Since(time.Unix(0, c.chanLast[1].Load())) > chanIdle {
				return fmt.Errorf("trades 频道帧静默 > %s（分频道看门狗重连）", chanIdle)
			}
			if lf := c.lastFr.Load(); lf != 0 && time.Since(time.Unix(0, lf)) > dataIdle {
				return fmt.Errorf("业务帧静默 > %s（ack≠存活——看门狗判死重连）", dataIdle)
			}
		}
	}
}

// subscribeCohort cohort 全员 books5+trades 订阅（≤100 args/帧分帧——
// 22 成员×2 频道=44 args 单帧足；帧间节流同 okxws 律）。
func (c *Collector) subscribeCohort(conn *websocket.Conn, co *Cohort) error {
	var args []map[string]string
	for _, m := range co.Members {
		args = append(args,
			map[string]string{"channel": "books5", "instId": m.InstID},
			map[string]string{"channel": "trades", "instId": m.InstID})
	}
	for i := 0; i < len(args); i += 100 {
		end := min(i+100, len(args))
		if err := conn.WriteJSON(map[string]any{"op": "subscribe", "args": args[i:end]}); err != nil {
			return fmt.Errorf("subscribe 帧 %d-%d: %w", i, end, err)
		}
		if end < len(args) {
			time.Sleep(50 * time.Millisecond) // sched-exempt-ok：订阅节流
		}
	}
	return nil
}
