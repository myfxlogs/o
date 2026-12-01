// audit_1201_ledger_test.go —— 审计/账本对账(八巡) RED 锚：入金/出金扫描器
// 回补基线未认 rebase 锚——锚前 venue 史腿回补=双计（asset_bills 已修同坑
// 异位漏修，assetbills-baseline-rebase-anchor-blind 判例二发）。
// 断言正确语义——修复落库后自然转绿。默认 skip；显跑：
// AUDIT_RED=1 go test ./internal/ledger/funding -run TestAuditRebaseAnchor
package funding

import (
	"os"
	"strconv"
	"testing"
	"time"
)

func auditRedGate1201ledger(t *testing.T) {
	t.Helper()
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
}

// 不变量（O-47224/assetbills-baseline-rebase-anchor-blind 判例钦定）：
// 「回补基线须认账本时代边界——创始龄≠唯一时代」。rebase_owner_decree
// 重锚后,锚前 venue 史腿已被 recon_adjust 锚差吸收——扫描器回补再逐腿簿
// =双计（net 虚胖 vs eq 恒差幻影 ledger_diff）。
// 现行 deposit.go:60/withdraw.go:66 基线=min(occurred_at) 创始龄裸值——
// asset_bills.go 同坑已修 GREATEST(创始龄,max(rebase锚)) 而此二件漏修
// （维度A 同语义三实现两形背离）。正确语义=锚前发生行 skip 不入账。
func TestAuditRebaseAnchorBackfillDoubleCount(t *testing.T) {
	auditRedGate1201ledger(t)
	ctx, pool := setup(t)
	seedBaseline(t, ctx, pool) // 创始龄 2026-10-24 04:07
	// 重锚锚行：2026-11-25 10:30（产线 rebase_owner_decree 10 行同形）。
	anchor := time.Date(2026, 11, 25, 10, 30, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,source_ref,source_table,occurred_at)
		VALUES('recon_adjust','okx','USDT',15000,998,'rebase_owner_decree',$1)`, anchor); err != nil {
		t.Fatal(err)
	}
	// 锚前发生（2026-11-20）锚后扫描到的入金——锚差已吸收,回补=双计。
	pre := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	preMs := pre.UnixMilli()
	depRows := []DepositRow{
		{DepID: "auditdep1", Ccy: "USDT", Amt: "1000", State: "2", Ts: itoa(preMs)},
	}
	dep := NewDepositScanner(pool, fakeDepSrc{rows: depRows})
	n, err := dep.Scan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("锚前(2026-11-20)发生的入金被回补入账 n=%d——锚行(2026-11-25 recon_adjust)已吸收该史,双计=net 虚胖 phantom ledger_diff（正确语义=pre-anchor skip,asset_bills GREATEST 基线同律）", n)
	}
	// 锚后发生（2026-11-26）入金=正当簿记域——须入账（防过杀）。
	post := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	dep2 := NewDepositScanner(pool, fakeDepSrc{rows: []DepositRow{
		{DepID: "auditdep2", Ccy: "USDT", Amt: "500", State: "2", Ts: itoa(post.UnixMilli())},
	}})
	n2, err := dep2.Scan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n2 != 1 {
		t.Fatalf("锚后发生的入金应入账 n=%d——锚只截史不截新流", n2)
	}
	// 出金镜像同律。
	wd := NewWithdrawalScanner(pool, fakeWdSrc{rows: []WithdrawalRow{
		{WdID: "auditwd1", Ccy: "USDT", Amt: "300", State: "2", Ts: itoa(preMs)},
	}})
	n3, err := wd.Scan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n3 != 0 {
		t.Fatalf("锚前发生的出金被回补入账 n=%d——出向双计同病（withdraw.go:66 同裸基线）", n3)
	}
}

// itoa int64→串（venue ts ms 方言）。
func itoa(v int64) string { return strconv.FormatInt(v, 10) }
