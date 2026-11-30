// surface.go —— 机会面行型+五面纯函数折算器（O-49732）：输入=md_*/
// fin_opp_hypothesis 投影，输出=统一 {venue,surface,kind,expected_apr,
// capacity_usd,cost_apr,net_apr,risk_label,evidence_ref} 排序行集。
// 纯函数零 IO——锚测直喂夹具；DB 取数在 fetch.go。
//
// 排序律：net_apr 降序（expected−cost）→capacity 降序→evidence_ref
// 升序定序；unevaluable 行沉底（率/价缺位不臆造分——fail-closed，
// 行仍产出带 reason 供审计面可见）。
package oppsurface

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"o/internal/platform/legset"
)

// Row 机会面统一行（JSON 键=spec 钦定形；指针字段=null=该维度无判据
// ——capacity 缺位面不臆造容量分，apr 缺位=unevaluable）。
type Row struct {
	Venue       string   `json:"venue"`
	Surface     string   `json:"surface"`
	Kind        string   `json:"kind"`
	ExpectedAPR *float64 `json:"expected_apr"`
	CapacityUSD *float64 `json:"capacity_usd"`
	CostAPR     *float64 `json:"cost_apr"`
	NetAPR      *float64 `json:"net_apr"`
	RiskLabel   string   `json:"risk_label"`
	EvidenceRef string   `json:"evidence_ref"`
	Unevaluable bool     `json:"unevaluable,omitempty"`
	Reason      string   `json:"reason,omitempty"`
}

func fptr(v float64) *float64 { return &v }

// SortRows 排序律（net_apr 降序→capacity 降序→evidence_ref 升序；
// unevaluable 沉底组内按 surface/kind 定序）。
func SortRows(rows []Row) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Unevaluable != b.Unevaluable {
			return !a.Unevaluable // 可评在前
		}
		if !a.Unevaluable {
			if na, nb := numOr(a.NetAPR), numOr(b.NetAPR); na != nb {
				return na > nb
			}
			if ca, cb := numOr(a.CapacityUSD), numOr(b.CapacityUSD); ca != cb {
				return ca > cb
			}
		}
		if a.Surface != b.Surface {
			return a.Surface < b.Surface
		}
		return a.EvidenceRef < b.EvidenceRef
	})
}

func numOr(p *float64) float64 {
	if p == nil {
		return math.Inf(-1)
	}
	return *p
}

// ── 面① funding 费率面 ──────────────────────────────────────────────
// FundingPrint md_funding 最新行投影（intervalH=派生周期小时——
// next_funding_ts−ts 实测，缺/失真回落 8h 钦定档）。
type FundingPrint struct {
	Venue     string
	InstID    string
	Rate      *float64 // funding_rate——NULL=率缺位 unevaluable
	IntervalH float64  // 结算周期小时（≤0=回落 8h）
	Ts        time.Time
}

// BuildFunding funding 面行：expected=|rate|×8760/intervalH（8h 档=spec
// 钦定 ×3×365=×1095 同值）；正/负率标收方方向；率缺位=unevaluable
// rate_absent 沉底。cost=0——对冲成本归下游模型（risk_label 载语义）。
func BuildFunding(rows []FundingPrint) []Row {
	out := make([]Row, 0, len(rows))
	for _, f := range rows {
		r := Row{Venue: f.Venue, Surface: "funding", Kind: "funding_carry",
			CostAPR: fptr(0), EvidenceRef: "md_funding:" + f.Venue + ":" + f.InstID + "@" + f.Ts.UTC().Format("2006-01-02T15:04Z")}
		if f.Rate == nil {
			r.Unevaluable, r.Reason = true, "rate_absent"
			out = append(out, r)
			continue
		}
		iv := f.IntervalH
		if iv <= 0 || iv > 24 {
			iv = 8
		}
		ann := math.Abs(*f.Rate) * 8760 / iv
		r.ExpectedAPR, r.NetAPR = fptr(ann), fptr(ann)
		r.RiskLabel = "needs_delta_hedge"
		if *f.Rate > 0 {
			r.RiskLabel = "short_collect_needs_delta_hedge"
		} else if *f.Rate < 0 {
			r.RiskLabel = "long_collect_needs_delta_hedge"
		} else {
			r.RiskLabel = "flat_needs_delta_hedge"
		}
		out = append(out, r)
	}
	return out
}

// ── 面② earn 活期面 ────────────────────────────────────────────────
// EarnQuote md_earn_rate 行投影。
type EarnQuote struct {
	Venue, Ccy string
	Rate       float64
}

// BuildEarn earn 面行：expected=net=rate（cost=0 垫底基准——capacity=null 无判据）。
func BuildEarn(rows []EarnQuote) []Row {
	out := make([]Row, 0, len(rows))
	for _, e := range rows {
		out = append(out, Row{Venue: e.Venue, Surface: "earn", Kind: "earn_flex",
			ExpectedAPR: fptr(e.Rate), CostAPR: fptr(0), NetAPR: fptr(e.Rate),
			RiskLabel:   "baseline_floor",
			EvidenceRef: "md_earn_rate:" + e.Venue + ":" + e.Ccy})
	}
	return out
}

// ── 面③ DCD/结构化品面 ──────────────────────────────────────────────
// DCDScreened 单品筛查投影（oppsurface.go 侧完成 ScreenYield 判——
// 本件只做过闸行投影，判据零重算）。
type DCDScreened struct {
	Venue, ProductID, Direction string
	APR, MaxSize                float64
	EarnAPY                     float64
	Ts                          time.Time
}

// BuildDCD DCD 面行（仅过闸品——双条件律=可裁门槛，拒组不入菜单
// 由 surface_counts 计数显形）：expected=年化息率，cost=earn 基准
// （锁仓机会成本），net=息率−earn——capacity=max_size 单笔上限。
func BuildDCD(rows []DCDScreened) []Row {
	out := make([]Row, 0, len(rows))
	for _, d := range rows {
		net := d.APR - d.EarnAPY
		out = append(out, Row{Venue: d.Venue, Surface: "dcd", Kind: "dcd_" + strings.ToLower(d.Direction),
			ExpectedAPR: fptr(d.APR), CapacityUSD: fptr(d.MaxSize),
			CostAPR: fptr(d.EarnAPY), NetAPR: fptr(net),
			RiskLabel:   "locked_" + strings.ToLower(d.Direction),
			EvidenceRef: "md_dcd_product:" + d.Venue + ":" + d.ProductID + "@" + d.Ts.UTC().Format("2006-01-02T15:04Z")})
	}
	return out
}

// ── 面④ 跨所价差面 ──────────────────────────────────────────────────
// VenueTick md_ticks 最新行投影（bid/ask/last+recv_ts 新鲜度）。
type VenueTick struct {
	Venue, InstID string
	Bid, Ask      float64
	Last          float64
	RecvTS        time.Time
	Canon         string // 归一键（oppsurface.go 侧 CanonKey 预填——纯函数面不自算）
}

// CanonKey 跨所规范键（v1 保守归一——只配确定同物）：
//
//	okx 系 'BTC-USDT-SWAP'/'BTC-USDT' → 'BTC'；CFD 系 'BTCUSD#'/'BTCUSDm'
//	剥方言尾得 'BTCUSD'，'USD' 尾剥后 ∈ okx 键集才配 'BTC'（EURUSD→EUR
//	∉集保原键不误配；XAUUSD→XAU∉集（okx 侧 XAUT）保原键——宁缺勿滥）。
func CanonKey(inst string, okxSet map[string]bool) string {
	s := strings.ToUpper(strings.TrimSpace(inst))
	for _, suf := range []string{"-USDT-SWAP", "-USD-SWAP", "-USDC-SWAP", "-USDT", "-USD", "-SWAP", "SWAP", "PERP"} {
		if strings.HasSuffix(s, suf) {
			s = strings.TrimSuffix(s, suf)
			break
		}
	}
	s = strings.TrimSuffix(s, "M")
	s = strings.TrimSuffix(s, "#")
	if okxSet[s] {
		return s
	}
	if strings.HasSuffix(s, "USD") {
		if base := strings.TrimSuffix(s, "USD"); okxSet[base] {
			return base
		}
	}
	return s
}

// BuildSpread 跨所价差面：canon 分组→(venue,canon) 取 SWAP 优先/最新
// tick 代表→异 venue 两两配对→**可执行边**=execEdge/mid（盘口真实边
// 非中间价差——不可吃=不算机会）；成本=双边 taker×2，年化=365/horizon
// （菜单口径假设 risk_label 显式标注非预测）；net≤0 不产行（费后阈）。
func BuildSpread(ticks []VenueTick, feeBps, horizonDays float64, now time.Time) []Row {
	if horizonDays <= 0 {
		horizonDays = 7
	}
	ann := 365 / horizonDays
	fee := 2 * feeBps / 10000 // 双边 taker
	// (canon,venue)→代表 tick（SWAP 优先→recv 新→last 大）。
	type key struct{ canon, venue string }
	rep := map[key]VenueTick{}
	for _, t := range ticks {
		if t.Canon == "" || t.Last <= 0 || t.RecvTS.IsZero() || now.Sub(t.RecvTS) > 3*time.Hour {
			continue // 归一键缺/价缺/陈>3h 不入配对面（fail-closed）
		}
		k := key{t.Canon, t.Venue}
		cur, ok := rep[k]
		if !ok || betterTick(t, cur) {
			rep[k] = t
		}
	}
	// canon→venue 集。
	byCanon := map[string][]VenueTick{}
	for k, t := range rep {
		byCanon[k.canon] = append(byCanon[k.canon], t)
	}
	var out []Row
	for _, vs := range byCanon {
		if len(vs) < 2 {
			continue
		}
		for i := 0; i < len(vs); i++ {
			for j := i + 1; j < len(vs); j++ {
				a, b := vs[i], vs[j]
				edge := execEdge(a, b)
				if edge <= 0 {
					continue
				}
				cost := fee
				net := edge - cost
				if net <= 0 {
					continue // 费后阈——净边不正不入菜单
				}
				out = append(out, Row{
					Venue: a.Venue, Surface: "spread", Kind: "cross_venue_disloc",
					ExpectedAPR: fptr(edge * ann), CapacityUSD: nil,
					CostAPR: fptr(cost * ann), NetAPR: fptr(net * ann),
					RiskLabel: "disloc_fade_ann_h" + strconv.FormatFloat(horizonDays, 'f', -1, 64) + "d_exec_edge",
					EvidenceRef: "md_ticks:" + a.Venue + ":" + a.InstID +
						"↔" + b.Venue + ":" + b.InstID + "@" + b.RecvTS.UTC().Format("2006-01-02T15:04Z")})
			}
		}
	}
	return out
}

func betterTick(a, b VenueTick) bool {
	as, bs := legset.IsSwapInst(a.InstID), legset.IsSwapInst(b.InstID)
	if as != bs {
		return as
	}
	if !a.RecvTS.Equal(b.RecvTS) {
		return a.RecvTS.After(b.RecvTS)
	}
	return a.Last > b.Last
}

// execEdge 可执行价差（买低卖高两方向取正边——盘口价非中间价）：
// a.ask<b.bid=买a卖b 边=b.bid−a.ask；反向同理；皆≤0=中间价差不可吃=0。
// 单边盘口缺（ask/bid=0）该方向不计——零价=无报价非免费边（fail-closed）。
func execEdge(a, b VenueTick) float64 {
	mid := (a.Last + b.Last) / 2
	if mid <= 0 {
		return 0
	}
	best := 0.0
	if a.Ask > 0 && b.Bid > 0 {
		best = math.Max(best, b.Bid-a.Ask)
	}
	if b.Ask > 0 && a.Bid > 0 {
		best = math.Max(best, a.Bid-b.Ask)
	}
	if best <= 0 {
		return 0
	}
	return best / mid
}

// ── 面⑤ 新品/新 venue 事件行 ────────────────────────────────────────
// HypothesisCard fin_opp_hypothesis 未决卡（proposed+parked）投影。
type HypothesisCard struct {
	ID                     int64
	Venue, Surface, Family string
}

// BuildHypothesis 未定价机会面：未决卡单列——APR 不可算=unevaluable 沉底，evidence=卡 id 锚。
func BuildHypothesis(cards []HypothesisCard) []Row {
	out := make([]Row, 0, len(cards))
	for _, h := range cards {
		out = append(out, Row{Venue: h.Venue, Surface: "hypothesis:" + h.Surface,
			Kind: "hypothesis_unpriced", Unevaluable: true, Reason: "apr_not_computable",
			RiskLabel:   "unpriced_" + h.Family,
			EvidenceRef: "fin_opp_hypothesis:#" + strconv.FormatInt(h.ID, 10)})
	}
	return out
}
