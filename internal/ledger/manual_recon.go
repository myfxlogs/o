// manual_recon.go —— O-70340 外部手动操作自动 reconcile 环（run.go scan
// 尾段挂拍，节流自持）：业主 venue 侧手动操作=一等输入非异常——
// ledger_diff 升件→读 venue 流水 diff 窗→置信分级归因：
//
//	高置信（未属 O 执行的外部流和≈符号差，单账户单候选）→
//	  fin_manual_recon attributed 行+ops_event 记事行引「升件#id」
//	  自销（deskOrphanResolve 先例形——处置为 sem_matrix 闸事件，
//	  记事=探测席自账合法形）；
//	低置信（歧义/多候选/额不配/非本位键/超时）→escalated 留审，
//	  禁强行归因（假账比不补更糟=fail-safe 方向钉死）；
//	证据未至（bills ingest 滞后域）→pending 候下拍。
//
// O-排除双闸：position_ref 非空（已归仓 O 仓）∨ OKX bill clOrdId 命中
// fin_order_leg/fin_risk_decision——O 自执行流永不入外部证据集；
// MT5 deal 腿须 fin_venue_position 手动仓实证互证（position_ref
// 归仓成功=O 的已由 SQL 闸排）。
package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"
)

const (
	manualReconIvl      = 10 * time.Minute   // sweep 拍距（scan 事件驱动节流）
	manualReconLookback = 24 * time.Hour     // 流证据窗（esc 前——告警因果域）
	manualReconSettle   = 2 * time.Hour      // 流证据窗（esc 后——ingest 滞后域）
	manualReconPosLook  = 7 * 24 * time.Hour // 仓位证据窗（册外仓 opened 可早于告警）
	manualReconMaxAge   = 48 * time.Hour     // pending 超时→escalated 终态标
	manualReconAncient  = 7 * 24 * time.Hour // 超龄 esc 不评（史账归人工档案）
)

// Runner 侧节流面（NewRunner 缺省 manualReconIvl；零值=逐拍跑——测试径）。
func (r *Runner) reconSweepIvl() time.Duration {
	if r.reconSweepIvlD > 0 {
		return r.reconSweepIvlD
	}
	return manualReconIvl
}

// manualReconSweepLogged scan 尾段挂点——败=计数+WARN 不挡对账/快照径。
func (r *Runner) manualReconSweepLogged(ctx context.Context) {
	if time.Since(r.reconSweepAt) < r.reconSweepIvl() {
		return
	}
	r.reconSweepAt = time.Now()
	if err := r.manualReconSweep(ctx); err != nil {
		r.rej.Inc("write_err")
		log.Printf("WARN [ledger] 手动操作归因环败——本轮让位: %v", err)
	}
}

// manualEsc 未销对账升件行（scope=ledger_diff_<venue>_<ccy>）。
type manualEsc struct {
	ID    int64
	Scope string
	Note  string
	Ts    time.Time
}

// manualReconSweep 未销 ledger_diff 升件逐件归因评估。
func (r *Runner) manualReconSweep(ctx context.Context) error {
	rows, err := r.pool.Query(ctx, `SELECT e.id, e.esc_scope, e.note, e.ts
		FROM ops_event e
		WHERE e.event='升件' AND e.esc_class='对账' AND e.esc_scope LIKE 'ledger_diff_%'
		  AND e.ts > now() - $1::interval
		  AND NOT EXISTS (SELECT 1 FROM ops_event x WHERE x.ts>e.ts
			AND x.note ~ ('升件#'||e.id::text||'([^0-9]|$)'))
		ORDER BY e.id`, fmt.Sprintf("%d seconds", int64(manualReconAncient/time.Second)))
	if err != nil {
		return fmt.Errorf("未销对账升件读败: %w", err)
	}
	var escs []manualEsc
	for rows.Next() {
		var e manualEsc
		if err := rows.Scan(&e.ID, &e.Scope, &e.Note, &e.Ts); err != nil {
			rows.Close()
			return fmt.Errorf("升件行扫败: %w", err)
		}
		escs = append(escs, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("升件行迭代败: %w", err)
	}
	for _, e := range escs {
		if err := r.manualReconEval(ctx, e); err != nil {
			log.Printf("WARN [ledger] 归因评估败 esc#%d: %v", e.ID, err)
		}
	}
	return nil
}

// manualReconEval 单升件归因评估——证据采集→置信分级→判定行落账
// →attributed 同事务引「升件#id」销案（同 sig 判定不重复落行）。
func (r *Runner) manualReconEval(ctx context.Context, e manualEsc) error {
	m := reconScopeRx.FindStringSubmatch(e.Scope)
	if m == nil {
		return nil // 非标准 scope 形——不评
	}
	venue, ccy := m[1], strings.ToUpper(m[2])
	start := e.Ts.Add(-manualReconLookback)
	end := e.Ts.Add(manualReconSettle)
	flows, err := r.manualFlows(ctx, venue, ccy, start, end)
	if err != nil {
		return err
	}
	positions, err := r.manualPositions(ctx, venue, e.Ts.Add(-manualReconPosLook), end)
	if err != nil {
		return err
	}
	unbooked, err := r.manualUnbookedBills(ctx, venue, ccy, start, end)
	if err != nil {
		return err
	}
	// MT5 deal 腿互证——trade 族 kind 须 fin_venue_position 手动仓
	// 同账户时窗实证才计外部流（unconfirmed→other 桶不入和）。
	corroborated, err := r.manualDealCorroborate(ctx, flows, positions)
	if err != nil {
		return err
	}
	for i := range flows {
		flows[i].Manual = flowIsManual(flows[i], corroborated)
	}
	dUSD, dQty, signed, diffOK := reconDiffParse(e.Note, isBaseCCY(ccy))
	verdict, kind, acct, note := manualReconJudge(e, venue, ccy, flows, positions,
		unbooked, dUSD, dQty, signed, diffOK)
	sig := manualReconSig(flows, positions, unbooked)
	// 同签判定不重复落行（pending 候证据——新证据=新 sig 自然进评）。
	var lastSig, lastVerdict, lastKind string
	_ = r.pool.QueryRow(ctx, `SELECT sig,verdict,kind FROM fin_manual_recon
		WHERE esc_id=$1 ORDER BY id DESC LIMIT 1`, e.ID).Scan(&lastSig, &lastVerdict, &lastKind)
	if lastSig == sig && lastVerdict == verdict && lastKind == kind {
		return nil
	}
	ev, _ := json.Marshal(map[string]any{
		"flows": flows, "positions": positions, "unbooked": unbooked})
	var acctArg any
	if acct != "" {
		acctArg = acct
	}
	var reconID int64
	err = r.pool.QueryRow(ctx, `INSERT INTO fin_manual_recon
		(esc_id,venue,ccy,account_id,diff_usd,diff_qty,signed_diff,kind,verdict,evidence,sig,note)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11,$12) RETURNING id`,
		e.ID, venue, ccy, acctArg, dUSD, dQty, signed, kind, verdict, ev, sig, note).Scan(&reconID)
	if err != nil {
		return fmt.Errorf("归因判定行写败: %w", err)
	}
	if verdict == "attributed" {
		r.manualReconResolve(ctx, e, kind, acct, reconID, flows)
	}
	return nil
}

// manualReconResolve attributed 销案——记事行引「升件#id」同
// deskOrphanResolve 先例形；引证闸=已引不重复销（append-only 双保险）。
func (r *Runner) manualReconResolve(ctx context.Context, e manualEsc,
	kind, acct string, reconID int64, flows []mrFlow) {
	var cited int
	_ = r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event x
		WHERE x.ts>$1 AND x.note ~ ('升件#'||$2||'([^0-9]|$)')`,
		e.Ts, fmt.Sprintf("%d", e.ID)).Scan(&cited)
	if cited > 0 {
		return // 已有引证销案行——不重复销
	}
	var bills []string
	for _, f := range flows {
		if f.BillID != "" {
			bills = append(bills, f.BillID)
		}
	}
	ev := ""
	if len(bills) > 0 {
		ev = " 证据bills=" + strings.Join(bills[:min(6, len(bills))], ",")
	}
	note := fmt.Sprintf("升件#%d 销——外部手动操作自动归因 kind=%s acct=%s recon#%d flows=%d%s——账本recon判定行在案——探针自销",
		e.ID, kind, acct, reconID, len(flows), ev)
	if _, err := r.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','记事','',$1)`, note); err != nil {
		log.Printf("WARN [ledger] 归因销案行写败 esc#%d: %v", e.ID, err)
	}
}

// manualReconSig 证据签名——flows/positions/unbooked id 集排序拼接，
// 同证据集重评不重复落判定行（新证据=新 sig 自然进评）。
func manualReconSig(flows []mrFlow, positions []mrPos, unbooked []mrFlow) string {
	var ids []string
	for _, f := range flows {
		ids = append(ids, fmt.Sprintf("f%d", f.ID))
	}
	for _, p := range positions {
		ids = append(ids, fmt.Sprintf("p%s%d", p.Src, p.ID))
	}
	for _, f := range unbooked {
		ids = append(ids, fmt.Sprintf("u%d", f.ID))
	}
	return strings.Join(ids, ",")
}

func manualReconTol(signed float64) float64 {
	return max(1.0, absF(signed)*0.002)
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
func mrNear(a, b, tol float64) bool { return absF(a-b) <= tol }
func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
