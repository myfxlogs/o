// Events 经营事件报（T-0061：里程碑实时可见——非告警语义独立档）。
// 三事件起底：position_opened/funding_settled/position_closed；
// 事件驱动=ev_position/ev_cashflow NOTIFY 脊（T-0048 律禁周期环）；
// 独立开关 notify.feishu.events.enabled（键缺=false fail-closed 静默）；
// 同 id+kind 一键一推；推送败=计数+log 不递归告警；与告警文案分区 [经营事件]。
package notify

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EventPush 经营事件报推送件（sender 复用 Alerter 装配面——不新造通知栈）。
type EventPush struct {
	pool   *pgxpool.Pool
	cli    Sender
	chatID func() string
	on     func() bool
	mu     sync.Mutex
	sent   map[string]bool // "kind:id" 去重键
	cursor map[string]int64
}

// NewEventPush enabled/chatID 缺席=fail-closed（on=nil/false=只 log 不发）。
func NewEventPush(pool *pgxpool.Pool, cli Sender, chatID func() string, on func() bool) *EventPush {
	return &EventPush{pool: pool, cli: cli, chatID: chatID, on: on,
		sent: map[string]bool{}, cursor: map[string]int64{}}
}

// Scan 一拍（事件驱动调用点）：三事件源各查增推——无新行零推送。
func (e *EventPush) Scan(ctx context.Context) error {
	if e.on == nil || !e.on() {
		return nil
	}
	if cliNil(e.cli) || e.chatID == nil || e.chatID() == "" {
		return nil // 缺凭据/chat_id=静默降级（不炸推送面）
	}
	e.pushOpened(ctx)
	e.pushFunding(ctx)
	e.pushClosed(ctx)
	e.pushBotOpened(ctx)
	e.pushBotStopped(ctx)
	return nil
}

// push 发送+去重（key=kind:id 一键一推——重注入不重复推）。
func (e *EventPush) push(ctx context.Context, key, text string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.sent[key] {
		return
	}
	if _, err := e.cli.SendText(ctx, e.chatID(), "[经营事件] "+text); err != nil {
		log.Printf("[经营事件] %s 推送败（下拍重试）: %v", key, err)
		return // 败=下次事件拍重试，不计 sent（重试非刷屏——同 key 单推）
	}
	e.sent[key] = true
}

func (e *EventPush) pushOpened(ctx context.Context) {
	rows, err := e.pool.Query(ctx, `SELECT p.id,p.inst_id,p.notional_usd,p.opened_at,
		s.template_ref,p.execution_id FROM fin_position p LEFT JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE p.opened_at > now()-interval '10 minutes'
		  AND COALESCE(s.template_ref,'') NOT LIKE 'simdrill%' ORDER BY p.id`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, execID int64
		var inst string
		var notional float64
		var at interface{}
		var _tmpl *string
		if err := rows.Scan(&id, &inst, &notional, &at, &_tmpl, &execID); err != nil {
			continue // 扫行败跳过非吞——行级病灶不阻余行
		}
		name, detail := e.posName(ctx, execID, inst)
		e.push(ctx, fmt.Sprintf("opened:%d", id),
			fmt.Sprintf("开仓：%s，投入本金 $%.2f（%s）", name, notional, detail))
	}
}

func (e *EventPush) pushFunding(ctx context.Context) {
	if _, ok := e.cursor["funding"]; !ok {
		var maxID int64
		if err := e.pool.QueryRow(ctx,
			"SELECT COALESCE(max(id),0) FROM fin_cashflow WHERE kind='funding_settle'").Scan(&maxID); err == nil {
			e.cursor["funding"] = maxID // boot 播种基线——历史行不重推（重启防护）
		}
	}
	rows, err := e.pool.Query(ctx, `SELECT id,ccy,amount,position_ref FROM fin_cashflow
		WHERE kind='funding_settle' AND id>$1 ORDER BY id`, e.cursor["funding"])
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, posRef int64
		var ccy string
		var amt float64
		_ = rows.Scan(&id, &ccy, &amt, &posRef)
		e.cursor["funding"] = id
		var inst string
		var execID int64
		if err := e.pool.QueryRow(ctx,
			`SELECT inst_id,execution_id FROM fin_position WHERE id=$1`, posRef).Scan(&inst, &execID); err != nil {
			inst, execID = "", 0
		}
		name, _ := e.posName(ctx, execID, inst)
		e.push(ctx, fmt.Sprintf("funding:%d", id),
			fmt.Sprintf("资金费到账：%.4f %s（%s#%d）", amt, ccy, name, posRef))
	}
}

func (e *EventPush) pushClosed(ctx context.Context) {
	rows, err := e.pool.Query(ctx, `SELECT p.id,p.inst_id,p.notional_usd,
		COALESCE(p.settled_amount,0),COALESCE(p.settled_ccy,'USD'),p.execution_id FROM fin_position p
		LEFT JOIN fin_strategy s ON s.id=p.strategy_ref
		WHERE p.closed_at IS NOT NULL
		  AND p.settled_at IS NOT NULL AND p.settled_at > now()-interval '10 minutes'
		  AND COALESCE(s.template_ref,'') NOT LIKE 'simdrill%' ORDER BY p.id`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, execID int64
		var inst string
		var notional, pnl float64
		var ccy string
		_ = rows.Scan(&id, &inst, &notional, &pnl, &ccy, &execID)
		sign := "+"
		if pnl < 0 {
			sign = "-"
		}
		name, _ := e.posName(ctx, execID, inst)
		e.push(ctx, fmt.Sprintf("closed:%d", id),
			fmt.Sprintf("平仓：%s，本轮净盈亏 %s%.4f %s", name, sign, absf(pnl), ccy))
	}
}

// pushBotOpened 网格 bot 拉起推（fin_0227 补盲——bot 域≠fin_position 形，
// 手动/判官拉起源不分全报；参数取 params.quoteSz 投入额）。
func (e *EventPush) pushBotOpened(ctx context.Context) {
	rows, err := e.pool.Query(ctx, `SELECT id,inst_id,COALESCE(params->>'quoteSz','?')
		FROM fin_bot_order WHERE launched_at > now()-interval '10 minutes' ORDER BY id`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var inst, quoteSz string
		if err := rows.Scan(&id, &inst, &quoteSz); err != nil {
			continue
		}
		e.push(ctx, fmt.Sprintf("bot_opened:%d", id),
			fmt.Sprintf("网格开仓：%s 网格，投入 $%s", botBase(inst), quoteSz))
	}
}

// pushBotStopped 网格 bot 收单推（stopped/killed 翻帧——收割回报载末拍
// 已实现网格利；无快照=0）。
func (e *EventPush) pushBotStopped(ctx context.Context) {
	rows, err := e.pool.Query(ctx, `SELECT b.id,b.inst_id,b.state,
		COALESCE((SELECT grid_profit FROM fin_bot_equity_snap s WHERE s.bot_id=b.id
			ORDER BY ts DESC LIMIT 1),0) FROM fin_bot_order b
		WHERE b.stopped_at IS NOT NULL AND b.stopped_at > now()-interval '10 minutes' ORDER BY b.id`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var inst, state string
		var gridProfit float64
		if err := rows.Scan(&id, &inst, &state, &gridProfit); err != nil {
			continue
		}
		why := "收单"
		if state == "killed" {
			why = "闸停"
		}
		e.push(ctx, fmt.Sprintf("bot_stopped:%d", id),
			fmt.Sprintf("网格%s：%s 网格，已实现网格利 %.4f USD", why, botBase(inst), gridProfit))
	}
}

// botBase inst_id→标的名（BTC-USDT→BTC——同 hedgeName 截首段律）。
func botBase(inst string) string {
	if i := strings.IndexByte(inst, '-'); i > 0 {
		return inst[:i]
	}
	return inst
}

// hedgeName inst_id→人话仓名（T-0065：ETH-USDT-SWAP→「ETH 期现对冲仓」；
// 黑话 inst_id/notional/策略名不进业主文案——内部编号细节超需禁推；
// 只合双腿对冲形,单腿永续走 posName 方向支）。
func hedgeName(inst string) string {
	base := inst
	if i := strings.IndexByte(inst, '-'); i > 0 {
		base = inst[:i] // ETH-USDT-SWAP→ETH
	}
	return base + " 期现对冲仓"
}

// posName 仓名+仓形照实念——腿面实证分族:带现货腿=期现对冲仓(旧壳
// 沿用);单腿永续=方向探针仓(dir族上线后被误贴对冲标——业主勘误
// 实证:推送把 pos173 裸空 MET 报成「现货买入+永续卖出对冲」)。
// 读败=不臆构,inst 原样退。
func (e *EventPush) posName(ctx context.Context, execID int64, inst string) (name, detail string) {
	var spotLegs int
	var swapSide string
	if err := e.pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE inst_id NOT LIKE '%-SWAP'),
		COALESCE(max(side) FILTER (WHERE inst_id LIKE '%-SWAP'),'')
		FROM fin_order_leg WHERE execution_id=$1`, execID).Scan(&spotLegs, &swapSide); err != nil || inst == "" {
		return inst, "仓"
	}
	if spotLegs > 0 {
		return hedgeName(inst), "现货买入+永续卖出对冲"
	}
	sideCN := "永续单腿"
	if swapSide == "sell" {
		sideCN = "永续卖出单腿"
	} else if swapSide == "buy" {
		sideCN = "永续买入单腿"
	}
	base := inst
	if i := strings.IndexByte(inst, '-'); i > 0 {
		base = inst[:i]
	}
	return base + " 方向探针仓", sideCN + "·方向裸腿"
}

func absf(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
