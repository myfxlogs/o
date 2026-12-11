// Package qtywatch —— O-70700 币量守成观测臂（O-70660 裁定 Q4 件——
// 判据码零动纯观测非闸）：
//
//	① venue 实读 per-ccy 核验：venue 持仓全币种快照（交易户
//	  cashBal+stgyEq 现金基 + funding bal + savings amt + dcd 在持/
//	  在途名义 + fin_transit_hold 在途回加——与 okxQtyNAV 三分量
//	  +在途挂账同构）vs ledger {ccy:qty} 向量（fin_cashflow venue=
//	  'okx' 非 earn_in/out 全量 + parked/dcdBase/nativeBase 三组件
//	  ——internal/ledger 导出函数同源消费禁第二副本漂移）；数量差
//	  超阈→ops_event 升件（escpost.Insert 对账域——只述事实不闸
//	  不停）。**venue→ledger 反向枚举**——既有 recon 白名单
//	  (FundCcy/wl) 是 ledger 驱动，venue 持仓而账本零足迹的币
//	  （空投/未建账/册外）结构性隐身，本臂补此盲；
//	② 成本缺失币监控：成本=0 而数量≠0 的币（fin_order_leg 现货腿
//	  均价法回放 covered=0 或 venueQty>covered——零成本认可件）
//	  数量异动告警——售出/增持被静默时显形；异动基线=本臂上拍
//	  量表快照（ops_event 量表行 JSON——self_state/dcd_live 指纹
//	  同例零新表）；
//	③ 持仓面对账（O-100010④）：venue /account/positions signed
//	  合约量 vs 账本 O 在持 exec 腿+册外仓册——币量向量不含衍生品
//	  敞口，本臂补 SWAP 持仓盲区（裸仓/错配仓结构性隐身面）；
//	④ 告警径=ops_event 升件（escpost 唯一 Go 写径——票抑/去重/
//	  经济闸全继承），valence 由差额量级承载于 note 机读段。
//
// 判据边界（如实登记）：mtm 盯市偏移不入量域（USD 口径件——qty
// 探针对照面=现金基两侧同不含 upl）；usd 豁免近似=静态+跟踪行
// amount_usd 合计（trackedExempt resolver 机件不复制——破带/
// 回退语义归 ledger recon 本体，本臂只压已定性静态豁免）；qty
// 豁免跨账户合计（recon 按 account_id 精确扣——venue 级折叠面
// 宁宽勿漏方向=多豁非漏报）；无价币差=相对阈照报（无价≠静默
// 同 recon 判例）。
package qtywatch

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger"
	"o/internal/platform/config"
	"o/internal/platform/notify"
	"o/internal/platform/rejects"
	"o/internal/platform/roster"
	"o/internal/platform/writefail"
)

// Getter venue 签名 GET 窄面（cmd/research authClient 同形满足——
// 结构化接口禁 import cmd 面；okxexec.Client.ReadOnly 同形）。
type Getter interface {
	Get(ctx context.Context, pathWithQuery string) (json.RawMessage, error)
}

// Runner 币量守成观测岗（md 池=价格面/fin 池=账面+升件+快照）。
type Runner struct {
	pool *pgxpool.Pool // md 池（md_ticks 价格面）
	fin  *pgxpool.Pool // fin 池（fin_* 账面+ops_event+ops_esc）
	cfg  *config.Client
	al   *notify.Alerter
	get  Getter
	rej  *rejects.Door
}

func NewRunner(pool *pgxpool.Pool, cfg *config.Client) *Runner {
	return &Runner{pool: pool, cfg: cfg,
		rej: rejects.New("qtywatch", "venue_read", "ledger_read", "price_read",
			"scan_err", "snapshot_write", "esc_write")}
}

// AttachFin fin 池挂接（账面/升件/快照写面——缺席=观测面让位）。
func (r *Runner) AttachFin(pool *pgxpool.Pool) *Runner { r.fin = pool; return r }

// AttachAlerter 告警器挂接（boot 级异常面——可选 nil 静默）。
func (r *Runner) AttachAlerter(a *notify.Alerter) *Runner { r.al = a; return r }

// AttachVenue venue 签名读面挂接（readcred authClient——缺席=
// venue 快照读败让位本拍，fail-closed 不假零）。
func (r *Runner) AttachVenue(g Getter) *Runner { r.get = g; return r }

// Run 在编岗+低频拍（注册+心跳 30s+拍距热启 research.qtywatch.
// interval_min 缺省 30min——对账域慢变面低频拍钦定形）。
func (r *Runner) Run(ctx context.Context, errc chan<- error) {
	if err := roster.Register(ctx, r.pool, "币量守成", "research",
		"币量守成观测——venue全币种快照vs账本{ccy:qty}向量对拍+成本缺失币异动告警（O-70700纯观测零闸）", nil); err != nil {
		errc <- fmt.Errorf("币量守成 register: %w", err)
		return
	}
	go roster.BeatLoop(ctx, r.pool, "币量守成", 30*time.Second, errc)
	for {
		interval := 30 * time.Minute
		if v, err := r.cfg.GetFloat("research.qtywatch.interval_min"); err == nil && v > 0 {
			interval = time.Duration(v * float64(time.Minute))
		}
		if err := r.scan(ctx); err != nil {
			r.scanFail(ctx, err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval): // sched-exempt-ok 观测面无推送源——周期拍唯一径
		}
	}
}

// scanFail 拍败自报（O-99998 观测失明根修——roster heartbeat 只证
// 进程活不证扫描成，permission denied 连刷两日零升件实证）：走
// writefail 唯一自报径——esc_class='写败' scope=RESEARCH-TICK/
// qtywatch 24h 同 scope 去重（peer 臂同式判例域）；detail=err 原文
// （pgx/venue 错误不载凭据——同族臂同判例）。
func (r *Runner) scanFail(ctx context.Context, err error) {
	log.Printf("WARN [qtywatch] 拍败（让位下拍）: %v", err)
	writefail.Report(ctx, "research/qtywatch", "工单#O-99998",
		"RESEARCH-TICK/qtywatch", "拍败: "+err.Error())
}

// scan 一拍：venue 快照→账本向量→价面→双判据→升件+量表快照。
func (r *Runner) scan(ctx context.Context) error {
	if r.fin == nil || r.get == nil {
		return fmt.Errorf("fin池/venue读面缺席——观测面让位")
	}
	if v, err := r.cfg.GetFloat("research.qtywatch.enabled"); err == nil && v == 0 {
		return nil // 显式退役闸（热启可关——臂静默非死，同 oppsurface 先例）
	}
	to := 3 * time.Minute
	sctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	ctx = sctx

	// ReconSets 单源出——wlSet 供 venue 侧 dcd settleCcy 防双计判，
	// parked/dcdBase/nativeBase 供账本侧组件归集（同源消费零漂移）。
	wl, parked, dcdBase, nativeBase, err := ledger.ReconSets(ctx, r.fin)
	if err != nil {
		r.rej.Inc("ledger_read")
		return fmt.Errorf("ReconSets 读败: %w", err)
	}
	vqty, err := r.venueQty(ctx, wl)
	if err != nil {
		r.rej.Inc("venue_read")
		return fmt.Errorf("venue 快照读败: %w", err)
	}
	lqty, qex, uex, err := r.ledgerQty(ctx, parked, dcdBase, nativeBase)
	if err != nil {
		r.rej.Inc("ledger_read")
		return fmt.Errorf("账本向量读败: %w", err)
	}
	px, err := r.prices(ctx)
	if err != nil {
		r.rej.Inc("price_read")
		return fmt.Errorf("价面读败: %w", err)
	}
	cost, err := r.costReplay(ctx)
	if err != nil {
		r.rej.Inc("ledger_read")
		return fmt.Errorf("成本回放读败: %w", err)
	}
	vpos, vmeta, err := r.venuePosQty(ctx)
	if err != nil {
		r.rej.Inc("venue_read")
		return fmt.Errorf("持仓快照读败: %w", err)
	}
	lpos, err := r.ledgerPosQty(ctx)
	if err != nil {
		r.rej.Inc("ledger_read")
		return fmt.Errorf("持仓账本读败: %w", err)
	}
	p := r.params()
	prev := r.prevSnapshot(ctx) // 须在 snapshot 写前取——本拍行未落时最新行=上拍
	r.diffEsc(ctx, vqty, lqty, qex, uex, px, p)
	r.moveEsc(ctx, vqty, cost, px, p, prev)
	r.posEsc(ctx, vpos, vmeta, lpos)
	return r.snapshot(ctx, vqty)
}

// params 判据参数面（app_config 热启——缺键=缺省值）。
type params struct {
	diffUSD   float64 // 币量差 USD 阈（priced 键）
	unpricedR float64 // 无价币相对阈（|diff|/max(|v|,|l|)）
	moveUSD   float64 // 零成本币异动 USD 阈（priced）
	moveRel   float64 // 零成本币异动相对阈（unpriced/兜底）
	qtyEPS    float64 // 币量零阈
}

func (r *Runner) params() params {
	p := params{diffUSD: 2.0, unpricedR: 0.10, moveUSD: 5.0, moveRel: 0.30, qtyEPS: 1e-9}
	if v, err := r.cfg.GetFloat("research.qtywatch.diff_usd"); err == nil && v > 0 {
		p.diffUSD = v
	}
	if v, err := r.cfg.GetFloat("research.qtywatch.unpriced_rel"); err == nil && v > 0 {
		p.unpricedR = v
	}
	if v, err := r.cfg.GetFloat("research.qtywatch.move_usd"); err == nil && v > 0 {
		p.moveUSD = v
	}
	if v, err := r.cfg.GetFloat("research.qtywatch.move_rel"); err == nil && v > 0 {
		p.moveRel = v
	}
	return p
}
