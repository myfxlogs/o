package perfnav

import (
	"encoding/json"
	"math/big"
	"strings"
	"testing"
	"time"
)

// earnrecon_test.go —— CN-014 验收：lending-history 逐小时行
// 证据显式承载（forensics okx_residual_bridge_calc_20261210.json
// 逐行原值——结算周期语义非文档明文，测试按行证据钉死推断，
// 禁 raw 累计 earnings 直加）。

var reconEpoch = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

// zeroFlow 零流核验夹具——DOGE/FIL post-epoch bill/cashflow
// 零流量在 spec/forensics 在案（USDT 申购案为反例锚）。
func zeroFlow() EarnFlowCheck {
	return EarnFlowCheck{ZeroFlowVerified: true, FlowEvidenceRef: "forensics-zero-flow"}
}

// reconCutoff forensics 手工实证形态 inventory cutoff=06:35:19Z
// （CTO 裁定②——07:11Z 拉取含 07:02 rows，collector 须先按
// cutoff 过滤；DOGE/FIL 真行锚在本契约下复现既有数字）。
var reconCutoff = mustTime("2026-12-10T06:35:19Z")

func lhRow(ccy, ts, amt, earnings, rate string) LendingHistoryRow {
	return LendingHistoryRow{
		CCY:      ccy,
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
// 自排序）：末位 pre-epoch 锚点=forensics 真行（ts=1796857294000
// →2026-12-09T23:01:34Z，amt/earnings/rate 原值）；首行=epoch
// 前最后一小时应计（不扣计一次），余六行=post-epoch 应计逐行
// 扣除。CTO 连续性二轮补强①——pre-epoch 锚点行必备（head 闸）。
func dogeRows() []LendingHistoryRow {
	return []LendingHistoryRow{
		lhRow("DOGE", "2026-12-10T06:04:02+00:00", "295.4061829872670336", "0.00000859", "0.0003"),
		lhRow("DOGE", "2026-12-09T23:01:34+00:00", "295.4061027285251311", "0.00001146", "0.0004"),
		lhRow("DOGE", "2026-12-10T00:01:15+00:00", "295.4061141940583536", "0.00001146", "0.0004"),
		lhRow("DOGE", "2026-12-10T05:00:18+00:00", "295.4061715217311411", "0.00000859", "0.0003"),
		lhRow("DOGE", "2026-12-10T04:02:06+00:00", "295.4061600561956936", "0.00001146", "0.0004"),
		lhRow("DOGE", "2026-12-10T03:03:35+00:00", "295.4061485906606911", "0.00001146", "0.0004"),
		lhRow("DOGE", "2026-12-10T02:01:26+00:00", "295.4061371251261336", "0.00001146", "0.0004"),
		lhRow("DOGE", "2026-12-10T01:03:03+00:00", "295.4061256595920211", "0.00001146", "0.0004"),
		// 八轮 FIX2——R₋₂ 双步锚链补件（ts∈(E−2h,E−1h]）：forensics
		// 真行；无此行=anchor_chain_absent:rm2。
		lhRow("DOGE", "2026-12-09T22:01:45+00:00", "295.4060912629923536", "0.00001146", "0.0004"),
	}
}

// TestEarnReconDOGERealRows CN-014 实证锚（CTO 驳回返工口径）
// ——DOGE inventory 295.40620018 − Σ全部post行 0.00007448
// →纯本金 295.40612570；accrued=首行 0.00001146 单列计一次；
// post-first=0.00006302；恒等式 principal+accrued+postFirst
// =inventory（与 forensics calc 逐字段对拍）。
func TestEarnReconDOGERealRows(t *testing.T) {
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, dogeRows(), reconEpoch, "DOGE",
		"forensics/okx_savings_lending_history_202610T0711Z.json", zeroFlow())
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
	if !recon.LastPreEpochAnchorTS.Equal(mustTime("2026-12-09T23:01:34+00:00")) {
		t.Fatalf("pre-epoch 锚点=%s want 2026-12-09T23:01:34Z（forensics 真行）",
			recon.LastPreEpochAnchorTS)
	}
}

// filRows forensics 真行（FIX2 抽为共享夹具——S2 变体负例复用）。
func filRows() []LendingHistoryRow {
	return []LendingHistoryRow{
		lhRow("FIL", "2026-12-10T06:01:56+00:00", "0.6064407362325607", "0.00000021", "0.0037"),
		lhRow("FIL", "2026-12-09T23:02:05+00:00", "0.60643917686584", "0.00000022", "0.0038"),
		lhRow("FIL", "2026-12-10T00:01:41+00:00", "0.6064394004728969", "0.00000022", "0.0038"),
		lhRow("FIL", "2026-12-10T05:01:39+00:00", "0.6064405185094183", "0.00000021", "0.0037"),
		lhRow("FIL", "2026-12-10T04:02:15+00:00", "0.6064402949019491", "0.00000021", "0.0037"),
		lhRow("FIL", "2026-12-10T03:02:05+00:00", "0.6064400712945624", "0.00000022", "0.0038"),
		lhRow("FIL", "2026-12-10T02:00:58+00:00", "0.6064398476872581", "0.00000022", "0.0038"),
		lhRow("FIL", "2026-12-10T01:01:33+00:00", "0.6064396240800363", "0.00000022", "0.0038"),
		// 八轮 FIX2——R₋₂ 双步锚链补件（ts∈(E−2h,E−1h]）：forensics 真行。
		lhRow("FIL", "2026-12-09T22:01:30+00:00", "0.6064389532588612", "0.00000022", "0.0038"),
	}
}

// TestEarnReconFILRealRows FIL 同型锚——纯本金 0.60643966，
// accrued 2.2E-7，post-first 0.00000129。
func TestEarnReconFILRealRows(t *testing.T) {
	rows := filRows()
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("0.60644117"), reconCutoff, rows, reconEpoch, "FIL", "forensics-fil", zeroFlow())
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
		lhRow("USDT", "2026-12-09T23:45:00+00:00", "100.5", "0.5", "0.02"),   // epoch 前锚点行（head 闸：→01:00=75min≤90）
		lhRow("USDT", "2026-12-10T01:00:00+00:00", "100.51", "0.01", "0.02"), // 首个 post-epoch 行
	}
	// FIX §10+FIX2①：唯一 post 行踩 01:00 整点=epoch+1h 边界——
	// R0/R1 两窗皆不含（读数早于 R1 结算形态）；R₋₂ 亦缺席——
	// 双步锚链任一缺席→unproven anchor_chain_absent；行证据面仍在。
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("100.51"), mustTime("2026-12-10T02:00:00Z"), rows, reconEpoch, "USDT", "t", zeroFlow())
	if err != nil {
		t.Fatalf("Reconstruct: %v", err)
	}
	if recon.PrincipalQtyProven || recon.EpochPrincipalQty != nil {
		t.Fatal("锚链缺席应 unproven——EpochPrincipalQty 禁精确值")
	}
	if !strings.Contains(recon.PrincipalUnprovenRsn, "anchor_chain_absent") {
		t.Fatalf("unproven 原因=%q want anchor_chain_absent", recon.PrincipalUnprovenRsn)
	}
	if recon.RowsSubtracted != 1 ||
		recon.PostEpochInterestQty.Cmp(RatMust("0.01")) != 0 {
		t.Fatal("单 post-epoch 行=首行本身应全额扣入本金剔除面")
	}
	if recon.PostFirstInterestQty.Sign() != 0 {
		t.Fatal("单 post-epoch 行 post-first 应=0")
	}
}

// TestEarnReconNoPostEpochRows 无 post-epoch 行——连续性未证明
// （API 缺段与真无结算不可分）→PrincipalQtyProven=false；
// accrued 无行证据=nil 不猜零；行证据面仍在。
func TestEarnReconNoPostEpochRows(t *testing.T) {
	rows := []LendingHistoryRow{
		lhRow("USDT", "2026-12-09T23:00:00+00:00", "100.5", "0.5", "0.02"),
	}
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("100.5"), mustTime("2026-12-10T02:00:00Z"), rows, reconEpoch, "USDT", "t", zeroFlow())
	if err != nil {
		t.Fatalf("Reconstruct: %v", err)
	}
	if recon.PrincipalQtyProven || recon.EpochPrincipalQty != nil {
		t.Fatal("无 post-epoch 行应 unproven——连续性未证明禁精确本金")
	}
	if !strings.Contains(recon.PrincipalUnprovenRsn, "no_post_epoch_settlement_rows") {
		t.Fatalf("unproven 原因=%q want no_post_epoch_settlement_rows",
			recon.PrincipalUnprovenRsn)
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
	if _, err := ReconstructEarnEpochPrincipal(nil, time.Time{}, nil, reconEpoch, "DOGE", "t", zeroFlow()); err == nil {
		t.Fatal("inventory nil 应拒")
	}
	bad := []LendingHistoryRow{{TS: time.Time{}, Earnings: big.NewRat(1, 1)}}
	if _, err := ReconstructEarnEpochPrincipal(RatMust("1"), mustTime("2026-12-10T02:00:00Z"), bad, reconEpoch, "USDT", "t", zeroFlow()); err == nil {
		t.Fatal("row ts zero 应拒")
	}
	noEarn := []LendingHistoryRow{{
		TS: mustTime("2026-12-10T01:00:00+00:00"), Amt: RatMust("1"),
	}}
	if _, err := ReconstructEarnEpochPrincipal(RatMust("1"), mustTime("2026-12-10T02:00:00Z"), noEarn, reconEpoch, "USDT", "t", zeroFlow()); err == nil {
		t.Fatal("row earnings nil 应拒")
	}
	// 扣减超 inventory→负本金降级 unproven（行证据与读数矛盾——
	// recon 是证据面，负值精确值比无值更误导；fail-closed 同
	// 流量闸律）。FIX2①：合成夹具须先备全四锚链（ρ=0 完好）
	// 才能走到负值判定。
	neg := []LendingHistoryRow{
		lhRow("USDT", "2026-12-09T22:30:00+00:00", "1", "0", "0.02"),   // R₋₂
		lhRow("USDT", "2026-12-09T23:45:00+00:00", "1", "0", "0.02"),   // R₋₁
		lhRow("USDT", "2026-12-10T00:30:00+00:00", "1", "0.6", "0.02"), // R0
		lhRow("USDT", "2026-12-10T01:30:00+00:00", "1", "0.6", "0.02"), // R1
	}
	negRecon, err := ReconstructEarnEpochPrincipal(RatMust("1"), mustTime("2026-12-10T02:00:00Z"), neg, reconEpoch, "USDT", "t", zeroFlow())
	if err != nil {
		t.Fatalf("负值案不应 error 应 recon: %v", err)
	}
	if negRecon.PrincipalQtyProven || negRecon.EpochPrincipalQty != nil ||
		negRecon.PrincipalUnprovenRsn != "epoch_principal_negative_after_deductions" {
		t.Fatalf("负本金应 unproven: %+v", negRecon)
	}
}

// TestEarnReconNoDoubleCount CTO 驳回返工硬验收——双计回归：
// principal+accrued+postFirst=inventory 恒等式精确成立；
// principal 不含首行应计（本金腿 AssetQty=EpochPrincipalQty
// 与 SrcEarnAccrual 腿=EpochAccruedQty 相加恰=inventory−
// postFirstInterest，绝不=inventory 双计）。
func TestEarnReconNoDoubleCount(t *testing.T) {
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, dogeRows(), reconEpoch, "DOGE", "t", zeroFlow())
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
		RatMust("295.40620018"), reconCutoff, dogeRows(), reconEpoch, "DOGE", "t", zeroFlow())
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
	accrued.EarnRecon = recon // A1：应计腿计费 qty 绑 proven accrued
	accrued.LegKey = "earn_accrual:doge"

	// FIX2 补件：official strike 时点必须= recon.EpochTS
	// （跨 epoch recon 禁复挂）——req 默认 testTS=12-11 与
	// recon epoch=12-10 不符，须对齐。
	r := req("295.40613716", []InputLeg{principal, accrued})
	r.NavDate = reconEpoch
	r.StrikeTS = reconEpoch
	a, err := Assemble(r)
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeOfficial {
		t.Fatalf("state=%s want official（成对 recon 应过闸）", a.State)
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

// TestEarnReconFlowGate CTO 裁定①——post-epoch 本金流闸：
// USDT 03:07→04:07 amt 跳变含 118.90425409 Earn 申购实证——
// 未核/未建模禁输出精确 EpochPrincipalQty；建模流按带方向
// 净额扣减；零流核验须带证据锚。
func TestEarnReconFlowGate(t *testing.T) {
	// 案a：空流声明——FIX2④：无声明输入=unproven
	// flow_declaration_absent（连待验输入都没有，闭环不得凭
	// 行面自证）；行证据面仍落账。
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, dogeRows(), reconEpoch, "DOGE", "t",
		EarnFlowCheck{})
	if err != nil {
		t.Fatalf("Reconstruct: %v", err)
	}
	if recon.PrincipalQtyProven || recon.EpochPrincipalQty != nil ||
		!strings.Contains(recon.PrincipalUnprovenRsn, "flow_declaration_absent") {
		t.Fatalf("空声明应 unproven flow_declaration_absent: %+v", recon)
	}
	if recon.EpochAccruedQty == nil || recon.RowsSubtracted != 7 {
		t.Fatal("unproven 不应吞行证据面")
	}

	// 案b：零流 verified 但无证据锚→仍 unproven（fail-closed）
	if _, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, dogeRows(), reconEpoch, "DOGE", "t",
		EarnFlowCheck{ZeroFlowVerified: true}); err == nil {
		t.Fatal("零流核验缺 FlowEvidenceRef 应拒——集合级扫描证据必填")
	}

	// 案c：逐流明细建模本金流（CTO 五轮硬回归——USDT 申购
	// 实证锚：118.90425409=两笔同向申购 bill 链，bill ts≠
	// lending-history 结算行 ts；净额仅派生+交叉校验）
	recon3, err := ReconstructEarnEpochPrincipal(
		RatMust("7301.2087142"), reconCutoff, usdtRows(), reconEpoch, "USDT", "t",
		usdtSubFlow())
	if err != nil {
		t.Fatalf("Reconstruct3: %v", err)
	}
	// principal=inventory−Σ全部post行earnings−派生净流入
	want := new(big.Rat).Sub(
		new(big.Rat).Sub(RatMust("7301.2087142"), RatMust("0.09888746")),
		RatMust("118.90425409"))
	if !recon3.PrincipalQtyProven || recon3.EpochPrincipalQty.Cmp(want) != 0 {
		t.Fatalf("逐流建模 principal=%v want %s",
			recon3.EpochPrincipalQty, RatDecimal(want, 8))
	}
	if recon3.NetPrincipalFlowQty == nil ||
		recon3.NetPrincipalFlowQty.Cmp(RatMust("118.90425409")) != 0 {
		t.Fatalf("派生净额=%v want 118.90425409（Σin−Σout 仅派生）",
			recon3.NetPrincipalFlowQty)
	}

	// 案d：zero_verified 与逐流明细并存=矛盾显式拒
	if _, err := ReconstructEarnEpochPrincipal(
		RatMust("1"), reconCutoff, dogeRows(), reconEpoch, "DOGE", "t",
		EarnFlowCheck{ZeroFlowVerified: true, FlowEvidenceRef: "x",
			Flows: []EarnPrincipalFlow{{
				Asset: "DOGE", TS: mustTime("2026-12-10T02:00:00Z"),
				Direction: EarnFlowIn, Qty: RatMust("5"), FlowKey: "bill-x", EvidenceRef: "bill-ev-x",
			}}}); err == nil {
		t.Fatal("flow 矛盾声明应拒")
	}
}

// usdtRows forensics 真行——USDT pre 锚点（ts=1796857426000→
// 2026-12-09T23:03:46Z）+7 条 post-epoch 行（00:05:34→06:05:29，
// 全≤cutoff 06:35:19；07:04:11 越界不入）。amt 于 04:07:09 行
// 跳变 +118.9——申购 bill ts=02:18:05/08 落在 02:06:59→03:07:30
// 结算间隔内，amt 跳变在下一结算行才显形（CTO 五轮实证：
// 申购时刻≠lending-history row 结算时刻）。
func usdtRows() []LendingHistoryRow {
	return []LendingHistoryRow{
		lhRow("USDT", "2026-12-10T06:05:29+00:00", "7301.1803054741155594", "0.01416895", "0.02"),
		lhRow("USDT", "2026-12-09T23:03:46+00:00", "7182.1776965905962964", "0.01393801", "0.02"),
		lhRow("USDT", "2026-12-10T00:05:34+00:00", "7182.1916346066741548", "0.01407742", "0.0202"),
		lhRow("USDT", "2026-12-10T01:07:15+00:00", "7182.2055726227520132", "0.01407745", "0.0202"),
		lhRow("USDT", "2026-12-10T02:06:59+00:00", "7182.2196500463097981", "0.01407747", "0.0202"),
		lhRow("USDT", "2026-12-10T03:07:30+00:00", "7182.233727497186731", "0.0140775", "0.0202"),
		lhRow("USDT", "2026-12-10T04:07:09+00:00", "7301.1520590656560569", "0.0141689", "0.02"),
		lhRow("USDT", "2026-12-10T05:06:56+00:00", "7301.1661365717178293", "0.01423977", "0.0201"),
		// 八轮 FIX2——R₋₂ 双步锚链补件（ts∈(E−2h,E−1h]）：forensics
		// 真行；追加在末位，r[0] 仍=06:05:29 尾行（dropLast 不受影响）。
		lhRow("USDT", "2026-12-09T22:05:21+00:00", "7182.1776965905962964", "0.01393801", "0.02"),
	}
}

// usdtSubFlow USDT 申购逐流明细（CTO 五轮硬回归实证锚）——
// fin_venue_bill 两笔同向申购：ab-105943121050/1186=+52.67683134
// @02:18:05、ab-105943122565/2699=+66.22742275@02:18:08；
// 合计 118.90425409=NetPrincipalFlow 交叉校验值。逐流
// ts/billId/方向建模，净额仅派生。
func usdtSubFlow() EarnFlowCheck {
	return EarnFlowCheck{
		Flows: []EarnPrincipalFlow{
			{
				Asset: "USDT", TS: mustTime("2026-12-10T02:18:05Z"),
				Direction: EarnFlowIn,
				Qty:       RatMust("52.67683134"),
				FlowKey:   "ab-105943121186", EvidenceRef: "bill-ev-1186", // type75 申购腿 bill_id（FIX §3.5 经济键）
			},
			{
				Asset: "USDT", TS: mustTime("2026-12-10T02:18:08Z"),
				Direction: EarnFlowIn,
				Qty:       RatMust("66.22742275"),
				FlowKey:   "ab-105943122699", EvidenceRef: "bill-ev-2699",
			},
		},
		NetPrincipalFlow: RatMust("118.90425409"), // 交叉校验=Σ派生
		FlowEvidenceRef:  "fin_venue_bill type75 window=02:00-03:00Z pages=1",
	}
}

// TestEarnReconFlowDetailGate CTO 四轮②+五轮——逐流结构闸：
// 净额+单 ref 无明细=不充分证据显式拒；净额≠明细派生=矛盾
// 显式拒；逐流 asset/ts/direction/qty/evidence_ref 缺一=拒；
// 出金方向建模（out 负向扣除）；多流派生净额=Σin−Σout。
func TestEarnReconFlowDetailGate(t *testing.T) {
	// 案a：净额+单 ref 无逐流明细→显式拒（CTO 四轮②钉死）
	if _, err := ReconstructEarnEpochPrincipal(
		RatMust("100"), reconCutoff, usdtRows(), reconEpoch, "USDT", "t",
		EarnFlowCheck{NetPrincipalFlow: RatMust("118.90425409"),
			FlowEvidenceRef: "fin_venue_bill#usdt-sub"}); err == nil {
		t.Fatal("净额无明细应拒——净额+单ref不充分证据")
	}
	// 案b：净额与明细派生不一致→矛盾显式拒
	bad := usdtSubFlow()
	bad.NetPrincipalFlow = RatMust("118.0")
	if _, err := ReconstructEarnEpochPrincipal(
		RatMust("100"), reconCutoff, usdtRows(), reconEpoch, "USDT", "t",
		bad); err == nil {
		t.Fatal("净额≠派生合计应拒——输入矛盾")
	}
	// 案c：逐流证据面缺一逐拒——asset 异币/ts 零/direction 非法/
	// qty 非正/evidence_ref 空
	base := usdtSubFlow().Flows[0]
	for name, mut := range map[string]func(*EarnPrincipalFlow){
		"asset_mismatch":  func(f *EarnPrincipalFlow) { f.Asset = "DOGE" },
		"asset_absent":    func(f *EarnPrincipalFlow) { f.Asset = "" },
		"ts_zero":         func(f *EarnPrincipalFlow) { f.TS = time.Time{} },
		"direction_bad":   func(f *EarnPrincipalFlow) { f.Direction = "sideways" },
		"qty_zero":        func(f *EarnPrincipalFlow) { f.Qty = RatMust("0") },
		"qty_nil":         func(f *EarnPrincipalFlow) { f.Qty = nil },
		"flow_key_absent": func(f *EarnPrincipalFlow) { f.FlowKey = " " },
		// CTO 八轮预审②——逐流 evidence_ref 必填（FlowKey 是
		// 经济身份不替代出处说明）
		"evidence_ref_absent": func(f *EarnPrincipalFlow) { f.EvidenceRef = " " },
	} {
		f := base
		mut(&f)
		if _, err := ReconstructEarnEpochPrincipal(
			RatMust("100"), reconCutoff, usdtRows(), reconEpoch, "USDT", "t",
			EarnFlowCheck{Flows: []EarnPrincipalFlow{f}, FlowEvidenceRef: "t"}); err == nil {
			t.Fatalf("%s 应拒——逐流证据面缺一不可", name)
		}
	}
	// 案d：出金方向建模——in 50/out 30→派生净额=+20 从 inventory 扣
	// （申购正/赎回负统一按带方向净额扣除）
	// FIX §10/§4.4：USDT 真行底必须照报两笔真申购（行内带
	// 118.90425409 跳变）再叠加合成流——inv=7321.2087142、
	// 派生净额=118.90425409+20=138.90425409、本金仍 7182.20557265
	dirFlow := EarnFlowCheck{Flows: []EarnPrincipalFlow{
		{Asset: "USDT", TS: mustTime("2026-12-10T02:18:05Z"),
			Direction: EarnFlowIn, Qty: RatMust("52.67683134"), FlowKey: "ab-105943121186", EvidenceRef: "bill-ev-1186"},
		{Asset: "USDT", TS: mustTime("2026-12-10T02:18:08Z"),
			Direction: EarnFlowIn, Qty: RatMust("66.22742275"), FlowKey: "ab-105943122699", EvidenceRef: "bill-ev-2699"},
		{Asset: "USDT", TS: mustTime("2026-12-10T02:30:00Z"),
			Direction: EarnFlowIn, Qty: RatMust("50"), FlowKey: "bill-in-1", EvidenceRef: "bill-ev-in"},
		{Asset: "USDT", TS: mustTime("2026-12-10T03:00:00Z"),
			Direction: EarnFlowOut, Qty: RatMust("30"), FlowKey: "bill-out-1", EvidenceRef: "bill-ev-out"},
	}, FlowEvidenceRef: "synthetic-dir+real-sub"}
	reconD, err := ReconstructEarnEpochPrincipal(
		RatMust("7321.2087142"), reconCutoff, usdtRows(), reconEpoch,
		"USDT", "t", dirFlow)
	if err != nil {
		t.Fatalf("出入金混合案应过: %v", err)
	}
	if reconD.NetPrincipalFlowQty == nil ||
		reconD.NetPrincipalFlowQty.Cmp(RatMust("138.90425409")) != 0 {
		t.Fatalf("派生净额=%v want 138.90425409（Σin−Σout）", reconD.NetPrincipalFlowQty)
	}
	// principal=inventory−0.09888746−20
	wantD := new(big.Rat).Sub(
		new(big.Rat).Sub(RatMust("7321.2087142"), RatMust("0.09888746")),
		RatMust("138.90425409"))
	if !reconD.PrincipalQtyProven || reconD.EpochPrincipalQty.Cmp(wantD) != 0 {
		t.Fatalf("混合流 principal=%v want %s",
			reconD.EpochPrincipalQty, RatDecimal(wantD, 8))
	}
	// PrincipalFlows 留痕=canonical 排序（CTO 六轮③——入参序
	// 不影响序列化；本案 in 流 ts 较早应排前）
	if len(reconD.PrincipalFlows) != 4 ||
		!reconD.PrincipalFlows[0].TS.Before(reconD.PrincipalFlows[3].TS) ||
		reconD.PrincipalFlows[3].Direction != EarnFlowOut {
		t.Fatalf("PrincipalFlows 未 canonical 升序: %+v", reconD.PrincipalFlows)
	}
	// CTO 八轮预审①——有流路径同落集合级扫描证据+声明面
	if reconD.FlowEvidenceRef != "synthetic-dir+real-sub" || reconD.ZeroFlowVerified {
		t.Fatalf("有流 recon 集合级证据未落账: ev=%q zero=%v",
			reconD.FlowEvidenceRef, reconD.ZeroFlowVerified)
	}
}

// TestEarnReconFlowWindowGate CTO 六轮阻断回归——流窗
// (epochTS, inventoryCutoffTS] 判定+evidence_ref 唯一+canonical
// 排序三闸（实证错数：epoch 前申购误扣 7301.08→7291.08、
// cutoff 后赎回误加回→7311.08、重复流双扣 52.67→105.35）。
func TestEarnReconFlowWindowGate(t *testing.T) {
	inv := RatMust("7301.2087142")
	// 案a：epoch 前申购流（ts=epoch 前）→窗外 fail-closed 拒
	// ——旧行为把它从 inventory 扣=本金系统性低估 10
	preFlow := EarnFlowCheck{FlowEvidenceRef: "t", Flows: []EarnPrincipalFlow{{
		Asset: "USDT", TS: mustTime("2026-12-09T23:30:00Z"),
		Direction: EarnFlowIn, Qty: RatMust("10"), FlowKey: "bill-pre", EvidenceRef: "bill-ev-pre",
	}}}
	if _, err := ReconstructEarnEpochPrincipal(
		inv, reconCutoff, usdtRows(), reconEpoch, "USDT", "t",
		preFlow); err == nil {
		t.Fatal("epoch 前流应拒——窗外不属本 epoch 本金面")
	}
	// 案b：cutoff 后赎回流（ts>inventoryCutoff）→窗外拒——旧行
	// 为为它加回 10（out 负向净额反向抬升本金）
	postFlow := EarnFlowCheck{FlowEvidenceRef: "t", Flows: []EarnPrincipalFlow{{
		Asset: "USDT", TS: mustTime("2026-12-10T07:00:00Z"),
		Direction: EarnFlowOut, Qty: RatMust("10"), FlowKey: "bill-post", EvidenceRef: "bill-ev-post",
	}}}
	if _, err := ReconstructEarnEpochPrincipal(
		inv, reconCutoff, usdtRows(), reconEpoch, "USDT", "t",
		postFlow); err == nil {
		t.Fatal("cutoff 后流应拒——读数后流不属本 epoch 面")
	}
	// 案c：evidence_ref 重复（分页重叠双扣险——52.67683134 重复
	// 计两次=net 105.35）→fail-closed 拒
	dupRef := EarnFlowCheck{Flows: []EarnPrincipalFlow{
		{Asset: "USDT", TS: mustTime("2026-12-10T02:18:05Z"),
			Direction: EarnFlowIn, Qty: RatMust("52.67683134"), FlowKey: "ab-dup", EvidenceRef: "bill-ev-dup"},
		{Asset: "USDT", TS: mustTime("2026-12-10T02:18:08Z"),
			Direction: EarnFlowIn, Qty: RatMust("52.67683134"), FlowKey: "ab-dup", EvidenceRef: "bill-ev-dup"},
	}, FlowEvidenceRef: "t"}
	if _, err := ReconstructEarnEpochPrincipal(
		inv, reconCutoff, usdtRows(), reconEpoch, "USDT", "t",
		dupRef); err == nil {
		t.Fatal("flow_key 重复应拒——同经济流双扣险")
	}
	// 案d：边界正锚——flow.ts=epochTS+1s 与 =cutoff 均在窗内
	// （(epoch,cutoff] 左开右闭）；canonical 排序：入参倒序
	// →PrincipalFlows 升序同构
	boundary := EarnFlowCheck{Flows: []EarnPrincipalFlow{
		{Asset: "USDT", TS: reconCutoff,
			Direction: EarnFlowIn, Qty: RatMust("1"), FlowKey: "bill-edge-hi", EvidenceRef: "bill-ev-hi"},
		{Asset: "USDT", TS: reconEpoch.Add(time.Second),
			Direction: EarnFlowOut, Qty: RatMust("2"), FlowKey: "bill-edge-lo", EvidenceRef: "bill-ev-lo"},
	}, FlowEvidenceRef: "synthetic-boundary"}
	// §4.4 夹具律：net=−1→inv'=7182.20557265+0.09888746−1
	invB := RatMust("7181.30446011")
	reconB, err := ReconstructEarnEpochPrincipal(
		invB, reconCutoff, usdtRows(), reconEpoch, "USDT", "t", boundary)
	if err != nil {
		t.Fatalf("窗边界正锚应过: %v", err)
	}
	if len(reconB.PrincipalFlows) != 2 ||
		!reconB.PrincipalFlows[0].TS.Equal(reconEpoch.Add(time.Second)) ||
		!reconB.PrincipalFlows[1].TS.Equal(reconCutoff) {
		t.Fatalf("PrincipalFlows 未 canonical 升序: %+v", reconB.PrincipalFlows)
	}
	// 派生净额=−2+1=−1（out 先 in 后按 ts 排序不影响净额）
	if reconB.NetPrincipalFlowQty == nil ||
		reconB.NetPrincipalFlowQty.Cmp(RatMust("-1")) != 0 {
		t.Fatalf("净额=%v want -1", reconB.NetPrincipalFlowQty)
	}
	// 案e：同集换序→PrincipalFlows 序列化同构（hash 稳定锚）
	rev := EarnFlowCheck{Flows: []EarnPrincipalFlow{
		usdtSubFlow().Flows[1], usdtSubFlow().Flows[0],
	}, FlowEvidenceRef: "fin_venue_bill type75 window=02:00-03:00Z pages=1"}
	rev.NetPrincipalFlow = RatMust("118.90425409")
	reconR, err := ReconstructEarnEpochPrincipal(
		inv, reconCutoff, usdtRows(), reconEpoch, "USDT", "t", rev)
	if err != nil {
		t.Fatalf("换序案应过: %v", err)
	}
	reconF, err := ReconstructEarnEpochPrincipal(
		inv, reconCutoff, usdtRows(), reconEpoch, "USDT", "t", usdtSubFlow())
	if err != nil {
		t.Fatalf("正序案应过: %v", err)
	}
	if len(reconR.PrincipalFlows) != 2 || len(reconF.PrincipalFlows) != 2 ||
		reconR.PrincipalFlows[0].FlowKey != reconF.PrincipalFlows[0].FlowKey ||
		reconR.PrincipalFlows[1].FlowKey != reconF.PrincipalFlows[1].FlowKey {
		t.Fatal("换序后 PrincipalFlows 序不同——hash 稳定性破")
	}
}

// TestEarnReconUnprovenAssemblyGate CTO 裁定①下游闸——official
// strike 遇 unproven EarnRecon 腿=rejected_incomplete（按腿
// 必需性 fail-closed）；intraday shadow 豁免。
func TestEarnReconUnprovenAssemblyGate(t *testing.T) {
	// 闭环时代 unproven 制造=对拍断裂：inventory +0.001 使
	// P_back−R1.Amt 超 tol→closure_break（FIX §3.2——声明只是
	// 输入，proven 由闭环裁决）。
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40720018"), reconCutoff, dogeRows(), reconEpoch, "DOGE", "t",
		zeroFlow())
	if err != nil {
		t.Fatalf("Reconstruct: %v", err)
	}
	earnLeg := leg("okx", "earn", "DOGE", "295.4", "0", "0.04936", ScopeActive)
	earnLeg.LegKey = "earn_principal:doge"
	earnLeg.EarnRecon = recon

	// official（非 intraday）：unproven→rejected_incomplete
	a, err := Assemble(req("295.4", []InputLeg{earnLeg}))
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if a.State != StrikeRejectedIncomplete {
		t.Fatalf("state=%s want rejected_incomplete（unproven 禁 official）", a.State)
	}
	found := false
	for _, m := range a.MissingLegs {
		if strings.HasPrefix(m.Reason, "earn_principal_flow_unproven:") &&
			m.Venue == "okx" && m.AccountID == "earn" && m.Asset == "DOGE" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing leg 缺 earn_principal_flow_unproven: %+v", a.MissingLegs)
	}

	// intraday shadow 豁免（探索面不挡）
	shadow := req("295.4", []InputLeg{earnLeg})
	shadow.Intraday = true
	a2, err := Assemble(shadow)
	if err != nil {
		t.Fatalf("Assemble2: %v", err)
	}
	if a2.State != StrikeShadow {
		t.Fatalf("intraday state=%s want shadow", a2.State)
	}
}

// TestEarnReconCutoffContract CTO 裁定②——inventory cutoff/行
// 边界契约：零 cutoff 显式拒；row.ts>cutoff 显式拒（forensics
// 实证形态：cutoff=06:35:19Z、rows 含 07:02 不得计入）；覆盖
// 窗连续性缺段/尾段缺段→unproven；结算时刻漂移（54–67min
// 间隔）不误伤（DOGE/FIL 真行锚在各测试复现）。
func TestEarnReconCutoffContract(t *testing.T) {
	// 案a：零 inventoryTS→显式拒（无 cutoff 不得计算精确本金）
	if _, err := ReconstructEarnEpochPrincipal(
		RatMust("1"), time.Time{}, dogeRows(), reconEpoch, "DOGE", "t",
		zeroFlow()); err == nil {
		t.Fatal("零 cutoff 应拒")
	}

	// 案b：forensics 实证形态——全量 8 post-epoch 行含 07:02:05
	// +cutoff=06:35:19Z→显式拒（collector 须先过滤留证据）
	full := append(dogeRows(), lhRow(
		"DOGE", "2026-12-10T07:02:05+00:00", "295.4061915864192868",
		"0.00000859", "0.0003"))
	if _, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, full, reconEpoch, "DOGE", "t",
		zeroFlow()); err == nil {
		t.Fatal("row.ts>cutoff 应拒——07:02 利息不得计入")
	}
	// 过滤后 7 行（collector 契约）→复现既有锚
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, dogeRows(), reconEpoch, "DOGE",
		"t", zeroFlow())
	if err != nil {
		t.Fatalf("过滤后应过: %v", err)
	}
	if !recon.PrincipalQtyProven ||
		recon.EpochPrincipalQty.Cmp(RatMust("295.40612570")) != 0 {
		t.Fatalf("cutoff 契约下 principal=%v want 295.40612570",
			recon.EpochPrincipalQty)
	}
	if !recon.InventoryCutoffTS.Equal(reconCutoff) {
		t.Fatal("InventoryCutoffTS 未落证据面")
	}
	// CTO 八轮预审①——集合级扫描证据随 recon 落账（earn_recon
	// jsonb+snapshot_hash 可审；零流声明面同存——等额巧合残余
	// 例外唯一防线=扫描完备性证据不得校验后丢弃）
	if !recon.ZeroFlowVerified || recon.FlowEvidenceRef != "forensics-zero-flow" {
		t.Fatalf("集合级扫描证据未落 recon: zero=%v ev=%q",
			recon.ZeroFlowVerified, recon.FlowEvidenceRef)
	}

	// 案c：中段缺段——抽掉 03:03:35 行→间隔~121min>阈→unproven
	gapped := []LendingHistoryRow{}
	for _, r := range dogeRows() {
		if !r.TS.Equal(mustTime("2026-12-10T03:03:35+00:00")) {
			gapped = append(gapped, r)
		}
	}
	reconG, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, gapped, reconEpoch, "DOGE", "t",
		zeroFlow())
	if err != nil {
		t.Fatalf("缺段案应 recon 非 error: %v", err)
	}
	if reconG.PrincipalQtyProven || reconG.EpochPrincipalQty != nil {
		t.Fatal("中段缺段应 unproven 禁精确本金")
	}
	if !strings.Contains(reconG.PrincipalUnprovenRsn, "mid_gap_") {
		t.Fatalf("unproven 原因=%q want mid_gap", reconG.PrincipalUnprovenRsn)
	}
	// accrued/postFirst 行证据面仍在（缺段不吞已证事实）
	if reconG.EpochAccruedQty == nil || reconG.RowsSubtracted != 6 {
		t.Fatal("缺段案行证据面应保留")
	}

	// 案d：尾段缺段——cutoff 推到 08:30（末行 06:04→尾段~146min
	// >阈）→unproven（应结算行缺席不可与真无结算分）
	reconT, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), mustTime("2026-12-10T08:30:00Z"),
		dogeRows(), reconEpoch, "DOGE", "t", zeroFlow())
	if err != nil {
		t.Fatalf("尾段案应 recon: %v", err)
	}
	if reconT.PrincipalQtyProven {
		t.Fatal("尾段缺段应 unproven")
	}
	if !strings.Contains(reconT.PrincipalUnprovenRsn, "tail_gap_") {
		t.Fatalf("unproven 原因=%q want tail_gap", reconT.PrincipalUnprovenRsn)
	}
}

// TestEarnReconContinuityHeadAnchor CTO 连续性二轮补强回归三案
// ——覆盖窗=pre-epoch 锚点→post rows→cutoff 全链，阈值=90min
// 硬上限（禁嫌疑窗口 median 自证）：
//
//	①首行迟到案：epoch 后前两行缺失→首个实为 02:01 迟到行，
//	  head_gap≈3h→unproven 且迟到行不得误充 epoch accrued；
//	②系统性隔行缺段案：隔行缺失使相邻间隔≈120min——旧
//	  max(90,1.5×median≈120)=180min 阈会自我放宽漏检，新硬
//	  上限 90min→mid_gap unproven；
//	③无 pre-epoch 锚点案：全 post 行无 ts≤epoch 锚→
//	  no_pre_epoch_anchor unproven。
func TestEarnReconContinuityHeadAnchor(t *testing.T) {
	// 案①首行迟到——抽掉 00:01:15/01:03:03 两行，首个 post 行
	// 变 02:01:26 迟到行；last_pre=23:01:34→head≈2h59m>90min
	late := []LendingHistoryRow{}
	for _, r := range dogeRows() {
		if !r.TS.Equal(mustTime("2026-12-10T00:01:15+00:00")) &&
			!r.TS.Equal(mustTime("2026-12-10T01:03:03+00:00")) {
			late = append(late, r)
		}
	}
	reconL, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, late, reconEpoch, "DOGE", "t", zeroFlow())
	if err != nil {
		t.Fatalf("迟到案应 recon 非 error: %v", err)
	}
	if reconL.PrincipalQtyProven || reconL.EpochPrincipalQty != nil {
		t.Fatal("首行迟到应 unproven 禁精确本金")
	}
	if !strings.HasPrefix(reconL.PrincipalUnprovenRsn, "post_epoch_continuity_unproven:head_gap_") {
		t.Fatalf("unproven 原因=%q want head_gap", reconL.PrincipalUnprovenRsn)
	}
	if reconL.EpochAccruedQty != nil {
		t.Fatal("head 未证时迟到行不得误充 epoch accrued——应 nil")
	}
	if reconL.RowsSubtracted != 5 {
		t.Fatalf("rows_subtracted=%d want 5（迟到行仍计入扣减面证据）",
			reconL.RowsSubtracted)
	}

	// 案②系统性隔行缺段——按时间序留 post 行 00:01/02:01/04:02/
	// 06:04（每隔一行缺）+pre 锚点：相邻间隔≈120min×3——旧
	// median 自适应阈=max(90,1.5×~121min)≈181min 会全放行（循环
	// 证据病），90min 硬上限→首个 mid_gap 即 unproven
	keepTs := []time.Time{
		mustTime("2026-12-10T00:01:15+00:00"),
		mustTime("2026-12-10T02:01:26+00:00"),
		mustTime("2026-12-10T04:02:06+00:00"),
		mustTime("2026-12-10T06:04:02+00:00"),
	}
	everyOther := []LendingHistoryRow{}
	for _, r := range dogeRows() {
		keep := !r.TS.After(reconEpoch) // pre 锚点恒保留
		for _, k := range keepTs {
			keep = keep || r.TS.Equal(k)
		}
		if keep {
			everyOther = append(everyOther, r)
		}
	}
	reconE, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, everyOther, reconEpoch, "DOGE", "t", zeroFlow())
	if err != nil {
		t.Fatalf("隔行案应 recon 非 error: %v", err)
	}
	if reconE.PrincipalQtyProven || reconE.EpochPrincipalQty != nil {
		t.Fatal("系统性隔行缺段应 unproven——阈值不得随缺段自我放宽")
	}
	if !strings.Contains(reconE.PrincipalUnprovenRsn, "mid_gap_") {
		t.Fatalf("unproven 原因=%q want mid_gap", reconE.PrincipalUnprovenRsn)
	}
	// 首行 00:01 仍是真 epoch 边界行（head 已证）——accrued
	// 证据面保留；mid 缺段只废本金精确值
	if reconE.EpochAccruedQty == nil ||
		reconE.EpochAccruedQty.Cmp(RatMust("0.00001146")) != 0 {
		t.Fatal("mid 缺段案首行 accrued 证据面应保留")
	}

	// 案③无 pre-epoch 锚点——剔除全部 ts≤epoch 行（23:01:34 与
	// FIX2 新增 R₋₂ 22:01:45 同属 pre 面），全 post：
	// epoch 边界无证→unproven，accrued 同废
	noAnchor := []LendingHistoryRow{}
	for _, r := range dogeRows() {
		if r.TS.After(reconEpoch) {
			noAnchor = append(noAnchor, r)
		}
	}
	reconN, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, noAnchor, reconEpoch, "DOGE", "t", zeroFlow())
	if err != nil {
		t.Fatalf("无锚点案应 recon 非 error: %v", err)
	}
	if reconN.PrincipalQtyProven || reconN.EpochPrincipalQty != nil {
		t.Fatal("无 pre-epoch 锚点应 unproven")
	}
	if !strings.Contains(reconN.PrincipalUnprovenRsn, "no_pre_epoch_anchor") {
		t.Fatalf("unproven 原因=%q want no_pre_epoch_anchor",
			reconN.PrincipalUnprovenRsn)
	}
	if reconN.EpochAccruedQty != nil || !reconN.LastPreEpochAnchorTS.IsZero() {
		t.Fatal("无锚点案 accrued 应 nil 且锚点证据面应零值")
	}
}

// TestEarnReconRowIdentityGate CTO 四轮补①——行证据身份闸：
// asset 必填靶、每行 CCY 强制一致（异币混行/缺 ccy 行=输入
// 污染显式拒）、同 ts 重复行=分页重叠双扣险 fail-closed、
// evidenceRef 必填（行证据源锚缺席不得重建）。
func TestEarnReconRowIdentityGate(t *testing.T) {
	// 案a：异币混行——dogeRows 中一行 CCY 改 FIL→显式拒
	mixed := dogeRows()
	mixed[2].CCY = "FIL"
	if _, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, mixed, reconEpoch,
		"DOGE", "t", zeroFlow()); err == nil {
		t.Fatal("异币混行应拒——ccy 与 asset 不一致")
	}
	// 案b：行 ccy 缺席→显式拒
	noCCY := dogeRows()
	noCCY[0].CCY = ""
	if _, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, noCCY, reconEpoch,
		"DOGE", "t", zeroFlow()); err == nil {
		t.Fatal("行 ccy 缺席应拒——行级资产身份必填")
	}
	// 案c：同 ts 重复行（分页重叠）→显式拒防双扣
	dup := append(dogeRows(), dogeRows()[0])
	if _, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, dup, reconEpoch,
		"DOGE", "t", zeroFlow()); err == nil {
		t.Fatal("同 ts 重复行应拒——分页重叠双扣险")
	}
	// 案d：evidenceRef 空/空白→显式拒（行证据源锚必填）
	for _, ev := range []string{"", "   "} {
		if _, err := ReconstructEarnEpochPrincipal(
			RatMust("295.40620018"), reconCutoff, dogeRows(), reconEpoch,
			"DOGE", ev, zeroFlow()); err == nil {
			t.Fatalf("evidenceRef=%q 应拒——行证据源锚必填", ev)
		}
	}
	// 案e：asset 空→显式拒（币种一致性闸无靶）
	if _, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, dogeRows(), reconEpoch,
		"", "t", zeroFlow()); err == nil {
		t.Fatal("asset 空应拒")
	}
	// 反向锚：asset 大小写/空白归一——" doge " 与 "DOGE" 行一致
	recon, err := ReconstructEarnEpochPrincipal(
		RatMust("295.40620018"), reconCutoff, dogeRows(), reconEpoch,
		" doge ", "t", zeroFlow())
	if err != nil {
		t.Fatalf("asset 归一应过: %v", err)
	}
	if !recon.PrincipalQtyProven {
		t.Fatal("归一 asset 下真行锚应 proven")
	}
}

// TestEarnReconClosureProbeMatrix FIX §4.3/P0–P10 全量回归——
// COS 六轮探针案转正为仓内回归：proven 只能由 R1 前向锚闭环
// 对拍产生（|P_back−R1.Amt|≤tol），声明面（ZeroFlowVerified/
// Flows）只是待验输入——P1–P10 缺陷输入全须 unproven/error，
// EpochPrincipalQty=nil 禁精确值。
func TestEarnReconClosureProbeMatrix(t *testing.T) {
	inv := "7301.2087142" // okx_inventory_20261210T0635Z savings USDT amt
	type probe struct {
		name   string
		inv    string
		rows   []LendingHistoryRow
		cutoff time.Time
		flow   EarnFlowCheck
		wantOK bool   // true=应 proven
		wantRS string // unproven 时原因子串（""=不校验）
		wantEr bool   // true=应 error（行级拒）
	}
	dropLast := func() []LendingHistoryRow {
		r := usdtRows()
		return r[1:] // usdtRows[0]=06:05:29 尾行（降序原序——去掉它）
	}
	negEarnRows := func() []LendingHistoryRow {
		r := usdtRows()
		for i := range r {
			if r[i].TS.Equal(mustTime("2026-12-10T03:07:30Z")) {
				r[i].Earnings = RatMust("-5")
			}
		}
		return r
	}
	oneFlow := EarnFlowCheck{Flows: usdtSubFlow().Flows[:1],
		FlowEvidenceRef: "fin_venue_bill type75 partial"}
	revFlow := EarnFlowCheck{
		Flows: []EarnPrincipalFlow{
			{Asset: "USDT", TS: mustTime("2026-12-10T02:18:05Z"),
				Direction: EarnFlowOut, Qty: RatMust("52.67683134"),
				FlowKey: "ab-105943121186", EvidenceRef: "bill-ev-1186"},
			{Asset: "USDT", TS: mustTime("2026-12-10T02:18:08Z"),
				Direction: EarnFlowOut, Qty: RatMust("66.22742275"),
				FlowKey: "ab-105943122699", EvidenceRef: "bill-ev-2699"},
		}, FlowEvidenceRef: "fin_venue_bill type75 reversed"}
	wrongAmt := EarnFlowCheck{
		Flows: []EarnPrincipalFlow{
			{Asset: "USDT", TS: mustTime("2026-12-10T02:18:05Z"),
				Direction: EarnFlowIn, Qty: RatMust("52.67683134"),
				FlowKey: "ab-105943121186", EvidenceRef: "bill-ev-1186"},
			{Asset: "USDT", TS: mustTime("2026-12-10T02:18:08Z"),
				Direction: EarnFlowIn, Qty: RatMust("62.22742275"),
				FlowKey: "ab-105943122699", EvidenceRef: "bill-ev-2699"},
		}, FlowEvidenceRef: "fin_venue_bill type75 wrong-amt"}
	// P4 type130/131 划转腿与 type75/76 申购腿同经济流双报——
	// FlowKey 各异（划转腿 venue 键）→净额双计→闭环断
	doubleLeg := EarnFlowCheck{
		Flows: []EarnPrincipalFlow{
			{Asset: "USDT", TS: mustTime("2026-12-10T02:18:05Z"),
				Direction: EarnFlowIn, Qty: RatMust("52.67683134"),
				FlowKey: "ab-105943121186", EvidenceRef: "bill-ev-1186"},
			{Asset: "USDT", TS: mustTime("2026-12-10T02:18:05Z"),
				Direction: EarnFlowIn, Qty: RatMust("52.67683134"),
				FlowKey: "type130-transfer-105943121050", EvidenceRef: "bill-ev-t130"},
			{Asset: "USDT", TS: mustTime("2026-12-10T02:18:08Z"),
				Direction: EarnFlowIn, Qty: RatMust("66.22742275"),
				FlowKey: "ab-105943122699", EvidenceRef: "bill-ev-2699"},
			{Asset: "USDT", TS: mustTime("2026-12-10T02:18:08Z"),
				Direction: EarnFlowIn, Qty: RatMust("66.22742275"),
				FlowKey: "type131-transfer-105943122565", EvidenceRef: "bill-ev-t131"},
		}, FlowEvidenceRef: "fin_venue_bill double-leg"}
	// P5 同一 bill 两种 ref 写法→canonical FlowKey 相同→去重显式拒
	dupKey := EarnFlowCheck{
		Flows: []EarnPrincipalFlow{
			{Asset: "USDT", TS: mustTime("2026-12-10T02:18:05Z"),
				Direction: EarnFlowIn, Qty: RatMust("52.67683134"),
				FlowKey: "ab-105943121186", EvidenceRef: "bill-ev-1186"},
			{Asset: "USDT", TS: mustTime("2026-12-10T02:18:05Z"),
				Direction: EarnFlowIn, Qty: RatMust("52.67683134"),
				FlowKey: "ab-105943121186", EvidenceRef: "bill-ev-1186"}, // 同经济键重报
		}, FlowEvidenceRef: "fin_venue_bill dup-key"}
	probes := []probe{
		{"P0 真值(真inventory+两笔真流)", inv, usdtRows(), reconCutoff, usdtSubFlow(), true, "", false},
		{"P1 错锚 inventory=06:05行amt", "7301.1803054741155594", usdtRows(), reconCutoff, usdtSubFlow(), false, "closure_break", false},
		{"P2 零流谎报(行内有118.9跳变)", inv, usdtRows(), reconCutoff, zeroFlow(), false, "closure_break", false},
		{"P3 漏一笔流", inv, usdtRows(), reconCutoff, oneFlow, false, "closure_break", false},
		{"P4 type130/131 双腿同经济流", inv, usdtRows(), reconCutoff, doubleLeg, false, "closure_break", false},
		{"P5 同 bill 重复 FlowKey", inv, usdtRows(), reconCutoff, dupKey, false, "", true},
		{"P6 方向填反(申购报out)", inv, usdtRows(), reconCutoff, revFlow, false, "closure_break", false},
		{"P7 数额错位", inv, usdtRows(), reconCutoff, wrongAmt, false, "closure_break", false},
		{"P8 尾行缺失(earnings漏扣)", inv, dropLast(), reconCutoff, usdtSubFlow(), false, "closure_break", false},
		{"P9 inventory/cutoff 错配读数", "7301.22281234", usdtRows(), reconCutoff, usdtSubFlow(), false, "closure_break", false},
		{"P10 行earnings为负", inv, negEarnRows(), reconCutoff, usdtSubFlow(), false, "", true},
	}
	for _, p := range probes {
		recon, err := ReconstructEarnEpochPrincipal(
			RatMust(p.inv), p.cutoff, p.rows, reconEpoch, "USDT", "matrix", p.flow)
		if p.wantEr {
			if err == nil {
				t.Fatalf("%s: 应 error 拒（行级/声明级缺陷）", p.name)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: Reconstruct err=%v", p.name, err)
		}
		if p.wantOK {
			if !recon.PrincipalQtyProven || recon.EpochPrincipalQty == nil {
				t.Fatalf("%s: 应 proven 得 unproven rsn=%s", p.name, recon.PrincipalUnprovenRsn)
			}
			if recon.EpochPrincipalQty.Cmp(RatMust("7182.20557265")) != 0 {
				t.Fatalf("%s: principal=%s want 7182.20557265",
					p.name, RatDecimal(recon.EpochPrincipalQty, 12))
			}
			if recon.ForwardAnchorTS.IsZero() || recon.ForwardAnchorAmt == nil ||
				recon.ClosureDiff == nil || recon.ClosureTol == nil {
				t.Fatalf("%s: 闭环留痕字段缺席 %+v", p.name, recon)
			}
			continue
		}
		if recon.PrincipalQtyProven || recon.EpochPrincipalQty != nil {
			t.Fatalf("%s: 缺陷输入 proven=true qty=%v——闭环失守",
				p.name, recon.EpochPrincipalQty)
		}
		if p.wantRS != "" && !strings.Contains(recon.PrincipalUnprovenRsn, p.wantRS) {
			t.Fatalf("%s: rsn=%q want 含 %q", p.name, recon.PrincipalUnprovenRsn, p.wantRS)
		}
	}
}

// TestEarnReconJSONTimezoneCanonical FIX §6 回归——同一瞬时
// UTC 与 +08:00 输入→earn_recon JSON 同字节（snapshot_hash 不
// 得随时区漂移）。
func TestEarnReconJSONTimezoneCanonical(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	shift := func(rows []LendingHistoryRow) []LendingHistoryRow {
		out := make([]LendingHistoryRow, len(rows))
		copy(out, rows)
		for i := range out {
			out[i].TS = out[i].TS.In(cst)
		}
		return out
	}
	reconUTC, err := ReconstructEarnEpochPrincipal(
		RatMust("7301.2087142"), reconCutoff, usdtRows(), reconEpoch,
		"USDT", "tz", usdtSubFlow())
	if err != nil {
		t.Fatalf("Reconstruct UTC: %v", err)
	}
	reconCST, err := ReconstructEarnEpochPrincipal(
		RatMust("7301.2087142"), reconCutoff.In(cst), shift(usdtRows()),
		reconEpoch.In(cst), "USDT", "tz", usdtSubFlow())
	if err != nil {
		t.Fatalf("Reconstruct CST: %v", err)
	}
	b1, err1 := json.Marshal(reconUTC)
	b2, err2 := json.Marshal(reconCST)
	if err1 != nil || err2 != nil {
		t.Fatalf("marshal: %v / %v", err1, err2)
	}
	if string(b1) != string(b2) {
		t.Fatalf("earn_recon JSON 时区漂移:\nUTC=%s\nCST=%s", b1, b2)
	}
}
