// eval.go —— 双币赢评估+阈闸（T-0102 钦定初版，判据全 config 热启）：
// dist→term→notional→单 uly 方向不叠→apr 顺闸，拒因=首触（evidence.reason）；
// 锁仓币=C 基础币/P 计价币（quoteCcy 族，USDG/USDC/RLUSD 计价产品各归各币）。
// 判据缺位=unevaluable fail-closed（禁虚构判据）。
package dcd

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/execfam"
	"o/internal/research/evalgate"
)

// Params 阈闸判据（票面初版数值种 0043——热启可调）。
type Params struct {
	MinDistPct  float64 // strike 距现价 ≥N%
	MaxTermDays float64 // 期限 ≤N 天
	MinAPR      float64 // 年化 ≥N
	NotionalPct float64 // 名义 ≤可用币种余量×N%
}

// Eval 单品评估结论。
type Eval struct {
	Product   Product
	Template  string // dcd_call / dcd_put
	Spot      float64
	TermDays  float64
	DistPct   float64
	APR       float64
	Avail     float64 // 锁仓侧币种可动余量（C=基础币、P=计价币）
	Verdict   string  // proposed / rejected / unevaluable
	Reason    string  // 拒因/不可评估因（evidence.reason）
	lockedCcy string  // 锁仓侧币种
	Arm       string  // 评估律源标（O-49274：dual_condition=双条件放行律臂——evidence.arm 落卡可溯）
}

// lockedCcyOf 锁仓侧币种（C=锁基础币卖 call；P=锁计价币卖 put——quoteCcy
// 族 USDT/USDG/USDC/RLUSD，缺省回落 USDT 兼容旧夹具）。
func lockedCcyOf(p Product) string {
	if p.Direction == "C" {
		return firstSeg(p.Uly)
	}
	if p.QuoteCcy != "" {
		return p.QuoteCcy
	}
	return "USDT"
}

func firstSeg(uly string) string {
	for i := 0; i < len(uly); i++ {
		if uly[i] == '-' {
			return uly[:i]
		}
	}
	return uly
}

// Evaluate 单品评估（spot=现价 md_ticks 同源；avail=锁仓侧可动余量，
// <0=判据缺位——unevaluable fail-closed）。
func Evaluate(p Product, spot, avail float64, params Params) Eval {
	e := Eval{Product: p, Spot: spot, APR: p.AnnualizedYield,
		Avail: avail, lockedCcy: lockedCcyOf(p)}
	e.Template = "dcd_put" // venue 方言 C/P→模板名 call/put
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
	e.DistPct = math.Abs(p.Strike-spot) / spot * 100
	// 闸序=票面钦定顺序，拒因取首触。
	if e.DistPct < params.MinDistPct {
		e.Verdict, e.Reason = "rejected", "dist_thin"
		return e
	}
	if e.TermDays > params.MaxTermDays {
		e.Verdict, e.Reason = "rejected", "term_over"
		return e
	}
	if avail < 0 {
		e.Verdict, e.Reason = "unevaluable", "coins_absent"
		return e
	}
	// T-0208①：可支付币种闸——锁仓币种非户持仓集（C 锁基币户内≈0
	// =申购币种与持仓币种错配实证）→unevaluable ccy_unfundable 钉
	//（avail=0 与 insufficient_balance 分流：零币种=不可支付定性非余量不足）。
	if avail == 0 && p.Direction == "C" {
		e.Verdict, e.Reason = "unevaluable", "ccy_unfundable"
		return e
	}
	if avail*params.NotionalPct/100 < p.MinSize {
		e.Verdict, e.Reason = "rejected", "insufficient_balance"
		return e
	}
	if e.APR < params.MinAPR {
		e.Verdict, e.Reason = "rejected", "apr_thin"
		return e
	}
	e.Verdict = "proposed"
	return e
}

// Evidence 证据体（评估卡 jsonb——溯源锚：productId/strike/term/dist_pct/spot）。
func (e Eval) Evidence() map[string]any {
	ev := map[string]any{
		"productId": e.Product.ProductID, "uly": e.Product.Uly,
		"venue": e.Product.Venue, "surface": e.Product.Surface,
		"strike": e.Product.Strike, "term": e.TermDays,
		"dist_pct": e.DistPct, "spot": e.Spot, "apr": e.APR,
		"locked_ccy": e.lockedCcy, "avail": e.Avail,
		"min_size": e.Product.MinSize, "reason": e.Reason,
		// T-0205②甲案：减项分解显式在场（分解过且为零≠没分解——
		// DCD 宣告 APR 为唯一收益源，无腿费/fee/滑点结构薄=0 钉实）。
		"fee_bps": 0, "slippage_bps": 0, "settle_cost_bps": 0, "deduction_mode": "declared_apr",
	}
	if e.Arm != "" {
		ev["arm"] = e.Arm
	}
	return ev
}

// Legs 模板语义标注（legs jsonb——非腿对冲族：锁仓卖权 carry）。
func (e Eval) Legs() map[string]any {
	if e.Product.Direction == "C" {
		return map[string]any{"locked": e.lockedCcy, "sell": "call", "settle": "expiry"}
	}
	return map[string]any{"locked": e.lockedCcy, "sell": "put", "settle": "expiry"}
}

// spot uly 现价（T-0117 返修③/④——uly 方言归一：OKX DCD uly=标的指数名，
// USD 指数族含 BTC-USD/BTC-USDG（USDG=USDG 稳定币计价族，标的仍是 BTC），
// 行情只采 *-USDT/*-USDT-SWAP——okx-api-spec 符号方言同族坑。归一序
// uly→uly+T→uly+T-SWAP→uly-SWAP，USDG 尾再补 USDG→USDT 变体，首命中即回）。
func (r *Runner) spot(ctx context.Context, uly string) float64 {
	return SpotPx(ctx, r.pool, uly)
}

// SpotPx uly 现价导出面（O-49732 同源单点——消费面只准 md_ticks/md_mark_index WS 行）。
func SpotPx(ctx context.Context, pool *pgxpool.Pool, uly string) float64 {
	cands := []string{uly, uly + "T", uly + "T-SWAP", uly + "-SWAP"}
	if alt := strings.Replace(uly, "USDG", "USDT", 1); alt != uly {
		cands = append(cands, alt, alt+"-SWAP")
	}
	var last *float64
	for _, inst := range cands {
		_ = pool.QueryRow(ctx, `SELECT v FROM (SELECT last v,ts FROM md_ticks WHERE inst_id=$1 AND venue<>'sim'
			UNION ALL SELECT px,ts FROM md_mark_index WHERE inst_id=$1) q
			ORDER BY ts DESC LIMIT 1`, inst).Scan(&last)
		if last != nil {
			return *last
		}
	}
	return 0
}

// availOf 锁仓侧可动余量（C=基础币、P=计价币 quoteCcy）；venue 分派
// 读件（O-49818——binance=全额−应付合计）；读件缺=ok=false（unevaluable）。
func (r *Runner) availOf(ctx context.Context, venue string, p Product) (float64, bool) {
	if r.coins == nil {
		return 0, false
	}
	coins, err := r.coins(ctx, venue)
	if err != nil {
		r.rej.Inc("dcd_coins_absent")
		return 0, false
	}
	if p.Direction == "P" {
		return coins[lockedCcyOf(p)], true
	}
	return coins[firstSeg(p.Uly)], true
}

// directionStacked 单 uly 方向不叠闸（在途提案/策略任一在案=叠）。
func (r *Runner) directionStacked(ctx context.Context, uly, tmpl string) (bool, error) {
	var n int
	err := r.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM fin_proposal
		WHERE direction=$2 AND (inst_id=$1 OR inst_id LIKE $1||'-%')
		AND state IN ('fin_proposed','fin_armed'))
		+ (SELECT count(*) FROM fin_strategy
		WHERE direction=$2 AND (inst_id=$1 OR inst_id LIKE $1||'-%')
		AND state<>'retired')`, uly, tmpl).Scan(&n)
	return n > 0, err
}

// persistProduct 在架产品状态行（T-0123 状态表化——产品键 upsert 末帧覆盖，
// 在架集=键域全量；评估可溯源照旧）。spot 列=溯源快照非价格源（消费面
// 只准 md_ticks WS 行——T-0171 价格源律）。
func (r *Runner) persistProduct(ctx context.Context, s Surface, p Product, spot float64) error {
	var raw json.RawMessage
	if len(p.Raw) > 0 {
		raw = p.Raw
	} else {
		raw = json.RawMessage("{}")
	}
	_, err := r.pool.Exec(ctx, `INSERT INTO md_dcd_product(ts,venue,surface,uly,product_id,
		direction,strike,expiry,annualized_yield,min_size,max_size,spot,raw)
		VALUES(now(),$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (venue,product_id) DO UPDATE SET ts=EXCLUDED.ts,surface=EXCLUDED.surface,
		uly=EXCLUDED.uly,direction=EXCLUDED.direction,strike=EXCLUDED.strike,
		expiry=EXCLUDED.expiry,annualized_yield=EXCLUDED.annualized_yield,
		min_size=EXCLUDED.min_size,max_size=EXCLUDED.max_size,spot=EXCLUDED.spot,raw=EXCLUDED.raw`,
		s.Venue, s.Surface, p.Uly, p.ProductID, p.Direction,
		nullF(p.Strike), nullT(p.Expiry), nullF(p.AnnualizedYield),
		nullF(p.MinSize), nullF(p.MaxSize), nullF(spot), raw)
	return err
}

// persistEval 评估卡落表；proposed 且无 open 同品提案→fin_proposal 行（闸后唯一提案径）。
// T-0330 前置拒：执行径未建族（dcd_put 等）proposed 翻 rejected/exec_family_
// missing 如实，不进提案队列（族码=template 列）。
// T-0353 件④业主资产域闸：锁仓币≠USDT 的 proposed 分流 fin_condition_gap
// （评估卡如实留 proposed+evidence.proposal_path 自释「proposed 而无提案」）。
func (r *Runner) persistEval(ctx context.Context, e Eval, tplOn map[string]bool) error {
	if e.Verdict == "proposed" && !execfam.Has(e.Template) {
		e.Verdict, e.Reason = "rejected", "exec_family_missing"
	}
	owner := e.Verdict == "proposed" && OwnerDomain(e)
	// O-33377：模板态闸——目录解钳后禁用模板评估卡照落 proposed（复核拍
	// 证据面+提案前审计链），但不起 fin_proposal 行（钱径闸在模板态，
	// 名册复核翻启用才放行——与 surfaces 声明闸解耦成对称两半）。
	tmplOff := e.Verdict == "proposed" && !tplOn[e.Template]
	ev := e.Evidence()
	if owner {
		ev["proposal_path"] = "condition_gap_owner_domain"
	} else if tmplOff { // O-49818：业主域分流先于模板态闸——owner 标记不被
		// template_disabled 覆盖（实际路由=condreq 非模板缺位）。
		ev["proposal_path"] = "template_disabled"
	}
	legs, _ := json.Marshal(e.Legs())
	evb, _ := json.Marshal(ev)
	// 工单#22904 指纹闸：同(inst,template,direction)最新行 verdict+net_apr
	// 未变=信念未迁→跳 INSERT 复用行 id 续提案径（判词/净额变迁仍产新版史）。
	evalID, same, err := evalgate.SameFingerprint(ctx, r.pool, e.Product.ProductID,
		e.Template, e.Template, e.Verdict, nullF(e.APR))
	if err != nil {
		return err
	}
	if !same {
		if err := r.pool.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,
			gross_apr,net_apr,verdict,legs,evidence)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			e.Product.ProductID, e.Template, e.Template, nullF(e.APR), nullF(e.APR),
			e.Verdict, legs, evb).Scan(&evalID); err != nil {
			return err
		}
	}
	if e.Verdict != "proposed" {
		if e.Reason != "" {
			log.Printf("[research/dcd] %s 闸拒 %s（%s）", e.Product.ProductID, e.Verdict, e.Reason)
		}
		return nil
	}
	if owner {
		return RequestOwnerDomain(ctx, r.fin, e, r.rej, "research/dcd")
	}
	if tmplOff {
		log.Printf("[research/dcd] %s 模板 %s 未启用——评估卡留 proposed 不起提案（名册态闸）",
			e.Product.ProductID, e.Template)
		return nil
	}
	var banned int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_venue_untradeable
		WHERE inst_id=$1`, e.Product.ProductID).Scan(&banned); err == nil && banned > 0 {
		log.Printf("[research/dcd] %s 黑名单命中（venue_untradeable）——候选不起草", e.Product.ProductID)
		return nil
	}
	var open int
	if err := r.pool.QueryRow(ctx,
		"SELECT count(*) FROM fin_proposal WHERE inst_id=$1 AND state='fin_proposed'",
		e.Product.ProductID).Scan(&open); err != nil {
		return err
	}
	if open > 0 {
		return nil // 已挂提案不重复提案
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr)
		VALUES($1,$2,$3,$4)`, evalID, e.Product.ProductID, e.Template, nullF(e.APR))
	if err == nil {
		log.Printf("[research/dcd] 提案落卡 %s %s apr=%.4f（验证官闸过）",
			e.Product.ProductID, e.Template, e.APR)
	}
	return err
}
