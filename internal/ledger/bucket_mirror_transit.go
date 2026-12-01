package ledger

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"o/internal/platform/escpost"
)

// bucket_mirror_transit.go —— 在途镜像三钉机件（O-53707 r3——打回#53816/
// #53946 双返修）：预算核销化+链序约束+完成路径中性消耗+部署激活基线+
// 正侧证据帽+transit_stuck 精确取。设计判例=KB inflight-budget-consumption-
// not-reload（每拍重载无限透支/方向不匹噪声吸收/异链消耗虚充/史腿污染账基
// 四坑定案）。行数闸拆分件——母件 bucket_mirror.go 守恒分解+镜像写径。

// sideKey 在途预算侧键（账户+方向——source 户负差/dest 户正差角色位）。
type sideKey struct {
	acct string
	sign float64
}

// transitOpDir 在途证据 op 方向表（O-53707②返修——生产 35796 链实证：
// earn_redeem=RedeemToTrading 开仓/网格赎回链（mover.go——赎回穿 funding
// 摆渡→trading 终户，funding 穿行段 venue 账单腿自抵如#11648/#11649
// 同刻±2.06）；earn_deposit=depositIdle 闲扫回存链反向 trading→earn。
// 表外 op（dcd_settle=binance 域/dcd_baseline/residual 族=非划转语义）
// 零覆盖 fail-closed）。
var transitOpDir = map[string][2]string{
	"earn_redeem":  {"earn", "trading"},
	"earn_deposit": {"trading", "earn"},
}

// transitSideBudget 在途侧预算（O-53707③返修——exactly-once 闭合+
// 链序约束）。三维构成：
//
//	负侧（源户）预算=Σ证据amt（该户任源角 op）−Σ负向完成腿——证据核销制：
//	  盖一次耗一绝，每拍不重载；
//	正侧（目的户）预算=上游源户负向累计消耗−本户正向累计消耗——**链序约束**：
//	  钱须先离源户（负侧消耗在账）才可言到目的户；trading MTM 噪声无上游
//	  消耗=零预算结构性不盖（噪声正反交替纵有证据在案亦不入——O-53334
//	  88腿事故形数学死亡）；
//	消耗=侧户**全** acct_transfer 腿按符号分档累计（transit 镜腿+守恒配对
//	  非transit镜腿+fin_venue_bill 账单腿同算——完成路径不问谁写，O-53707
//	  打回③「非transit镜腿/正常入账腿不扣」残盖洞闭）；T-0060 后停泊链
//	  无正常入账腿（earn_in/earn_out 停写在案），完成腿族=镜腿+账单腿。
//
// 严格加性不净值（反向腿不复原预算——自我纠正 reversal 腿计入对侧消耗，
// 有界漏损方向=欠盖告警非过盖吸噪，fail-safe 向）。读败=空图 fail-closed。
func (r *Runner) transitSideBudget(ctx context.Context, gkey string) map[sideKey]float64 {
	out := map[sideKey]float64{}
	venue, ccy, _ := strings.Cut(gkey, "/")
	// 部署激活基线（O-53707 r3——打回#53946 迁移期预算污染根修）：
	// 证据与消耗双腿只算 fin_0303 迁移生效后行——部署前噪声/旧镜腿
	// 数千腿（生产实读 trading ±~3700/24h）不入账，否则正侧预算被史腿
	// 压负=真赎回饿盖∨被史噪声充上游=53334 换向复活。基线源=
	// schema_migrations append-only 簿记（零新增状态件）；迁移未在案
	// =机制未激活零预算 fail-closed。
	var activation time.Time
	if err := r.pool.QueryRow(ctx, `SELECT applied_at FROM schema_migrations
		WHERE version=303`).Scan(&activation); err != nil {
		return out // 迁移未落地=在途机制未激活，零覆盖 fail-closed
	}
	evRows, err := r.pool.Query(ctx, `SELECT intent->>'op',
		COALESCE(sum((intent->>'amt')::float8),0)
		FROM fin_risk_decision WHERE reason='transfer' AND decision='allow'
		AND intent->>'venue'=$1 AND intent->>'ccy'=$2
		AND ts>=$3 AND ts>now()-interval '24 hours' GROUP BY 1`, venue, ccy, activation)
	if err != nil {
		log.Printf("WARN [ledger] 在途证据读败 %s——本组按无盖处理: %v", gkey, err)
		return out
	}
	defer evRows.Close()
	srcEv := map[string]float64{} // 源户证据累计（负侧预算底料）
	dstOf := map[string]string{}  // 源户→目的户链联（正侧上游查径）
	for evRows.Next() {
		var op string
		var amt float64
		if err := evRows.Scan(&op, &amt); err != nil || amt <= 0 {
			continue
		}
		dir, ok := transitOpDir[op]
		if !ok {
			continue // 未知 op 零覆盖 fail-closed
		}
		srcAcct := venue + ":" + dir[0]
		srcEv[srcAcct] += amt
		dstOf[srcAcct] = venue + ":" + dir[1]
	}
	// 消耗累计：同窗同 venue+ccy 全 acct_transfer 腿按户+符号分档
	//（transit 与否/何源概不区——完成路径中性）。
	negUse := map[string]float64{} // 户负向累计消耗
	posUse := map[string]float64{} // 户正向累计消耗
	coRows, err := r.pool.Query(ctx, `SELECT account_id, sign(amount),
		COALESCE(sum(abs(amount)),0) FROM fin_cashflow
		WHERE kind='acct_transfer'
		AND venue=$1 AND ccy=$2 AND ts>=$3 AND ts>now()-interval '24 hours'
		GROUP BY 1,2`, venue, ccy, activation)
	if err != nil {
		log.Printf("WARN [ledger] 在途核销读败 %s——保守按零预算处理: %v", gkey, err)
		return map[sideKey]float64{}
	}
	defer coRows.Close()
	for coRows.Next() {
		var acct string
		var sgn, used float64
		if err := coRows.Scan(&acct, &sgn, &used); err != nil {
			continue
		}
		if sgn < 0 {
			negUse[acct] += used
		} else {
			posUse[acct] += used
		}
	}
	// 负侧预算=证据−负向消耗；正侧预算=min(上游负向消耗,源户证据)−正向
	// 消耗（链序+证据帽——打回#53946②钦定「正侧预算不得超过该证据链
	// 上游已核销额」：消耗面含非证据链腿（守恒配对噪声对属异链同户）
	// 可超证据额，帽防异链消耗虚充正侧预算）。
	for srcAcct, ev := range srcEv {
		if b := ev - negUse[srcAcct]; b > 0 {
			out[sideKey{srcAcct, -1}] = b
		}
		dst := dstOf[srcAcct]
		up := negUse[srcAcct]
		if ev < up {
			up = ev // 证据帽——上游核销归因以证据额为界
		}
		if b := up - posUse[dst]; b > 0 {
			out[sideKey{dst, 1}] = b
		}
	}
	return out
}

// transitStuckCheck 在途滞留升件（O-53707③钉：只算 source_table=
// 'md_account_events' AND transit=true 在途镜腿——守恒配对腿/fin_venue_bill
// 单边账/他源 acct_transfer 概不入集）。同 venue+ccy 净额=在途段挂账
// 未完（配对自抵零），最老腿过 24h 结算截止且净额超容差=滞留实锤升件
// （dedup 24h 同 scope；销案后续漂=新事证重升）。
func (r *Runner) transitStuckCheck(ctx context.Context, tol float64) {
	rows, err := r.pool.Query(ctx, `SELECT venue,ccy,sum(amount),min(ts)
		FROM fin_cashflow WHERE kind='acct_transfer'
		AND source_table='md_account_events' AND transit
		GROUP BY venue,ccy`)
	if err != nil {
		r.rej.Inc("recon_probe_failed")
		log.Printf("WARN [ledger] 在途滞留探测读败: %v", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var venue, ccy string
		var sum float64
		var oldest time.Time
		if err := rows.Scan(&venue, &ccy, &sum, &oldest); err != nil {
			continue
		}
		if math.Abs(sum) <= tol || time.Since(oldest) <= 24*time.Hour {
			continue
		}
		scope := fmt.Sprintf("transit_stuck_%s_%s", venue, ccy)
		note := fmt.Sprintf("在途结算滞留升件 %s/%s: 在途镜腿净额 %.4f 超容差 %.2f 且最老腿 %s 过 24h 结算截止窗——Earn 在途段挂账未完，定性归唤知会话",
			venue, ccy, sum, tol, oldest.Format("01-02 15:04"))
		if _, err := escpost.Insert(ctx, r.pool, "对账", scope, note, 24*time.Hour); err != nil {
			r.rej.Inc("write_err")
			log.Printf("WARN [ledger] transit_stuck 升件写败 %s: %v", scope, err)
		}
	}
}
