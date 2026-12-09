package hunger

// audit_1209_gateexempt_test.go —— 审计RED③（2026-12-09 饥饿感知域）：
// depBlindWhitelist xvenue_open_gate 豁免前提灭失仍压制失明告警——
// 豁免理由键钦定「exec.xvenue_open 暗发闸关（默认 false）=零产预期态」,
// 产线实读闸=true 已开而四对豁免每拍照压（ops_event #97253-56 今日在案）:
// 四信号产者全活（carry_diff/xvenue_spread/mt5_swap/depth5 近7d有行）而
// xvenue-carry 评估全史仅 3 行止于 2026-10-30——真失明被静态豁免吞。
// 静态册条编码动态前提（闸态）零时效机制=判例级「两处说法不一」。
//
// 正确语义：豁免前提（闸关）灭失=豁免失效,失明照报。本锚以生产同形
// 桩景（真豁免册+闸开+产者活+消费死）跑 ProbeDeps,断言失明升件在。
// 修复=豁免条件化绑闸态（或闸开即删条）,本测试自然 GREEN。

import (
	"context"
	"os"
	"testing"
	"time"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func auditRedGate1209gateexempt(t *testing.T) {
	t.Helper()
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
}

func TestAuditGateOpenExemptionStale(t *testing.T) {
	auditRedGate1209gateexempt(t)
	// 真豁免册在场（depFixture 会换空——本锚测的恰是册条与时效,直装不借）。
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	// 闸开前提（生产实读同形）——先于 cfg.Load 落键。
	if _, err := pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('exec.xvenue_open','true') ON CONFLICT(key) DO UPDATE SET value='true'`); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	s := New(pool, cfg)
	seedHypoNeeds(t, pool, "xvenue-carry", "xvenue_carry", []string{"carry_diff"})
	seedEvalAt(t, pool, "xvenue-carry", 10*24*time.Hour) // 全集在列近窗零=消费死
	seedSignal(t, pool, "carry_diff", "BTC-USDT-SWAP", 0)
	seedDepScan(t, pool, 0) // 排 scan 哨兵噪——本锚只问 carry_diff 对
	// ③族 eval→proposal 对消噪（提案消费在册非本锚对象）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr)
		SELECT id,inst_id,direction,0 FROM fin_opp_eval`); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDeps(ctx); err != nil {
		t.Fatalf("probe: %v", err)
	}
	// 正确语义：闸开=豁免前提灭失——signal:carry_diff→xvenue-carry 失明照报。
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_class='观测盲' AND esc_scope=$1`,
		"signal:carry_diff→xvenue-carry").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("闸开下 xvenue-carry 失明升件缺席（n=%d——静态豁免压真失明,产线同形:闸=true+产者活+评估全史3行止于10-30+豁免留账每照压）", n)
	}
}
