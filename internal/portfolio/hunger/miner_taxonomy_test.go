package hunger

import (
	"context"
	"testing"
)

// O-79060 红桩①：2026-12-05/06 实产夹具复刻——market_structure(_pos)/
// desk_lifespan/hunger_gap/研究交付全是业务感知、卫生或动机输入，不是
// 工程病灶；修前 highRisk 单件直矿，修后零 fin_eng_lesson pending。
func TestMinerReplay202612NoiseSignalsSkipped(t *testing.T) {
	s, pool := minerFixture(t)
	ctx := context.Background()
	seedOps(t, pool, "探测席", "升件", "", "mkts rapid_move tier=B rapid_move inst=O-USDT-SWAP dir=up win=1h move=16.41%", "market_structure", "O-USDT-SWAP")
	seedOps(t, pool, "探测席", "升件", "", "esccompact20261205T135220Z tier=B 非持仓市场结构digest rows=5 scopes=5", "market_structure", "digest_tier_B")
	seedOps(t, pool, "探测席", "升件", "", "mkts rapid_move tier=A rapid_move inst=BTC-USDT dir=up win=1h move=4.71%", "market_structure_pos", "BTC-USDT")
	seedOps(t, pool, "探测席", "升件", "", "票桌明杀：工单#47266（P3）零活动>7d未领——机杀挂起候裁72h窗", "desk_lifespan", "47266")
	seedOps(t, pool, "探测席", "升件", "", "v=4 动机/hunger_gap: 真账年化 4.22% < 目标 8%", "动机", "hunger_gap")
	seedOps(t, pool, "研究员", "升件", "O-62622", "O-62622求知digest交付——新闻驱动慢错价获利面量化 docs/research/O-62622-news-mispricing/README.md@4a6f3b61", "", "")
	seedOps(t, pool, "研究员", "升件", "54596", "XM网格实证排名交付:AUDUSD/EURUSD首选,金银BTC禁", "finding", "xm-grid-empirical")
	n, err := s.MineLessons(ctx)
	if err != nil {
		t.Fatalf("mine: %v", err)
	}
	if n != 0 || pendingCount(t, pool) != 0 {
		t.Fatalf("业务/卫生/动机信号误矿: n=%d pending=%d", n, pendingCount(t, pool))
	}
}

// O-79060 验收正锚：断流/对账/部署/审计类升件仍是工程教训源——分类面
// 只截业务/卫生/动机输入，不把工程病灶面一并灭掉。
func TestMinerEngineeringEscClassesStillMine(t *testing.T) {
	s, pool := minerFixture(t)
	ctx := context.Background()
	seedOps(t, pool, "探测席", "升件", "", "MT5 桥行情断流超阈", "断流", "MT5 桥行情")
	seedOps(t, pool, "探测席", "升件", "", "okx USDT 账实差超阈", "对账", "ledger_diff_okx_USDT")
	seedOps(t, pool, "探测席", "升件", "", "landq 未并支滞留", "部署", "landq_starved")
	seedOps(t, pool, "审计席", "升件", "", "audit_deploy_dirty_stamp RED", "审计", "audit_deploy_dirty")
	n, err := s.MineLessons(ctx)
	if err != nil {
		t.Fatalf("mine: %v", err)
	}
	if n != 4 || pendingCount(t, pool) != 4 {
		t.Fatalf("工程类升件未全产: n=%d pending=%d", n, pendingCount(t, pool))
	}
	for _, sig := range []string{
		"升件:断流:MT5 桥行情",
		"升件:对账:ledger_diff_okx_USDT",
		"升件:部署:landq_starved",
		"升件:审计:audit_deploy_dirty",
	} {
		var got int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_eng_lesson WHERE signature=$1`, sig).Scan(&got); err != nil || got != 1 {
			t.Fatalf("工程候选缺 sig=%s got=%d err=%v", sig, got, err)
		}
	}
}

// O-79060 豁免锚：黑名册 scope 伴随处置败/闸坏证据时，命题已从业务
// 事实转为机制失效——market_structure 簇重新进矿；event=处置 证据行
// 只作豁免证据，不自身成簇（处置类不在矿工签名集）。
func TestMinerNoiseScopeFailureEvidenceExempt(t *testing.T) {
	s, pool := minerFixture(t)
	ctx := context.Background()
	seedOps(t, pool, "探测席", "升件", "", "mkts rapid_move tier=A rapid_move inst=TEST-USDT dir=up win=1h move=8%", "market_structure", "TEST-USDT")
	seedOps(t, pool, "处置席", "处置", "", "market_structure 探针处置败：闸坏后 TEST-USDT 帧无法归档", "market_structure", "TEST-USDT")
	n, err := s.MineLessons(ctx)
	if err != nil {
		t.Fatalf("mine: %v", err)
	}
	if n != 1 {
		t.Fatalf("豁免后候选数坏: n=%d", n)
	}
	var got int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_eng_lesson
		WHERE signature='升件:market_structure:TEST-USDT'`).Scan(&got); err != nil || got != 1 {
		t.Fatalf("同scope机制失效证据未豁免黑名册簇: got=%d err=%v n=%d", got, err, n)
	}
}

// O-79060 复审#80767负桩①：黑名册升件原题自含「闸坏」但零候选外独立
// 证据=自叙事非伴随证据——不豁免不进矿（修前候选自身 note 命中即自豁免）。
func TestMinerNoiseSelfNoteFailureWordsNotExempt(t *testing.T) {
	s, pool := minerFixture(t)
	ctx := context.Background()
	seedOps(t, pool, "探测席", "升件", "", "mkts rapid_move 归档闸坏：TEST-USDT 帧无法落账", "market_structure", "TEST-USDT")
	n, err := s.MineLessons(ctx)
	if err != nil {
		t.Fatalf("mine: %v", err)
	}
	if n != 0 || pendingCount(t, pool) != 0 {
		t.Fatalf("候选自身note含闸坏不应自豁免: n=%d pending=%d", n, pendingCount(t, pool))
	}
}

// O-79060 复审#80767负桩②：sibling 同族升件互证同样不构成独立证据——
// 黑名册升件=候选永非证据，两行同 scope 一行含闸坏仍全灭（证据须
// 处置/判词/工程类等候选外行）。
func TestMinerNoiseSiblingEscNotEvidence(t *testing.T) {
	s, pool := minerFixture(t)
	ctx := context.Background()
	seedOps(t, pool, "探测席", "升件", "", "mkts rapid_move tier=B rapid_move inst=TEST-USDT move=5%", "market_structure", "TEST-USDT")
	seedOps(t, pool, "探测席", "升件", "", "mkts digest 闸坏：TEST-USDT 归档失败重试中", "market_structure", "TEST-USDT")
	n, err := s.MineLessons(ctx)
	if err != nil {
		t.Fatalf("mine: %v", err)
	}
	if n != 0 || pendingCount(t, pool) != 0 {
		t.Fatalf("sibling同族升件互证不应豁免: n=%d pending=%d", n, pendingCount(t, pool))
	}
}
