package hunger

// depblind_exemptpremise_test.go —— O-99950 残口复核锚：豁免前提时效
// 机制常驻回归（audit_1209_gateexempt_test.go 的 AUDIT_RED=1 显跑锚只在
// 修复期手动复证——check_all/常规 go test 全 skip，前提判定失守零常驻
// 报警=本票实证残口）。本件同形桩景去 env 闸：真豁免册+生产同形键，
// 闸开/闸关/键缺席三态逐一断言豁免面行为。
//
// 语义钉（depblind_exemptpremise.go 头注同式）：
//   闸开=true     → 前提灭失→豁免失效→失明照报（升件在/豁免行缺席）
//   闸关=false    → 前提仍立→豁免维持（豁免行在/失明升件缺席）
//   键缺席=读败   → 与 exec 面 fail-closed 同式——读不出=闸关前提仍立
//                  →豁免维持（观测面不自创第三口径）

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// depPremiseFixture 豁免前提桩景（audit_1209 同形——真 depBlindWhitelist
// 在场不借 depFixture 空册：测的恰是册条×前提联动）。gate=""=不落键。
func depPremiseFixture(t *testing.T, gate string) *Sensor {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if gate != "" {
		if _, err := pool.Exec(ctx,
			`INSERT INTO app_config(key,value) VALUES('exec.xvenue_open',$1)
			 ON CONFLICT(key) DO UPDATE SET value=$1`, gate); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	s := New(pool, cfg)
	seedHypoNeeds(t, pool, "xvenue-carry", "xvenue_carry", []string{"carry_diff"})
	seedEvalAt(t, pool, "xvenue-carry", 10*24*time.Hour) // 消费死=全集在列近窗零
	seedSignal(t, pool, "carry_diff", "BTC-USDT-SWAP", 0)
	seedDepScan(t, pool, 0) // 粗扫臂活——隔 scan 哨兵噪只问本对
	// ③族 eval→proposal 对消噪（提案消费在册非本锚对象）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr)
		SELECT id,inst_id,direction,0 FROM fin_opp_eval`); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestDepExemptPremiseGateOpen 前提灭失=豁免失效失明照报（生产实证同形：
// O-99620 deploy 后 #97253-56 豁免行止于 deploy 前、#100364-71 失明行
// 即刻起报——本锚把该链固化为常驻回归）。
func TestDepExemptPremiseGateOpen(t *testing.T) {
	s := depPremiseFixture(t, "true")
	if err := s.ProbeDeps(context.Background()); err != nil {
		t.Fatalf("probe: %v", err)
	}
	pool := s.pool
	ctx := context.Background()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_class='观测盲'
		AND esc_scope='signal:carry_diff→xvenue-carry'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("闸开下失明升件缺席（n=%d err=%v——前提灭失豁免仍压=病灶回潮）", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='依赖对豁免' AND note LIKE 'key=signal:carry_diff→xvenue-carry%'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("闸开下豁免行仍落（n=%d——前提判定失效）", n)
	}
}

// TestDepExemptPremiseGateClosed 前提仍立=豁免维持不误报（闸关/键缺席
// 双形——缺席=GetBool 读败与 exec 面 fail-closed 同式归「闸关前提立」）。
func TestDepExemptPremiseGateClosed(t *testing.T) {
	for _, tc := range []struct {
		name string
		gate string // ""=键缺席（读败形）
	}{
		{"gate_false", "false"},
		{"gate_absent_readfail", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := depPremiseFixture(t, tc.gate)
			if err := s.ProbeDeps(context.Background()); err != nil {
				t.Fatalf("probe: %v", err)
			}
			pool := s.pool
			ctx := context.Background()
			var n int
			var note string
			if err := pool.QueryRow(ctx, `SELECT count(*),COALESCE(max(note),'') FROM ops_event
				WHERE event='依赖对豁免' AND note LIKE 'key=signal:carry_diff→xvenue-carry%'`).Scan(&n, &note); err != nil || n != 1 {
				t.Fatalf("前提仍立下豁免行缺（n=%d err=%v——豁免被误杀=闸关回退失明）", n, err)
			}
			if !strings.Contains(note, "理由键=xvenue_open_gate") {
				t.Fatalf("豁免行缺理由键: %s", note)
			}
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
				WHERE event IN ('升件','候票','观测') AND esc_class='观测盲'
				AND esc_scope='signal:carry_diff→xvenue-carry'`).Scan(&n); err != nil || n != 0 {
				t.Fatalf("前提仍立下失明误报（n=%d——豁免面误杀）", n)
			}
		})
	}
}
