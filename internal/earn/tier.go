// tier.go —— O-70470 分层停泊 tier2 收益增强层（诊断①结构缺口根修：
// 原扫资单终点=Simple Earn 活期 ~1%，$8356 备付金永不参评更高收益面，
// 同额泊 DCD 13–72% APR 年差 $585–1000 白捡不捡）。
//
// 分层模型（spec 钦定）：
//
//	tier0=交易户保证金缓冲——既有 floor(collateral reserve)+positionCover
//	  量扣截量已冻在交易户，本层不动；
//	tier1=活期流动性备付——earn.tier1_reserve_usd 保底留活期 T+0，
//	  晋级放量/开仓赎回 RedeemToTrading 应战硬约束；
//	tier2=收益增强层——活期超出 tier1∧未部署部分，封顶
//	  earn.tier2_max_usd，单笔 clip earn.tier2_clip_usd，锁仓≤30d，
//	  标的=OKX DCD P 向（锁 USDT 卖 put 收益），单 uly 方向不叠。
//
// DCD 转换风险量化入账（spec 禁线——不许当无风险息差卖）：卖 put
// 被接盘=按 strike 价接 BTC——决策行/量表载 strike(接盘成本)/spot/
// dist 安全边际/worst_loss 本金界；前置闸 dist≥earn.tier2_min_dist_pct
// ∧apr≥earn.tier2_min_apr∧单 uly 不叠，叠加 dcdexec.Open 内
// riskcap+Gate.Check 风险环可裁面。strategy_ref=fin_strategy 伞行
// （template_ref='earn_tier2'，state=retired——lifecycle 环天然跳过；
// Gate.Check 要 StrategyRef!=0∧敞口 JOIN fin_strategy 方计入，复审
// 驳回实证哨兵 0=恒 intent_incomplete 拒+敞口隐身双伤）。
//
// 执行径=复用 dcdexec.Open 全链（quote→风控闸→fin_execution→摆渡
// →trade→order-status 定真态→fin_position 同事务）——venue 三步缝/
// 幂等/歧态势律全继承，结算=dcdSettleReconcile 既有 venue 级对账拍
// 按 venue_ord_id 确证收敛，回款落 funding→idleFund 扫回活期自愈环。
package earn

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"time"
)

const (
	// tier2StrategyTemplate 备付分配伞策略 template_ref（fin_0357 种子行；
	// 运行期按 template_ref 解析真 id——bigserial 不钉死值，种子缺席=
	// tier2_config_missing fail-closed 不部署）。
	tier2StrategyTemplate = "earn_tier2"
	keyTier2Enabled       = "earn.tier2_enabled"
	keyTier1Reserve       = "earn.tier1_reserve_usd"
	keyTier2Max           = "earn.tier2_max_usd"
	keyTier2Clip          = "earn.tier2_clip_usd"
	keyTier2MinAPR        = "earn.tier2_min_apr"
	keyTier2MinDist       = "earn.tier2_min_dist_pct"
	tier2Dir              = "P" // 锁计价币(USDT)卖 put——备付本位匹配
	tier2TermMax          = "30 days"
	// tier2FeedMaxAge 产品快照新鲜度界——SG 桥投影断供实证（2026-12-07
	// md_dcd_product max(ts)=11-10 陈月余）：陈快照的 strike/spot/apr
	// 是月前值，dist 闸按旧价放行=接盘风险量化失真——feed 陈即整层
	// 让位（fail-closed：宁泊活期不拿旧价参评）。
	tier2FeedMaxAge = "72 hours"
	// tier2OpenFailCooldown 单产品开仓败冷却窗——venue 侧恒拒
	// （quote 无报价/产品停挂）按产品粒度冷却让位次优候选；窗内
	// 到期重试（瞬时拒自愈径不误杀），窗外复位防永久拉黑。
	tier2OpenFailCooldown = 30 * time.Minute
)

// Tier2Spec tier2 开仓规格（earn 域自持型——cmd 装配层适配为
// dcdexec.Spec，earn 不反向依赖 trading/dcdexec 防域循环）。
type Tier2Spec struct {
	StrategyRef int64 // fin_strategy 伞行 id（tier2StrategyRef 解析——闸/exposure JOIN 键）
	ProductID   string
	Uly         string
	Direction   string // 'P'|'C'
	Template    string // dcd_put|dcd_call
	NotionalUSD float64
	// O-70630 币本位字段（BTC 臂）：NotionalCcy=锁仓币（空=USDT 旧径）、
	// NotionalAmt=锁仓币本位数量（BTC 额——泊行 btc_amount/对账锚）、
	// NotionalSz=venue notionalSz 串（8dp 截断形——透传 dcdexec.Spec）、
	// AnchorPx=开仓时守锚值（锚守实证载荷——strike≥anchor 裁定证）。
	NotionalCcy string
	NotionalAmt float64
	NotionalSz  string
	AnchorPx    float64
	Strike      float64 // 接盘成本 USDT/BTC
	Spot        float64 // 决策时现价
	APR         float64
	TermDays    float64
	DistPct     float64 // P 向=(spot-strike)/spot；C 向=(strike-spot)/spot OTM 距
	WorstLoss   float64 // 被接盘全损界=notional（全额抵押买入，BTC→0 上界）
}

// AttachTier2Open 挂 tier2 开仓缝（产线=dcdexec.Open 装配闭包；nil=
// 收益层让位只观测不动钱——测试/凭据缺席面）。
func (w *Worker) AttachTier2Open(fn func(ctx context.Context, s Tier2Spec) (int64, error)) *Worker {
	w.t2open = fn
	return w
}

// Tier2Yield tier2 收益层单拍（scan 末拍同件导出——装配层桩测直触面；
// 生产径=Run→scan 内嵌调用零漂移）。
func (w *Worker) Tier2Yield(ctx context.Context) error { return w.tier2Yield(ctx) }

// tier2Yield scan 末拍：tier2 收益层部署评估（让位不连坐——败=计数+
// ALERT 下拍重试，同 sweep 退避律防 venue 锤击）。
func (w *Worker) tier2Yield(ctx context.Context) error {
	if w.t2open == nil {
		w.dgSkip("tier2_opener_absent")
		return nil
	}
	on, err := w.cfg.GetBool(keyTier2Enabled)
	if err != nil || !on {
		w.rej.Inc("tier2_disabled")
		w.dgSkip("tier2_disabled")
		return nil // 缺键/读败=fail-closed 停部署（同 autoPurchaseOn 律）
	}
	if !w.autoPurchaseOn() {
		w.dgSkip("auto_purchase_off")
		return nil // 自动申购总闸同罩——停用中 tier2 不动钱
	}
	// 在途让位同 sweepIdle 律——fin_execution open<1h=钱在途不叠注
	// （共享件=tier_btc.go tier2InFlight——BTC 臂同闸同件防口径漂移）。
	inFlight, err := w.tier2InFlight(ctx)
	if err != nil {
		w.rej.Inc("tier2_read_fail")
		return err
	}
	if inFlight > 0 {
		w.dgSkip("tier2_inflight")
		return nil
	}
	cfg, ok := w.tier2Config(ctx)
	if !ok {
		w.rej.Inc("tier2_config_missing")
		return nil
	}
	parked, err := w.tier2Parked(ctx)
	if err != nil {
		w.rej.Inc("tier2_balance_read_fail")
		log.Printf("ALERT [earn] tier2 活期余额读败——本拍让位: %v", err)
		return nil
	}
	book, err := w.tier2Committed(ctx)
	if err != nil {
		w.rej.Inc("tier2_read_fail")
		return err
	}
	// O-70630 币种分桶消费：USDT 臂 committed=USD 稳定币+Other 保守
	// 双边计；uly=USD 桶∪Other 桶（BTC 臂名义/uly 不挤占本臂——
	// 跨臂同 underlying 并存=collar 结构非同币叠注）。
	committed := book.USD + book.Other
	busyUly := mergeUlySet(book.UlyUSD, book.UlyOther)
	headroom := tier2Headroom(parked, committed, cfg)
	if headroom <= 0 {
		w.dgSkip("tier2_no_headroom")
		return nil
	}
	// O-70570 败后全局节流（原同因键退避改造——轮换后键必异同退避
	// 失效，实证 scan 拍频~2s/拍连珠 quote 触 venue 429 风暴）：任何
	// t2open 败后 5min 内整层不再发起——venue 负载上限与轮换正交，
	// 产品粒度裁让位归 tier2FailAt 冷却表；置候选查询前省连珠窗
	// 内重复 DISTINCT ON 读。
	if time.Since(w.lastTier2FailAt) < 5*time.Minute {
		w.rej.Inc("tier2_backoff")
		w.dgSkip("tier2_backoff")
		return nil
	}
	cands, err := w.tier2Candidates(ctx, cfg.minAPR)
	if err != nil {
		w.rej.Inc("tier2_read_fail")
		return err
	}
	// O-70570 开仓败产品冷却轮换：venue 恒拒产品占位首候选会空转
	// 饿死次优（实证 52927 同产 5min 周期锤 quote 至到期）——冷却
	// 窗内滤出让位次优；全员冷却=整层让位如实记名（非「无货」）。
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
		w.dgSkip("tier2_open_backoff")
		return nil
	}
	pick, ok := pickTier2(live, busyUly, cfg.minDist, headroom, cfg.clip)
	if !ok {
		if w.tier2FeedStale(ctx) {
			w.dgSkip("tier2_stale_feed")
		} else {
			w.dgSkip("tier2_no_product")
		}
		return nil
	}
	// 伞策略行解析（闸 StrategyRef!=0 硬要件+敞口 JOIN 键——缺席=
	// config_missing fail-closed 不部署，哨兵 0 径已被复审驳回实证）
	sref, ok := w.tier2StrategyRef(ctx)
	if !ok {
		w.rej.Inc("tier2_config_missing")
		w.dgSkip("tier2_config_missing")
		return nil
	}
	spec := Tier2Spec{StrategyRef: sref, ProductID: pick.ProductID, Uly: pick.Uly, Direction: tier2Dir,
		Template: "dcd_put", NotionalUSD: pick.NotionalUSD, Strike: pick.Strike,
		Spot: pick.Spot, APR: pick.APR, TermDays: pick.TermDays,
		DistPct: pick.DistPct, WorstLoss: pick.NotionalUSD}
	execID, err := w.t2open(ctx, spec)
	if err != nil {
		w.rej.Inc("tier2_open_failed")
		w.lastTier2FailAt = time.Now()
		if w.tier2FailAt == nil {
			w.tier2FailAt = map[string]time.Time{}
		}
		w.tier2FailAt[pick.ProductID] = time.Now()
		log.Printf("ALERT [earn] tier2 DCD 开仓败 %s %.2f USDT（%v）——产品冷却 %s+全局节流 5min", pick.ProductID, pick.NotionalUSD, err, tier2OpenFailCooldown)
		return nil // 让位不连坐——钱留活期
	}
	w.lastTier2FailAt = time.Time{}
	delete(w.tier2FailAt, pick.ProductID) // 成交复位冷却——下次败重新计窗
	w.tier2Book(ctx, spec, execID)
	return nil
}

// tier2Config 热读五键（缺一=fail-closed 不部署——半配置臆造参数禁）。
type tier2Cfg struct {
	reserve, maxUSD, clip, minAPR, minDist float64
}

func (w *Worker) tier2Config(ctx context.Context) (tier2Cfg, bool) {
	var c tier2Cfg
	var err error
	if c.reserve, err = w.getF(keyTier1Reserve); err != nil {
		return c, false
	}
	if c.maxUSD, err = w.getF(keyTier2Max); err != nil {
		return c, false
	}
	if c.clip, err = w.getF(keyTier2Clip); err != nil {
		return c, false
	}
	if c.minAPR, err = w.getF(keyTier2MinAPR); err != nil {
		return c, false
	}
	if c.minDist, err = w.getF(keyTier2MinDist); err != nil {
		return c, false
	}
	// 闸帽夹（复审实证补面：risk.max_notional_usd 种子=500——clip>闸帽
	// 单笔必遭 notional_cap 拒白转；clip 有效值=min(配置,闸帽)，读败=
	// fail-closed 同其他键律）。
	gateCap, err := w.getF("risk.max_notional_usd")
	if err != nil {
		return c, false
	}
	if gateCap > 0 && gateCap < c.clip {
		c.clip = gateCap
	}
	return c, true
}

// tier2Headroom 纯函数——tier 预算核算（桩测面）：
// tier1=reserve 保底活期；tier2 额度=min(maxUSD, parked−reserve−committed)；
// 单笔 clip 截量。committed=已部署 tier2 名义（含在途 open/ambiguous）。
func tier2Headroom(parked, committed float64, c tier2Cfg) float64 {
	tier2Cap := math.Min(c.maxUSD, parked-c.reserve)
	h := tier2Cap - committed
	if h < 0 {
		return 0
	}
	return math.Min(h, c.clip)
}

// tier2Parked 活期停泊 USDT 现读（SavingsBalance raw——amt 口径同
// refreshParkingSnapshot：amt 已含 pending 不双计）。
func (w *Worker) tier2Parked(ctx context.Context) (float64, error) {
	if w.api == nil {
		return 0, fmt.Errorf("earn venue 未挂接")
	}
	raw, err := w.api.SavingsBalance(ctx)
	if err != nil {
		return 0, err
	}
	var rows []struct {
		Ccy string `json:"ccy"`
		Amt string `json:"amt"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return 0, err
	}
	var bal float64
	for _, r := range rows {
		if r.Ccy == w.ccy {
			bal += parseAmt(r.Amt)
		}
	}
	return bal, nil
}
