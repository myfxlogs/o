// carrytrack.go —— O-70590 收租族证据分轨（业主生存级令：收租兵永毕不了
// 业=机器永不上岗根修）：
//
//	族属判据=execfam.EvidenceClass 单源 + fin_strategy.criteria
//	evidence_class 开户快照（mint 时落元数据，散读回落模板册——
//	册后补登的旧行同判不双轨）。
//	收租轨考核=执行成本实证非方向准确性：
//	  paper→probe=结算样本数（fin_paper_fill 收入流笔数）+净额+回撤——
//	    墙钟与置信下界证伪闸不适用（收租无预测可过拟合；资金费率
//	    是发布数据，LB 测「租金流是否统计为正」=拿预测考题审结构
//	    命题——考题错配病灶根修）；
//	  probe→live=真仓执行成本实证——probe 态收租策略经 openProbe
//	    开真仓小仓（fasttrack 同消费面扩轨），fin_cashflow 实收
//	    funding_settle 样本数+净捕获正占比+|fee|/notional 费率界
//	    ——禁线「执行成本实证必须真仓真单」：paper 虚拟 fill 不作数；
//	方向轨=现行判据面原样（min_hours 墙钟+confGate+entryCondition）。
//
// 热键全走 lifecycle.carry.* 域（config-write-domain lifecycle.* dm
// 册已覆写；depConfigReaders lifecycle 域已册）——缺/坏/非正回缺省
// 不 fail-closed（验收守望非钱径硬闸——armed_ttl_h/reject_cooldown_s
// 同先例；钱径闸=live_switch/演习/形态/开仓侧全继承原样不动）。
package lifecycle

import (
	"context"
	"fmt"

	"o/internal/platform/execfam"
)

const (
	carryDefMinPaperSettles = 8    // paper→probe 收入结算样本下限（funding 8h 档≈2.7d 观察窗——样本数即墙钟替身）
	carryDefMinLiveSettles  = 4    // probe→live 真仓 funding_settle 实收样本下限（≈32h 实收窗）
	carryDefMinPosFrac      = 0.5  // 净捕获稳定性：实收结算正占比下限
	carryDefMaxFeeFrac      = 0.02 // 执行成本界：|fee cashflow|/notional 上限（往返 taker 费实测 ~0.1-0.3%——2% 宽界防误伤拦真病灶）
	carryDefMaxProbeOpen    = 4    // carry probe 真仓并发帽（fasttrack_max_open 同构——小仓实盘须有界）
)

// carryParams 收租轨判据件包（热键装载——任一键缺坏回该键缺省不拖拍）。
type carryParams struct {
	minPaperSettles int64
	minLiveSettles  int64
	minPosFrac      float64
	maxFeeFrac      float64
	maxProbeOpen    int64
}

func (r *Runner) carryParams() carryParams {
	p := carryParams{
		minPaperSettles: carryDefMinPaperSettles,
		minLiveSettles:  carryDefMinLiveSettles,
		minPosFrac:      carryDefMinPosFrac,
		maxFeeFrac:      carryDefMaxFeeFrac,
		maxProbeOpen:    carryDefMaxProbeOpen,
	}
	if v, err := r.cfg.GetInt("lifecycle.carry.min_paper_settles"); err == nil && v > 0 {
		p.minPaperSettles = v
	}
	if v, err := r.cfg.GetInt("lifecycle.carry.min_live_settles"); err == nil && v > 0 {
		p.minLiveSettles = v
	}
	if v, err := r.cfg.GetFloat("lifecycle.carry.min_pos_frac"); err == nil && v > 0 && v <= 1 {
		p.minPosFrac = v
	}
	if v, err := r.cfg.GetFloat("lifecycle.carry.max_fee_frac"); err == nil && v > 0 {
		p.maxFeeFrac = v
	}
	if v, err := r.cfg.GetInt("lifecycle.carry.max_probe_open"); err == nil && v > 0 {
		p.maxProbeOpen = v
	}
	return p
}

// isCarryTrack 族属判词：criteria.evidence_class 开户快照优先（元数据
// 单源钉死——mint 后族册改判不追溯改轨）；快照缺=""→execfam.
// EvidenceClass 模板册回落（册前 mint 的存量行同判——SATS/OKB 案）。
func isCarryTrack(tmpl, stamped string) bool {
	cls := stamped
	if cls == "" {
		cls = execfam.EvidenceClass(tmpl)
	}
	return cls == "carry"
}

// carrySettleN paper 收入结算样本数（fin_paper_fill kind∈funding/swap/pnl
// ——收租族记账臂全写 funding/swap，pnl 位兼容保留；fee/snapshot/open
// 等非收入项不入列同 confGate 口径）。
func (r *Runner) carrySettleN(ctx context.Context, strategyID int64) (int64, error) {
	var n int64
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_paper_fill
		WHERE strategy_id=$1 AND kind IN ('funding','swap','pnl')`, strategyID).Scan(&n)
	return n, err
}

// carryLiveGate probe→live 收租轨真仓执行成本实证（禁线钉死：实收证据
// 必须真仓真单——fin_cashflow 实账行，paper 虚拟 fill 不计入）：
//
//	样本数=该策略名下 fin_position 归仓的 funding_settle 实收笔数
//	  （归仓链=fin_cashflow.position_ref→fin_position.id→strategy_ref——
//	  bills 记账件按 inst+时窗归仓既有径，禁另造归因）；
//	净捕获=Σ实收>0 且正占比≥minPosFrac（结算持续为正=租金命题在真仓
//	  上续存——翻面由 FundingFlip 平闸另管，本闸只证「收到了」）；
//	执行成本=|fee cashflow|/notional≤maxFeeFrac（venue 实收费用界——
//	  现货腿买卖价差不入 fee kind 属已知欠账面，注释钉明不虚构覆盖）。
//
// 仓缺/零实收=证据不足不晋（fail-closed 同经济判据缺位待遇——probe
// 态滞留自续试，非否决）。
func (r *Runner) carryLiveGate(ctx context.Context, strategyID int64, notional float64) (bool, string) {
	cp := r.carryParams()
	var n, posN int64
	var sum float64
	if err := r.pool.QueryRow(ctx, `SELECT count(*),
		count(*) FILTER (WHERE cf.amount>0), COALESCE(sum(cf.amount),0)
		FROM fin_cashflow cf JOIN fin_position p ON p.id=cf.position_ref
		WHERE p.strategy_ref=$1 AND cf.kind='funding_settle'`,
		strategyID).Scan(&n, &posN, &sum); err != nil {
		return false, fmt.Sprintf("收租实收面读败 fail-closed: %v", err)
	}
	if n < cp.minLiveSettles {
		return false, fmt.Sprintf("收租实收样本不足（funding_settle=%d<%d——真仓结算窗未满不宣判）",
			n, cp.minLiveSettles)
	}
	frac := float64(posN) / float64(n)
	if frac < cp.minPosFrac {
		return false, fmt.Sprintf("净捕获不稳（实收正占比=%.2f<%.2f N=%d——租金命题真仓续存未证）",
			frac, cp.minPosFrac, n)
	}
	if sum <= 0 {
		return false, fmt.Sprintf("净捕获非正（Σ实收=%.4f N=%d——收租真账未兑现不晋）", sum, n)
	}
	var feeSum float64
	if err := r.pool.QueryRow(ctx, `SELECT COALESCE(sum(abs(cf.amount)),0)
		FROM fin_cashflow cf JOIN fin_position p ON p.id=cf.position_ref
		WHERE p.strategy_ref=$1 AND cf.kind='fee'`,
		strategyID).Scan(&feeSum); err != nil {
		return false, fmt.Sprintf("收租费用面读败 fail-closed: %v", err)
	}
	if notional > 0 && feeSum/notional > cp.maxFeeFrac {
		return false, fmt.Sprintf("执行成本越界（|fee|=%.4f/notional=%.0f=%.4f>%.4f——真仓费用实证不达标）",
			feeSum, notional, feeSum/notional, cp.maxFeeFrac)
	}
	return true, fmt.Sprintf("收租实证过（settle=%d 正占比=%.2f Σ=%.4f fee率=%.4f）",
		n, frac, sum, feeSum/notional)
}
