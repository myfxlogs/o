// klinesub.go —— 工单#13065 日K采集臂：business 端点独立连接。
// 2026-11-13 venue 实测：candle* 频道全族（1D/1Dutc/1W/1H）于 /public 端点
// 全拒 60018「channel doesn't exist」，于 /business 返真帧——K 线面不在
// 公开端点，须独立连接。订阅集=活跃集同面（ActiveSetUnion 唯一真源），
// 帧径=公共 handle()→parseCandle→queue→writer 同幂等写面。
package okxws

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const BusinessURL = "wss://ws.okx.com:443/ws/v5/business"

// klineDataIdle candle 业务帧看门狗阈（工单#22844——订阅假死判死重连；
// 形成中 1D 帧 venue 秒级连推实证，活跃集任一在交易 inst 即常新）。
const klineDataIdle = 10 * time.Minute

// klineLoop business 端点连接臂：拨号→klineDial→终则退避重连。
// 独立于 public 连接的生命周期——candle 面死连不拖行情面（同 backoff 谱）。
func (c *Collector) klineLoop(ctx context.Context) {
	backoff := backoffMin
	for ctx.Err() == nil {
		// WS 订阅态=连接级——新连清零重订全活跃集（工单#22844：订阅图
		// 跨连存续→重连后零 subscribe 帧=假活静默死根因）。
		sub := map[string]bool{}
		t1sub := map[string]bool{} // O-100007：cohort×{1m,5m} 订阅图（键 inst|bar）
		conn, _, err := websocket.DefaultDialer.DialContext(ctx, c.bizURL, http.Header{})
		if err != nil {
			log.Printf("[okxws] business 拨号: %v——%s 后重试", err, backoff)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff): // sched-exempt-ok 退避重连期界
			}
			backoff = min(backoff*2, backoffMax)
			continue
		}
		err = c.klineDial(ctx, conn, sub, t1sub)
		_ = conn.Close()
		if ctx.Err() != nil {
			return
		}
		log.Printf("[okxws] business 连接终: %v——%s 后重连", err, backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff): // sched-exempt-ok 退避重连期界
		}
		backoff = min(backoff*2, backoffMax)
	}
}

// klineDial 单连接生命周期：活跃集 candle1D + cohort candle1m/5m 订阅→读循环+ping+30s 集重订。
func (c *Collector) klineDial(ctx context.Context, conn *websocket.Conn, sub, t1sub map[string]bool) error {
	c.klineSync(ctx, conn, sub, t1sub)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		for {
			mt, data, err := conn.ReadMessage()
			if err != nil {
				errCh <- err
				return
			}
			if mt == websocket.TextMessage && string(data) == "pong" {
				continue
			}
			c.handle(data)
		}
	}()
	ping := time.NewTicker(pingEvery) // sched-exempt-ok WS 心跳节
	defer ping.Stop()
	syncTick := time.NewTicker(30 * time.Second) // sched-exempt-ok 活跃集重订轮询
	defer syncTick.Stop()
	watch := time.NewTicker(30 * time.Second) // sched-exempt-ok candle 帧看门狗节
	defer watch.Stop()
	// 工单#22844：本连首帧宽限——lastKline 跨连存续，起表防旧戳即触发。
	c.lastKline.Store(time.Now().UnixNano())
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-errCh:
			return err
		case <-ping.C:
			if err := conn.WriteMessage(websocket.TextMessage, []byte("ping")); err != nil {
				return err
			}
		case <-syncTick.C:
			c.klineSync(ctx, conn, sub, t1sub)
		case <-watch.C:
			// 订阅假死自愈臂——有订无帧超 klineDataIdle 判死重连。
			if len(sub) == 0 {
				continue
			}
			idle := time.Since(time.Unix(0, c.lastKline.Load()))
			if idle > klineDataIdle {
				return fmt.Errorf("candle1D 业务帧静默 %s（订阅假死——看门狗判死重连）", idle.Round(time.Second))
			}
		}
	}
}

// klineSync 活跃集 candle1D + cohort candle1m/5m 动态重订：新入者加订、
// 出集者退订、60018 拒收不再重发（共表拒集读件——USDT 键域+拒集滤同
// tickGate 判据族）。O-100007：T1 cohort 册=app_config md.t0.cohort
// （O-100006 persistCohort 产物——缺席/空集=零 T1 订阅不虚构标的）。
func (c *Collector) klineSync(ctx context.Context, conn *websocket.Conn, sub, t1sub map[string]bool) {
	set, err := c.activeSet(ctx)
	if err != nil {
		c.rej.Inc("activeset_read_failed")
		return
	}
	var adds []map[string]string
	for inst := range set {
		if !sub[inst] && !c.refused(inst) && isUSDTInst(inst) {
			adds = append(adds, map[string]string{"channel": "candle1D", "instId": inst})
		}
	}
	if err := subscribeAll(conn, adds); err != nil {
		return
	}
	for _, a := range adds {
		sub[a["instId"]] = true
	}
	for inst := range sub {
		if !set[inst] {
			if err := conn.WriteJSON(subArgs("unsubscribe", "candle1D", inst)); err != nil {
				return
			}
			delete(sub, inst)
		}
	}
	if len(adds) > 0 {
		log.Printf("[okxws] business candle1D 订阅 insts=%d", len(sub))
	}
	c.t1Sync(ctx, conn, t1sub)
}

// t1Sync cohort×{candle1m,candle5m} 重订（O-100007——键 inst|bar；
// cohort 册读败=本轮 T1 面让位不连坐 1D 面；cohort 出集=退订）。
// O-100021 双判闸=t1WriteGate（T1Surface 宿主标记∧md_1122 表存在实证
// ∧restGet 在册——旧闸 restGet!=nil 即 T1 面=假前提实证：SG 瘦件
// attachLocalWritePred 注 restGet 后 cohort 镜像非空→误订写无表库，
// 42P01 批毒连丢 ticks/funding；闸假=本轮让位不退订已订——表存在
// 实证为瞬态读败时订阅面不抖）。
func (c *Collector) t1Sync(ctx context.Context, conn *websocket.Conn, t1sub map[string]bool) {
	if !c.t1WriteGate(ctx) {
		return
	}
	cohort, err := c.t1Cohort(ctx)
	if err != nil {
		return // 册缺席/读败——T1 订阅面让位（1D 面不受影响）
	}
	want := map[string]bool{}
	for inst := range cohort {
		for _, bar := range t1KlineBars {
			want[t1SeriesKey(inst, bar)] = true
		}
	}
	var adds []map[string]string
	for key := range want {
		inst, bar := t1SplitKey(key)
		if !t1sub[key] && !c.refused(inst) && isUSDTInst(inst) {
			adds = append(adds, map[string]string{"channel": "candle" + bar, "instId": inst})
		}
	}
	if err := subscribeAll(conn, adds); err != nil {
		return
	}
	for _, a := range adds {
		t1sub[t1SeriesKey(a["instId"], strings.TrimPrefix(a["channel"], "candle"))] = true
	}
	for key := range t1sub {
		if !want[key] {
			inst, bar := t1SplitKey(key)
			if err := conn.WriteJSON(subArgs("unsubscribe", "candle"+bar, inst)); err != nil {
				return
			}
			delete(t1sub, key)
		}
	}
	if len(adds) > 0 {
		log.Printf("[okxws] business T1 candle 订阅 series=%d", len(t1sub))
	}
}

// refuseMark/refused 60018 拒收集互斥面（public/business 双臂读环并发写同
// 表——拒因=inst 不存在者 venue 侧双臂同真，共表合理；重连清表=自然放行）。
func (c *Collector) refuseMark(inst string) {
	c.refuseMu.Lock()
	defer c.refuseMu.Unlock()
	if c.refuseSub != nil {
		c.refuseSub[inst] = true
	}
}
func (c *Collector) refused(inst string) bool {
	c.refuseMu.Lock()
	defer c.refuseMu.Unlock()
	return c.refuseSub != nil && c.refuseSub[inst]
}

// refuseSnap 拒集读快照（迭代面前先快照再遍历——锁内读指针防换表竞）。
func (c *Collector) refuseSnap() map[string]bool {
	c.refuseMu.Lock()
	defer c.refuseMu.Unlock()
	out := make(map[string]bool, len(c.refuseSub))
	for k := range c.refuseSub {
		out[k] = true
	}
	return out
}

// refuseReset 重连清表（dialLoop 指件换表——指针读写同锁）。
func (c *Collector) refuseReset() {
	c.refuseMu.Lock()
	defer c.refuseMu.Unlock()
	c.refuseSub = map[string]bool{}
}
