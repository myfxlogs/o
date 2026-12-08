// expect_esc.go —— 元探通用形（工单#10605 业主令④B件）：「预期产出 vs 实产」
// 差分不变式面。断流探（healthComps 注册表）只管采集 feed 面;本件管
// 「自己产没人看」的环内生产面——beat/账页件死了无人替它报丧
// （navStale 先例同律:读件「陈值不判」≠「断供不可见」）。
// 声明=(面名,产出谓词,实产询,阈,断供注) 一件一册;探针只述实数,
// 判词归唤知会话 runbook 预期产出档。增面=增册行,勿再写专属探针。
package main

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// expectDecl 生产面期望产出声明——实产询返回窗内实数（标量行数）;
// 窗长按面拍节钦定（≈1.5× 拍长——误报防宽不误判）。
type expectDecl struct {
	name, prod, query string
	need              float64
	note              string
}

// expectDecls 期望产出注册表——量表 beat 册（拍→窗同表列载）：
// beat 内件查询败=静默零行,此前无探看得见。
var expectDecls = []expectDecl{
	{"armed_distance", "量表 armed_distance(20h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='armed_distance' AND ts>now()-interval '30 hours'`, 1,
		"armedBeat 断供——armed 距阈拒面账页停更"},
	{"owner_ledger", "量表 owner_ledger(20h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='owner_ledger' AND ts>now()-interval '30 hours'`, 1,
		"ownerLedgerBeat 断供——业主令账+点破率曲线停更"},
	{"profit_daily", "量表 profit_daily(20h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='profit_daily' AND ts>now()-interval '30 hours'`, 1,
		"profitDailyBeat 断供——日产出账页停更"},
	{"self_state", "量表 self_state(6h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='self_state' AND ts>now()-interval '9 hours'`, 1,
		"selfStateBeat 断供——冷启动账页停更"},
	{"books_daily", "量表 books_daily(20h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='books_daily' AND ts>now()-interval '30 hours'`, 1,
		"booksBeat 断供——账房日对账停更"},
	{"pnl_attr_daily", "量表 pnl_attr_daily(20h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='pnl_attr_daily' AND ts>now()-interval '30 hours'`, 1,
		"pnlAttrBeat 断供——策略盈亏归因账页停更"},
	{"family_edge", "量表 family_edge(20h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='family_edge' AND ts>now()-interval '30 hours'`, 1,
		"famEdgeBeat 断供——族证据账量表停更"},
	{"evidence_ladder", "量表 evidence_ladder(20h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='evidence_ladder' AND ts>now()-interval '30 hours'`, 1,
		"evladderBeat 断供——证据→规模阶梯 shadow 量表停更"},
	{"portfolio_riskcap", "量表 portfolio_riskcap(30min拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='portfolio_riskcap' AND ts>now()-interval '4 hours'`, 1,
		"riskcapBeat 断供——组合风险帽 shadow 量表停更（O-54610 B3）"},
	{"evl_accept", "量表 evl_accept(20h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='evl_accept' AND ts>now()-interval '30 hours'`, 1,
		"evAcceptBeat 断供——阶梯验收审计量表停更（O-60490）"},
	{"alloc_inputs", "量表 alloc_inputs(20h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='alloc_inputs' AND ts>now()-interval '30 hours'`, 1,
		"allocinBeat 断供——引擎输入卡 shadow 量表停更（O-54616 D1）"},
	{"alloc_shadow", "量表 alloc_shadow(20h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='alloc_shadow' AND ts>now()-interval '30 hours'`, 1,
		"allocShadowBeat 断供——shadow 组合分配建议帧停更（O-60750 D2）"},
	{"ladder_exec", "量表 ladder_exec(2h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='ladder_exec' AND ts>now()-interval '5 hours'`, 1,
		"ladderExecBeat 断供——规模阶梯 active 拍停更（O-70510 C2）"},
	{"self_aware", "量表 self_aware(6h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='self_aware' AND ts>now()-interval '9 hours'`, 1,
		"selfAwareBeat 断供——自我意识器官帧停更"},
	{"regime", "量表 regime(6h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='regime' AND ts>now()-interval '9 hours'`, 1,
		"regimeBeat 断供——世模环境帧停更"},
	{"owner_model", "量表 owner_model(20h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='owner_model' AND ts>now()-interval '30 hours'`, 1,
		"ownerModelBeat 断供——懂你模型帧停更"},
	{"pulse_gate", "量表 pulse_gate(6h拍)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='pulse_gate' AND ts>now()-interval '9 hours'`, 1,
		"pulseGateCheck 断供——评臂活性脉搏闸停更（O-54603 闸死谁知道 watchdog 兜底）"},
	{"ds_freshness", "量表 ds_freshness(6h拍+变fp即发)",
		`SELECT count(*) FROM ops_event WHERE event='量表'
			AND ticket='ds_freshness' AND ts>now()-interval '12 hours'`, 1,
		"dsFreshnessCheck 断供——数据集鲜度普查停更（O-60910 孤儿数据集免疫面死了谁看——独立径监督钉④）"},
}

// expectProdEscCheck 期望产出面探——注册表册逐件对拍:实产<阈=升件
// expect_*。值指纹=实数（变值复燃=新现实;销后同值 30d 内不火）。
func (c coreService) expectProdEscCheck(ctx context.Context, deadSince map[string]time.Time) {
	// 部署冷启宽免（工单#13830——升件#13763 self_aware 死窗1m39s 复绿实证：
	// 新册面部署零窗行必先火后自愈=噪音源）。末次部署龄<宽免窗=首产拍
	// 未完本拍全册让位；读败照常评（读径病灶不得借宽免暗灭）;真断供
	// 宽免期后下一拍照升。
	var depTs time.Time
	if err := c.pool.QueryRow(ctx, `SELECT ts FROM ops_event WHERE seat='DEPLOY'
		AND event='部署' AND note LIKE '%o-core:%' AND note LIKE '%rc=0%'
		ORDER BY id DESC LIMIT 1`).Scan(&depTs); err == nil &&
		time.Since(depTs) < 10*time.Minute {
		return
	}
	for _, d := range expectDecls {
		var n float64
		if err := c.pool.QueryRow(ctx, d.query).Scan(&n); err != nil {
			continue // 读件败本册让位（全谱同律）
		}
		d := d
		c.escEdgeUV(ctx, deadSince, "预期产出", "expect_"+d.name,
			strconv.Itoa(int(n)), n < d.need, func() string {
				return fmt.Sprintf(
					"预期产出/expect_%s: %s 窗内实产 %g<期望≥%g——%s（定性归唤知会话预期产出档）",
					d.name, d.prod, n, d.need, d.note)
			})
	}
}
