package perfnav

import (
	"math/big"
	"testing"
	"time"
)

// earnrecon_test.go —— CN-014 验收：lending-history 逐小时行
// 证据显式承载（forensics okx_residual_bridge_calc_20261210.json
// 逐行原值——结算周期语义非文档明文，测试按行证据钉死推断，
// 禁 raw 累计 earnings 直加）。

var reconEpoch = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

func lhRow(ts, amt, earnings, rate string) LendingHistoryRow {
	return LendingHistoryRow{
		TS:       mustTime(ts),
		Amt:      RatMust(amt),
		Earnings: RatMust(earnings),
		Rate:     RatMust(rate),
	}
}

func mustTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

// dogeRows forensics 逐行原值（降序 API 原序故意打乱——函数须
// 自排序）：首行=epoch 前最后一小时应计（不扣计一次），余六行
// =post-epoch 应计逐行扣除。
func dogeRows() []LendingHistoryRow {
	return []LendingHistoryRow{
		lhRow("2026-12-10T06:04:02+00:00", "295.4061829872670336", "0.00000859", "0.0003"),
		lhRow("2026-12-10T00:01:15+00:00", "295.4061141940583536", "0.00001146", "0.0004"),
		lhRow("2026-12-10T05:00:18+00:00", "295.4061715217311411", "0.00000859", "0.0003"),
		lhRow("2026-12-10T04:02:06+00:00", "295.4061600561956936", "0.00001146", "0.0004"),
		lhRow("2026-12-10T03:03:35+00:00", "295.4061485906606911", "0.00001146", "0.0004"),
		lhRow("2026-12-10T02:01:26+00:00", "295.4061371251261336", "0.00001146", "0.0004"),
		lhRow("2026-12-10T01:03:03+00:00", "295.4061256595920211", "0.00001146", "0.0004"),
	}
}

// TestEarnReconDOGERealRows CN-014 实证锚（CTO 驳回返工口径）
// ——DOGE inventory 295.40620018 − Σ全部post行 0.00007448
// →纯本金 295.40612570；accrued=首行 0.00001146 单列计一次；
// post-first=0.00006302；恒等式 principal+accrued+postFirst
// =inventory（与 forensics calc 逐字段对拍）。
func TestEarnReconDOGERealRows(t *testing.T) {
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), dogeRows(), reconEpoch,
		"forensics/okx_savings_lending_history_202610T0711Z.json")
	if err != nil {
		t.Fatalf("ReconstructEarnEpochPrincipal: %v", err)
	}
	if recon.EpochPrincipalQty.Cmp(RatMust("295.40612570")) != 0 {
		t.Fatalf("epoch principal=%s want 295.40612570（纯本金=inventory−Σ全部post行）",
			RatDecimal(recon.EpochPrincipalQty, 8))
	}
	if recon.PostEpochInterestQty.Cmp(RatMust("0.00007448")) != 0 {
		t.Fatalf("post-epoch 扣减总额=%s want 0.00007448（含首行）",
			RatDecimal(recon.PostEpochInterestQty, 8))
	}
	if recon.PostFirstInterestQty.Cmp(RatMust("0.00006302")) != 0 {
		t.Fatalf("post-first interest=%s want 0.00006302",
			RatDecimal(recon.PostFirstInterestQty, 8))
	}
	if recon.RowsSubtracted != 7 {
		t.Fatalf("rows_subtracted=%d want 7（全部 post-epoch 行）", recon.RowsSubtracted)
	}
	if recon.EpochAccruedQty == nil ||
		recon.EpochAccruedQty.Cmp(RatMust("0.00001146")) != 0 {
		t.Fatalf("epoch accrued=%v want 0.00001146（首行计一次不扣）",
			recon.EpochAccruedQty)
	}
	if !recon.FirstPostEpochTS.Equal(mustTime("2026-12-10T00:01:15+00:00")) {
		t.Fatalf("first post-epoch ts=%s", recon.FirstPostEpochTS)
	}
}

// TestEarnReconFILRealRows FIL 同型锚——纯本金 0.60643966，
// accrued 2.2E-7，post-first 0.00000129。
func TestEarnReconFILRealRows(t *testing.T) {
	rows := []LendingHistoryRow{
		lhRow("2026-12-10T06:01:56+00:00", "0.6064407362325607", "0.00000021", "0.0037"),
		lhRow("2026-12-10T00:01:41+00:00", "0.6064394004728969", "0.00000022", "0.0038"),
		lhRow("2026-12-10T05:01:39+00:00", "0.6064405185094183", "0.00000021", "0.0037"),
		lhRow("2026-12-10T04:02:15+00:00", "0.6064402949019491", "0.00000021", "0.0037"),
		lhRow("2026-12-10T03:02:05+00:00", "0.6064400712945624", "0.00000022", "0.0038"),
		lhRow("2026-12-10T02:00:58+00:00", "0.6064398476872581", "0.00000022", "0.0038"),
		lhRow("2026-12-10T01:01:33+00:00", "0.6064396240800363", "0.00000022", "0.0038"),
	}
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("0.60644117"), rows, reconEpoch, "forensics-fil")
	if err != nil {
		t.Fatalf("ReconstructEarnEpochPrincipal: %v", err)
	}
	if recon.EpochPrincipalQty.Cmp(RatMust("0.60643966")) != 0 {
		t.Fatalf("epoch principal=%s want 0.60643966（纯本金）",
			RatDecimal(recon.EpochPrincipalQty, 8))
	}
	if recon.PostEpochInterestQty.Cmp(RatMust("0.00000151")) != 0 {
		t.Fatalf("post-epoch 扣减总额=%s want 0.00000151（含首行）",
			RatDecimal(recon.PostEpochInterestQty, 8))
	}
	if recon.PostFirstInterestQty.Cmp(RatMust("0.00000129")) != 0 {
		t.Fatalf("post-first interest=%s want 0.00000129",
			RatDecimal(recon.PostFirstInterestQty, 8))
	}
	if recon.EpochAccruedQty == nil ||
		recon.EpochAccruedQty.Cmp(RatMust("0.00000022")) != 0 {
		t.Fatalf("epoch accrued=%v want 2.2E-7", recon.EpochAccruedQty)
	}
}

// TestEarnReconEpochBoundary epoch 前行不参与扣减（其 earnings
// 滚入发生在 epoch 前本属 epoch 数量）；仅一条 post-epoch 行
// 时=首行语义——earnings 全额剔出本金单列 accrued，post-first=0。
func TestEarnReconEpochBoundary(t *testing.T) {
	rows := []LendingHistoryRow{
		lhRow("2026-12-09T23:00:00+00:00", "100.5", "0.5", "0.02"),   // epoch 前行
		lhRow("2026-12-10T01:00:00+00:00", "100.51", "0.01", "0.02"), // 首个 post-epoch 行
	}
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("100.51"), rows, reconEpoch, "t")
	if err != nil {
		t.Fatalf("Reconstruct: %v", err)
	}
	if recon.EpochPrincipalQty.Cmp(RatMust("100.50")) != 0 {
		t.Fatalf("principal=%s want 100.50（纯本金=inventory−首行earnings）",
			RatDecimal(recon.EpochPrincipalQty, 8))
	}
	if recon.RowsSubtracted != 1 ||
		recon.PostEpochInterestQty.Cmp(RatMust("0.01")) != 0 {
		t.Fatal("单 post-epoch 行=首行本身应全额扣入本金剔除面")
	}
	if recon.PostFirstInterestQty.Sign() != 0 {
		t.Fatal("单 post-epoch 行 post-first 应=0")
	}
	if recon.EpochAccruedQty.Cmp(RatMust("0.01")) != 0 {
		t.Fatalf("accrued=%v want 0.01", recon.EpochAccruedQty)
	}
}

// TestEarnReconNoPostEpochRows 无 post-epoch 行——inventory 即
// epoch 数量近似，accrued 无证据=nil 不猜零。
func TestEarnReconNoPostEpochRows(t *testing.T) {
	rows := []LendingHistoryRow{
		lhRow("2026-12-09T23:00:00+00:00", "100.5", "0.5", "0.02"),
	}
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("100.5"), rows, reconEpoch, "t")
	if err != nil {
		t.Fatalf("Reconstruct: %v", err)
	}
	if recon.EpochPrincipalQty.Cmp(RatMust("100.5")) != 0 {
		t.Fatal("无 post-epoch 行 principal 应=inventory")
	}
	if recon.EpochAccruedQty != nil {
		t.Fatal("无 post-epoch 行 accrued 应 nil（无证据不猜零）")
	}
	if recon.RowsSubtracted != 0 {
		t.Fatal("rows_subtracted 应 0")
	}
}

// TestEarnReconGuards 负值/缺字段显式拒——行证据与读数矛盾
// 不得静默出数。
func TestEarnReconGuards(t *testing.T) {
	if _, err := ReconstructEarnEpochPrincipal(nil, nil, reconEpoch, "t"); err == nil {
		t.Fatal("inventory nil 应拒")
	}
	bad := []LendingHistoryRow{{TS: time.Time{}, Earnings: big.NewRat(1, 1)}}
	if _, err := ReconstructEarnEpochPrincipal(RatMust("1"), bad, reconEpoch, "t"); err == nil {
		t.Fatal("row ts zero 应拒")
	}
	noEarn := []LendingHistoryRow{{
		TS: mustTime("2026-12-10T01:00:00+00:00"), Amt: RatMust("1"),
	}}
	if _, err := ReconstructEarnEpochPrincipal(RatMust("1"), noEarn, reconEpoch, "t"); err == nil {
		t.Fatal("row earnings nil 应拒")
	}
	// 扣减超 inventory→负本金显式拒
	neg := []LendingHistoryRow{
		lhRow("2026-12-10T01:00:00+00:00", "1", "0", "0.02"),
		lhRow("2026-12-10T02:00:00+00:00", "1", "5", "0.02"),
	}
	if _, err := ReconstructEarnEpochPrincipal(RatMust("1"), neg, reconEpoch, "t"); err == nil {
		t.Fatal("epoch principal 负值应拒")
	}
}

// TestEarnReconNoDoubleCount CTO 驳回返工硬验收——双计回归：
// principal+accrued+postFirst=inventory 恒等式精确成立；
// principal 不含首行应计（本金腿 AssetQty=EpochPrincipalQty
// 与 SrcEarnAccrual 腿=EpochAccruedQty 相加恰=inventory−
// postFirstInterest，绝不=inventory 双计）。
func TestEarnReconNoDoubleCount(t *testing.T) {
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), dogeRows(), reconEpoch, "t")
	if err != nil {
		t.Fatalf("Reconstruct: %v", err)
	}
	// 恒等式：principal + accrued + postFirst = inventory
	sum := new(big.Rat).Add(recon.EpochPrincipalQty, recon.EpochAccruedQty)
	sum.Add(sum, recon.PostFirstInterestQty)
	if sum.Cmp(recon.InventoryQty) != 0 {
		t.Fatalf("恒等式破：principal+accrued+postFirst=%s want inventory=%s",
			RatDecimal(sum, 8), RatDecimal(recon.InventoryQty, 8))
	}
	// 本金+应计=epoch 资产面=inventory−postFirst（≠inventory——
	// post-first 应计属 epoch 后滚入不计入）
	epochAssets := new(big.Rat).Add(recon.EpochPrincipalQty, recon.EpochAccruedQty)
	want := new(big.Rat).Sub(recon.InventoryQty, recon.PostFirstInterestQty)
	if epochAssets.Cmp(want) != 0 {
		t.Fatalf("epoch 资产面=%s want inventory−postFirst=%s",
			RatDecimal(epochAssets, 8), RatDecimal(want, 8))
	}
	// 反向锚：若首行应计混入本金（旧错式），principal+accrued
	// 会超 inventory−postFirst=双计——新式必须不等
	oldWrong := new(big.Rat).Add(
		new(big.Rat).Sub(recon.InventoryQty, recon.PostFirstInterestQty),
		recon.EpochAccruedQty)
	if epochAssets.Cmp(oldWrong) == 0 {
		t.Fatal("epoch 资产面=旧错式值——首行应计疑似双计")
	}
}

// TestEarnReconAssemblyNoDoubleCount 装配面双计回归——本金腿
// （AssetQty=EpochPrincipalQty）+应计腿（SrcEarnAccrual，
// AssetQty=EpochAccruedQty）同 asset 两 source_type 腿：计费
// 合计恰=inventory−postFirstInterest=epoch 资产面，绝不
// =inventory（首行应计若混本金必双计超界）。
func TestEarnReconAssemblyNoDoubleCount(t *testing.T) {
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), dogeRows(), reconEpoch, "t")
	if err != nil {
		t.Fatalf("Reconstruct: %v", err)
	}
	principal := leg("okx", "earn", "DOGE",
		RatDecimal(recon.EpochPrincipalQty, 18), "0", "0.04936", ScopeActive)
	principal.LegKey = "earn_principal:doge"
	principal.EarnRecon = recon
	accrued := leg("okx", "earn", "DOGE",
		RatDecimal(recon.EpochAccruedQty, 18), "0", "0.04936", ScopeActive)
	accrued.SourceType = SrcEarnAccrual
	accrued.LegKey = "earn_accrual:doge"

	a, err := Assemble(req("295.40613716", []InputLeg{principal, accrued}))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	// epoch 资产面数量=inventory−postFirst=295.40613716（两腿合计）；
	// net 为 USD 口径=数量×0.04936 epoch close
	wantNet := RatMul(RatMust("295.40613716"), RatMust("0.04936"))
	if a.TotalNetAssetsUSD == nil || a.TotalNetAssetsUSD.Cmp(wantNet) != 0 {
		t.Fatalf("net=%s want %s（本金+应计=epoch资产面×价）",
			RatDecimal(a.TotalNetAssetsUSD, 8), RatDecimal(wantNet, 8))
	}
	// 反向锚：数量面≠inventory——inventory 含 post-first 应计属
	// epoch 后；USD 面同理不得=inventory×价
	invNet := RatMul(recon.InventoryQty, RatMust("0.04936"))
	if a.TotalNetAssetsUSD.Cmp(invNet) == 0 {
		t.Fatal("net=inventory×价——post-first 应计疑似误计入 epoch")
	}
}
