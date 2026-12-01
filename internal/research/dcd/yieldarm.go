// yieldarm.go —— DCD 选品臂双条件放行律+报价排序面（O-49274，判词钦定
// 不议——施工只造机械面）：
//
//	行权价=业主可接受卖价（双层锚=max(底价锚 yield_anchor_px, 现价×
//	  anchor_mult 浮动带)——px>0=「跌破不卖」绝价地板+带随价浮,
//	  px=0=纯浮动带缺省；近档优先于远档）；
//	年化息率 ≥ 活期 earn_apy×apr_mult（earn_apy=md_earn_rate 最新——
//	  锁仓币无率回落 USDT 档；缺位=unevaluable fail-closed）；
//	深虚值薄息档（95000-C 式）由 APR 条件自然滤——息率/被卖走概率同硬币。
//
// 方向律：C=锁基币卖 call——strike≥anchor（卖价不低于可接受价）；
// P=锁计价币卖 put——strike≤spot/anchor_mult（买价不高于可接受折扣）。
// 达标产品走 persistEval 同链（fin_opp_eval 卡+提案/业主域分流——
// BTC 锁仓币=OwnerDomain→fin_condition_gap，非直开仓）。
// 机械闸随行（不可支付/余量不足=判据缺位非阈值裁量——与 Evaluate 同构
// 不臆造可负担提案）；dist/term/阈值 APR 不入本律（阈值=双条件本体）。
package dcd

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// YieldParams 双条件律判据（config 热启——research.dcd.yield_*）。
type YieldParams struct {
	AnchorMult float64 // 现价锚倍（默认 1.15——C 要求 strike≥spot×此值）
	APRMul     float64 // 息率门槛倍（默认 3——APR≥earn_apy×此值）
	AnchorPx   float64 // 业主底价锚（>0=「跌破不卖」绝价——C 锚=max(px,spot×mult) 双层,P 同锚=可接受买价上限）
}

// QuoteRow 报价排序面行（产出面=ops_event 量表行+md_dcd_product 在册）。
type QuoteRow struct {
	ProductID string
	Uly       string
	Direction string
	Strike    float64
	DistPct   float64 // |strike−spot|/spot
	AnchorPct float64 // strike 相对锚档位置（C=(strike/anchor−1)×100）
	APR       float64
	TermDays  float64
	Tier      string // near/mid/far——锚档邻近度（被卖走概率档注记）
	Pass      bool   // 双条件全过
	Reason    string // 未过拒因
}

// anchorOf 可接受价锚——双层锚（业主令 11-30 浮动带裁）：
// C 锚=max(底价锚 px, 现价×mult 浮动带)——px=「跌破不卖」绝价
// （市崩锚不跟跌、行权价全不及格=持币等），浮动带跟涨
// （市涨锚随价上,不拿陈锚低价卖飞）；px=0=纯浮动带缺省。
func anchorOf(spot float64, yp YieldParams) float64 {
	band := spot * yp.AnchorMult
	if yp.AnchorPx > 0 {
		return math.Max(yp.AnchorPx, band)
	}
	return band
}

// floorOf 方向闸下限（C=strike≥anchor 卖高；P=strike≤spot/mult 折扣买
// ——业主报锚价时 P 同锚=业主可接受买价上限）。
func floorOf(p Product, spot float64, yp YieldParams) float64 {
	if p.Direction == "P" {
		if yp.AnchorPx > 0 {
			return yp.AnchorPx
		}
		return spot / yp.AnchorMult
	}
	return anchorOf(spot, yp)
}

// EvaluateYield 单品双条件律评估（复用 Eval 落卡形——Template/锁仓币
// 语义与 Evaluate 同源，提案链 persistEval 零改动消费）。avail<0=
// 判据缺位 unevaluable；avail==0&&C=ccy_unfundable；名义不足=
// notional_cap_below_min——机械闸与 Evaluate 同序在阈值闸前。
func EvaluateYield(p Product, spot, avail, earnAPY float64,
	yp YieldParams, np Params) Eval {
	e := Eval{Product: p, Spot: spot, APR: p.AnnualizedYield,
		Avail: avail, lockedCcy: lockedCcyOf(p), Arm: "dual_condition",
		notionalPct: np.NotionalPct}
	e.Template = "dcd_put"
	if p.Direction == "C" {
		e.Template = "dcd_call"
	}
	if p.Expiry.IsZero() {
		e.Verdict, e.Reason = "unevaluable", "expiry_missing"
		return e
	}
	e.TermDays = math.Ceil(time.Until(p.Expiry).Hours() / 24)
	if spot <= 0 {
		e.Verdict, e.Reason = "unevaluable", "spot_missing"
		return e
	}
	if p.Strike <= 0 {
		e.Verdict, e.Reason = "unevaluable", "strike_missing"
		return e
	}
	if earnAPY <= 0 {
		e.Verdict, e.Reason = "unevaluable", "earn_rate_absent"
		return e
	}
	if avail < 0 {
		e.Verdict, e.Reason = "unevaluable", "coins_absent"
		return e
	}
	if avail == 0 && p.Direction == "C" {
		e.Verdict, e.Reason = "unevaluable", "ccy_unfundable"
		return e
	}
	if avail*np.NotionalPct/100 < p.MinSize {
		e.Verdict, e.Reason = "rejected", "notional_cap_below_min"
		return e
	}
	e.DistPct = math.Abs(p.Strike-spot) / spot * 100
	// 条件一+二：行权价=可接受卖价 ∧ 息率≥earn×mult（公共闸 yieldGate
	// ——EvaluateYield 与 oppsurface ScreenYield 同源单点，判词零漂移）。
	if reason := yieldGate(p, spot, earnAPY, yp); reason != "" {
		e.Verdict, e.Reason = "rejected", reason
		return e
	}
	e.Verdict = "proposed"
	return e
}

// yieldGate 双条件律本体（条件一锚档+条件二 APR——EvaluateYield 机械闸
// 后段与 oppsurface 菜单判同源；返回拒因空串=过闸）。
func yieldGate(p Product, spot, earnAPY float64, yp YieldParams) string {
	// 条件一：行权价=可接受卖价（C≥anchor 卖高；P≤折扣买价上限）。
	floor := floorOf(p, spot, yp)
	if p.Direction == "C" && p.Strike < floor {
		return "anchor_below"
	}
	if p.Direction == "P" && p.Strike > floor {
		return "anchor_above"
	}
	// 条件二：年化息率≥活期 earn_apy×mult（深虚值薄息档自然滤）。
	if p.AnnualizedYield < earnAPY*yp.APRMul {
		return "apr_below_3x_earn"
	}
	return ""
}

// LockedCcy 锁仓侧币种导出面（oppsurface earn_apy 回落键——与
// lockedCcyOf 同源单点）。
func LockedCcy(p Product) string { return lockedCcyOf(p) }

// ScreenYield 双条件菜单判（O-49732 机会面消费——判据缺位（expiry/
// spot/strike/earn 缺）与过闸拒因分列返；avail 类账户机械闸不入——
// 机会面=可裁菜单非提案，账户可负担性归下游评估链）。
func ScreenYield(p Product, spot, earnAPY float64, yp YieldParams) (bool, string) {
	switch {
	case p.Expiry.IsZero():
		return false, "expiry_missing"
	case spot <= 0:
		return false, "spot_missing"
	case p.Strike <= 0:
		return false, "strike_missing"
	case earnAPY <= 0:
		return false, "earn_rate_absent"
	}
	if reason := yieldGate(p, spot, earnAPY, yp); reason != "" {
		return false, reason
	}
	return true, ""
}

// RankQuotes 报价排序面（全产品集→排序行：过闸组按锚档邻近升序+APR
// 降序排前（近档高息在前），拒组殿后按 APR 降序——远档薄息垫底现形）。
func RankQuotes(ps []Product, spotOf func(Product) float64,
	availOf func(Product) (float64, bool), earnAPY float64,
	yp YieldParams, np Params) []QuoteRow {
	out := make([]QuoteRow, 0, len(ps))
	for _, p := range ps {
		spot := spotOf(p)
		avail, ok := availOf(p)
		if !ok {
			avail = -1
		}
		e := EvaluateYield(p, spot, avail, earnAPY, yp, np)
		row := QuoteRow{ProductID: p.ProductID, Uly: p.Uly, Direction: p.Direction,
			Strike: p.Strike, APR: p.AnnualizedYield, TermDays: e.TermDays,
			Pass: e.Verdict == "proposed", Reason: e.Reason}
		if spot > 0 {
			row.DistPct = math.Abs(p.Strike-spot) / spot * 100
			anchor := floorOf(p, spot, yp)
			if anchor > 0 {
				row.AnchorPct = (p.Strike/anchor - 1) * 100
			}
		}
		// 邻近档：距锚 ≤5%=near、≤15%=mid、余=far（被卖走概率档注记——
		// 近档=行权概率高档、远档=薄息档同硬币）。
		switch ad := math.Abs(row.AnchorPct); {
		case ad <= 5:
			row.Tier = "near"
		case ad <= 15:
			row.Tier = "mid"
		default:
			row.Tier = "far"
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pass != out[j].Pass {
			return out[i].Pass // 过闸组在前
		}
		if out[i].Pass {
			// 过闸：锚档邻近升序（近档优先）→APR 降序。
			ai, aj := math.Abs(out[i].AnchorPct), math.Abs(out[j].AnchorPct)
			if ai != aj {
				return ai < aj
			}
			return out[i].APR > out[j].APR
		}
		return out[i].APR > out[j].APR // 拒组 APR 降序殿后
	})
	return out
}

// EarnAPY 最新活期 earn 现率（md_earn_rate——锁仓币无率回落 USDT 档；
// 全缺=nil fail-closed 由调用侧判 unevaluable）。venue 缺省=okx 旧径。
func EarnAPY(ctx context.Context, pool *pgxpool.Pool, lockedCcy string) *float64 {
	return EarnAPYVenue(ctx, pool, "okx", lockedCcy)
}

// EarnAPYVenue venue 分源活期 earn 现率（O-50205：binance 面 earn 率由
// user stream 宿主喂 md_earn_rate venue='binance'——双条件 earn×3 判据
// 按产品所在 venue 取对应活期基准，不再一刀切 okx 档）。
func EarnAPYVenue(ctx context.Context, pool *pgxpool.Pool, venue, lockedCcy string) *float64 {
	for _, ccy := range []string{lockedCcy, "USDT"} {
		if ccy == "" {
			continue
		}
		var r float64
		if err := pool.QueryRow(ctx, `SELECT rate FROM md_earn_rate
			WHERE venue=$1 AND ccy=$2 ORDER BY ts DESC LIMIT 1`, venue, ccy).
			Scan(&r); err == nil && r > 0 {
			return &r
		}
	}
	return nil
}
