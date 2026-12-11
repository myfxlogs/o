// sizing.go —— 平仓目标量量纲消歧+venue 现读对齐（T-0419 自 facts.go 拆件——行数棘轮）。
package guard

import (
	"context"
	"math"
	"strings"

	"o/internal/mt5"
	"o/internal/platform/legset"
)

// closeWant 平仓目标量（下单方言量纲消歧——T-0419 根修：开腿 sz 量纲随
// sz_unit 漂移〔quote=美元额〕，裸拷当 base 发=错平——生产实证 24.99 美元额
// 只清 1.3% 币量）：
//
//	SWAP=sz 张数；sz_unit=lot=sz 手数（T-0145 mt5——qty_base 是币量面值
//	换算非下单方言，禁当手数发）；qty_base>0=venue 实填币量（唯一真源）；
//	sz_unit=base=sz；quote 腿 qty_base 缺/量纲未消歧=(0,false)——
//	sizedCloseLegs 备源 venue 余额实查（钦定「读腿/读持仓余额」双径），
//	美元额禁当 base 卖。
func (l leg) closeWant() (float64, bool) {
	if legset.IsSwapInst(l.inst) {
		return l.sz, true
	}
	if l.szUnit == "lot" {
		return l.sz, true // T-0145：mt5 手数量纲——sz=下单手数=平仓手数同方言
	}
	if l.qtyBase > 0 {
		return l.baseQtyNet(l.qtyBase), true
	}
	if l.szUnit == "base" {
		return l.baseQtyNet(l.sz), true
	}
	return 0, false
}

// baseQtyNet 基币计费现货腿的实收量净额化（O-100010——venue 对级 fee
// 币异构实证：OKB/SATS-USDT=USDT 计费实收=qtyBase 全额；BTC/ETH/CORE/
// VVV-USDT=基币计费实收=qtyBase+fee（fee 负=扣）——毛量当平仓量=超卖
// fee 额挪用共享池。feeCcy==inst 基币段（'-' 前段）才生效；合约腿
// （SWAP/datedFUT）结算币非基币、quote 计费腿 feeCcy≠基币段=零扰动）。
func (l leg) baseQtyNet(q float64) float64 {
	if legset.IsContractInst(l.inst) || l.feeCcy == "" {
		return q
	}
	if base, _, ok := strings.Cut(l.inst, "-"); ok && l.feeCcy == base {
		return q + l.fee
	}
	return q
}

// VenueSizer 平仓量 venue 现读面（cmd 装配注入——guard 不识 venue 方言）。
// D-0008 钦定径（canon cex-close-sz-fee-in-base）：再操作量从 venue 实况推
// ——现货平仓量=availBal（taker 费基准币内扣致实持<委托）、合约=posCcy 张数； 禁抄腿行委托量。读败=fail-closed 不构平仓腿。
type VenueSizer interface {
	SpotAvailBal(ctx context.Context, instID string) (float64, error)
	ContractPos(ctx context.Context, instID string) (float64, error) // 净持仓张数 abs
	LotSz(ctx context.Context, instID string) (float64, error)       // 数量步长
}

// alignCloseSz 平仓量对齐：min(腿记录, venue 实读) 按 lotSz 网格向下取整； 对齐后≤0=false（fail-closed 不发残量单）。
func alignCloseSz(want, avail, lotSz float64) (float64, bool) {
	sz := math.Min(want, avail)
	if lotSz > 0 {
		sz = math.Floor(sz/lotSz+1e-9) * lotSz
	}
	if sz <= 0 {
		return 0, false
	}
	return sz, true
}

// settledLeg 外部已结腿（工单#21745）：venue 实读对齐零=币/仓已不在场
// （residual_clear 外扫/外部移动等外因清场）——非读败，fail-closed 死锁
// 的正解是「不构平腿+残量挂账」非整单锁死。avail=实读残量、want=腿账
// 目标量（SzKnown=false 时=avail 备源同值）。
type settledLeg struct {
	idx    int
	venue  string
	instID string
	avail  float64
	want   float64
}

// sizedCloseLegs 反向腿 venue 实读定量（T-0046 ②根修）——读败/sizer 缺/
// lotSz 败=fail-closed 整单拒（不发半仓平仓）；腿 venue 实读对齐零=
// settledLeg 出列+对应槽清空（幸存腿由调用侧前置归并——execwiring
// Legs[1]==""→单腿径契约位）。
// T-0145 venue 路由：腿按 Venue 分派现读件（跨 venue 双腿——mt5 腿走
// Mt5Sizer OpenedOrders 实读手数；venue 无路由=fail 不开非默认错 venue 件）。
func (w *Warden) sizedCloseLegs(ctx context.Context, cls [2]CloseLeg) ([2]CloseLeg, []settledLeg, bool) {
	var settled []settledLeg
	for i, cl := range cls {
		if cl.InstID == "" {
			continue // 单腿仓空槽（棒5c——方向族 reverse 一腿一空）
		}
		szr := w.sizerFor(cl.Venue)
		if szr == nil {
			return cls, nil, false // venue 现读面缺席=禁发（跨 venue 无兜底——错 venue 件=错读量）
		}
		var avail float64
		var err error
		if mt5.IsCfdProtoVenue(ctx, w.pool, cl.Venue) || legset.IsContractInst(cl.InstID) { // O-37449：cfd 类全族 CFD 腿 ContractPos 径；升件#52170 合约类谓词单源(SWAP∪datedFUT)
			avail, err = szr.ContractPos(ctx, cl.InstID)
		} else {
			avail, err = szr.SpotAvailBal(ctx, cl.InstID)
		}
		if err != nil {
			return cls, nil, false
		}
		lot, err := szr.LotSz(ctx, cl.InstID)
		if err != nil {
			return cls, nil, false
		}
		// T-0419：腿账不可定（SzKnown=false——quote 腿 qty_base 缺/量纲未消歧）
		// →目标量备源=venue 余额实查（钦定双径之「读持仓余额」）；腿账可定
		// =min(腿实得,venue 实余) 双界对齐。美元额绝不当 base 发。
		want := cl.Sz
		if !cl.SzKnown {
			want = avail
		}
		sz, ok := alignCloseSz(want, avail, lot)
		if !ok {
			settled = append(settled, settledLeg{idx: i, venue: cl.Venue, instID: cl.InstID, avail: avail, want: want})
			cls[i] = CloseLeg{} // 外结腿清空槽——不构平腿（残量由 noteSettledLeg 挂账）
			continue
		}
		cls[i].Sz = sz
		cls[i].SzKnown = true
	}
	return cls, settled, true
}

// AttachVenueSizer 挂 venue 路由现读面（T-0145——跨 venue 双腿按腿 venue 分派；
// 同 venue 重复挂=后覆前幂等）。w.sizer=okx 默认兜底（未挂路由的 venue）。
func (w *Warden) AttachVenueSizer(venue string, s VenueSizer) {
	if w.sizers == nil {
		w.sizers = map[string]VenueSizer{}
	}
	w.sizers[venue] = s
}

// sizerFor 腿 venue 路由现读件（T-0145）：venue 路由在册=专用件；okx/空=
// 默认 w.sizer 兜底（单 venue 仓不变行为）；外 venue 无专用件=nil
// fail-closed（错 venue 件=错读量——binance 腿抄 okx sizer=异 venue 误读）。
func (w *Warden) sizerFor(venue string) VenueSizer {
	if s, ok := w.sizers[venue]; ok && s != nil {
		return s
	}
	if venue == "okx" || venue == "" {
		return w.sizer
	}
	return nil
}
