package main

// perfnav_strike_gate_test.go —— O-100022 official 前置闸验收：
// 双证据（recon告警键清零 ∧ COS cos_final签键）闭合/未闭合两态
// 各实证+过期行/错席签键边界。真 PG（fin_recon_component/ops_event
// 真表真迁移——判据 SQL 与生产同件）。

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func gateTestPool(t *testing.T) *coreService {
	t.Helper()
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	// 包级 schema 共享——案间清场防行集串扰（本包仅本件用
	// fin_recon_component；cos_final 标记行按 note 前缀清）。
	if _, err := pool.Exec(ctx, `DELETE FROM fin_recon_component`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM ops_event WHERE note LIKE '%cos_final%'`); err != nil {
		t.Fatal(err)
	}
	return &coreService{pool: pool}
}

func seedReconRow(t *testing.T, ctx context.Context, svc *coreService,
	acct, venue, ccy string, age time.Duration) {
	t.Helper()
	if _, err := svc.pool.Exec(ctx, `INSERT INTO fin_recon_component
		(account_id,venue,ccy,venue_total,venue_locked,ledger_total,
		 ledger_locked,cash_diff,locked_diff,exempt,diff_usd,dominant,ts)
		VALUES($1,$2,$3,0,0,295.4,0,-295.4,0,0,295.4,'cash',now()-$4::interval)`,
		acct, venue, ccy, age.String()); err != nil {
		t.Fatal(err)
	}
}

func seedCosFinal(t *testing.T, ctx context.Context, svc *coreService,
	seat, event, note string, age time.Duration) {
	t.Helper()
	if _, err := svc.pool.Exec(ctx, `INSERT INTO ops_event
		(seat,event,ticket,note,ts) VALUES($1,$2,'O-100003',$3,now()-$4::interval)`,
		seat, event, note, age.String()); err != nil {
		t.Fatal(err)
	}
}

// 案①未闭合：recon 告警键在窗+签键缺——挂起。
func TestArtifactGateUnclosed(t *testing.T) {
	ctx := context.Background()
	svc := gateTestPool(t)
	seedReconRow(t, ctx, svc, "okx:trading", "okx", "DOGE", time.Minute)
	seedReconRow(t, ctx, svc, "okx:trading", "okx", "USDT", time.Minute)

	st := svc.perfnavArtifactGateCheck(ctx)
	if st.closed {
		t.Fatalf("告警键在窗+签键缺=应未闭合, got closed openKeys=%v cosFinal=%v", st.openKeys, st.cosFinal)
	}
	if len(st.openKeys) != 2 {
		t.Fatalf("openKeys 应=2(DOGE+USDT) got=%v", st.openKeys)
	}
	for _, k := range st.openKeys {
		if !strings.Contains(k, "okx:trading|okx|") {
			t.Fatalf("键形坏 %q", k)
		}
	}
}

// 案②机读面清而签键缺——仍挂（双证据缺一不可）。
func TestArtifactGateCosFinalRequired(t *testing.T) {
	ctx := context.Background()
	svc := gateTestPool(t)

	st := svc.perfnavArtifactGateCheck(ctx)
	if st.closed || st.cosFinal {
		t.Fatalf("零告警键+签键缺=应未闭合 got=%+v", st)
	}
	if len(st.openKeys) != 0 {
		t.Fatalf("openKeys 应空 got=%v", st.openKeys)
	}
}

// 案③双证据齐——闭合放行。
func TestArtifactGateClosed(t *testing.T) {
	ctx := context.Background()
	svc := gateTestPool(t)
	seedCosFinal(t, ctx, svc, "COS", "裁决",
		"②负残逐币判词落账——DOGE/ETH/FIL调零+USDT键闭合 cos_final", time.Hour)

	st := svc.perfnavArtifactGateCheck(ctx)
	if !st.closed {
		t.Fatalf("签键在+零告警键=应闭合 got=%+v", st)
	}
}

// 案④告警键清零但 cos_final 是他席/无标记——不算签键仍挂。
func TestArtifactGateCosFinalSeatAndToken(t *testing.T) {
	ctx := context.Background()
	svc := gateTestPool(t)
	seedCosFinal(t, ctx, svc, "探测席", "量表", "cos_final 伪造试件——非COS席不计", time.Hour)
	seedCosFinal(t, ctx, svc, "COS", "裁决", "②负残判词在案但无签键标记", time.Hour)

	st := svc.perfnavArtifactGateCheck(ctx)
	if st.cosFinal || st.closed {
		t.Fatalf("非COS席+无标记行不应计签键 got cosFinal=%v closed=%v", st.cosFinal, st.closed)
	}
}

// 案⑤过期告警行（>30min 静默）=该键已出阈不计 open；
// 过期 cos_final（>7d）不计签键。
func TestArtifactGateStaleEvidence(t *testing.T) {
	ctx := context.Background()
	svc := gateTestPool(t)
	seedReconRow(t, ctx, svc, "okx:trading", "okx", "DOGE", 2*time.Hour)
	seedCosFinal(t, ctx, svc, "COS", "裁决", "cos_final 旧签", 8*24*time.Hour)

	st := svc.perfnavArtifactGateCheck(ctx)
	if len(st.openKeys) != 0 {
		t.Fatalf("2h前告警行应过期不计 open got=%v", st.openKeys)
	}
	if st.cosFinal {
		t.Fatal("8d前 cos_final 应过期不计签键")
	}
	if st.closed {
		t.Fatal("双证据皆过期=应未闭合")
	}
}

// 案⑥币集覆写——app_config 注入只查 BTC 键，DOGE 告警行不计。
func TestArtifactGateCCYOverride(t *testing.T) {
	ctx := context.Background()
	svc := gateTestPool(t)
	if _, err := svc.pool.Exec(ctx, `INSERT INTO app_config(key,value)
		VALUES('perfnav.strike_gate.ccys','"BTC, eth "')`); err != nil {
		t.Fatal(err)
	}
	seedReconRow(t, ctx, svc, "okx:trading", "okx", "DOGE", time.Minute)
	seedCosFinal(t, ctx, svc, "COS", "裁决", "cos_final", time.Hour)

	ccys := artifactGateCCYList(ctx, svc.pool)
	want := map[string]bool{"BTC": true, "ETH": true}
	if len(ccys) != 2 || !want[ccys[0]] || !want[ccys[1]] {
		t.Fatalf("ccys 解析坏 got=%v", ccys)
	}
	st := svc.perfnavArtifactGateCheck(ctx)
	// DOGE 行不在覆写币集→机读面清；签键在→闭合。
	if !st.closed {
		t.Fatalf("覆写币集下 DOGE 行不应计 open got=%+v", st)
	}
}

// 案⑦挂起升件落账——escpost 径 ops_event 升件/候票行在案。
func TestArtifactGateEscLands(t *testing.T) {
	ctx := context.Background()
	svc := gateTestPool(t)
	seedReconRow(t, ctx, svc, "okx:trading", "okx", "DOGE", time.Minute)
	st := svc.perfnavArtifactGateCheck(ctx)
	if st.closed {
		t.Fatal("前置应未闭合")
	}
	svc.perfnavArtifactGateEsc(ctx, time.Now().UTC().Truncate(24*time.Hour), st)

	var n int
	var note string
	if err := svc.pool.QueryRow(ctx, `SELECT count(*),
		COALESCE(max(note),'') FROM ops_event
		WHERE esc_class='perfnav_gate' AND esc_scope LIKE 'strike_precond:%'`).
		Scan(&n, &note); err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatal("挂起升件未落 ops_event")
	}
	if !strings.Contains(note, "cos_final签键缺") {
		t.Fatalf("note 缺项明细不全: %s", note)
	}
}
