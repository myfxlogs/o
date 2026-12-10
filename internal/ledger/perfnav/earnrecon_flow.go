package perfnav

import (
	"fmt"
	"math/big"
	"strings"
)

// earnrecon_flow.go —— Earn epoch 本金流逐流核验（CTO 四轮②
// +五轮裁定拆件：净额+单 ref 不满足，须逐流 asset/ts/
// direction/qty/evidence_ref 结构；净额仅派生且与明细合计
// 一致；USDT 118.90425409 实证=bill 链两笔同向申购，申购
// 时刻≠lending-history 结算行时刻）。

// resolveEarnFlows 逐流本金流核验+净额派生（CTO 四轮②裁定）：
//   - 每流 asset=目标币种/ts 非零/direction∈{in,out}/qty>0/
//     evidence_ref 非空——缺一=输入污染显式拒；
//   - 净额仅派生=Σin−Σout——手喂 NetPrincipalFlow 无明细=不
//     充分证据显式拒；NetPrincipalFlow 非 nil 时须=派生净额
//     （不一致=输入矛盾显式拒）；
//   - ZeroFlowVerified 与逐流明细互斥——并存=输入矛盾显式拒；
//   - proven=零流核验（须集合级证据锚）∨ 明细非空（逐流锚
//     已在校验层保证）。
func resolveEarnFlows(flow EarnFlowCheck, asset string) (net *big.Rat, proven bool, err error) {
	for i, f := range flow.Flows {
		fa := strings.ToUpper(strings.TrimSpace(f.Asset))
		if fa == "" {
			return nil, false, fmt.Errorf("perfnav: earn recon flow[%d] asset 缺席——逐流币种身份必填", i)
		}
		if fa != asset {
			return nil, false, fmt.Errorf("perfnav: earn recon flow[%d] asset=%s 与 recon asset=%s 不一致——异币流显式拒", i, f.Asset, asset)
		}
		if f.TS.IsZero() {
			return nil, false, fmt.Errorf("perfnav: earn recon flow[%d] ts 零值——流时点必填", i)
		}
		if f.Direction != EarnFlowIn && f.Direction != EarnFlowOut {
			return nil, false, fmt.Errorf("perfnav: earn recon flow[%d] direction=%q 非 in|out", i, f.Direction)
		}
		if f.Qty == nil || f.Qty.Sign() <= 0 {
			return nil, false, fmt.Errorf("perfnav: earn recon flow[%d] qty 非正/nil——本金量必填", i)
		}
		if strings.TrimSpace(f.EvidenceRef) == "" {
			return nil, false, fmt.Errorf("perfnav: earn recon flow[%d] evidence_ref 缺席——逐流证据锚必填", i)
		}
		if net == nil {
			net = new(big.Rat)
		}
		signed := new(big.Rat).Set(f.Qty)
		if f.Direction == EarnFlowOut {
			signed.Neg(signed)
		}
		net.Add(net, signed)
	}
	if flow.ZeroFlowVerified && len(flow.Flows) > 0 {
		return nil, false, fmt.Errorf("perfnav: earn recon flow 矛盾——zero_verified 与逐流明细并存")
	}
	if flow.NetPrincipalFlow != nil {
		if len(flow.Flows) == 0 {
			return nil, false, fmt.Errorf("perfnav: earn recon flow 净额 %s 无逐流明细——净额+单ref不充分证据显式拒",
				RatDecimal(flow.NetPrincipalFlow, 18))
		}
		if net == nil || net.Cmp(flow.NetPrincipalFlow) != 0 {
			return nil, false, fmt.Errorf("perfnav: earn recon flow 净额 %s 与明细派生 %s 不一致——输入矛盾显式拒",
				RatDecimal(flow.NetPrincipalFlow, 18), RatDecimal(net, 18))
		}
	}
	proven = (flow.ZeroFlowVerified && flow.FlowEvidenceRef != "") || len(flow.Flows) > 0
	return net, proven, nil
}
