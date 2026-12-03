// write.go —— cmcweb 写面执行件（O-54612）：relay POST /write/intent
// +/write/probe 端点。业主自营 TRX 对冲工具（L3 半自动封顶——决策永归业主,
// 本件=哑执行臂零策略判断;台账=幂等/审计账非业绩账,pnl 不进 O 策略账本）。
//
// 实证地基（设计 §0.5 十项实据钦定禁重推导）：
//
//	写面=POST /v3/accounts/{id}/orders REST JSON——orderQuantity 字符串;
//	202+Filled+filledVWAP 同步确认;netting=true 平仓=反向单+必携
//	requestedOrderIdsToClose;transactionId 服务端不幂等（同键再发=再成交,
//	$1.25 学费铭文——幂等三件套是性命攸关非理论）。
//
// 历史翻案（O-59182）:早期实据曾记「warmup:true=官方零成本探针」——证伪:
// 2026-12-02 12:04 同源 warmup:true 请求 O2-G7-C93CF8 真成交 Sell 2500
// X-AFQUL 并留仓（ops_event#56117/#58987）。warmup 无零仓位保证,禁作探针;
// /write/probe 现为纯只读（positions GET 活性证据）,零 orders POST。
//
// 幂等三件套：①全局 in-flight 锁（PG intent_id 唯一约束+submitted 残留即
//
//	挡——跨重启存活）②pre/post positions 快照 diff 仲裁③歧态势全局面
//	闭锁（fin_cmc_write_state.lockdown——唯一出路=人工对账 UPDATE 解锁,
//	禁自动补单）。
package cmcweb

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// writeMinInterval——throttle 节奏闸（spec 钦定 10s;upstream 秒级连发拒
	// CloseReasons.OrderThrottled 实据#4——低频天然契合）。
	writeMinInterval = 10 * time.Second
	// writeJWTMaxAge——活性闸之二：JWT 分钟级短命（实据#10,5-15min 轮换），
	// 抓取龄>60s=供给链半死不放行。
	writeJWTMaxAge = 60 * time.Second
	// writeSnapSettle——post 快照固定延迟（WS type6 推送+REST 记账落地窗）。
	writeSnapSettle = 6 * time.Second
	// writeInstrument——品种钉死（spec:instrumentId 钉死 X-AFQUL=TRX;
	// 机闸非配置——白名单外品种参数层物理拒达）。
	writeInstrument = "X-AFQUL"
	writeSellQty    = 1e-9 // diff 匹配容差（units——上游整数粒度）
)

// WriteIntent 端点入参（POST /write/intent body）。
type WriteIntent struct {
	IntentID     string  `json:"intentId"`
	Direction    string  `json:"direction"` // Sell|Buy——机闸钉死语义:open 仅 Sell,close 仅 Buy
	Quantity     float64 `json:"quantity"`
	Mode         string  `json:"mode"` // open|close
	CloseOrderID string  `json:"closeOrderId,omitempty"`
	// O-54615 条件单面：triggerPrice>0→armed 态落账监控拍触发（空=市价
	// 即执行同现状）;expiresAt RFC3339 可选缺省+24h（改价禁=cancel+重 armed）。
	TriggerPrice float64 `json:"triggerPrice,omitempty"`
	ExpiresAt    string  `json:"expiresAt,omitempty"`
}

// WriteResult 端点回执。
type WriteResult struct {
	Status     string  `json:"status"` // confirmed|failed|ambiguous|retryable|rejected
	OrderID    string  `json:"orderId,omitempty"`
	FilledVWAP float64 `json:"filledVWAP,omitempty"`
	Detail     string  `json:"detail,omitempty"`
}

// WriteDesk 写面执行桌（relay mux 挂点）。
type WriteDesk struct {
	relay     *Relay
	browser   *Browser
	pool      *pgxpool.Pool
	accountID int64
	maxUnits  float64

	mu    sync.Mutex       // in-flight 进程内单飞（PG 行=跨重启层）
	now   func() time.Time // 测试注入
	sleep func(time.Duration)
	// posFn 仓面快照源——生产=d.positions(REST 页内 fetch);测试注入桩。
	posFn func(context.Context) (string, float64, error)
	// fetchFn/postFn 页内传输缝（O-59182）:只读径只准走 fetchFn;postFn=
	// orders 写径唯一出口——单测双层计数锚（探针零 POST 回归）。
	fetchFn func(context.Context, string, string) (string, int, error)
	postFn  func(context.Context, string, string, string) (string, int, error)
}

func NewWriteDesk(relay *Relay, browser *Browser, pool *pgxpool.Pool, accountID int64, maxUnits float64) *WriteDesk {
	if maxUnits <= 0 {
		maxUnits = 5000 // cmc.write.max_units 缺省（spec 钦定）
	}
	d := &WriteDesk{relay: relay, browser: browser, pool: pool,
		accountID: accountID, maxUnits: maxUnits, now: time.Now, sleep: time.Sleep}
	d.posFn = d.positions
	d.fetchFn = browser.PageFetch
	d.postFn = browser.PageFetchPost
	return d
}

// SweepDangling boot 扫残：submitted 态 intent=重启前未知结果单——
// 全转 ambiguous+全局闭锁（in-flight 锁跨重启存活的另一面:疑单永阻写）。
func (d *WriteDesk) SweepDangling(ctx context.Context) {
	n, err := d.pool.Exec(ctx, `UPDATE fin_cmc_write_intent
		SET state='ambiguous',detail=COALESCE(detail,'')||';boot扫残:重启前submitted未决',updated_at=now()
		WHERE state='submitted'`)
	if err != nil {
		log.Printf("[cmcweb-write] boot 扫残败: %v", err)
		return
	}
	if n.RowsAffected() > 0 {
		reason := fmt.Sprintf("boot 扫残 %d 笔 submitted 未决——人工对账前写面闭锁", n.RowsAffected())
		d.lockdown(ctx, reason)
		log.Printf("[cmcweb-write] %s", reason)
	}
}

func (d *WriteDesk) lockdown(ctx context.Context, reason string) {
	if _, err := d.pool.Exec(ctx, `UPDATE fin_cmc_write_state
		SET lockdown=true,lock_reason=$1,updated_at=now() WHERE id=1`, reason); err != nil {
		log.Printf("[cmcweb-write] 闭锁行写败: %v", err)
	}
	if _, err := d.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		SELECT 'cmcweb','升件','cmc_write',$1,'钱径','cmcweb 写面'
		WHERE NOT EXISTS (SELECT 1 FROM ops_event WHERE event='升件' AND ticket='cmc_write'
			AND note LIKE $2 AND ts>now()-interval '24 hours')`,
		"歧态势闭锁: "+reason, "歧态势闭锁:"+reason[:min(len(reason), 24)]+"%"); err != nil {
		log.Printf("[cmcweb-write] 闭锁升件写败: %v", err)
	}
}

// locked 全局面闭锁态读（闸件——任一歧态势后写径物理拒达）。
func (d *WriteDesk) locked(ctx context.Context) (bool, string) {
	var locked bool
	var reason *string
	if err := d.pool.QueryRow(ctx,
		`SELECT lockdown,lock_reason FROM fin_cmc_write_state WHERE id=1`).Scan(&locked, &reason); err != nil {
		return true, "闭锁态读败 fail-closed: " + err.Error()
	}
	if reason == nil {
		return locked, ""
	}
	return locked, *reason
}

// throttleCheck 节奏闸——PG last_write_at 跨重启真源（spec 10s 最小间隔）。
func (d *WriteDesk) throttleCheck(ctx context.Context) error {
	var last *time.Time
	if err := d.pool.QueryRow(ctx,
		`SELECT last_write_at FROM fin_cmc_write_state WHERE id=1`).Scan(&last); err != nil {
		return fmt.Errorf("throttle 读败 fail-closed: %w", err)
	}
	if last != nil && d.now().Sub(*last) < writeMinInterval {
		return fmt.Errorf("节奏闸:距上笔 %.1fs<阈 %vs", d.now().Sub(*last).Seconds(), writeMinInterval.Seconds())
	}
	return nil
}

// livenessGates 活性三闸（spec 件②钦定——任一不过 fail-closed）：
// app WS 在录+JWT 抓取龄<60s+healthz 全绿（upstream 活+watchdog 拍鲜+死窗未超）。
func (d *WriteDesk) livenessGates() error {
	if !d.browser.WSAlive() {
		return fmt.Errorf("活性闸①:app WS 未在录")
	}
	if age := d.browser.AppJWTAge(); age > writeJWTMaxAge || age < 0 {
		return fmt.Errorf("活性闸②:JWT 抓取龄 %v>阈 %v（供给链半死）", age.Round(time.Second), writeJWTMaxAge)
	}
	if ok, why := d.relay.healthy(); !ok {
		return fmt.Errorf("活性闸③:healthz sick——%s", why)
	}
	return nil
}

// positions 仓面快照（实据#7 读端点——pre/post diff 数据源）。
func (d *WriteDesk) positions(ctx context.Context) (raw string, shortNet float64, err error) {
	jwt := d.browser.AppJWT()
	if jwt == "" {
		return "", 0, fmt.Errorf("JWT 未捕获")
	}
	body, status, err := d.fetchFn(ctx,
		fmt.Sprintf("https://connectapi.cmcmarkets.com/v2/accounts/%d/positions", d.accountID), jwt)
	if err != nil {
		return "", 0, err
	}
	if status != 200 {
		return body, 0, fmt.Errorf("positions status %d", status)
	}
	var shape struct {
		Positions json.RawMessage `json:"positions"`
	}
	if jerr := json.Unmarshal([]byte(body), &shape); jerr != nil {
		return body, 0, fmt.Errorf("positions 形状漂移 fail-closed: %w", jerr)
	}
	return body, shortNetOf(body), nil
}
