package perfnav

import (
	"math/big"
	"strings"
	"testing"
	"time"
)

// strike_test.go —— O-99995 验收夹具（纯计算面，零 IO）：
//   验收②excluded 负归属腿不进 net_assets 但 detail 可见；
//   验收③缺 active 必需腿→rejected_incomplete；
//   验收⑤05:10 shadow 复算 npu≈0.99731197；
//   验收⑥DCD aggregate/component 不重复计+notional_shadow；
//   验收④epoch 单位复算 npu=1.0。

var testTS = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

func leg(venue, acct, asset string, aq, lq, px string, scope ScopeState) InputLeg {
	return InputLeg{
		Venue: venue, AccountID: acct, Asset: asset,
		AssetQty: RatMust(aq), LiabilityQty: RatMust(lq),
		PriceUSD:        RatMust(px),
		SourceType:      SrcVenueAPI,
		ScopeState:      scope,
		ValuationModel:  ValSpotMark,
		Confidence:      ConfHigh,
		NetRole:         NetStandalone,
		ScopeDeployable: true, // 夹具默认 scope 可部署——scope=false 案显式覆写
	}
}

func req(units string, legs []InputLeg) StrikeRequest {
	return StrikeRequest{
		NavDate: testTS, StrikeTS: testTS, ScopeVersion: "test-v1",
		EnumerationBasis: EnumVenueDirect, // official 闸④——夹具默认合法基
		BaselineID:       "baseline:test-official",
		BaselineStatus:   BaselineOfficial, // official 闸⑥——夹具默认 official 基准
		Legs:             legs, UnitsOutstanding: RatMust(units),
	}
}

// TestAssembleScopeFilter 验收②：excluded venue 负债/负归属腿不进
// total_net_assets，但腿明细留痕可见（scope_state=excluded 行在）。
func TestAssembleScopeFilter(t *testing.T) {
	legs := []InputLeg{
		leg("okx", "main", "USDT", "10000", "0", "1", ScopeActive),
		leg("xm", "110660304", "USD", "500", "0", "1", ScopeActive),
		// Binance excluded——partner payable 负归属腿实证样本：
		// liability_qty>0 应付大于资产→若计入会污染 NAV
		leg("binance", "main", "BTC", "-0.0687154467", "0.07", "90000", ScopeExcluded),
		// Exness retired 残腿列示不计
		leg("exness", "3001157", "USD", "12.5", "0", "1", ScopeRetired),
	}
	a, err := Assemble(req("10500", legs))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeOfficial {
		t.Fatalf("state=%s want official", a.State)
	}
	// active 计入：10000+500=10500；excluded BTC 负腿与 retired USD 不计
	if a.TotalNetAssetsUSD.Cmp(RatMust("10500")) != 0 {
		t.Fatalf("net=%s want 10500（excluded/retired 污染）", RatDecimal(a.TotalNetAssetsUSD, 8))
	}
	if a.TotalLiabUSD.Sign() != 0 {
		t.Fatalf("liab=%s want 0——负债腿不得混入资产面", RatDecimal(a.TotalLiabUSD, 8))
	}
	// detail 可见性：四条腿全留痕，excluded/retired InScope=false
	if len(a.Counted) != 4 {
		t.Fatalf("counted rows=%d want 4（excluded 须列示）", len(a.Counted))
	}
	var exOk bool
	for _, cl := range a.Counted {
		if cl.Leg.Venue == "binance" && !cl.Counted {
			t.Fatal("excluded 腿 counted=false——列示腿不该被 dedup 判")
		}
		if cl.Leg.Venue == "binance" && cl.InScope {
			t.Fatal("excluded 腿 InScope=true——scope filter 失效")
		}
		if cl.Leg.Venue == "binance" {
			exOk = true
		}
	}
	if !exOk {
		t.Fatal("excluded 腿未留痕")
	}
}

// TestAssembleNegativeLiabilityActive active 负债腿正确分向——
// liability_qty 独立减项（partner payable 在 active scope 时）。
func TestAssembleNegativeLiabilityActive(t *testing.T) {
	legs := []InputLeg{
		leg("okx", "main", "USDT", "1000", "0", "1", ScopeActive),
		leg("venue", "v", "BONUS", "0", "200", "1", ScopeActive), // 应付负债
	}
	a, err := Assemble(req("800", legs))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.TotalLiabUSD.Cmp(RatMust("200")) != 0 {
		t.Fatalf("liab=%s want 200", RatDecimal(a.TotalLiabUSD, 8))
	}
	if a.TotalNetAssetsUSD.Cmp(RatMust("800")) != 0 {
		t.Fatalf("net=%s want 800（1000−200）", RatDecimal(a.TotalNetAssetsUSD, 8))
	}
}

// TestAssembleRejectedIncomplete 验收③：缺 active 必需腿/缺价/
// 份额非正→rejected_incomplete，value 列不落。
func TestAssembleRejectedIncomplete(t *testing.T) {
	// 案a：collector 声明 active 腿读败
	a, err := Assemble(StrikeRequest{
		NavDate: testTS, StrikeTS: testTS, UnitsOutstanding: RatMust("100"),
		EnumerationBasis: EnumVenueDirect,
		BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
		Legs: []InputLeg{leg("okx", "m", "USDT", "50", "0", "1", ScopeActive)},
		Missing: []MissingLeg{
			{Venue: "xm", AccountID: "110660304", Asset: "USD", ScopeState: ScopeActive, Reason: "read_fail"},
			{Venue: "binance", Asset: "BTC", ScopeState: ScopeExcluded, Reason: "read_fail"}, // excluded 缺席不挡
		},
	})
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeRejectedIncomplete {
		t.Fatalf("state=%s want rejected_incomplete", a.State)
	}
	if a.TotalNetAssetsUSD != nil || a.NavPerUnit != nil {
		t.Fatal("rejected 却落 value——半腿静默成账")
	}
	if len(a.MissingLegs) != 1 || a.MissingLegs[0].Venue != "xm" {
		t.Fatalf("missing=%+v want 仅 xm active 腿", a.MissingLegs)
	}

	// 案b：active 腿 qty≠0 缺价
	noPx := leg("okx", "m", "ETH", "1", "0", "1", ScopeActive)
	noPx.PriceUSD = nil
	a2, err := Assemble(req("100", []InputLeg{noPx}))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a2.State != StrikeRejectedIncomplete {
		t.Fatalf("缺价腿 state=%s want rejected", a2.State)
	}

	// 案c：份额非正
	a3, err := Assemble(req("0", []InputLeg{leg("okx", "m", "USDT", "50", "0", "1", ScopeActive)}))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a3.State != StrikeRejectedIncomplete {
		t.Fatalf("units=0 state=%s want rejected", a3.State)
	}
}

// TestAssembleShadow0510 验收⑤：05:10 shadow 案例复算——
// total≈12321.0802 / units=12354.2889 → nav_per_unit≈0.99731197，
// Intraday=true→shadow 不写 official。
func TestAssembleShadow0510(t *testing.T) {
	legs := []InputLeg{
		leg("okx", "main", "USDT", "11282.5002", "0", "1", ScopeActive),
		leg("xm", "110660304", "USD", "1038.58", "0", "1", ScopeActive),
	}
	a, err := Assemble(StrikeRequest{
		NavDate: testTS, StrikeTS: testTS, ScopeVersion: "shadow-v1",
		Legs: legs, UnitsOutstanding: RatMust("12354.2889"), Intraday: true,
	})
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeShadow {
		t.Fatalf("state=%s want shadow（intraday 不得 official）", a.State)
	}
	if a.TotalNetAssetsUSD.Cmp(RatMust("12321.0802")) != 0 {
		t.Fatalf("net=%s want 12321.0802", RatDecimal(a.TotalNetAssetsUSD, 8))
	}
	// npu = 12321.0802/12354.2889 ≈ 0.99731197（8 位定点锚）
	if got := RatDecimal(a.NavPerUnit, 8); got != "0.99731197" {
		t.Fatalf("nav_per_unit=%s want 0.99731197", got)
	}
}

// TestAssembleNetGroupDedup 验收⑥：DCD aggregate 1350 与 component
// 450×3 同 net_group——aggregate 在则 component 不计费不重复计；
// BTC DCD 腿 valuation_model=notional_shadow→unresolved 可见。
func TestAssembleNetGroupDedup(t *testing.T) {
	mk := func(role NetRole, vm ValuationModel, asset, qty, key string) InputLeg {
		l := leg("dcd", "acct", asset, qty, "0", "1", ScopeActive)
		l.NetGroup = "dcd-btc-001"
		l.NetRole = role
		l.LegKey = key // CTO 裁定——component/aggregate 必填稳定身份
		l.ValuationModel = vm
		return l
	}
	legs := []InputLeg{
		leg("okx", "main", "USDT", "10000", "0", "1", ScopeActive),
		mk(NetAggregate, ValNotionalShadow, "BTC-DCD", "1350", "product_id:dcd-agg"),
		mk(NetComponent, ValSpotMark, "BTC-DCD-a", "450", "position_ref:a"),
		mk(NetComponent, ValSpotMark, "BTC-DCD-b", "450", "position_ref:b"),
		mk(NetComponent, ValSpotMark, "BTC-DCD-c", "450", "position_ref:c"),
	}
	a, err := Assemble(req("11350", legs))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	// 计费=10000+1350=11350——component 三腿 1350 不重复加
	if a.TotalNetAssetsUSD.Cmp(RatMust("11350")) != 0 {
		t.Fatalf("net=%s want 11350（aggregate+component 重复计）",
			RatDecimal(a.TotalNetAssetsUSD, 8))
	}
	var aggC, compNC int
	for _, cl := range a.Counted {
		if cl.Leg.NetGroup != "dcd-btc-001" {
			continue
		}
		if cl.Leg.NetRole == NetAggregate && cl.Counted {
			aggC++
		}
		if cl.Leg.NetRole == NetComponent && !cl.Counted {
			compNC++
		}
	}
	if aggC != 1 || compNC != 3 {
		t.Fatalf("dedup 判错 agg=%d comp落选=%d", aggC, compNC)
	}
	// notional_shadow→unresolved 估值可见（占位显式缺）
	if a.UnresolvedValUSD == nil || a.UnresolvedValUSD.Cmp(RatMust("1350")) != 0 {
		t.Fatalf("unresolved=%v want 1350（notional_shadow 显式缺）",
			RatDecimal(a.UnresolvedValUSD, 8))
	}
	if len(a.UnresolvedItems) == 0 {
		t.Fatal("unresolved_items 空——DCD 不确定性须显式列示")
	}
}

// TestNetGroupGate O-100003 B4——aggregate/component 一致性闸
// 四案全 MissingLeg→rejected_incomplete：
//
//	①组内 scope_state 混态=结构歧义；
//	②多 aggregate=归属歧义；
//	③aggregate 非 active+component 在=静默整组计 0 禁；
//	④aggregate qty≠Σcomponent（1e-8 容差外）=声明与腿集矛盾。
//
// 一致组放行锚=TestAssembleNetGroupDedup/TestWriteStrikeDCDLegKey。
func TestNetGroupGate(t *testing.T) {
	mk := func(role NetRole, scope ScopeState, asset, qty, key string) InputLeg {
		l := leg("dcd", "acct", asset, qty, "0", "1", scope)
		l.NetGroup = "g1"
		l.NetRole = role
		l.LegKey = key
		return l
	}
	base := func() StrikeRequest {
		return StrikeRequest{
			NavDate: testTS, StrikeTS: testTS, ScopeVersion: "v1",
			Legs: nil, UnitsOutstanding: RatMust("100"), Intraday: true,
		}
	}
	reasons := func(legs []InputLeg) []string {
		r := base()
		r.Legs = legs
		a, err := Assemble(r)
		if err != nil {
			t.Fatalf("Assemble: %v", err)
		}
		if a.State != StrikeRejectedIncomplete {
			t.Fatalf("state=%s want rejected_incomplete", a.State)
		}
		var out []string
		for _, m := range a.MissingLegs {
			out = append(out, m.Reason)
		}
		return out
	}
	has := func(rs []string, prefix string) bool {
		for _, r := range rs {
			if len(r) >= len(prefix) && r[:len(prefix)] == prefix {
				return true
			}
		}
		return false
	}

	// ① scope 混态（agg active+comp retired）
	rs := reasons([]InputLeg{
		mk(NetAggregate, ScopeActive, "BTC-DCD", "1350", "agg"),
		mk(NetComponent, ScopeRetired, "BTC-DCD-a", "450", "c1"),
		mk(NetComponent, ScopeRetired, "BTC-DCD-b", "450", "c2"),
		mk(NetComponent, ScopeRetired, "BTC-DCD-c", "450", "c3"),
	})
	if !has(rs, "net_group_scope_mixed:g1") {
		t.Fatalf("混态缺口=%v want net_group_scope_mixed", rs)
	}

	// ② 多 aggregate
	rs = reasons([]InputLeg{
		mk(NetAggregate, ScopeActive, "BTC-DCD", "1350", "agg1"),
		mk(NetAggregate, ScopeActive, "BTC-DCD", "1350", "agg2"),
	})
	if !has(rs, "net_group_multi_aggregate:g1") {
		t.Fatalf("多 aggregate 缺口=%v", rs)
	}

	// ③ aggregate 非 active+component 在（同 retired 态过①——
	// 静默整组计 0 禁）
	rs = reasons([]InputLeg{
		mk(NetAggregate, ScopeRetired, "BTC-DCD", "1350", "agg"),
		mk(NetComponent, ScopeRetired, "BTC-DCD-a", "450", "c1"),
		mk(NetComponent, ScopeRetired, "BTC-DCD-b", "450", "c2"),
		mk(NetComponent, ScopeRetired, "BTC-DCD-c", "450", "c3"),
	})
	if !has(rs, "net_group_aggregate_inactive:g1") {
		t.Fatalf("inactive aggregate 缺口=%v", rs)
	}

	// ④ qty 恒等式违例（1350 vs 1349——容差 1e-8 外）
	rs = reasons([]InputLeg{
		mk(NetAggregate, ScopeActive, "BTC-DCD", "1350", "agg"),
		mk(NetComponent, ScopeActive, "BTC-DCD-a", "450", "c1"),
		mk(NetComponent, ScopeActive, "BTC-DCD-b", "450", "c2"),
		mk(NetComponent, ScopeActive, "BTC-DCD-c", "449", "c3"),
	})
	if !has(rs, "net_group_aggregate_mismatch:g1:asset_qty") {
		t.Fatalf("qty 不符缺口=%v", rs)
	}

	// ⑤ 对照：一致组（agg 1350=Σcomp 450×3）不产 net_group 缺口
	r := base()
	r.Legs = []InputLeg{
		mk(NetAggregate, ScopeActive, "BTC-DCD", "1350", "agg"),
		mk(NetComponent, ScopeActive, "BTC-DCD-a", "450", "c1"),
		mk(NetComponent, ScopeActive, "BTC-DCD-b", "450", "c2"),
		mk(NetComponent, ScopeActive, "BTC-DCD-c", "450", "c3"),
	}
	a, err := Assemble(r)
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	for _, m := range a.MissingLegs {
		if strings.HasPrefix(m.Reason, "net_group_") {
			t.Fatalf("一致组误产缺口=%+v", m)
		}
	}
}

// TestAssembleEarnAccrualSplit COS 补证③：Earn amt/earnings/pendingAmt
// 分列——本金腿+earn_accrual 腿各自计价；pendingAmt 永不单列腿
// （已含于 amt——双计禁令）。earnings 应计显式建模不静默忽略。
func TestAssembleEarnAccrualSplit(t *testing.T) {
	principal := leg("okx", "earn", "DOGE", "295.40619158", "0", "0.04857", ScopeActive)
	principal.SourceType = SrcVenueAPI
	accrual := leg("okx", "earn", "DOGE", "1.5", "0", "0.04857", ScopeActive)
	accrual.SourceType = SrcEarnAccrual                                  // earnings 应计——与本金分列
	accrual.EarnRecon = &EarnEpochRecon{EpochAccruedQty: RatMust("1.5")} // A1 绑定
	accrual.Confidence = ConfMedium                                      // 应计口径=估计面
	legs := []InputLeg{
		leg("okx", "main", "USDT", "10000", "0", "1", ScopeActive),
		principal, accrual,
	}
	// FIX2 成对绑定：本测试目的=amt/earnings/pendingAmt 分列
	// 计价语义（合成 qty 无真 recon 对）——official 面须恰好
	// principal+accrual 成对绑 proven recon，合成夹具走 intraday
	// shadow 探索面豁免（探索面本就不判 official）。
	r := req("10000", legs)
	r.Intraday = true
	a, err := Assemble(r)
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	// 计价=10000 + 295.40619158×0.04857 + 1.5×0.04857
	//     =10000 + 14.3461... + 0.072855 ≈ 10014.4189...
	expDoges := RatAdd(RatMust("295.40619158"), RatMust("1.5"))
	expNet := RatAdd(RatMust("10000"), RatMul(expDoges, RatMust("0.04857")))
	if a.TotalNetAssetsUSD.Cmp(expNet) != 0 {
		t.Fatalf("net=%s want %s（earnings 未分列或 pendingAmt 双计）",
			RatDecimal(a.TotalNetAssetsUSD, 8), RatDecimal(expNet, 8))
	}
	// earnings 腿 source_type 可溯——audit 面分列在案
	var sawAccrual bool
	for _, cl := range a.Counted {
		if cl.Leg.SourceType == SrcEarnAccrual {
			sawAccrual = true
		}
	}
	if !sawAccrual {
		t.Fatal("earn_accrual 腿未留痕——应计口径缺失")
	}
}

// TestAssembleResidualAsset 三选一强制（COS 补证②）：
//
//	priced low-conf residual→计资产向量+unresolved 显式量化；
//	无价 active 腿→rejected_incomplete（禁静默消失）；
//	空 confidence→unresolved 不静默零。
func TestAssembleResidualAsset(t *testing.T) {
	// 案a：residual DOGE 按公开价计入+low confidence→unresolved
	doge := leg("okx", "funding", "DOGE", "295.40619158", "0", "0.04857", ScopeActive)
	doge.Confidence = ConfLow
	nft := leg("okx", "funding", "NFT", "51788586.877993", "0", "0.00000016744", ScopeActive)
	nft.Confidence = ConfLow // NFT≈8.67USD 公开价粗估
	a, err := Assemble(req("100", []InputLeg{
		leg("okx", "main", "USDT", "70", "0", "1", ScopeActive),
		doge, nft,
	}))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeOfficial {
		t.Fatalf("state=%s want official（residual 有价可估）", a.State)
	}
	// unresolved=两条 low-conf 腿估值和——不得静默零
	if a.UnresolvedValUSD == nil || a.UnresolvedValUSD.Sign() <= 0 {
		t.Fatal("unresolved_valuation 静默零——residual 缺口被抹")
	}
	// 案b：无价 active 腿→rejected（不静默消失也不臆造价）
	unpriced := leg("okx", "funding", "MYSTERY", "5", "0", "1", ScopeActive)
	unpriced.PriceUSD = nil
	a2, err := Assemble(req("100", []InputLeg{unpriced}))
	if err != nil {
		t.Fatalf("Assemble2: %v", err)
	}
	if a2.State != StrikeRejectedIncomplete {
		t.Fatalf("无价腿 state=%s want rejected_incomplete", a2.State)
	}
	// 案c：空 confidence 腿→unresolved（未声明确定性不得静默当高）
	noConf := leg("okx", "funding", "FIL", "0.60644095", "0", "0.42", ScopeActive)
	noConf.Confidence = ""
	a3, err := Assemble(req("100", []InputLeg{
		leg("okx", "main", "USDT", "99", "0", "1", ScopeActive), noConf,
	}))
	if err != nil {
		t.Fatalf("Assemble3: %v", err)
	}
	wantUnres := RatMul(noConf.AssetQty, noConf.PriceUSD)
	if a3.UnresolvedValUSD == nil || a3.UnresolvedValUSD.Cmp(wantUnres) != 0 {
		t.Fatalf("unresolved=%s want %s（空置信腿未显式缺）",
			RatDecimal(a3.UnresolvedValUSD, 8), RatDecimal(wantUnres, 8))
	}
}

// TestAssembleEnumerationGate COS 补证②硬口径：official strike 枚举
// 依据非 venue_direct→rejected_incomplete（ledger 盲区链双向失真
// 实证——NFT 漏消费/BTT·SHIB 幻影残差/DOGE 族对销归零）；intraday
// shadow 探索面豁免（shadow 本就不得转正）。
func TestAssembleEnumerationGate(t *testing.T) {
	legs := []InputLeg{leg("okx", "m", "USDT", "100", "0", "1", ScopeActive)}
	// 案a：official+ledger_chain→rejected
	a, err := Assemble(StrikeRequest{
		NavDate: testTS, StrikeTS: testTS, UnitsOutstanding: RatMust("100"),
		EnumerationBasis: EnumLedgerChain, Legs: legs,
		BaselineID: "baseline:test-official", BaselineStatus: BaselineOfficial,
	})
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeRejectedIncomplete {
		t.Fatalf("ledger_chain official state=%s want rejected", a.State)
	}
	found := false
	for _, m := range a.MissingLegs {
		if m.Reason == "enumeration_basis_not_venue_direct:ledger_chain" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing_legs 缺枚举闸审计: %+v", a.MissingLegs)
	}
	// 案b：official+未声明（空）→同拒
	a2, _ := Assemble(StrikeRequest{
		NavDate: testTS, StrikeTS: testTS, UnitsOutstanding: RatMust("100"),
		Legs: legs, BaselineID: "baseline:test-official", BaselineStatus: BaselineOfficial,
	})
	if a2.State != StrikeRejectedIncomplete {
		t.Fatalf("未声明 official state=%s want rejected", a2.State)
	}
	// 案c：intraday+ledger_chain→shadow 放行（探索面豁免）
	a3, _ := Assemble(StrikeRequest{
		NavDate: testTS, StrikeTS: testTS, UnitsOutstanding: RatMust("100"),
		EnumerationBasis: EnumLedgerChain, Legs: legs, Intraday: true,
	})
	if a3.State != StrikeShadow {
		t.Fatalf("intraday ledger_chain state=%s want shadow", a3.State)
	}
	// 案d：official+venue_direct→official（对照）
	a4, _ := Assemble(req("100", legs))
	if a4.State != StrikeOfficial {
		t.Fatalf("venue_direct state=%s want official", a4.State)
	}
}

// TestAssembleCapitalLayers COS#102063 当期资本分层current语义：owner_total_assets=全量
// 计费腿净资产（residual 计入）；managed_deployable=剔除
// residual_nondeployable/illiquid_or_dust 腿净贡献——一数不兼任。
func TestAssembleCapitalLayers(t *testing.T) {
	residual := leg("okx", "savings", "DOGE", "295.4", "0", "0.05", ScopeActive)
	residual.CapitalClass = CapResidualNondeploy
	residual.Confidence = ConfLow
	dust := leg("okx", "funding", "NFT", "1000", "0", "0.001", ScopeActive)
	dust.CapitalClass = CapIlliquidDust
	dust.Confidence = ConfLow
	legs := []InputLeg{
		leg("okx", "main", "USDT", "10000", "0", "1", ScopeActive),
		leg("xm", "110660304", "USD", "1000", "0", "1", ScopeActive),
		residual, dust,
	}
	a, err := Assemble(req("11000", legs))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	// net=11000 + 295.4×0.05 + 1000×0.001 = 11000+14.77+1 = 11015.77
	expNet := RatAdd(RatMust("11000"),
		RatAdd(RatMul(RatMust("295.4"), RatMust("0.05")), RatMust("1")))
	if a.TotalNetAssetsUSD.Cmp(expNet) != 0 {
		t.Fatalf("net=%s want %s", RatDecimal(a.TotalNetAssetsUSD, 8), RatDecimal(expNet, 8))
	}
	// owner_total=net（residual 计入——业主资本真值）
	if a.OwnerTotalAssetsUSD == nil || a.OwnerTotalAssetsUSD.Cmp(expNet) != 0 {
		t.Fatalf("owner_total=%v want %s", a.OwnerTotalAssetsUSD, RatDecimal(expNet, 8))
	}
	// managed_deployable=net−(14.77+1)=11000——residual/尘全剔
	expDeploy := RatMust("11000")
	if a.ManagedDeployableCapitalUSD == nil || a.ManagedDeployableCapitalUSD.Cmp(expDeploy) != 0 {
		t.Fatalf("managed_deployable=%v want %s",
			a.ManagedDeployableCapitalUSD, RatDecimal(expDeploy, 8))
	}
	// 案b：全 deployable 腿→两基同值（无 residual 时不虚构差异）
	a2, _ := Assemble(req("100", []InputLeg{leg("okx", "m", "USDT", "100", "0", "1", ScopeActive)}))
	if a2.OwnerTotalAssetsUSD.Cmp(a2.ManagedDeployableCapitalUSD) != 0 {
		t.Fatal("无非部署腿时两基应同值")
	}
}

// TestAssembleDeployableIntersection CTO 裁定锚——managed_deployable
// =active∧scope include_in_deployable∧capital_class=deployable 三重
// 相交：同 okx scope 内 USDT 可部署+NFT/DOGE 残余不可部署混合案；
// scope=false 的 deployable-class 腿同样剔除（scope 开关≠全资产
// 可部署，双向防误读）。
func TestAssembleDeployableIntersection(t *testing.T) {
	usdt := leg("okx", "funding", "USDT", "10000", "0", "1", ScopeActive)
	doge := leg("okx", "funding", "DOGE", "295.4", "0", "0.05", ScopeActive)
	doge.CapitalClass = CapResidualNondeploy
	doge.Confidence = ConfLow
	nft := leg("okx", "earn", "NFT", "1000", "0", "0.001", ScopeActive)
	nft.CapitalClass = CapIlliquidDust
	nft.Confidence = ConfLow
	// scope 级 include_in_deployable=false——class=deployable 也剔
	scopeOff := leg("okx", "legacy", "USDT", "500", "0", "1", ScopeActive)
	scopeOff.ScopeDeployable = false
	legs := []InputLeg{usdt, doge, nft, scopeOff}
	a, err := Assemble(req("10500", legs))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	// net=10000+14.77+1+500=10515.77——owner_total 全量计
	expNet := RatMust("10515.77")
	if a.OwnerTotalAssetsUSD == nil || a.OwnerTotalAssetsUSD.Cmp(expNet) != 0 {
		t.Fatalf("owner_total=%v want %s", a.OwnerTotalAssetsUSD, RatDecimal(expNet, 8))
	}
	// managed=仅 usdt 腿 10000——doge/nft（scope=true∧class 非部署）
	// 剔+scopeOff（class=deployable∧scope=false）剔——双向防误读
	// 同案覆盖：scope 开关不放行资产级非部署类，class 不放行
	// scope 级关闭腿。
	if a.ManagedDeployableCapitalUSD == nil || a.ManagedDeployableCapitalUSD.Cmp(RatMust("10000")) != 0 {
		t.Fatalf("managed_deployable=%v want 10000（三重相交）",
			RatDecimal(a.ManagedDeployableCapitalUSD, 8))
	}
}

// TestDeploymentRatio spec④ deployment_ratio 报表口径——deployed
// 显式缺→nil 不估；net≤0 拒算；正常比=精确有理。
func TestDeploymentRatio(t *testing.T) {
	// 显式缺→nil（不估不补零）
	r, err := DeploymentRatio(nil, RatMust("100"))
	if err != nil || r != nil {
		t.Fatalf("deployed=nil 应 (nil,nil) got (%v,%v)", r, err)
	}
	// 正常比：3000/12000=0.25
	r, err = DeploymentRatio(RatMust("3000"), RatMust("12000"))
	if err != nil {
		t.Fatalf("DeploymentRatio: %v", err)
	}
	if r.Cmp(RatMust("0.25")) != 0 {
		t.Fatalf("ratio=%s want 0.25", RatDecimal(r, 8))
	}
	// net≤0 拒算
	if _, err = DeploymentRatio(RatMust("100"), RatMust("0")); err == nil {
		t.Fatal("net=0 应拒未拒")
	}
}

// TestAssembleEpochReplay 验收④单元面：epoch 口径 units=12354.2889——
// 净资产=份额额时 npu 恒 1.0（epoch 初始态锚）；npu=精确有理商
// 非 float 近似（验收⑦）。
func TestAssembleEpochReplay(t *testing.T) {
	// 净和恰=12354.2889：okx 10239.53 + xm 1038.58 + btc 76.1789
	btcQty := RatMust("0.00031745")
	btcPx := RatMust("240000") // 0.00031745*240000=76.188
	legs := []InputLeg{
		leg("okx", "main", "USDT", "10239.53", "0", "1", ScopeActive),
		leg("xm", "110660304", "USD", "1038.58", "0", "1", ScopeActive),
		{Venue: "okx", AccountID: "main", Asset: "BTC",
			AssetQty: btcQty, LiabilityQty: RatMust("0"), PriceUSD: btcPx,
			SourceType: SrcVenueAPI, ScopeState: ScopeActive,
			ValuationModel: ValSpotMark, Confidence: ConfHigh, NetRole: NetStandalone},
	}
	units := RatMust("12354.2889")
	a, err := Assemble(req("12354.2889", legs))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	wantNet := new(big.Rat).Add(RatMust("10239.53"), RatMust("1038.58"))
	wantNet.Add(wantNet, RatMul(btcQty, btcPx))
	if a.TotalNetAssetsUSD.Cmp(wantNet) != 0 {
		t.Fatalf("net=%s want %s", RatDecimal(a.TotalNetAssetsUSD, 8), RatDecimal(wantNet, 8))
	}
	expNPU, _ := RatQuo(wantNet, units)
	if a.NavPerUnit.Cmp(expNPU) != 0 {
		t.Fatal("nav_per_unit 非精确商——float 病灶复发")
	}
	// 净=份额额构造案：npu 应=1（验收④ epoch 回放等价面）
	parity, err := Assemble(StrikeRequest{
		NavDate: testTS, StrikeTS: testTS, UnitsOutstanding: units,
		EnumerationBasis: EnumVenueDirect,
		BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
		Legs: []InputLeg{leg("okx", "m", "USDT", "12354.2889", "0", "1", ScopeActive)},
	})
	if err != nil {
		t.Fatalf("Assemble parity: %v", err)
	}
	if parity.NavPerUnit.Cmp(big.NewRat(1, 1)) != 0 {
		t.Fatalf("epoch parity npu=%s want 1", RatDecimal(parity.NavPerUnit, 8))
	}
}

// TestAssemblePhantomFeeGate COS#102123 费证闸——phantom 修账声明
// 缺 FeeQty/同额不符/缺 FeeBillRef 任一=声明不成立→
// rejected_incomplete（费用补簿修账非资产核销，禁猜）。
func TestAssemblePhantomFeeGate(t *testing.T) {
	good := PhantomWriteoff{
		Venue: "okx", AccountID: "funding", Asset: "BTT",
		LedgerClaim: RatMust("320000"), FeeQty: RatMust("320000"),
		FeeBillRef: "fin_venue_bill#withdraw-2025-BTT",
		Reason:     "fee_repair",
	}
	base := func(p PhantomWriteoff) StrikeRequest {
		return StrikeRequest{
			NavDate: testTS, StrikeTS: testTS, UnitsOutstanding: RatMust("100"),
			EnumerationBasis: EnumVenueDirect,
			BaselineID:       "baseline:test-official", BaselineStatus: BaselineOfficial,
			Legs:             []InputLeg{leg("okx", "m", "USDT", "100", "0", "1", ScopeActive)},
			PhantomWriteoffs: []PhantomWriteoff{p},
		}
	}
	// 案a：费证齐→official（修账声明成立不阻 strike）
	a, err := Assemble(base(good))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeOfficial {
		t.Fatalf("费证齐 state=%s want official", a.State)
	}
	// 案b：FeeQty 缺席→rejected
	bad := good
	bad.FeeQty = nil
	a2, _ := Assemble(base(bad))
	if a2.State != StrikeRejectedIncomplete {
		t.Fatalf("FeeQty 缺席 state=%s want rejected", a2.State)
	}
	// 案c：claim≠fee 同额不符→rejected
	bad2 := good
	bad2.FeeQty = RatMust("319999")
	a3, _ := Assemble(base(bad2))
	if a3.State != StrikeRejectedIncomplete {
		t.Fatalf("同额不符 state=%s want rejected", a3.State)
	}
	// 案d：bill 锚缺席→rejected
	bad3 := good
	bad3.FeeBillRef = ""
	a4, _ := Assemble(base(bad3))
	if a4.State != StrikeRejectedIncomplete {
		t.Fatalf("bill 缺席 state=%s want rejected", a4.State)
	}
}

// TestSnapshotHashSingleFieldSensitivity CTO 裁定③——snapshot_hash
// 全覆盖：valuation_model/confidence/price_source/post_epoch_flow/
// recon_note/shadow_base_proven/earn_recon/evidence_ref 等腿级
// 字段+枚举基/intraday/strike 级声明任一单字段变更=hash 必变
// （漏一字段=该字段漂移不被快照感知=replay 幂等判据失效）。
func TestSnapshotHashSingleFieldSensitivity(t *testing.T) {
	base := req("10000", []InputLeg{
		leg("okx", "main", "USDT", "10000", "0", "1", ScopeActive),
		leg("okx", "earn", "DOGE", "295.4", "0", "0.05", ScopeActive),
	})
	a0, err := Assemble(base)
	if err != nil {
		t.Fatalf("Assemble base: %v", err)
	}
	h0 := a0.InputSnapshotHash
	if h0 == "" {
		t.Fatal("base hash 空")
	}
	tru := true
	mutations := map[string]func(*StrikeRequest){
		"venue":         func(r *StrikeRequest) { r.Legs[0].Venue = "binance" },
		"account_id":    func(r *StrikeRequest) { r.Legs[0].AccountID = "sub" },
		"asset":         func(r *StrikeRequest) { r.Legs[0].Asset = "BTC" },
		"asset_qty":     func(r *StrikeRequest) { r.Legs[0].AssetQty = RatMust("9999") },
		"liability_qty": func(r *StrikeRequest) { r.Legs[0].LiabilityQty = RatMust("1") },
		"price_usd":     func(r *StrikeRequest) { r.Legs[0].PriceUSD = RatMust("2") },
		"source_type":   func(r *StrikeRequest) { r.Legs[0].SourceType = SrcLedger },
		"scope_state":   func(r *StrikeRequest) { r.Legs[0].ScopeState = ScopeRetired },
		"net_group":     func(r *StrikeRequest) { r.Legs[0].NetGroup = "g1" },
		"net_role":      func(r *StrikeRequest) { r.Legs[0].NetRole = NetComponent },
		"leg_key":       func(r *StrikeRequest) { r.Legs[0].LegKey = "k1" },
		"capital_class": func(r *StrikeRequest) { r.Legs[0].CapitalClass = CapIlliquidDust },
		"scope_deployable": func(r *StrikeRequest) {
			r.Legs[0].ScopeDeployable = false
		},
		"valuation_model": func(r *StrikeRequest) {
			r.Legs[0].ValuationModel = ValNotionalShadow
		},
		"confidence": func(r *StrikeRequest) { r.Legs[0].Confidence = ConfLow },
		"price_source": func(r *StrikeRequest) {
			r.Legs[0].PriceSource = "okx_public_1h_close:2026-12-09T23:00Z"
		},
		"post_epoch_flow": func(r *StrikeRequest) {
			v := false
			r.Legs[0].PostEpochFlow = &v
		},
		"recon_note": func(r *StrikeRequest) {
			r.Legs[0].ReconNote = "o33206_rebase_net_leg"
		},
		"shadow_base_proven": func(r *StrikeRequest) {
			r.Legs[0].ShadowBaseProven = &tru
		},
		"evidence_ref": func(r *StrikeRequest) {
			r.Legs[0].EvidenceRef = "ev-1"
		},
		"source_ts": func(r *StrikeRequest) {
			r.Legs[0].SourceTS = testTS.Add(time.Hour)
		},
		"pre_epoch_exists": func(r *StrikeRequest) {
			f := false
			r.Legs[0].PreEpochExists = &f
		},
		"earn_recon": func(r *StrikeRequest) {
			r.Legs[1].EarnRecon = &EarnEpochRecon{
				InventoryQty:       RatMust("295.4"),
				EpochPrincipalQty:  RatMust("295.3"),
				PrincipalQtyProven: true,
				EvidenceRef:        "forensics-x",
			}
		},
		"phantom_writeoff": func(r *StrikeRequest) {
			r.PhantomWriteoffs = []PhantomWriteoff{{
				Venue: "okx", Asset: "BTT",
				LedgerClaim: RatMust("320000"), FeeQty: RatMust("320000"),
				FeeBillRef: "bill#1", Reason: "fee_repair",
			}}
		},
		"accrued_income": func(r *StrikeRequest) {
			r.UnresolvedAccruedIncomeUSD = RatMust("1.5")
		},
		"accrued_items": func(r *StrikeRequest) {
			r.UnresolvedAccruedItems = []string{"okx/USDT/earn"}
		},
		"baseline_id": func(r *StrikeRequest) { r.BaselineID = "baseline:other" },
		"baseline_status": func(r *StrikeRequest) {
			r.BaselineStatus = BaselineShadow
		},
		"enumeration_basis": func(r *StrikeRequest) {
			r.EnumerationBasis = EnumLedgerChain
		},
		"intraday":       func(r *StrikeRequest) { r.Intraday = true },
		"scope_version":  func(r *StrikeRequest) { r.ScopeVersion = "v2" },
		"valuation_conf": func(r *StrikeRequest) { r.ValuationConf = "low" },
		"risk_adj": func(r *StrikeRequest) {
			r.RiskAdjEquityUSD = RatMust("9999")
		},
		"deployed_capital": func(r *StrikeRequest) {
			r.DeployedCapitalUSD = RatMust("8000")
		},
		"units_outstanding": func(r *StrikeRequest) {
			r.UnitsOutstanding = RatMust("9999")
		},
		"missing_legs": func(r *StrikeRequest) {
			r.Missing = []MissingLeg{{Venue: "xm", Asset: "USD",
				ScopeState: ScopeActive, Reason: "read_fail"}}
		},
	}
	for name, mut := range mutations {
		r := base // 浅拷贝请求面（Legs 下方重建防共享底层数组）
		r.Legs = append([]InputLeg(nil), base.Legs...)
		mut(&r)
		a, err := Assemble(r)
		if err != nil {
			t.Fatalf("%s: Assemble: %v", name, err)
		}
		if a.InputSnapshotHash == h0 {
			t.Fatalf("字段 %s 变更 hash 不变——snapshot 覆盖漏面", name)
		}
	}
}

// TestSnapshotHashReplayStability CTO 裁定③——重放稳定：同输入
// 集合（腿序打乱/EarnRecon 独立重建同值）→同 hash；rejected
// 装配同样落 hash（幂等重放判据覆盖全态）。
func TestSnapshotHashReplayStability(t *testing.T) {
	tru := true
	mkLegs := func() []InputLeg {
		l1 := leg("okx", "main", "USDT", "10000", "0", "1", ScopeActive)
		l1.ShadowBaseProven = &tru
		l2 := leg("okx", "earn", "DOGE", "295.4", "0", "0.05", ScopeActive)
		return []InputLeg{l1, l2}
	}
	r1 := req("10500", mkLegs())
	a1, err := Assemble(r1)
	if err != nil {
		t.Fatalf("Assemble1: %v", err)
	}
	// 腿序打乱+独立重建同值腿→hash 必同
	r2 := req("10500", []InputLeg{mkLegs()[1], mkLegs()[0]})
	a2, err := Assemble(r2)
	if err != nil {
		t.Fatalf("Assemble2: %v", err)
	}
	if a1.InputSnapshotHash != a2.InputSnapshotHash {
		t.Fatal("腿序变 hash 变——规范序列化未生效")
	}
	// rejected 装配也落 hash（replay 幂等判据覆盖 rejected 态）
	r3 := req("10500", mkLegs())
	r3.Missing = []MissingLeg{{Venue: "xm", Asset: "USD",
		ScopeState: ScopeActive, Reason: "read_fail"}}
	a3, err := Assemble(r3)
	if err != nil {
		t.Fatalf("Assemble3: %v", err)
	}
	if a3.State != StrikeRejectedIncomplete {
		t.Fatalf("state=%s want rejected_incomplete", a3.State)
	}
	if a3.InputSnapshotHash == "" {
		t.Fatal("rejected 装配 hash 空——replay 判据缺面")
	}
	// missing 声明入 hash——同腿集不同 missing=异快照（official→
	// rejected 覆写判定依赖，store 态机闸 fail-closed 前提）
	if a3.InputSnapshotHash == a1.InputSnapshotHash {
		t.Fatal("missing 声明变 hash 不变——读败声明面漏入快照")
	}
}

// TestSnapshotHashCanonicalPrecision CTO 四轮补②——规范序列化
// 精度面：①SourceTS 无损格式（同秒不同 ms 必异 hash——旧
// Unix() 秒粒度会碰撞）；②phantoms/accruedItems 语义无序集合
// canonical sort——同集换序必同 hash（序噪声不得污染 replay/
// 态机判据）。
func TestSnapshotHashCanonicalPrecision(t *testing.T) {
	mkReq := func() StrikeRequest {
		r := req("10500", []InputLeg{
			leg("okx", "main", "USDT", "10000", "0", "1", ScopeActive),
		})
		r.PhantomWriteoffs = []PhantomWriteoff{
			{Venue: "okx", AccountID: "main", Asset: "BTT",
				LedgerClaim: RatMust("320000"), FeeQty: RatMust("320000"),
				FeeBillRef: "bill#btt", Reason: "fee_repair", EvidenceRef: "ev-b"},
			{Venue: "okx", AccountID: "main", Asset: "SHIB",
				LedgerClaim: RatMust("82258.63"), FeeQty: RatMust("82258.63"),
				FeeBillRef: "bill#shib", Reason: "fee_repair", EvidenceRef: "ev-s"},
		}
		r.UnresolvedAccruedItems = []string{"okx/USDT/earn", "okx/DOGE/earn"}
		return r
	}
	hash := func(r StrikeRequest) string {
		a, err := Assemble(r)
		if err != nil {
			t.Fatalf("Assemble: %v", err)
		}
		return a.InputSnapshotHash
	}
	h0 := hash(mkReq())

	// 案①同集换序——phantoms 两行对调+accruedItems 对调→同 hash
	rReorder := mkReq()
	rReorder.PhantomWriteoffs[0], rReorder.PhantomWriteoffs[1] =
		rReorder.PhantomWriteoffs[1], rReorder.PhantomWriteoffs[0]
	rReorder.UnresolvedAccruedItems[0], rReorder.UnresolvedAccruedItems[1] =
		rReorder.UnresolvedAccruedItems[1], rReorder.UnresolvedAccruedItems[0]
	if hash(rReorder) != h0 {
		t.Fatal("无序集合换序 hash 变——canonical sort 未生效")
	}

	// 案②同秒不同亚秒——SourceTS 仅差 500ms（同秒内）→必异
	// hash（旧 Unix() 秒粒度会碰撞判同快照）
	rMs := mkReq()
	rMs.Legs[0].SourceTS = testTS
	rMs2 := mkReq()
	rMs2.Legs[0].SourceTS = testTS.Add(500 * time.Millisecond)
	if hash(rMs) == hash(rMs2) {
		t.Fatal("SourceTS 亚秒差 hash 不变——无损格式未生效（秒粒度碰撞）")
	}
}

// TestOwnerDirectiveBasisGate CTO 裁定①回归——owner_directive
// 种子基不得过 official 枚举基闸（假标 venue_direct=假证据；
// 只有真实全量 venue direct 枚举证据才可写 venue_direct）。
func TestOwnerDirectiveBasisGate(t *testing.T) {
	r := req("10000", []InputLeg{
		leg("okx", "main", "USDT", "10000", "0", "1", ScopeActive),
	})
	r.EnumerationBasis = EnumOwnerDirective
	a, err := Assemble(r)
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeRejectedIncomplete {
		t.Fatalf("state=%s want rejected_incomplete（owner_directive 禁 official）",
			a.State)
	}
	found := false
	for _, m := range a.MissingLegs {
		if m.Reason == "enumeration_basis_not_venue_direct:owner_directive" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing legs=%+v want enumeration_basis reason", a.MissingLegs)
	}
	// intraday shadow 面豁免（探索面不受枚举基闸）
	r.Intraday = true
	a2, err := Assemble(r)
	if err != nil {
		t.Fatalf("Assemble2: %v", err)
	}
	if a2.State != StrikeShadow {
		t.Fatalf("intraday state=%s want shadow", a2.State)
	}
}

// TestAssembleStrikeTSGate CTO 四轮②裁定——official strike 时点
// 钉死 nav_date UTC00:00 机闸：非日界时刻/零值显式
// rejected_incomplete；intraday shadow 探索面豁免。
func TestAssembleStrikeTSGate(t *testing.T) {
	legs := []InputLeg{
		leg("okx", "main", "USDT", "100", "0", "1", ScopeActive),
	}
	// 案a：StrikeTS=当日 15:30 UTC（非日界）→rejected
	r := req("100", legs)
	r.StrikeTS = testTS.Add(15*time.Hour + 30*time.Minute)
	a, err := Assemble(r)
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeRejectedIncomplete {
		t.Fatalf("state=%s want rejected_incomplete（strike_ts 非日界）",
			a.State)
	}
	found := false
	for _, m := range a.MissingLegs {
		if m.Reason == "strike_ts_not_nav_date_utc0" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing legs=%+v want strike_ts reason", a.MissingLegs)
	}
	// 案b：StrikeTS 零值→拒（时点证据缺席不得冒充 official）
	r2 := req("100", legs)
	r2.StrikeTS = time.Time{}
	a2, err := Assemble(r2)
	if err != nil {
		t.Fatalf("Assemble2: %v", err)
	}
	if a2.State != StrikeRejectedIncomplete {
		t.Fatal("strike_ts 零值应 rejected")
	}
	// 案c：intraday shadow 豁免——非日界时刻 shadow 面放行
	r3 := req("100", legs)
	r3.StrikeTS = testTS.Add(15 * time.Hour)
	r3.Intraday = true
	a3, err := Assemble(r3)
	if err != nil {
		t.Fatalf("Assemble3: %v", err)
	}
	if a3.State != StrikeShadow {
		t.Fatalf("intraday state=%s want shadow", a3.State)
	}
	// 案d：StrikeTS=nav_date 当日 00:00 UTC→official 放行（正锚）
	a4, err := Assemble(req("100", legs))
	if err != nil {
		t.Fatalf("Assemble4: %v", err)
	}
	if a4.State != StrikeOfficial {
		t.Fatalf("state=%s want official（日界正锚）", a4.State)
	}
}
