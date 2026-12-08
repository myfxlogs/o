// driftqty.go —— O-70650 delta_drift 腿量口径根修（生存级）：
//
// 病灶实证（position#293-295 收租长子三连 <15min 处决）：旧 imb=
// (n1−n2)/avg×1e4，n=腿 USD 名义**现价**（notionalNow=qty×tick 现价）——
// 价格/基差噪声直接入漂移量；OKB 两腿开仓价差 spot76.71/perp76.55 天生
// ~21bps>band20bps=出生即超标，15min 内市场正常呼吸必触杀。且
// fin_order_leg 腿量为开仓静态记录——旧指标对「成交/清扫/漏单」真漂移
// 结构性失明（量不变、价动即报失衡）。
//
// 新口径=腿量基量差分（价格/基差零入量）：
//
//	book  = 全体在仓仓腿账面符号化基量Σ（fin_order_leg 实填量→base 单位）；
//	venue = venue 现读取符号化基量Σ（ContractPosDir×ctVal / SpotAvailBal）；
//	relLoss_i = clamp((book_i−venue_i)/|book_i|,0,1) = 腿 i 池级缺失率
//	  （venue<book=腿量真损；venue>book=外部加仓/簿记未销——clamp 归零
//	  不杀：多余敞口非本仓病灶，归人面不归 guard）；
//	diffBps = |relLossA − relLossB|×1e4 = 对冲比破缺（两腿同比例损=
//	  仍对冲不杀；单边失=裸 delta 实锤）。
//	同 driftKey 多仓共享池=venue 净额天然合并——簿记期望同口径合并
//	才可对拍；池失衡时同池仓同判同杀（净额语义下正确——逐仓归属在
//	venue 合并仓上本不可分）。
//
// 判死链（facts.go driftKill）：基线播种（drift_open_bps）→
// band_eff=max(exec.hedge_band_bps, drift_band_mult×|基线|)→
// 幼仓宽赦（drift_min_age_min）→滞回确认（drift_confirm_s——失衡须
// 持续跨窗=不可逆证据，guard杀仓须 irreversible 同 79253 哲学）。
package guard

import (
	"context"
	"math"
	"strings"
	"time"

	"o/internal/mt5"
	"o/internal/platform/legset"
)

// driftKey 腿池键——venue 现读与台账期望同键域（同 inst 跨 venue=不同池）。
type driftKey struct {
	venue, inst string
}

// driftState 腿量漂移面缓存态（guard.go Warden 嵌入一件——行棘轮顶线
// 拆件先例同 emergencyState）：book/bookBad=本次 driftEval 池账快照
// （调用内建不跨拍——腿面逐拍重算防陈账）；venue=per-key TTL 现读缓存
// （guard.drift_venue_ttl_s 缺省 30s）；breach=diff>band 首见时刻
// （滞回确认窗计时——非 breach 拍清位，重启清零重计=保守向）。
type driftState struct {
	venue  map[driftKey]driftVenueEnt
	breach map[int64]time.Time
}

// driftVenueEnt venue 现读缓存元（TTL 粒度——事件拍高频不放大 venue API）。
type driftVenueEnt struct {
	qty float64
	ok  bool
	at  time.Time
}

// legSign 腿方向符号（buy/long=+1，sell/short=−1；不可辨=false）。
func legSign(side string) (float64, bool) {
	switch side {
	case "buy", "long":
		return 1, true
	case "sell", "short":
		return -1, true
	}
	return 0, false
}

// legBaseQty 腿账面基量幅值（base 币单位——价格/基差零入量）：
//
//	qty_base>0：sz_unit=contract→实填张数×ctVal（datedFUT T-0483 钦定形），
//	  余=币量直取（spot 盯市唯一真源同 notionalNow 径）；
//	sz_unit=base→sz；contract→sz×ctVal；quote/lot/未消歧=false——
//	量纲未消歧腿入漂移面=病灶重现面（禁估不杀——调用方按不可判跳判）。
func (w *Warden) legBaseQty(ctx context.Context, l leg) (float64, bool) {
	if l.qtyBase > 0 {
		if l.szUnit == "contract" {
			ct, ok := w.ctValOf(ctx, l.venue, l.inst)
			if !ok {
				return 0, false
			}
			return l.qtyBase * ct, true
		}
		return l.qtyBase, true
	}
	switch l.szUnit {
	case "base":
		return l.sz, true
	case "contract":
		ct, ok := w.ctValOf(ctx, l.venue, l.inst)
		if !ok {
			return 0, false
		}
		return l.sz * ct, true
	}
	return 0, false
}

// legSignedBase 腿账面符号化基量（base 单位带方向）。
func (w *Warden) legSignedBase(ctx context.Context, l leg) (float64, bool) {
	s, ok := legSign(l.side)
	if !ok {
		return 0, false
	}
	q, ok := w.legBaseQty(ctx, l)
	if !ok {
		return 0, false
	}
	return s * q, true
}

// spotShapedInst 现货形判（BASE-QUOTE 单段形——期权多段形/合约形不收；
// 合约形已由 IsContractInst 先滤，余下非单段形=不可判键入 bad 集）。
func spotShapedInst(inst string) bool {
	return !legset.IsContractInst(inst) && strings.Count(inst, "-") == 1
}

// driftBookPool 全体在仓腿账符号化基量池（state∉closed/orphaned 全枚举——
// closing/close_failed 仓腿仍计：venue 量未走簿记未销=真差非失衡；
// 单腿/零腿产品形腿照计——venue 池含其真实敞口）。返回 bad=不可判键集
// （现货空腿 venue 无对应面/期权形/量纲未消歧腿所在键——该键漂移面整体
// 弃判不估，防 undercount→假 relLoss 误杀同池仓）。
func (w *Warden) driftBookPool(ctx context.Context) (map[driftKey]float64, map[driftKey]bool, error) {
	rows, err := w.pool.Query(ctx, `
		SELECT l.venue, l.inst_id, l.side, l.sz, l.sz_unit, l.qty_base
		FROM fin_order_leg l
		JOIN fin_position p ON p.execution_id = l.execution_id
		WHERE p.state NOT IN ('closed','orphaned') AND l.state='filled'`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	book := map[driftKey]float64{}
	bad := map[driftKey]bool{}
	for rows.Next() {
		var l leg
		var su *string
		var qb *float64
		if err := rows.Scan(&l.venue, &l.inst, &l.side, &l.sz, &su, &qb); err != nil {
			return nil, nil, err
		}
		if su != nil {
			l.szUnit = *su
		}
		if qb != nil {
			l.qtyBase = *qb
		}
		k := driftKey{venue: l.venue, inst: l.inst}
		// 现货形键上 sell/short 腿=venue 无对应面（现货不可做空）——
		// 簿记负量 vs venue 正量恒不可比，该键整体弃判。
		if spotShapedInst(l.inst) && (l.side == "sell" || l.side == "short") {
			bad[k] = true
			continue
		}
		v, ok := w.legSignedBase(ctx, l)
		if !ok {
			bad[k] = true
			continue
		}
		book[k] += v
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return book, bad, nil
}

// venueKeyBase venue 现读取符号化基量（base 单位）：
//
//	合约腿（cfd proto∨IsContractInst）→signedPosSizer.ContractPosDir×ctVal
//	  ——abs 读面在 net/hedge 模式符号不可辨=禁估 false（fail-closed 跳判，
//	  错符号比=假失衡病灶重现面）；无 signedPosSizer 面=false；
//	现货形→SpotAvailBal 币量（avail 无符号=多头面——现货空腿键已在
//	  driftBookPool bad 集弃判，不入本径）；
//	sizer 缺席/读败/ctVal 缺=false（调用方 facts_missing 跳判不杀）。
func (w *Warden) venueKeyBase(ctx context.Context, key driftKey) (float64, bool) {
	sizer := w.sizerFor(key.venue)
	if sizer == nil {
		return 0, false
	}
	if mt5.IsCfdProtoVenue(ctx, w.pool, key.venue) || legset.IsContractInst(key.inst) {
		sd, ok := sizer.(signedPosSizer)
		if !ok {
			return 0, false // 无符号读面=符号不可辨——禁估 false 不 abs 猜
		}
		pos, err := sd.ContractPosDir(ctx, key.inst)
		if err != nil {
			return 0, false
		}
		ct, ok := w.ctValOf(ctx, key.venue, key.inst)
		if !ok {
			return 0, false
		}
		return pos * ct, true
	}
	if !spotShapedInst(key.inst) {
		return 0, false // 期权形等非现货非合约形——venue 面不可判
	}
	bal, err := sizer.SpotAvailBal(ctx, key.inst)
	if err != nil {
		return 0, false
	}
	return bal, true
}

// driftVenueQty venue 现读取（per-key TTL 缓存——guard.drift_venue_ttl_s
// 缺省 30s；读败同 TTL 缓存不放大 venue API 调用）。
func (w *Warden) driftVenueQty(ctx context.Context, key driftKey) (float64, bool) {
	ttl := 30.0
	if v, err := w.getF("guard.drift_venue_ttl_s"); err == nil && v > 0 {
		ttl = v
	}
	if e, ok := w.drift.venue[key]; ok && w.clock().Sub(e.at) < time.Duration(ttl*float64(time.Second)) {
		return e.qty, e.ok
	}
	q, ok := w.venueKeyBase(ctx, key)
	if w.drift.venue == nil {
		w.drift.venue = map[driftKey]driftVenueEnt{}
	}
	w.drift.venue[key] = driftVenueEnt{qty: q, ok: ok, at: w.clock()}
	return q, ok
}

// driftBookNow 本拍腿量池账（每 driftEval 直建——双腿仓每拍一次小
// 查询同 scanOnce 逐仓查询量级；不跨拍缓存防腿面陈账误判）。
func (w *Warden) driftBookNow(ctx context.Context) (map[driftKey]float64, map[driftKey]bool, bool) {
	book, bad, err := w.driftBookPool(ctx)
	if err != nil {
		w.rej.Inc("facts_missing")
		return nil, nil, false
	}
	return book, bad, true
}

// driftAux 漂移判实况载荷（facts/人读串原料——venue/book 实值可复核）。
type driftAux struct {
	diffBps            float64
	relLossA, relLossB float64 // 腿缺失率（0-1）
	bookA, bookB       float64 // 池级簿记期望基量（带符号）
	venueA, venueB     float64 // venue 现读取（带符号）
	keyA, keyB         driftKey
}

// driftEval 双腿仓漂移判（价格/基差零入量——腿量基量差分）：
//
//	ok=false=漂移面不可判（键弃判集/簿记期望≈0/venue 读败——调用方
//	facts_missing 跳判不杀，fail-closed 同 notionalNow 旧径语义）。
func (w *Warden) driftEval(ctx context.Context, legs legSet) (driftAux, bool) {
	var d driftAux
	book, bad, ok := w.driftBookNow(ctx)
	if !ok {
		return d, false
	}
	rel := func(l leg) (float64, driftKey, float64, float64, bool) {
		k := driftKey{venue: l.venue, inst: l.inst}
		if bad[k] {
			return 0, k, 0, 0, false
		}
		bv := book[k]
		if math.Abs(bv) < 1e-12 {
			return 0, k, bv, 0, false // 簿记期望≈0=不可规范化——禁除零
		}
		vv, vok := w.driftVenueQty(ctx, k)
		if !vok {
			return 0, k, bv, 0, false
		}
		// relLoss=腿池级缺失率=1−venue/book（带号比——book/venue 同号域
		// 内 |venue|<|book|=真损；异号=方向翻转=全损；venue>book=外部
		// 加仓/簿记未销→比值>1→rl<0 clamp 归零不杀）。现货腿注：venue
		// 读=钱包总余额非仓位归属——外部持币会掩盖现货腿部分损（漏判
		// 向非误杀向，合约腿精确、现货腿近似——venue 面结构性上限）。
		rl := 1 - vv/bv
		if rl < 0 {
			rl = 0
		}
		if rl > 1 {
			rl = 1
		}
		return rl, k, bv, vv, true
	}
	rlA, kA, bvA, vvA, okA := rel(legs.a)
	rlB, kB, bvB, vvB, okB := rel(legs.b)
	if !okA || !okB {
		return d, false
	}
	d = driftAux{diffBps: math.Abs(rlA-rlB) * 10000,
		relLossA: rlA, relLossB: rlB,
		bookA: bvA, bookB: bvB, venueA: vvA, venueB: vvB, keyA: kA, keyB: kB}
	return d, true
}
