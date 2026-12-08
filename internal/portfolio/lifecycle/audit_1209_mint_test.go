package lifecycle

// audit_1209_mint_test.go —— 审计RED③（2026-12-09 生命周期域）：
// commitMint 开户三写非原子（fasttrack.go:156/176/183 三拍裸 pool.Exec）
// ——升件#27183 同族病灶未收编：transition 留痕写败/崩溃窗即产
// 「有策略行、零出生留痕」孤儿（吸收径撞 ON CONFLICT 后不再补
// transition 行=痕永失,非仅崩溃窗——一次 DB 瞬断即成永恒断点）。
// 不变量①「状态迁移全部经 Transition 留痕」在出生边即破。
//
// 正确语义：mint 三写（fin_strategy 建行+transition 留痕+proposal
// armed 回写）同 tx——留痕写败=开户整体回滚,下拍重试全量重来。
// 本锚故障注入：fin_strategy_transition 插前触发器抛错模拟瞬断,
// 断言不留孤儿策略行。修复=commitMint 三写收编单 tx,本测试自然 GREEN。

import (
	"os"
	"testing"
)

func auditRedGate1209mint(t *testing.T) {
	t.Helper()
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
}

func TestAuditMintAtomicity(t *testing.T) {
	auditRedGate1209mint(t)
	ctx, pool, cfg := setup(t)
	ftClean(t, ctx, pool, "ATM-USDT-SWAP")
	// 故障注入：transition 插前触发器恒抛——模拟瞬断/约束败（升件#27183
	// 取证窗同形）。测后必卸（defer——共享 schema 不留残）。
	if _, err := pool.Exec(ctx, `CREATE OR REPLACE FUNCTION audit_mint_atomicity_fault() RETURNS trigger AS $f$
		BEGIN RAISE EXCEPTION 'audit_fault_injection: transition 写败模拟'; END; $f$ LANGUAGE plpgsql`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `CREATE TRIGGER audit_mint_fault_trg BEFORE INSERT ON fin_strategy_transition
		FOR EACH ROW EXECUTE FUNCTION audit_mint_atomicity_fault()`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := pool.Exec(ctx, `DROP TRIGGER IF EXISTS audit_mint_fault_trg ON fin_strategy_transition`); err != nil {
			t.Logf("触发器卸败: %v", err)
		}
		if _, err := pool.Exec(ctx, `DROP FUNCTION IF EXISTS audit_mint_atomicity_fault()`); err != nil {
			t.Logf("函数卸败: %v", err)
		}
	}()
	mkPropEv(t, ctx, pool, "ATM-USDT-SWAP", "dir_perp_mom", "long_perp", 10, evFresh)
	r := NewRunner(pool, cfg)
	scanErr := r.scan(ctx)
	if scanErr == nil {
		t.Fatalf("故障注入下 scan 应报败（transition 写败上抛）——实 nil=注入未生效？")
	}
	// 正确语义：留痕写败=开户整体回滚——fin_strategy 零孤儿行。
	if n := onsetStratN(t, ctx, pool, "ATM-USDT-SWAP"); n != 0 {
		t.Fatalf("transition 写败后 fin_strategy 残留孤儿行 %d 条（有策略零出生留痕=#27183 同族痕永失——mint 三写须同 tx）", n)
	}
}
