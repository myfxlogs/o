// tier_btc.go —— O-70630 BTC 本位 tier2-C 臂（covered call 收益层：
// BTC 本金峰值部署面——spec「BTC 计价 tier2 执行径」施工件）。
//
// 与 USDT-P 臂（tier.go）并列独立评估、共享安全闸：
//
//	闸=earn.tier2_btc_enabled∧auto_purchase∧fin_execution 在途让位
//	  （同 tier2Yield 律——钱在途不叠注）；
//	备付=OKX funding+trading 户 BTC 可用余×md_ticks BTC-USDT 现价
//	  ×earn.tier2_btc_usable_frac（业主情报硬约束：挖矿现货 1/3
//	  周期解锁可用，cap=1/3 码内顶夹不可上调——Simple Earn BTC 不入
//	  备付判据，无赎回缝不臆部署）；
//	候选=md_dcd_product direction='C'∧notionalCcy='BTC'∧
//	  quoteCcy=USDT（结算本位=记账本位）∧strike≥锚∧期内∧新鲜∧
//	  apr≥阈——锚=research.dcd.yield_anchor_px 业主底价锚复用
//	  （COS 裁定：strike<82k 一律禁，低 APR=锚约束市价机器自裁）；
//	规模=USD 域核算（parkedUSD/committedUSD/max/clip 全 USD 计）→
//	  pick 后 BTC 额=notionalUSD/spot 截 8dp 透传 dcdexec.Spec。
//
// committed/uly 分桶消费 tier2CommittedBook（tier_book.go——BTC 臂
// 只计 BTC+Other 桶；USDT-P 与 BTC-C 同 underlying 并存=collar 结构，
// 臂内同 uly 不叠律不变）。伞策略行同 earn_tier2（敞口聚合同策略）。
package earn

import (
	"context"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	keyTier2BtcEnabled  = "earn.tier2_btc_enabled"
	keyTier2BtcMax      = "earn.tier2_btc_max_usd"
	keyTier2BtcClip     = "earn.tier2_btc_clip_usd"
	keyTier2BtcMinAPR   = "earn.tier2_btc_min_apr"
	keyTier2BtcMinDist  = "earn.tier2_btc_min_dist_pct"
	keyTier2BtcTermDays = "earn.tier2_btc_term_max_days"
	keyTier2BtcUsable   = "earn.tier2_btc_usable_frac"
	keyYieldAnchorPx    = "research.dcd.yield_anchor_px" // 业主底价锚复用（单源——research 侧同键）
	btcLockCcy          = "BTC"
	// btcUsableFracCap BTC 可用量硬约束顶（业主情报 2026-12-08：挖矿
	// 天然现货 1/3 周期解锁≈0.034BTC 可用非全量 0.1028——超配=动用
	// 未解锁本金=红线外；机器可下调（择时自裁）不可上调）。
	btcUsableFracCap = 1.0 / 3.0
)

// usdStableLockCcy USD 计价稳定币锁仓币闭集（tier2Committed 分桶+
// 候选判据共用——crypto 锁仓币=BTC/ETH/XAUT 等折算径域）。
func usdStableLockCcy(ccy string) bool {
	switch ccy {
	case "USDT", "USDC", "USD", "USDG", "RLUSD", "FDUSD", "DAI", "USDP",
		"TUSD", "USDD", "PYUSD", "USDE", "USD1", "BFUSD":
		return true
	}
	return false
}

// mergeUlySet uly 集合并（committed 分桶消费——臂域 uly=本臂桶∪
// Other 保守桶）。
func mergeUlySet(sets ...map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, s := range sets {
		for u := range s {
			out[u] = true
		}
	}
	return out
}

// tier2BtcCfg BTC 臂热读配置（全键必需缺一=fail-closed 不部署——
// 半配置臆造参数禁同 tier2Config 律；anchor=业主锚必需>0）。
type tier2BtcCfg struct {
	maxUSD, clip, minAPR, minDist, termDays, anchorPx, usableFrac float64
}

func (w *Worker) tier2BtcConfig(ctx context.Context) (tier2BtcCfg, bool) {
	var c tier2BtcCfg
	var err error
	if c.maxUSD, err = w.getF(keyTier2BtcMax); err != nil {
		return c, false
	}
	if c.clip, err = w.getF(keyTier2BtcClip); err != nil {
		return c, false
	}
	if c.minAPR, err = w.getF(keyTier2BtcMinAPR); err != nil {
		return c, false
	}
	if c.minDist, err = w.getF(keyTier2BtcMinDist); err != nil {
		return c, false
	}
	if c.termDays, err = w.getF(keyTier2BtcTermDays); err != nil {
		return c, false
	}
	if c.anchorPx, err = w.cfg.GetFloat(keyYieldAnchorPx); err != nil || c.anchorPx <= 0 {
		return c, false // 业主锚缺位=BTC 臂整体停（守锚是硬约束非可选）
	}
	if c.usableFrac, err = w.getF(keyTier2BtcUsable); err != nil || c.usableFrac <= 0 {
		return c, false // 可用量键缺位/非正=fail-closed（半配置臆造参数禁）
	}
	if c.usableFrac > btcUsableFracCap {
		c.usableFrac = btcUsableFracCap // 硬约束顶夹——1/3 解锁量外不可动用
	}
	// 闸帽夹同 tier2Config 律（clip>risk.max_notional_usd 单笔必遭
	// notional_cap 拒白转）。
	gateCap, err := w.getF("risk.max_notional_usd")
	if err != nil {
		return c, false
	}
	if gateCap > 0 && gateCap < c.clip {
		c.clip = gateCap
	}
	return c, true
}

// tier2BtcSpot BTC/USDT 现价（md_ticks okx BTC-USDT 本位 tick——
// venue 自家标记价=OKX DCD 定价同源域；新鲜度界 1h，陈 tick=喂价
// 断供 fail-closed 不拿旧价折算）。
func (w *Worker) tier2BtcSpot(ctx context.Context) (float64, error) {
	var px float64
	err := w.pool.QueryRow(ctx, `SELECT last::float8 FROM md_ticks
		WHERE venue=$1 AND inst_id='BTC-USDT' AND ts > now()-interval '1 hour'`,
		w.venue).Scan(&px)
	return px, err
}

// tier2BtcParked BTC 可部署备付 USD 现值=(funding+trading 可用余)
// ×spot×usableFrac——Simple Earn BTC 不入判据（无 BTC 赎回缝，锁定币
// 不可部署不臆计；funding/trading 为 DCD 扣款可达域）。usableFrac=
// 业主情报硬约束：挖矿现货 1/3 周期解锁可用（≈0.034BTC/0.1028 本金），
// 配置可下调择时不可上调（cap 在 tier2BtcConfig 夹）。
func (w *Worker) tier2BtcParked(ctx context.Context, spot, usableFrac float64) (float64, error) {
	if w.api == nil {
		return 0, fmt.Errorf("earn venue 未挂接")
	}
	fund, err := w.api.FundingAvail(ctx, btcLockCcy)
	if err != nil {
		return 0, err
	}
	trad, err := w.api.TradingAvailBal(ctx, btcLockCcy)
	if err != nil {
		return 0, err
	}
	return (fund + trad) * spot * usableFrac, nil
}

// tier2BtcHeadroom BTC 臂预算核算纯函数（桩测面）：BTC 本金无 tier1
// 保底概念（reserve=0）——额度=min(maxUSD,parkedUSD)−committedUSD，
// clip 截量。
func tier2BtcHeadroom(parkedUSD, committedUSD, maxUSD, clipUSD float64) float64 {
	h := math.Min(maxUSD, parkedUSD) - committedUSD
	if h < 0 {
		return 0
	}
	return math.Min(h, clipUSD)
}

// tier2InFlight 在途让位闸共享件（fin_execution open<1h=钱在途不叠注
// ——tier2Yield/tier2BtcYield 同律同件，防双查询口径漂移）。
func (w *Worker) tier2InFlight(ctx context.Context) (int, error) {
	var n int
	err := w.pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_execution WHERE state='open' AND created_at>now()-interval '1 hour'`).Scan(&n)
	return n, err
}

// tier2BtcYield BTC 臂单拍（scan 末拍同件导出——装配层桩测直触面；
// 生产径=scan 内嵌调用零漂移）。让位不连坐同 tier2Yield 律。
func (w *Worker) tier2BtcYield(ctx context.Context) error {
	if w.t2open == nil {
		w.dgSkip("tier2_btc_opener_absent")
		return nil
	}
	on, err := w.cfg.GetBool(keyTier2BtcEnabled)
	if err != nil || !on {
		w.rej.Inc("tier2_btc_disabled")
		w.dgSkip("tier2_btc_disabled")
		return nil // 缺键/读败=fail-closed 停部署（同 tier2_enabled 律）
	}
	if !w.autoPurchaseOn() {
		w.dgSkip("auto_purchase_off")
		return nil
	}
	inFlight, err := w.tier2InFlight(ctx)
	if err != nil {
		w.rej.Inc("tier2_btc_read_fail")
		return err
	}
	if inFlight > 0 {
		w.dgSkip("tier2_btc_inflight")
		return nil
	}
	cfg, ok := w.tier2BtcConfig(ctx)
	if !ok {
		w.rej.Inc("tier2_btc_config_missing")
		return nil
	}
	spot, err := w.tier2BtcSpot(ctx)
	if err != nil || spot <= 0 {
		w.rej.Inc("tier2_btc_spot_missing")
		w.dgSkip("tier2_btc_spot_missing")
		return nil // 现价缺位=USD 折算无本 fail-closed（不臆价）
	}
	parked, err := w.tier2BtcParked(ctx, spot, cfg.usableFrac)
	if err != nil {
		w.rej.Inc("tier2_btc_balance_read_fail")
		log.Printf("ALERT [earn] tier2-BTC 户余额读败——本拍让位: %v", err)
		return nil
	}
	book, err := w.tier2Committed(ctx)
	if err != nil {
		w.rej.Inc("tier2_btc_read_fail")
		return err
	}
	committed := book.BTC + book.Other
	busyUly := mergeUlySet(book.UlyBTC, book.UlyOther)
	headroom := tier2BtcHeadroom(parked, committed, cfg.maxUSD, cfg.clip)
	if headroom <= 0 {
		w.dgSkip("tier2_btc_no_headroom")
		return nil
	}
	// 败后全局节流/产品冷却表与 USDT 臂共享（venue 负载上限与币种
	// 正交——同 venue 429 风暴防双倍锤击；产品键域天然不相交）。
	if time.Since(w.lastTier2FailAt) < 5*time.Minute {
		w.rej.Inc("tier2_backoff")
		w.dgSkip("tier2_btc_backoff")
		return nil
	}
	cands, err := w.tier2BtcCandidates(ctx, cfg, spot)
	if err != nil {
		w.rej.Inc("tier2_btc_read_fail")
		return err
	}
	now := time.Now()
	for pid, t := range w.tier2FailAt {
		if now.Sub(t) >= tier2OpenFailCooldown {
			delete(w.tier2FailAt, pid)
		}
	}
	live := cands[:0]
	for _, c := range cands {
		if t, ok := w.tier2FailAt[c.ProductID]; ok && now.Sub(t) < tier2OpenFailCooldown {
			continue
		}
		live = append(live, c)
	}
	if len(cands) > 0 && len(live) == 0 {
		w.dgSkip("tier2_btc_open_backoff")
		return nil
	}
	pick, ok := pickTier2(live, busyUly, cfg.minDist, headroom, cfg.clip)
	if !ok {
		if w.tier2BtcFeedStale(ctx) {
			w.dgSkip("tier2_btc_stale_feed")
		} else {
			w.dgSkip("tier2_btc_no_product")
		}
		return nil
	}
	sref, ok := w.tier2StrategyRef(ctx)
	if !ok {
		w.rej.Inc("tier2_btc_config_missing")
		w.dgSkip("tier2_btc_config_missing")
		return nil
	}
	// BTC 名义=notionalUSD/armSpot 截 8dp（venue notionalSz 币本位——
	// dcdexec.Spec.NotionalSz 透传；NotionalAmt=实发截断额=泊行
	// btc_amount 对账锚）。
	btcAmt := math.Trunc(pick.NotionalUSD/spot*1e8) / 1e8
	btcSz := strconv.FormatFloat(btcAmt, 'f', 8, 64)
	btcSz = strings.TrimSuffix(strings.TrimRight(btcSz, "0"), ".")
	spec := Tier2Spec{StrategyRef: sref, ProductID: pick.ProductID, Uly: pick.Uly,
		Direction: "C", Template: "dcd_call", NotionalUSD: pick.NotionalUSD,
		NotionalCcy: btcLockCcy, NotionalAmt: btcAmt, NotionalSz: btcSz,
		AnchorPx: cfg.anchorPx, Strike: pick.Strike, Spot: spot, APR: pick.APR,
		TermDays: pick.TermDays, DistPct: pick.DistPct, WorstLoss: pick.NotionalUSD}
	execID, err := w.t2open(ctx, spec)
	if err != nil {
		w.rej.Inc("tier2_open_failed")
		w.lastTier2FailAt = time.Now()
		if w.tier2FailAt == nil {
			w.tier2FailAt = map[string]time.Time{}
		}
		w.tier2FailAt[pick.ProductID] = time.Now()
		log.Printf("ALERT [earn] tier2-BTC DCD 开仓败 %s %.8f BTC≈%.2f USD（%v）——产品冷却 %s+全局节流 5min",
			pick.ProductID, btcAmt, pick.NotionalUSD, err, tier2OpenFailCooldown)
		return nil // 让位不连坐——BTC 留户
	}
	w.lastTier2FailAt = time.Time{}
	delete(w.tier2FailAt, pick.ProductID)
	w.tier2Book(ctx, spec, execID)
	return nil
}
