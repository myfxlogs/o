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

// TestEarnReconDOGERealRows CN-014 实证锚——DOGE inventory
// 295.40620018 扣 post-epoch 应计 0.00006302 → epoch 本金
// 295.40613716；epoch 应计=首行 0.00001146 计一次（与 forensics
// calc 逐字段对拍）。
func TestEarnReconDOGERealRows(t *testing.T) {
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), dogeRows(), reconEpoch,
		"forensics/okx_savings_lending_history_202610T0711Z.json")
	if err != nil {
		t.Fatalf("ReconstructEarnEpochPrincipal: %v", err)
	}
	if recon.EpochPrincipalQty.Cmp(RatMust("295.40613716")) != 0 {
		t.Fatalf("epoch principal=%s want 295.40613716",
			RatDecimal(recon.EpochPrincipalQty, 8))
	}
	if recon.PostEpochInterestQty.Cmp(RatMust("0.00006302")) != 0 {
		t.Fatalf("post-epoch 扣减=%s want 0.00006302",
			RatDecimal(recon.PostEpochInterestQty, 8))
	}
	if recon.RowsSubtracted != 6 {
		t.Fatalf("rows_subtracted=%d want 6", recon.RowsSubtracted)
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

// TestEarnReconFILRealRows FIL 同型锚——扣 0.00000129→本金
// 0.60643988，epoch 应计 2.2E-7。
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
	if recon.EpochPrincipalQty.Cmp(RatMust("0.60643988")) != 0 {
		t.Fatalf("epoch principal=%s want 0.60643988",
			RatDecimal(recon.EpochPrincipalQty, 8))
	}
	if recon.PostEpochInterestQty.Cmp(RatMust("0.00000129")) != 0 {
		t.Fatalf("post-epoch 扣减=%s want 0.00000129",
			RatDecimal(recon.PostEpochInterestQty, 8))
	}
	if recon.EpochAccruedQty == nil ||
		recon.EpochAccruedQty.Cmp(RatMust("0.00000022")) != 0 {
		t.Fatalf("epoch accrued=%v want 2.2E-7", recon.EpochAccruedQty)
	}
}

// TestEarnReconEpochBoundary epoch 前行不参与扣减（其 earnings
// 滚入发生在 epoch 前本属 epoch 数量）；仅一条 post-epoch 行
// 时=首行语义——accrued 计一次、零扣减、本金=inventory。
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
	if recon.EpochPrincipalQty.Cmp(RatMust("100.51")) != 0 {
		t.Fatalf("principal=%s want 100.51（首行不扣）",
			RatDecimal(recon.EpochPrincipalQty, 8))
	}
	if recon.RowsSubtracted != 0 ||
		recon.PostEpochInterestQty.Sign() != 0 {
		t.Fatal("单 post-epoch 行不应有扣减")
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
