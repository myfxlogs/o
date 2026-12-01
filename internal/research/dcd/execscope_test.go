// execscope_test.go —— O-52778 币安 DCI 自动申购授权名单桩测：
// 名单内模板=binance_exec_direct 消费径；名单外 binance proposed 卡
// 照落 proposed 标 binance_exec_template_off（零提案零 condreq——
// 授权范围外不消费）；名单含 dcd_put 时 PUT 亦 direct；键缺=CALL-only
// fail-closed。附鲜度端到端核证（只核不改）：指纹闸下稳定 proposed
// 卡不产新行 ts 冻结→6h 鲜度窗饿死机制实证。
package dcd

import (
	"context"
	"testing"
	"time"
)

// binanceExecEvalFixture 构造 binance 面 proposed 评估卡（Evaluate 真
// 径产出——锁仓币/avail/notional 判据全真，非手搭骨架）。
func binanceExecEvalFixture(t *testing.T, dir, instID string, strike, minSize, apr, avail float64) Eval {
	t.Helper()
	d7 := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Second)
	p := Product{ProductID: instID, Venue: "binance", Surface: "dci",
		Uly: "BTC-USDT", QuoteCcy: "USDT", Direction: dir, Strike: strike,
		Expiry: d7, AnnualizedYield: apr, MinSize: minSize}
	e := Evaluate(p, 80000, avail, Params{MinDistPct: 8, MaxTermDays: 30,
		MinAPR: 0.04, NotionalPct: 20})
	if e.Verdict != "proposed" {
		t.Fatalf("夹具评估应 proposed: %+v", e)
	}
	return e
}

func proposalPathOf(t *testing.T, ctx context.Context, r *Runner, instID string) string {
	t.Helper()
	var pp *string
	if err := r.pool.QueryRow(ctx, `SELECT evidence->>'proposal_path' FROM fin_opp_eval
		WHERE inst_id=$1 ORDER BY id DESC LIMIT 1`, instID).Scan(&pp); err != nil {
		t.Fatalf("评估卡缺: %v", err)
	}
	if pp == nil {
		return ""
	}
	return *pp
}

// 名单三态：缺省 ["dcd_call"]（迁移 fin_0302 种子在案）→PUT 卡
// template_off 零提案零 condreq；名单扩含 dcd_put→PUT 亦 direct；
// 键缺→回落 CALL-only（PUT off/CALL direct 不放宽）。
func TestBinanceExecTemplateScope(t *testing.T) {
	ctx, r := setup(t)
	tplOn := map[string]bool{"dcd_call": true, "dcd_put": true}

	// ① 缺省名单 ["dcd_call"]（fin_0302 种子——setup 全迁移面在案）。
	call1 := binanceExecEvalFixture(t, "C", "bnd-dci-T9001", 92000, 0.01, 0.13, 1)
	put1 := binanceExecEvalFixture(t, "P", "bnd-dci-T9002", 68000, 100, 0.11, 500)
	for _, e := range []Eval{call1, put1} {
		if err := r.persistEval(ctx, e, tplOn); err != nil {
			t.Fatal(err)
		}
	}
	if pp := proposalPathOf(t, ctx, r, "bnd-dci-T9001"); pp != "binance_exec_direct" {
		t.Fatalf("CALL 卡应 exec_direct: %q", pp)
	}
	if pp := proposalPathOf(t, ctx, r, "bnd-dci-T9002"); pp != "binance_exec_template_off" {
		t.Fatalf("PUT 卡应 template_off（名单外如实自释）: %q", pp)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_proposal
		WHERE inst_id LIKE 'bnd-dci-%'`); n != 0 {
		t.Fatalf("binance 执行卡域应零提案行: %d", n)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_condition_gap
		WHERE kind='holding'`); n != 0 {
		t.Fatalf("名单外卡不走 RequestOwnerDomain——condreq 应零: %d", n)
	}

	// ② 名单扩含 dcd_put（owner 键覆写+热载）→PUT 卡亦 direct。
	if _, err := r.pool.Exec(ctx, `UPDATE app_config SET value='["dcd_call","dcd_put"]'
		WHERE key='research.binance_dci.exec_templates'`); err != nil {
		t.Fatal(err)
	}
	if err := r.cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	put2 := binanceExecEvalFixture(t, "P", "bnd-dci-T9003", 68000, 100, 0.11, 500)
	if err := r.persistEval(ctx, put2, tplOn); err != nil {
		t.Fatal(err)
	}
	if pp := proposalPathOf(t, ctx, r, "bnd-dci-T9003"); pp != "binance_exec_direct" {
		t.Fatalf("名单含 dcd_put 时 PUT 应 direct: %q", pp)
	}

	// ③ 键缺→回落 CALL-only（PUT off 不放宽——ban 钉死缺省不含 put）。
	if _, err := r.pool.Exec(ctx, `DELETE FROM app_config
		WHERE key='research.binance_dci.exec_templates'`); err != nil {
		t.Fatal(err)
	}
	if err := r.cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	put3 := binanceExecEvalFixture(t, "P", "bnd-dci-T9004", 68000, 100, 0.11, 500)
	call2 := binanceExecEvalFixture(t, "C", "bnd-dci-T9005", 92000, 0.01, 0.13, 1)
	for _, e := range []Eval{put3, call2} {
		if err := r.persistEval(ctx, e, tplOn); err != nil {
			t.Fatal(err)
		}
	}
	if pp := proposalPathOf(t, ctx, r, "bnd-dci-T9004"); pp != "binance_exec_template_off" {
		t.Fatalf("键缺 PUT 应回落 template_off: %q", pp)
	}
	if pp := proposalPathOf(t, ctx, r, "bnd-dci-T9005"); pp != "binance_exec_direct" {
		t.Fatalf("键缺 CALL 应回落 direct: %q", pp)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_proposal
		WHERE inst_id LIKE 'bnd-dci-%'`); n != 0 {
		t.Fatalf("全程 binance 域应零提案行: %d", n)
	}
}

// TestBinanceExecFingerprintStarvesWindow O-52778 鲜度端到端核证
// （spec 钦定只核不改——不改指纹闸）：evalgate.SameFingerprint 下，
// 持续 proposed 且 verdict+net_apr 未变的执行卡不产新行、ts 不刷新——
// 行 ts 冻结在首插时刻，6h 后滑出执行件鲜度窗（binance_dci_exec
// ts>now()-interval '6 hours'）=「有效卡被鲜度窗饿死」机制实证：
// APR 变动/判词翻转才产新版刷新 ts；本测刻画现状供收口如实报，
// 是否动指纹闸归业主/后续票裁量。
func TestBinanceExecFingerprintStarvesWindow(t *testing.T) {
	ctx, r := setup(t)
	tplOn := map[string]bool{"dcd_call": true, "dcd_put": true}
	e := binanceExecEvalFixture(t, "C", "bnd-dci-T9101", 92000, 0.01, 0.13, 1)
	if err := r.persistEval(ctx, e, tplOn); err != nil {
		t.Fatal(err)
	}
	var ts1 time.Time
	if err := r.pool.QueryRow(ctx, `SELECT ts FROM fin_opp_eval
		WHERE inst_id='bnd-dci-T9101'`).Scan(&ts1); err != nil {
		t.Fatal(err)
	}
	// 同指纹二拍（APR/verdict 未变——生产每拍同形）：不产新行 ts 不刷新。
	if err := r.persistEval(ctx, e, tplOn); err != nil {
		t.Fatal(err)
	}
	var n int
	var ts2 time.Time
	if err := r.pool.QueryRow(ctx, `SELECT count(*), max(ts) FROM fin_opp_eval
		WHERE inst_id='bnd-dci-T9101'`).Scan(&n, &ts2); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("同指纹重拍应复用行不产新版: %d", n)
	}
	if !ts1.Equal(ts2) {
		t.Fatalf("指纹未迁 ts 应冻结（首插时刻）: %v → %v", ts1, ts2)
	}
	// APR 变动=指纹异→产新版 ts 刷新（对照组——饿死只在指纹恒定时发生）。
	e2 := e
	e2.APR = 0.14
	if err := r.persistEval(ctx, e2, tplOn); err != nil {
		t.Fatal(err)
	}
	var n2 int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_opp_eval
		WHERE inst_id='bnd-dci-T9101'`).Scan(&n2); err != nil {
		t.Fatal(err)
	}
	if n2 != 2 {
		t.Fatalf("APR 变动应产新版史: %d", n2)
	}
}
