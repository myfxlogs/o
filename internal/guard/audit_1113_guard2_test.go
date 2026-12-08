// audit_1113_guard2_test.go —— 审计/风控哨戒(二巡) RED 锚：driftKill
// 基线语义——O-70650 腿量口径根修后不变量承接：粒度底级持续残差的仓
// 相对闸不得死码化（band_eff=max(hedge_band,mult×|drift_open|) 罩住
// 自身基线域）；基线 NULL 首拍实算落列零杀。默认 skip；显跑：
// AUDIT_RED=1 go test ./internal/guard -run TestAuditDriftBaselineRelativeGate
package guard

import (
	"os"
	"testing"
	"time"
)

func auditRedGateGuard2(t *testing.T) {
	t.Helper()
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
}

// TestAuditDriftBaselineRelativeGate 不变量（T-0064+canon
// lotsz-granularity-vs-hedge-band 口径迁移 O-70650）：漂移判词=腿量
// 失衡差分对基线 band_eff 偏移——「出生粒度残差不杀」。两破洞旧锚：
// ①基线已播种高残差的仓稳定小幅波动仍被裸值闸杀——相对闸死码化；
// ②基线 NULL 首拍残差不播种即杀——「残差入基线」钦定被架空。
// 新口径下等价不变量=band_eff 罩基线域+首拍播种零杀——修好本测试自然转绿。
func TestAuditDriftBaselineRelativeGate(t *testing.T) {
	auditRedGateGuard2(t)
	ctx, w, _ := setup(t)
	var stratID, execID, posID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue)
		 VALUES('BTC-USDT-SWAP','guard-test','live',24,'okx') RETURNING id`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		 VALUES($1,'BTC-USDT-SWAP',24,'open') RETURNING id`, stratID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	opened := time.Now().Add(-time.Hour) // 宽赦期满——基线/判带链可达
	// 面①：基线=8000bps 已播种（粒度底域），diff=8010 稳定——
	// band_eff=max(20,2×8000)=16000 罩住→不杀（相对闸非死码）。
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at,drift_open_bps)
		 VALUES($1,$2,'BTC-USDT-SWAP',24,$3,8000) RETURNING id`, execID, stratID, opened).Scan(&posID); err != nil {
		t.Fatal(err)
	}
	if w.driftKill(ctx, posID, opened, 8010, 20) {
		t.Fatal("面①：基线 8000/diff 8010 稳定残差被杀——band_eff 罩基线域失效（相对闸死码化复发）")
	}
	// 面②：基线 NULL 首拍——diff 实算应播种入列而非即杀。
	var pos2 int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
		 VALUES($1,$2,'BTC-USDT-SWAP',24,$3) RETURNING id`, execID, stratID, opened).Scan(&pos2); err != nil {
		t.Fatal(err)
	}
	if w.driftKill(ctx, pos2, opened, 5000, 20) {
		t.Fatal("面②：基线 NULL 首拍 diff 5000 未播种即杀——残差入基线判词被短路")
	}
	var seeded *float64
	if err := w.pool.QueryRow(ctx,
		"SELECT drift_open_bps FROM fin_position WHERE id=$1", pos2).Scan(&seeded); err != nil || seeded == nil {
		t.Fatal("面②：首拍后基线仍 NULL——播种径未走")
	}
}
