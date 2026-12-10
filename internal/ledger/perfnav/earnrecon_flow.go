package perfnav

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

// earnrecon_flow.go —— Earn epoch 本金流逐流核验（CTO 四轮②
// +五轮+六轮裁定拆件）：逐流 asset/ts/direction/qty/
// evidence_ref 五要素；净额仅派生=Σin−Σout 交叉校验；流 ts
// 只允许落在 (epochTS, inventoryCutoffTS] 本金窗内——窗外流
// 不属本 epoch 面，计入=错扣/错加回（CTO 六轮实证：epoch 前
// 申购误扣、cutoff 后赎回误加回）；evidence_ref 唯一防分页
// 双扣；PrincipalFlows canonical sort 保 hash 换序稳定。

// resolveEarnFlows 逐流本金流核验+净额派生+canonical 排序
// （CTO 四轮②+六轮裁定）：
//   - 每流 asset=目标币种/ts 非零/direction∈{in,out}/qty>0/
//     evidence_ref trim 后非空——缺一=输入污染显式拒；
//   - 流窗闸：epochTS < flow.ts <= cutoffTS——窗外流=非本
//     epoch 本金面，fail-closed 显式拒（collector 须先按窗
//     过滤并留机器可读过滤证据，禁静默混入）；
//   - evidence_ref 唯一——重复=分页/重试双扣险 fail-closed
//     显式拒；
//   - 净额仅派生=Σin−Σout——手喂 NetPrincipalFlow 无明细=不
//     充分证据显式拒；NetPrincipalFlow 非 nil 时须=派生净额
//     （不一致=输入矛盾显式拒）；
//   - ZeroFlowVerified 与逐流明细互斥——并存=输入矛盾显式拒；
//   - proven=零流核验（须集合级证据锚）∨ 明细非空（逐流锚
//     已在校验层保证）；
//   - 返回 flows=canonical 排序副本（TS→EvidenceRef→Direction
//     →Qty）——落 EarnEpochRecon.PrincipalFlows 后随
//     earn_recon jsonb+snapshot_hash 序列化，换序必同 hash。
func resolveEarnFlows(flow EarnFlowCheck, asset string, epochTS, cutoffTS time.Time) (net *big.Rat, flows []EarnPrincipalFlow, proven bool, err error) {
	seen := map[string]bool{}
	for i, f := range flow.Flows {
		fa := strings.ToUpper(strings.TrimSpace(f.Asset))
		if fa == "" {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] asset 缺席——逐流币种身份必填", i)
		}
		if fa != asset {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] asset=%s 与 recon asset=%s 不一致——异币流显式拒", i, f.Asset, asset)
		}
		if f.TS.IsZero() {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] ts 零值——流时点必填", i)
		}
		// 流窗闸（CTO 六轮①）：仅 (epochTS, cutoffTS] 本金窗内
		// 流可扣——epoch 前申购/赎回与 cutoff 后流均不属本
		// epoch 数量面；申购 bill 时刻≠结算行时刻但仍须落窗。
		if !f.TS.After(epochTS) || f.TS.After(cutoffTS) {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] ts=%s 窗外 (epoch=%s,cutoff=%s]——非本 epoch 本金面 fail-closed 拒",
				i, f.TS.UTC().Format("2006-01-02T15:04:05Z"),
				epochTS.UTC().Format("2006-01-02T15:04:05Z"),
				cutoffTS.UTC().Format("2006-01-02T15:04:05Z"))
		}
		if f.Direction != EarnFlowIn && f.Direction != EarnFlowOut {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] direction=%q 非 in|out", i, f.Direction)
		}
		if f.Qty == nil || f.Qty.Sign() <= 0 {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] qty 非正/nil——本金量必填", i)
		}
		evRef := strings.TrimSpace(f.EvidenceRef)
		if evRef == "" {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] evidence_ref 缺席/空白——逐流证据锚必填", i)
		}
		// flow 唯一性闸（CTO 六轮②）：evidence_ref=逐流稳定身份
		// ——重复=分页重叠/重试双扣险 fail-closed 显式拒。
		if seen[evRef] {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow[%d] evidence_ref=%q 重复——分页双扣险显式拒",
				i, evRef)
		}
		seen[evRef] = true
		if net == nil {
			net = new(big.Rat)
		}
		signed := new(big.Rat).Set(f.Qty)
		if f.Direction == EarnFlowOut {
			signed.Neg(signed)
		}
		net.Add(net, signed)
		fc := f
		fc.EvidenceRef = evRef // trim 后规范值入留痕面
		flows = append(flows, fc)
	}
	if flow.ZeroFlowVerified && len(flow.Flows) > 0 {
		return nil, nil, false, fmt.Errorf("perfnav: earn recon flow 矛盾——zero_verified 与逐流明细并存")
	}
	if flow.NetPrincipalFlow != nil {
		if len(flow.Flows) == 0 {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow 净额 %s 无逐流明细——净额+单ref不充分证据显式拒",
				RatDecimal(flow.NetPrincipalFlow, 18))
		}
		if net == nil || net.Cmp(flow.NetPrincipalFlow) != 0 {
			return nil, nil, false, fmt.Errorf("perfnav: earn recon flow 净额 %s 与明细派生 %s 不一致——输入矛盾显式拒",
				RatDecimal(flow.NetPrincipalFlow, 18), RatDecimal(net, 18))
		}
	}
	// canonical 排序（CTO 六轮③）——PrincipalFlows 落 earn_recon
	// jsonb+snapshot_hash，入参序不得影响序列化结果。
	sort.Slice(flows, func(i, j int) bool {
		a, b := flows[i], flows[j]
		if !a.TS.Equal(b.TS) {
			return a.TS.Before(b.TS)
		}
		if a.EvidenceRef != b.EvidenceRef {
			return a.EvidenceRef < b.EvidenceRef
		}
		if a.Direction != b.Direction {
			return a.Direction < b.Direction
		}
		return a.Qty.Cmp(b.Qty) < 0
	})
	proven = (flow.ZeroFlowVerified && strings.TrimSpace(flow.FlowEvidenceRef) != "") || len(flow.Flows) > 0
	return net, flows, proven, nil
}
