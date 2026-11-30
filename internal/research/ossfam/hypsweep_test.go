package ossfam

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
)

// ── hyp-sweep 假想卡评估覆盖筛查臂（工单O-49322）─────────────────

func seedHypCard(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	venue, surface, family, state, prims string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_opp_hypothesis
		(venue,surface,family,state,leg_primitives,requirements,evidence)
		VALUES($1,$2,$3,$4,$5::jsonb,'{}'::jsonb,'{}'::jsonb) RETURNING id`,
		venue, surface, family, state, prims).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func hypEvalRow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, inst string) (verdict, tpl, dir string, net *float64, reason string) {
	t.Helper()
	err := pool.QueryRow(ctx, `SELECT verdict,template,direction,net_apr,
		COALESCE(evidence->>'reason','') FROM fin_opp_eval
		WHERE inst_id=$1 ORDER BY id DESC LIMIT 1`, inst).
		Scan(&verdict, &tpl, &dir, &net, &reason)
	if err != nil {
		t.Fatal(err)
	}
	return
}

func TestHypSweepScreenE2E(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	seedCfg(t, ctx, pool, map[string]string{
		"research.hyp_sweep.scan_interval_min": "360",
		"research.hyp_sweep.coverage_fresh_d":  "7",
	})
	// 隔离清场：hypcard:* 筛行+TESTSWEEP-* 卡+测试 eval 模板行。
	for _, sql := range []string{
		"DELETE FROM fin_opp_eval WHERE template LIKE 'hypcard:%'",
		"DELETE FROM fin_opp_eval WHERE template IN ('testswp-covered','testswp-stale','testswp-surf','testswp_suf')",
		"DELETE FROM fin_opp_hypothesis WHERE surface LIKE 'TESTSWEEP-%' OR surface IN ('testswp-surf','testswp_suf_template')",
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	// ── 夹具卡 ──
	// ① 无覆盖 parked 卡→应落 unevaluable 筛行。
	idBare := seedHypCard(t, ctx, pool, "okx", "TESTSWEEP-bare", "testswp-bare", "parked",
		`["perp_long","perp_short"]`)
	// ② family 键命中鲜 eval→跳过（testswp-covered 模板今日有行）。
	idFamCov := seedHypCard(t, ctx, pool, "okx", "TESTSWEEP-famcov", "testswp-covered", "parked", `[]`)
	// ③ surface 剥 '_template' 尾缀命中鲜 eval→跳过（命名漂移归并；
	// family 置不相关值隔离——只 surface-strip 链路命中 'testswp-suf'）。
	idSufCov := seedHypCard(t, ctx, pool, "okx", "testswp_suf_template", "testswp-unrel", "proposed", `[]`)
	// ④ 覆盖陈旧（eval>7d）→视同无覆盖落筛行。
	idStale := seedHypCard(t, ctx, pool, "okx", "TESTSWEEP-stale", "testswp-stale", "parked", `[]`)
	// ⑤ adopted 卡不入扫描面。
	idAdopted := seedHypCard(t, ctx, pool, "okx", "TESTSWEEP-adopted", "testswp-adopted", "adopted", `[]`)
	// ⑥ surface 直接命中鲜 eval（surface 原名='testswp-surf'=模板名）。
	idSurf := seedHypCard(t, ctx, pool, "okx", "testswp-surf", "testswp-famx", "parked", `[]`)
	// 真臂产出行：family 命中（今日）+surface 剥尾缀命中（今日）+陈旧行。
	for _, tc := range []struct {
		tpl, inst string
		ts        time.Time
	}{
		{"testswp-covered", "TESTSWP-E1-SWAP", time.Now()},
		{"testswp_suf", "TESTSWP-E2-SWAP", time.Now()},
		{"testswp-stale", "TESTSWP-E3-SWAP", time.Now().Add(-10 * 24 * time.Hour)},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_opp_eval
			(inst_id,template,direction,verdict,net_apr,legs,evidence,ts)
			VALUES($1,$2,'long_perp','proposed',0.1,'[]'::jsonb,'{}'::jsonb,$3)`,
			tc.inst, tc.tpl, tc.ts); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_opp_eval
		(inst_id,template,direction,verdict,legs,evidence)
		VALUES('TESTSWP-E4-SWAP','testswp-surf','long_perp','rejected','[]'::jsonb,'{}'::jsonb)`); err != nil {
		t.Fatal(err)
	}

	r := NewHypSweepRunner(pool, loadCfg(t, ctx, pool))
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	// ① 筛行断言：hypcard:testswp-bare + hyp_screen + unevaluable + NULL net。
	instBare := fmt.Sprintf(hypScreenInstFmt, idBare)
	verdict, tpl, dir, net, reason := hypEvalRow(t, ctx, pool, instBare)
	if verdict != "unevaluable" || tpl != "hypcard:testswp-bare" || dir != "hyp_screen" {
		t.Fatalf("裸卡筛行 verdict=%s tpl=%s dir=%s 期望 unevaluable/hypcard:testswp-bare/hyp_screen",
			verdict, tpl, dir)
	}
	if net != nil {
		t.Fatalf("筛行 net_apr=%v 期望 NULL（无估值如实空）", *net)
	}
	if reason == "" {
		t.Fatal("筛行 evidence.reason 空——拒因必载")
	}
	var legsN int
	if err := pool.QueryRow(ctx, `SELECT jsonb_array_length(legs) FROM fin_opp_eval
		WHERE inst_id=$1`, instBare).Scan(&legsN); err != nil {
		t.Fatal(err)
	}
	if legsN != 2 {
		t.Fatalf("legs 原语数=%d 期望 2（卡 leg_primitives 入列）", legsN)
	}
	// ④ 陈旧覆盖→筛行照落。
	instStale := fmt.Sprintf(hypScreenInstFmt, idStale)
	verdict, tpl, _, _, _ = hypEvalRow(t, ctx, pool, instStale)
	if verdict != "unevaluable" || tpl != "hypcard:testswp-stale" {
		t.Fatalf("陈旧覆盖卡 verdict=%s tpl=%s 期望 unevaluable/hypcard:testswp-stale", verdict, tpl)
	}
	// ②③⑤⑥ 覆盖/态外卡→零筛行。
	for _, id := range []int64{idFamCov, idSufCov, idAdopted, idSurf} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_opp_eval
			WHERE inst_id=$1`, fmt.Sprintf(hypScreenInstFmt, id)).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("卡 %d 不应有筛行（覆盖/态外），实得 %d 行", id, n)
		}
	}
	// 指纹去重：重扫零新行（verdict+net NULL 未迁）。
	var before int
	if err := pool.QueryRow(ctx,
		"SELECT count(*) FROM fin_opp_eval WHERE template LIKE 'hypcard:%'").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var after int
	if err := pool.QueryRow(ctx,
		"SELECT count(*) FROM fin_opp_eval WHERE template LIKE 'hypcard:%'").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("重扫 hypcard 行数 %d→%d 期望不变（指纹闸去重）", before, after)
	}
	// 零提案零执行钦定径：direction='hyp_screen' fin_proposal 恒 0。
	var propN int
	if err := pool.QueryRow(ctx,
		"SELECT count(*) FROM fin_proposal WHERE direction='hyp_screen'").Scan(&propN); err != nil {
		t.Fatal(err)
	}
	if propN != 0 {
		t.Fatalf("fin_proposal hyp_screen 行=%d 期望 0（影子零提案）", propN)
	}
}

func TestHypSweepParamsFailClosed(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	// 判据键缺位→fail-closed 报错不筛查（fin_0287 已种键——先删再载
	// cfg 快照，params 前置闸在 screen/commit 前返回）。
	if _, err := pool.Exec(ctx,
		"DELETE FROM app_config WHERE key LIKE 'research.hyp_sweep.%'"); err != nil {
		t.Fatal(err)
	}
	r := NewHypSweepRunner(pool, loadCfg(t, ctx, pool))
	if err := r.ScanOnce(ctx); err == nil {
		t.Fatal("判据键缺位 ScanOnce 应报错（fail-closed）")
	}
}

func TestHypSweepGateKill(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	seedCfg(t, ctx, pool, map[string]string{
		"research.hyp_sweep.scan_interval_min": "360",
		"research.hyp_sweep.coverage_fresh_d":  "7",
		"gate.kill.hyp_sweep":                  "true",
	})
	r := NewHypSweepRunner(pool, loadCfg(t, ctx, pool))
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	} // gate 关=静默零产出不报错
}
