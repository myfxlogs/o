// perfnav_earnrecon.go —— O-100003 B2 Earn epoch recon 接线面：
// official strike 的 Earn 腿不走裸库存 amt——逐 ccy 产
// lending-history 行+bills 本金流扫描→ReconstructEarnEpochPrincipal
// （O-99995 八轮 FIX2 闭环实现）→principal(+accrual) 成对腿，
// EarnRecon 随 input earn_recon jsonb 落账。读败/重建错=
// MissingLeg 显式列 fail-closed，禁裸库存腿冒充 recon 面
// （earn_gate 组级闸：组内恰一非应计腿+应计腿 canonical 同
// recon——库存腿与 recon 腿同组并存=违例拒）。
//
// 腿键形：earn_principal:<ccy>=epoch 本金腿（AssetQty=
// recon.EpochPrincipalQty，unproven=nil→闸拒）；
// earn_accrual:<ccy>=SrcEarnAccrual 应计腿（AssetQty=
// EpochAccruedQty>0 时才产）。intraday shadow 面不走本件——
// shadow 读 earn_bal 裸库存腿（earnReconGates 对 intraday 豁免）。
package main

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"time"

	"o/internal/ledger/perfnav"
)

// perfnavEarnOfficialLegs official 面 Earn 腿集——rows=earnBal
// 活读原值行（amt 原串）；cutoff=库存读数时点（inventoryTS——
// lending 行 ts>cutoff=读数后结算不入本快照，先滤后证）；
// epoch=navDate 日界（official StrikeTS 钉死同值）。
// 返回腿集（principal+accrual 对）——失败腿走 addMiss 显式列。
func (c coreService) perfnavEarnOfficialLegs(ctx context.Context,
	navDate, cutoff time.Time, rows []okxEarnBal,
	scopeFn perfnav.ScopeFunc, pxFn perfnav.PriceFunc,
	addMiss func(accountID, reason string)) []perfnav.InputLeg {

	legs := make([]perfnav.InputLeg, 0, len(rows)*2)
	for _, r := range rows {
		ccy := strings.ToUpper(strings.TrimSpace(r.Ccy))
		qty, err := perfnav.ParseRat(strings.TrimSpace(r.Amt))
		if err != nil || qty == nil {
			addMiss("okx:earn", fmt.Sprintf("earn_recon:amt_parse_failed:%s amt=%q", ccy, r.Amt))
			continue
		}
		if qty.Sign() == 0 {
			continue // 零余额=无仓——不产腿不产 recon（无经济面）
		}
		recon, err := c.perfnavEarnRecon(ctx, navDate, cutoff, ccy, qty)
		if err != nil {
			addMiss("okx:earn", "earn_recon:"+err.Error())
			continue
		}
		sv := perfnav.ScopeView{}
		if scopeFn != nil {
			sv = scopeFn("okx:earn")
		}
		st := sv.State
		if !sv.Registered {
			st = perfnav.ScopePending
		}
		priceUSD, priceSrc := perfnavEarnPrice(ccy, pxFn)
		mkLeg := func(sourceType perfnav.SourceType, legKey string,
			assetQty *big.Rat) perfnav.InputLeg {
			return perfnav.InputLeg{
				Venue: "okx", AccountID: "okx:earn", Asset: ccy,
				AssetQty: assetQty, PriceUSD: priceUSD, PriceSource: priceSrc,
				SourceType: sourceType, SourceTS: cutoff,
				LegKey: legKey, ScopeState: st,
				ValuationModel: perfnav.ValSpotMark, Confidence: perfnav.ConfMedium,
				ScopeDeployable: sv.Deployable && st == perfnav.ScopeActive,
				EvidenceRef:     recon.EvidenceRef,
			}
		}
		// 本金腿——AssetQty 绑 recon.EpochPrincipalQty（unproven=nil
		// →腿级闸 earn_principal_qty_mismatch+unproven 双因拒）。
		principal := mkLeg(perfnav.SrcVenueAPI, "earn_principal:"+ccy,
			recon.EpochPrincipalQty)
		if principal.AssetQty == nil {
			// unproven 面腿 qty=库存读数原值仅审计面（计费面已被
			// 闸拒）——asset_qty NOT NULL 列+审计可读双保。
			principal.AssetQty = new(big.Rat).Set(qty)
		}
		principal.EarnRecon = recon
		legs = append(legs, principal)
		// 应计腿——EpochAccruedQty>0 才产（组级闸：accrued>0 缺
		// 应计腿=pairing_broken；=0/nil 无应计面不产腿）。
		if recon.EpochAccruedQty != nil && recon.EpochAccruedQty.Sign() > 0 {
			accrual := mkLeg(perfnav.SrcEarnAccrual, "earn_accrual:"+ccy,
				recon.EpochAccruedQty)
			accrual.EarnRecon = recon
			legs = append(legs, accrual)
		}
	}
	return legs
}

// perfnavEarnRecon 单 ccy epoch recon——lending-history 行归一+
// cutoff 过滤→bills 本金流扫描（证据行落 ops_event）→
// ReconstructEarnEpochPrincipal 闭环。返回 recon（proven 与否
// 由闭环裁决——unproven recon 照常回传由腿级闸拒，证据随
// jsonb 落账自带对拍面）。
func (c coreService) perfnavEarnRecon(ctx context.Context,
	epochTS, cutoff time.Time, ccy string, inventoryQty *big.Rat) (*perfnav.EarnEpochRecon, error) {
	if c.perfnavReads.lendingHist == nil {
		return nil, fmt.Errorf("read_absent:lending_history")
	}
	if c.perfnavReads.assetBills == nil {
		return nil, fmt.Errorf("read_absent:asset_bills")
	}
	// ① lending-history 行拉取——ccy 服务端过滤+limit=100
	// （hourly 结算≈4 天窗——锚链需 E−2h 起 ~7 行必覆盖）。
	lrows, err := c.perfnavReads.lendingHist(ctx, ccy, 0, 0, 100)
	if err != nil {
		return nil, fmt.Errorf("lending_history_read:%s", err)
	}
	// ② 行归一+cutoff 过滤——ts>cutoff=库存读数后结算行不入本
	// 快照（forensics 实证 cutoff 语义——混入=本金系统性低估）；
	// 过滤计数进 evidenceRef 留机器可读证据。
	var filtered int
	hrows := make([]perfnav.LendingHistoryRow, 0, len(lrows))
	for _, lr := range lrows {
		ts := time.UnixMilli(lr.TsMs).UTC()
		if ts.After(cutoff) {
			filtered++
			continue
		}
		amt, aerr := perfnav.ParseRat(strings.TrimSpace(lr.Amt))
		ear, eerr := perfnav.ParseRat(strings.TrimSpace(lr.Earnings))
		if aerr != nil || eerr != nil || amt == nil || ear == nil {
			return nil, fmt.Errorf("lending_row_parse:%s ts=%s amt=%q earn=%q",
				ccy, ts.Format(time.RFC3339), lr.Amt, lr.Earnings)
		}
		var rate *big.Rat
		if rs := strings.TrimSpace(lr.Rate); rs != "" {
			rate, _ = perfnav.ParseRat(rs) // rate 证据面——解析败不阻断
		}
		hrows = append(hrows, perfnav.LendingHistoryRow{
			CCY: lr.Ccy, TS: ts, Amt: amt, Earnings: ear, Rate: rate})
	}
	// ③ bills 本金流扫描——窗=(epoch,cutoff]，type75=in/76=out，
	// 130/131 划转显式排除；完备性证据行落 ops_event（CTO④
	// 双层：摘要行+scan.flowEvidenceRef hash 明细锚）。
	scan, err := perfnav.ScanEarnPrincipalBills(ctx,
		c.perfnavReads.assetBills, ccy, epochTS, cutoff)
	if err != nil {
		return nil, fmt.Errorf("bill_scan:%s", err)
	}
	evidenceRef := fmt.Sprintf(
		"okx:lending-history+asset/bills ccy=%s cutoff=%s rows=%d filtered=%d",
		ccy, cutoff.UTC().Format(time.RFC3339), len(hrows), filtered)
	perfnavFlowEvidenceB2(ctx, c.pool, epochTS, ccy, evidenceRef, scan)
	// ④ O-99995 闭环——声明面=scan.FlowCheck()（零流/逐流明细+
	// 集合级 FlowEvidenceRef 同证据锚）。
	recon, err := perfnav.ReconstructEarnEpochPrincipal(
		inventoryQty, cutoff, hrows, epochTS, ccy, evidenceRef, scan.FlowCheck())
	if err != nil {
		return nil, fmt.Errorf("reconstruct:%s", err)
	}
	return recon, nil
}

// perfnavEarnPrice Earn 腿计价——usdPeg=1 锚定，余走 px 件
// （同 CollectEarnLegs 口径——价缺=PriceUSD nil 由闸面列示）。
func perfnavEarnPrice(ccy string, pxFn perfnav.PriceFunc) (*big.Rat, string) {
	if perfnav.UsdPegAsset(ccy) {
		return big.NewRat(1, 1), "usd_par"
	}
	if pxFn != nil {
		if q, ok := pxFn("okx", "okx:earn", ccy); ok {
			return q.Px, q.Source
		}
	}
	return nil, ""
}
