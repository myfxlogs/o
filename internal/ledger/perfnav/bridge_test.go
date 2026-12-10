package perfnav

import (
	"testing"
	"time"
)

// bridge_test.go —— COS 补证④ residual asset bridge 验收夹具：
// epoch 重算全腿出桥——数量/价格/epoch 前已存在/纳入 shadow base/
// 未纳入原因五要素逐腿显式，residual/custody 禁静默消失。

var epochTS = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

// shadowBaseV1 O-99995 初始口径 shadow 向量（USDT/USD/BTC/SATS）。
var shadowBaseV1 = map[string]bool{
	"USDT": true, "USD": true, "BTC": true, "SATS": true,
}

func boolp(b bool) *bool { return &b }

func findBridge(t *testing.T, rows []BridgeEntry, venue, asset string) BridgeEntry {
	t.Helper()
	for _, r := range rows {
		if r.Venue == venue && r.Asset == asset {
			return r
		}
	}
	t.Fatalf("bridge 缺 %s/%s 腿——全量枚举失败", venue, asset)
	return BridgeEntry{}
}

// TestResidualBridgeEpochReplay epoch 重算桥接：residual/custody 腿
// 显式列示——DOGE（声明 epoch 前存在+low conf→unresolved）、NFT
// （SourceTS epoch 前观测→派生 yes）、FIL（读时点 epoch 后+未声明
// →unknown 不反推）、Earn 应计腿、excluded 腿原因链。
func TestResidualBridgeEpochReplay(t *testing.T) {
	preEpoch := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	postEpoch := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

	doge := leg("okx", "savings", "DOGE", "295.40619158", "0", "0.04857", ScopeActive)
	doge.SourceTS = preEpoch
	doge.PreEpochExists = boolp(true) // collector 流量史判定——权威声明
	doge.Confidence = ConfLow

	nft := leg("okx", "funding", "NFT", "51788586.877993", "0", "0.00000016744", ScopeActive)
	nft.SourceTS = preEpoch // epoch 前观测实证→派生 yes（无显式声明）
	nft.Confidence = ConfLow

	fil := leg("okx", "savings", "FIL", "0.60644095", "0", "0.42", ScopeActive)
	fil.SourceTS = postEpoch // 读时点晚于 epoch——不得反推不存在
	fil.Confidence = ConfMedium

	accrual := leg("okx", "savings", "DOGE", "1.5", "0", "0.04857", ScopeActive)
	accrual.SourceType = SrcEarnAccrual
	accrual.SourceTS = preEpoch
	accrual.PreEpochExists = boolp(false) // 应计自 epoch 后开始累计
	accrual.Confidence = ConfMedium

	binanceLeg := leg("binance", "main", "BTC", "-0.0687154467", "0.07", "90000", ScopeExcluded)

	legs := []InputLeg{
		leg("okx", "main", "USDT", "10000", "0", "1", ScopeActive),
		leg("xm", "110660304", "USD", "1038.58", "0", "1", ScopeActive),
		doge, nft, fil, accrual, binanceLeg,
	}
	a, err := Assemble(req("11038.58", legs))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeOfficial {
		t.Fatalf("state=%s want official", a.State)
	}

	rows := ResidualBridge(a, epochTS, shadowBaseV1)
	if len(rows) != len(legs) {
		t.Fatalf("bridge 行数=%d want %d（全量枚举）", len(rows), len(legs))
	}

	// 基内腿：USDT——in base/count/reason 空
	usdt := findBridge(t, rows, "okx", "USDT")
	if !usdt.InShadowBase || !usdt.CountedInNav || usdt.Reason != "" {
		t.Fatalf("USDT 桥行异常: %+v", usdt)
	}
	if usdt.PreEpochExists != nil {
		t.Fatal("USDT 未声明且无 epoch 前观测——PreEpochExists 应 nil")
	}

	// DOGE residual：声明 epoch 前存在+计入+unresolved+原因
	d := findBridge(t, rows, "okx", "DOGE")
	// 注：DOGE 两腿（principal+accrual）——findBridge 命中首个（principal 序在前）
	if d.SourceType != SrcVenueAPI {
		t.Fatalf("DOGE 首命中 source_type=%s want venue_api", d.SourceType)
	}
	if d.PreEpochExists == nil || !*d.PreEpochExists {
		t.Fatal("DOGE 显式声明 epoch 前存在未透传")
	}
	if d.InShadowBase {
		t.Fatal("DOGE residual 不该在 shadow base v1")
	}
	if !d.CountedInNav || !d.InUnresolved {
		t.Fatalf("DOGE counted=%v unresolved=%v want true/true", d.CountedInNav, d.InUnresolved)
	}
	if d.Reason != "residual_not_in_shadow_base_v1" {
		t.Fatalf("DOGE reason=%q", d.Reason)
	}
	// ValueUSD=295.40619158×0.04857（精确有理对拍）
	expDOGE := RatMul(RatMust("295.40619158"), RatMust("0.04857"))
	if d.ValueUSD.Cmp(expDOGE) != 0 {
		t.Fatalf("DOGE value=%s want %s", RatDecimal(d.ValueUSD, 8), RatDecimal(expDOGE, 8))
	}

	// NFT：SourceTS epoch 前观测→派生 PreEpochExists=true
	n := findBridge(t, rows, "okx", "NFT")
	if n.PreEpochExists == nil || !*n.PreEpochExists {
		t.Fatal("NFT epoch 前观测未派生 PreEpochExists=true")
	}
	if n.Reason != "residual_not_in_shadow_base_v1" {
		t.Fatalf("NFT reason=%q", n.Reason)
	}

	// FIL：读时点 epoch 后+未声明→unknown（nil）不反推
	f := findBridge(t, rows, "okx", "FIL")
	if f.PreEpochExists != nil {
		t.Fatal("FIL 读时点 post-epoch 不得反推 PreEpochExists")
	}
	if f.InUnresolved {
		t.Fatal("FIL ConfMedium+spot_mark 不该进 unresolved")
	}
	if f.Reason != "residual_not_in_shadow_base_v1" {
		t.Fatalf("FIL reason=%q", f.Reason)
	}

	// Earn 应计腿：earn_accrual 专属原因（应计非本金）
	var accrualRow *BridgeEntry
	for i, r := range rows {
		if r.SourceType == SrcEarnAccrual {
			accrualRow = &rows[i]
		}
	}
	if accrualRow == nil {
		t.Fatal("earn_accrual 腿未出桥")
	}
	if accrualRow.Reason != "earn_accrual_not_in_shadow_base" {
		t.Fatalf("accrual reason=%q", accrualRow.Reason)
	}
	if accrualRow.PreEpochExists == nil || *accrualRow.PreEpochExists {
		t.Fatal("accrual 声明 epoch 后开始累计应透传 false")
	}

	// excluded 腿：scope 原因优先——列示不计入
	b := findBridge(t, rows, "binance", "BTC")
	if b.CountedInNav {
		t.Fatal("excluded 腿 CountedInNav=true")
	}
	if b.Reason != "scope_excluded_not_counted" {
		t.Fatalf("binance reason=%q", b.Reason)
	}
}
