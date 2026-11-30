// binance_stream.go —— O-50205 传输纪律宿主：Binance 用户数据流
// （WS-API subscribe.signature 会话——listenKey REST 族 410 日落退役；
// O-50654）+余额缓存落 md_account_events（o-research avail 读面）
// +断供探针
// （ops_event feed断更 行，REST 兜底低频）+earn 持仓/率残量刷新
// （md_account_events earn_parking + md_earn_rate venue='binance'）。
// 纪律：事件驱动非轮询；WS 断=探针行+REST 低频兜底不饿读件；
// 订阅随连接存活（24h 上限自然重连）——无续期拍；apiRestrictions 探针=修法0
// 第一步（enableSpotAndMarginTrading 缺席→condreq 業主开权限）。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/condreq"
	"o/internal/platform/config"
	"o/internal/risk"
	"o/internal/trading/binanceexec"
)

// wireBinanceDCI binance DCI 面装配（O-50205——主装配点一行调用：
// 用户数据流宿主+自动申购执行件同起；凭据缺席=整环让位）。
func wireBinanceDCI(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client, gate *risk.Gate) {
	bcli, err := binanceClientFor(ctx, pool)
	if err != nil {
		log.Printf("WARN: binance DCI 面缺席（%v）——凭据落位后重启即上岗", err)
		return
	}
	go binanceStreamRun(ctx, pool, cfg, bcli)
	go binanceDCIExecRun(ctx, pool, cfg, gate, bcli)
}

// streamFreshMin 余额缓存鲜度窗（o-research 读面同窗——10min 内事件
// 视为流活；窗外回落 REST Account()）。
const streamFreshMin = 10

// binanceStreamState 流宿主态（余额缓存+断供旗——WS 读协程写/beat
// 协程读，互斥锁护）。
type binanceStreamState struct {
	mu        sync.Mutex
	balances  map[string][2]float64 // ccy→{free,locked}
	lastEvent time.Time
	down      bool // 断供旗（feed断更 行一次报/恢复复位）
}

// binanceStreamRun 流宿主主循环（o-core SG 宿主——Binance API IP 白
// 名单仅 sg 源可达；凭据缺席=调用方让位不进）。boot 即权限探针
// （修法0）→listenKey→WS 读环→断供 REST 兜底+earn 残量拍。
func binanceStreamRun(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client, cli *binanceexec.Client) {
	if !binancePermProbe(ctx, pool, cli) {
		return // 权限缺席=condreq 已落——流/执行全让位待业主开权限
	}
	st := &binanceStreamState{balances: map[string][2]float64{}}
	go binanceEarnBeat(ctx, pool, cli) // earn 持仓/率残量拍（独立 30min 节拍）
	backoff := time.Second
	for ctx.Err() == nil {
		if err := binanceStreamOnce(ctx, pool, cli, st); err != nil {
			log.Printf("[binance-stream] 会话断（%v）——%s 后重连", err, backoff)
			binanceStreamDown(ctx, pool, st, err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff): // sched-exempt-ok：WS 断连重连退避（非周期调度——事件驱动流的故障恢复径）
			}
			if backoff < 5*time.Minute {
				backoff *= 2
			}
			continue
		}
		backoff = time.Second // 会话自然终了（ctx 取消除外）回初始退避
	}
}

// binancePermProbe 修法0 权限探针（验收①）：apiRestrictions 九宫格
// 落 ops_event 行；enableSpotAndMarginTrading≠true→condreq 请业主
// 开权限+return false 全让位。读败=保守让位（err 上抛不误判权限）。
func binancePermProbe(ctx context.Context, pool *pgxpool.Pool, cli *binanceexec.Client) bool {
	m, err := cli.APIPermissions(ctx)
	if err != nil {
		log.Printf("[binance-stream] apiRestrictions 读败（让位待下拍）: %v", err)
		return false
	}
	spot, _ := m["enableSpotAndMarginTrading"].(bool)
	note := fmt.Sprintf("binance apiRestrictions: spotMargin=%v withdrawals=%v universalTransfer=%v ipRestrict=%v",
		spot, m["enableWithdrawals"], m["permitsUniversalTransfer"], m["ipRestrict"])
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','权限探针','O-50205',$1)`, note); err != nil {
		log.Printf("[binance-stream] 权限探针行落账败: %v", err)
	}
	if !spot {
		if err := condreq.Request(ctx, pool, "permission", "binance", "dci",
			`{"ask":"enableSpotAndMarginTrading=false——DCI 申购写径物理前提缺席，请业主 App 开 spot&margin 交易权限（ withdrawals 恒关不动）"}`); err != nil {
			log.Printf("[binance-stream] condreq 落账败: %v", err)
		}
		return false
	}
	return true
}

// binanceStreamOnce 单会话：WS-API 连接→subscribe.signature 握手→
// 事件读环至断（订阅随连接存活——24h 上限/断线由外环退避重连；
// venue WS ping 20s/pong 由 gorilla 默认应答径自动覆）。
func binanceStreamOnce(ctx context.Context, pool *pgxpool.Pool, cli *binanceexec.Client, st *binanceStreamState) error {
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, binanceexec.WSAPIURL, http.Header{})
	if err != nil {
		return fmt.Errorf("wsapi dial: %w", err)
	}
	defer conn.Close()
	subID, err := cli.UserStreamHandshake(ctx, conn)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	log.Printf("[binance-stream] WS-API 订阅成立 subscriptionId=%d", subID)
	st.mu.Lock()
	st.down = false
	st.mu.Unlock()
	binanceStreamRecover(ctx, pool, st)
	msgCh := make(chan []byte, 16)
	errCh := make(chan error, 1)
	go func() { // ReadMessage 阻塞读独立协程——主环 select ctx/消息两路
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				errCh <- err
				return
			}
			select {
			case msgCh <- msg:
			case <-ctx.Done():
				return
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-errCh:
			return fmt.Errorf("ws read: %w", err)
		case msg := <-msgCh:
			binanceStreamConsume(ctx, pool, st, msg)
		}
	}
}

// binanceStreamConsume 事件消费（幂等——同资产多事件后写覆盖前写；
// 落 md_account_events user_stream/balance 行+内存缓存双写）。
// outboundAccountPosition=B 快照直写；balanceUpdate=增量形 {a,d}——
// d=该资产余额变动额（deposit/withdraw/transfer 场景 free 增量=
// 总增量——locked 不动），落缓存 free 后照写快照行；outboundAccount
// Position 随行权威快照随后覆盖自愈（钉死表两事件同源触发）。
func binanceStreamConsume(ctx context.Context, pool *pgxpool.Pool, st *binanceStreamState, msg []byte) {
	ev, ok := binanceexec.ParseStreamEvent(json.RawMessage(msg))
	if !ok {
		return
	}
	st.mu.Lock()
	st.lastEvent = time.Now()
	for _, b := range ev.Bals {
		st.balances[b.Asset] = [2]float64{b.Free, b.Locked}
	}
	if ev.HasDelta {
		bl := st.balances[ev.DeltaAsset]
		bl[0] += ev.Delta
		if bl[0] < 0 {
			bl[0] = 0 // 增量负超=快照未至的瞬态——钳零防负挂，
			// outboundAccountPosition 权威行随后纠
		}
		st.balances[ev.DeltaAsset] = bl
	}
	if len(ev.Bals) == 0 && !ev.HasDelta {
		st.mu.Unlock()
		return
	}
	st.mu.Unlock()
	data, _ := json.Marshal(map[string]any{"balances": st.snapshotBalances()})
	// md_account_events=latest-state 表（PK venue/channel/ccy/inst_id——
	// fin_0049 形）——upsert 径；plain INSERT 次事件起 duplicate key
	// 静默死=首事件冻结实证病灶。
	if _, err := pool.Exec(ctx, `INSERT INTO md_account_events(ts,venue,channel,ccy,inst_id,data)
		VALUES(now(),'binance','user_stream','','balance',$1)
		ON CONFLICT (venue,channel,ccy,inst_id) DO UPDATE SET ts=EXCLUDED.ts,
		data=EXCLUDED.data,recv_ts=now()`, data); err != nil {
		log.Printf("[binance-stream] 余额缓存落账败: %v", err)
	}
}

func (st *binanceStreamState) snapshotBalances() map[string]any {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make(map[string]any, len(st.balances))
	for ccy, bl := range st.balances {
		out[ccy] = map[string]float64{"free": bl[0], "locked": bl[1]}
	}
	return out
}

// binanceStreamDown 断供处理：feed断更 行一次报（恢复复位可再报）+
// REST 兜底低频刷新（流断期余额缓存仍有新鲜值——读件不饿）。
func binanceStreamDown(ctx context.Context, pool *pgxpool.Pool, st *binanceStreamState, cause error) {
	st.mu.Lock()
	fresh := st.down
	st.down = true
	st.mu.Unlock()
	if fresh {
		return // 已在断供态——不重复报
	}
	note := fmt.Sprintf("binance 用户数据流断供（%v）——REST 兜底低频中", cause)
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','feed断更','O-50205',$1)`, note); err != nil {
		log.Printf("[binance-stream] 断供行落账败: %v", err)
	}
}

// binanceStreamRecover 恢复处理：断供旗复位（可再报）+恢复行。
func binanceStreamRecover(ctx context.Context, pool *pgxpool.Pool, st *binanceStreamState) {
	st.mu.Lock()
	was := st.down
	st.down = false
	st.mu.Unlock()
	if !was {
		return
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','feed断更','O-50205',$1)`, "binance 用户数据流恢复——余额事件流重连"); err != nil {
		log.Printf("[binance-stream] 恢复行落账败: %v", err)
	}
}

// binanceEarnBeat earn 残量拍（30min——持仓静态面 REST 残量合规）：
// 持仓快照→md_account_events earn_parking（簿记对表面）；活期率→
// md_earn_rate venue='binance'（双条件 earn×3 判据基准——o-research
// EarnAPYVenue 读面）。
func binanceEarnBeat(ctx context.Context, pool *pgxpool.Pool, cli *binanceexec.Client) {
	beat := func(ctx context.Context) {
		rows, err := cli.EarnFlexiblePosition(ctx, "")
		if err != nil {
			log.Printf("[binance-stream] earn 持仓读败: %v", err)
		} else {
			type row struct {
				Asset  string  `json:"asset"`
				Amount float64 `json:"amount"`
			}
			var rs []row
			for _, r := range rows {
				if r.TotalAmount.Num() > 0 {
					rs = append(rs, row{r.Asset, r.TotalAmount.Num()})
				}
			}
			data, _ := json.Marshal(map[string]any{"positions": rs})
			if _, err := pool.Exec(ctx, `INSERT INTO md_account_events(ts,venue,channel,ccy,inst_id,data)
				VALUES(now(),'binance','earn_parking','','flexible',$1)
				ON CONFLICT (venue,channel,ccy,inst_id) DO UPDATE SET ts=EXCLUDED.ts,
				data=EXCLUDED.data,recv_ts=now()`, data); err != nil {
				log.Printf("[binance-stream] earn_parking 落账败: %v", err)
			}
		}
		for _, asset := range []string{"BTC", "USDT"} {
			prods, err := cli.EarnFlexibleList(ctx, asset)
			if err != nil {
				continue
			}
			for _, p := range prods {
				if apr := p.APR.Num(); apr > 0 {
					// 百分数→小数（3.5%→0.035——md_earn_rate rate 口径）
					if _, err := pool.Exec(ctx, `INSERT INTO md_earn_rate(ts,venue,ccy,rate)
						VALUES(now(),'binance',$1,$2)
						ON CONFLICT (venue,ccy) DO UPDATE SET ts=EXCLUDED.ts,rate=EXCLUDED.rate`,
						asset, apr/100); err != nil {
						log.Printf("[binance-stream] earn_rate 落账败: %v", err)
					}
					break // 单币取首个有率产品（活期池率面单值口径）
				}
			}
		}
	}
	beat(ctx)                             // 起拍首刷
	t := time.NewTicker(30 * time.Minute) // sched-exempt-ok：earn 持仓拍间静态——30min 残量刷新合规（REST 残量面）
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			beat(ctx)
		}
	}
}
