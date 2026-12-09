// Package earn —— Earn 停泊态+动态比较底执行面（D-0006 业主令「金钱不眠」）。
// 员工「配管」（编制册投资域既有卡：闲置不瞒报/承接位自动枚）在岗三件套：
//  1. Earn 现率采集：公开面 lending-rate-summary→md_earn_rate 事实行（采不到=告警
//     计数不入假值）；研究域动态比较底与停泊决策同源此表。
//  2. 扫额回拢：交易户闲余 USDT（WS 快照行 avail，鲜<5min）>earn.sweep_min_usd（热启）
//     →EarnTransfer(deposit) 回存；失败=告警计数+下拍重试（不静默）。
//  3. 开仓前置赎回 RedeemToTrading：执行链 leg1 前调用（EarnTransfer(redeem,
//     notional+buffer)）；赎回/划转败=fail-closed 不开仓。
//  4. 残币处置（T-0439 钱径风控面——原 T-0095 v3 杂币归口下线）：扫袋白名单
//     外交易户余量=未授权敞口——阈上走执行径市价清 USDT（复用 execution
//     缝 Place/Resolve 不新造下单码），终拒不可卖入 fin_known_residual 豁免册，
//     败/歧态升件不补单；白名单内（计价币）残币仍零换手停泊旧径；
//     ev_position 腿平主触发+ev_account 巡检兜底。
//
// 留痕：每次钱动落 fin_risk_decision（reason=transfer——内部移动不走敞口判）；
// earn_in/earn_out 现金流行自 T-0060 停写（venue 内部划转 NAV 零影响，单边
// 落行=等额假差），留痕径=decision 行+md_account_events earn_parking 事件行。
// 快照纪律：earn 余额快照只事件锚定写（boot 首读+移动后刷）——周期态摄入禁新增。
package earn

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"o/internal/platform/events"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/notify"
	"o/internal/platform/rejects"
	"o/internal/platform/roster"
	"o/internal/trading/okxexec"
)

const (
	defaultVenue   = "okx"
	defaultCcy     = "USDT" // Earn 停泊本位（杂币不入账闭集；枚举面限 USDT 同规）
	beatEvery      = 30 * time.Second
	parkingSrcBoot = "earn_boot" // 快照行 src：boot 首读
	parkingSrcMove = "earn_move" // 快照行 src：移动后事件锚定刷
	// keyAutoPurchase T-0342 停用开关键（app_config JSON bool——生产缺键
	// =fail-closed 停申购；播种默认 true 保持现行为）。
	keyAutoPurchase = "earn.auto_purchase_enabled"
)

// VenueAPI venue 停泊面（注入式——earn 不识 venue 方言，产线=okxexec.Client）。
type VenueAPI interface {
	SavingsPurchase(ctx context.Context, ccy string, amt float64) error
	SavingsRedeem(ctx context.Context, ccy string, amt float64) error
	// SavingsBalance raw 返回（client.go T-holding 契约——earn 侧按 ccy 过滤解析）。
	SavingsBalance(ctx context.Context) (json.RawMessage, error)
	AssetTransfer(ctx context.Context, ccy string, amt float64, from, to string) (clTID, transID string, err error)
	AssetTransferState(ctx context.Context, ccy, clTID string) (string, error)
	// O-70630 BTC 臂备付现读缝（funding/trading 户逐币可用余——
	// okxexec.Client 同签名实现直挂；crypto 锁仓币无 Savings 面
	// 备付判据只能走户余额）。FundingAvail 兼作 O-81783 赎回到账
	// 实读（OKX /asset/balances 适配）。
	FundingAvail(ctx context.Context, ccy string) (float64, error)
	TradingAvailBal(ctx context.Context, ccy string) (float64, error)
}

// Worker 配管在岗体（rateFn 可注入=测试面；api 缺席=仅现率采集在岗；
// venue/ccy 字段化——生产默认 okx/USDT，测试键域隔离用）。
type Worker struct {
	al    *notify.Alerter
	pool  *pgxpool.Pool
	cfg   *config.Client
	rej   *rejects.Door
	api   VenueAPI
	venue string
	ccy   string
	// idle 交易户闲余现读件（T-0048：快照行出局——availEq 实读注入；
	// nil/读败=fail-closed 禁动钱）。
	idle func(ctx context.Context) (float64, error)
	// idleFund funding 户闲余现读件（T-0149 ②：入金天然落 funding 户——
	// 钱到即闲而原扫面只看交易户=真缺口；/asset/balances REST 低频件）。
	idleFund func(ctx context.Context) (float64, error)
	// coins 交易户逐币可动余量现读件（残币处置判据源；nil=处置让位）。
	coins func(ctx context.Context) (map[string]float64, error)
	// liab venue 负债现读件（O-40829 意向豁免判据④——nil=源缺席降级）。
	liab   func(ctx context.Context) (bool, error)
	rateFn func(ctx context.Context) (okxexec.RateSummary, error)
	// haltStaleAfter 停摆置位显形阈（工单#22248①——生产 24h；
	// 注入位=测缝，updated_at 受 bump_config_generation 触发器保护
	// 测试不可回拨故开时长注入）。
	haltStaleAfter time.Duration
	mu             sync.Mutex // 单飞锁：redeem 持锁必进（开仓不排队），sweep TryLock 让位
	// T-0059 同因退避：上一拍 sweep 败（amt 近似+时点）——同因 5min 内不再发
	// （终拒后同参重试=死锁环实证；告警随尝试节拍自然 ≤1 条/5min）。
	lastSweepFailAmt float64
	lastSweepFailAt  time.Time
	// lastReserveTopup 抵押保底泊资冷却锚（O-41364——15min 窗内不重复
	// RedeemToTrading：读面滞后/连败防锤 venue）。
	lastReserveTopup time.Time
	// O-70470 tier2 收益层：开仓缝注入件+败后全局节流锚（O-70570 改
	// 全局时点制——轮换后同因键退避失效，venue 负载上限独立成立）。
	t2open          func(ctx context.Context, s Tier2Spec) (int64, error)
	lastTier2FailAt time.Time
	// redeemSettleWait/redeemSettlePoll 赎回到账轮询窗（生产默认 90s/500ms；
	// 测试注入短窗——异步部分到账不得按发起额盲转）。
	redeemSettleWait time.Duration
	redeemSettlePoll time.Duration
	// O-70570 tier2 开仓败产品冷却表（productID→败时点）——确定性挑选
	// 首个可行者语义下，venue 恒拒产品（52927 无报价等）占位首候选
	// 空转饿死其余可报价候选；败后冷却窗内滤出候选让位次优。
	tier2FailAt map[string]time.Time
	// dg/dgMu 决策上下文聚合窗（O-69400 件②——拍聚合 digest 落
	// ops_event 量表；独立锁因 afterMove 走 w.mu 持锁执行径跨径竞）。
	dgMu        sync.Mutex
	dg          econWin
	dgCpAt      time.Time
	dgBootFlush bool
}

// NewWorker 装配（api 未挂接=现率采集岗；AttachVenue 后停泊钱动上岗）。
func NewWorker(pool *pgxpool.Pool, cfg *config.Client) *Worker {
	return &Worker{pool: pool, cfg: cfg, venue: defaultVenue, ccy: defaultCcy,
		haltStaleAfter:   24 * time.Hour,
		redeemSettleWait: 90 * time.Second, redeemSettlePoll: 500 * time.Millisecond,
		rej: rejects.New("earn", "rate_fetch_failed", "rate_parse_failed", "missing_param",
			"idle_missing", "idle_fund_missing", "sweep_skip_inflight", "sweep_busy", "sweep_backoff", "venue_absent",
			"deposit_failed", "transfer_ambiguous", "compensation_failed", "auto_purchase_off",
			"snapshot_refresh_failed", "write_err", "custody_marked", "transfer_rejected",
			"residual_exposure", "residual_clear_failed", "residual_exempted",
			"residual_clear_halted", "sweep_intent_exempt",
			"sweep_collateral_reserve", "reserve_topup_failed", "reserve_topup_cooldown",
			"sweep_position_cover", "cover_read_fail",
			"clearer_absent", "gross_fallback",
			"tier2_disabled", "tier2_config_missing", "tier2_balance_read_fail",
			"tier2_read_fail", "tier2_backoff", "tier2_open_failed",
			"tier2_btc_disabled", "tier2_btc_config_missing", "tier2_btc_balance_read_fail",
			"tier2_btc_read_fail", "tier2_btc_spot_missing", "redeem_inflight"),
		rateFn: func(ctx context.Context) (okxexec.RateSummary, error) {
			return okxexec.LendingRateSummary(ctx, defaultCcy)
		}}
}

// AttachVenue 挂接 venue 停泊面（cmd 装配层凭据就位后调用——earn 不解凭据）。
func (w *Worker) AttachVenue(api VenueAPI) { w.api = api }

// AttachAlerter 挂告警器（nil=静默降级）。
func (w *Worker) AttachAlerter(a *notify.Alerter) { w.al = a }

// AttachIdle 挂交易户闲余现读件（装配层接线——availEq 口径）。
func (w *Worker) AttachIdle(fn func(ctx context.Context) (float64, error)) { w.idle = fn }

// AttachIdleFunding 挂 funding 户闲余现读件（T-0149——入金落 funding 天然
// 闲资面；装配层=AssetBalances 找 USDT availBal）。
func (w *Worker) AttachIdleFunding(fn func(ctx context.Context) (float64, error)) { w.idleFund = fn }

// AttachCoins 挂交易户逐币可动余量现读件（T-0439 残币处置判据源）。
func (w *Worker) AttachCoins(fn func(ctx context.Context) (map[string]float64, error)) *Worker {
	w.coins = fn
	return w
}

// Run 配管上岗（Register+BeatLoop 30s+扫描循环；boot 首读刷停泊快照——事件锚定形）。
func (w *Worker) Run(ctx context.Context, errc chan<- error) {
	if err := roster.Register(ctx, w.pool, "配管", "portfolio", "闲置承接岗——Earn 停泊+现率采集", nil); err != nil {
		errc <- fmt.Errorf("配管 register: %w", err)
		return
	}
	go roster.BeatLoop(ctx, w.pool, "配管", 30*time.Second, errc)
	w.dgBootFlush = !w.dgRestore(ctx)
	defer func() { w.dgFlush(context.Background()) }()
	if err := w.refreshParkingSnapshot(ctx, parkingSrcBoot); err != nil {
		log.Printf("[earn] boot 停泊快照缺席（凭据落位后移动时自愈）: %v", err)
	}
	// 事件化（T-0048：周期环拆——unified 余额帧 ev_account 驱动一拍；
	// T-0095 v3：+ev_position 腿平主触发（close 执行后扫残币——复用不新造环））。
	events.ListenLoop(ctx, w.pool, "earn", []string{"ev_account", "ev_position"}, w.scan)
}

// scan 一拍三件：现率采样（独立——败不连坐扫额）+抵押保底泊资（O-41364
// ——sweep 反向=redeem 复用件，钱先到判据才有据）+扫额回拢+残币归口。
func (w *Worker) scan(ctx context.Context) error {
	w.dgBeat() // O-69400 件②：器官搏动计数+到窗 digest 冲刷
	w.pollRate(ctx)
	w.collateralReserveTopup(ctx)
	if err := w.sweepIdle(ctx); err != nil {
		return err
	}
	if err := w.sweepResidual(ctx); err != nil {
		return err
	}
	if err := w.tier2Yield(ctx); err != nil { // O-70470：分层停泊 tier2 收益层末拍（让位不连坐）
		return err
	}
	if err := w.tier2BtcYield(ctx); err != nil { // O-70630：BTC 本位 tier2-C 臂末拍（同让位律）
		return err
	}
	w.tier2BookGapAudit(ctx) // O-71170：tier2Book 静默零行兜底审计（只读+24h 去重升件不连坐）
	return nil
}

// pollRate 现率采样→md_earn_rate 事实行（append-only；采不到=计数不入假值）。
func (w *Worker) pollRate(ctx context.Context) {
	rs, err := w.rateFn(ctx)
	if err != nil {
		w.rej.Inc("rate_fetch_failed")
		log.Printf("ALERT [earn] Earn 现率采样败（不入假值）: %v", err)
		return
	}
	if rs.AvgRate <= 0 {
		w.rej.Inc("rate_parse_failed")
		log.Printf("ALERT [earn] Earn 现率采样空值（avgRate=%v）——不入假值", rs.AvgRate)
		return
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO md_earn_rate(ts,venue,ccy,rate) VALUES(now(),$1,$2,$3)
		ON CONFLICT (venue,ccy) DO UPDATE SET ts=EXCLUDED.ts,rate=EXCLUDED.rate`, w.venue, w.ccy, rs.AvgRate); err != nil {
		w.rej.Inc("write_err")
		log.Printf("[earn] md_earn_rate 写败: %v", err)
	}
}

// autoPurchaseOn T-0342 停用开关热读：earn.auto_purchase_enabled——只闸 O 发起的
// 自动申购（sweep 回存/funding 直购/残币归口）；开仓赎回 RedeemToTrading 不经
// 此闸（票面钦定边界——停开关不得误伤开仓资金可用性）。读败/缺键=false
// fail-closed+计数门。
func (w *Worker) autoPurchaseOn() bool {
	on, err := w.cfg.GetBool(keyAutoPurchase)
	if err != nil || !on {
		w.rej.Inc("auto_purchase_off")
		return false
	}
	return true
}

// depositIdleFunding funding 户闲资直购 Earn（T-0149 ②：funding→Earn 单跳
// 免摆渡；58350 竞态幂等+clientId 幂等键+歧态禁补单 fail-closed 同规——
// 败=计数+ALERT+同因 5min 退避）。
func (w *Worker) depositIdleFunding(ctx context.Context, amt float64) bool {
	if !w.autoPurchaseOn() {
		w.dgSkip("auto_purchase_off")
		return false // T-0342 防线内再闸——停用中直购不发（钱留 funding 户）
	}
	// T-0149 返修①：入段前同参 5min 退避闸——lastSweepFailAmt/At 读闸与
	// 交易户径同构（连败两拍第二拍不重发死锁环根修）。
	if time.Since(w.lastSweepFailAt) < 5*time.Minute && math.Abs(amt-w.lastSweepFailAmt) < 0.01 {
		w.rej.Inc("sweep_backoff")
		w.dgSkip("sweep_backoff")
		return false
	}
	if !w.mu.TryLock() {
		w.rej.Inc("sweep_busy")
		w.dgSkip("sweep_busy")
		return false
	}
	defer w.mu.Unlock()
	if err := w.api.SavingsPurchase(ctx, w.ccy, amt); err != nil {
		w.rej.Inc("deposit_failed")
		log.Printf("ALERT [earn] funding 户直购败 %.8f USDT（%v）——钱留 funding 户，同因 5min 退避", amt, err)
		w.lastSweepFailAmt, w.lastSweepFailAt = amt, time.Now()
		return false
	}
	w.afterMove(ctx, "earn_deposit", w.ccy, amt, "earn_out", -amt,
		"funding", "earn",
		fmt.Sprintf("funding 户闲资 %.8f USDT 直购 Earn 停泊（入金落 funding 径 T-0149）", amt))
	return true
}

// tradingIdleUSDT 交易户闲余（venue 现读件——快照出局；读件缺/读败=fail-closed 禁动钱）。
func (w *Worker) tradingIdleUSDT(ctx context.Context) (float64, bool, error) {
	if w.idle == nil {
		w.rej.Inc("idle_missing")
		return 0, false, nil
	}
	avail, err := w.idle(ctx)
	if err != nil {
		w.rej.Inc("idle_missing")
		log.Printf("ALERT [earn] 交易户闲余现读败——扫额让位 fail-closed: %v", err)
		return 0, false, nil
	}
	return avail, true, nil
}

// getF 标量判据读（typed client——T-0018 标量契约根修口径；缺/坏=fail-closed 上抛）。
func (w *Worker) getF(k string) (float64, error) { return w.cfg.GetFloat(k) }
