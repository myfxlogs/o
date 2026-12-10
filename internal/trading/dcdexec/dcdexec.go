// Package dcdexec —— DCD 产品开仓执行件（T-0461 自 cmd/core/open.go 抽立
// 单源：产线 hedgeOpener.dcdOpen 与 simdrill DCD 演习格同径消费——venue
// 三步缝注入式，venue IO 之外全产线同码，禁影子实现）。
//
// 序=产线钉死：notionalCcy 锁仓币回填（md_dcd_product.raw——缺件
// fail-closed 不臆造）→quote 重取（陈旧提案 productId 重 quote 不盲执）
// →风控闸→fin_execution intent 行→trade→order-status 对拍定真态→
// tx{fin_position+exec state}。拒因持久化同原位：quote 步上游拦=
// fin_eval_reject 拒件；trade 步=fin_execution.venue_err_* 同 UPDATE。
package dcdexec

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/posreason"
	"o/internal/portfolio/riskcap"
	"o/internal/risk"
	"o/internal/trading/okxexec"
)

// Venue dcd 执行三步缝（产线=*okxexec.Client 同签名实现；仿真=dcdsim 桩）
// +钱径摆渡缝三件（sfp/dcd=finance 产品——扣款源=funding 户,缺额自
// trading 幂等摆渡,T-0059 三态仲裁律；仿真桩=恒满仓径过）。
type Venue interface {
	DcdQuote(ctx context.Context, productID, notionalSz, notionalCcy string) (string, error)
	DcdTrade(ctx context.Context, quoteID string) (json.RawMessage, error)
	DcdOrderStatus(ctx context.Context, ordID string) (json.RawMessage, error)
	FundingAvail(ctx context.Context, ccy string) (float64, error)
	TradingAvailBal(ctx context.Context, ccy string) (float64, error)
	AssetTransfer(ctx context.Context, ccy string, amt float64, from, to string) (clTID, transID string, err error)
	AssetTransferState(ctx context.Context, ccy, clTID string) (string, error)
}

// 户编码（venue 方言——OKX: 6=funding 资金户/18=trading 交易户；
// finance 产品申购扣款源恒=funding 户,交易户持币须摆渡）。
const (
	AcctFunding = okxexec.AcctFunding
	AcctTrading = okxexec.AcctTrading
)

// Spec dcd 开仓规格（自持型——不引 lifecycle.OpenSpec 防域反向依赖）。
type Spec struct {
	StrategyRef int64
	Venue       string
	InstID      string // productId
	Direction   string
	Template    string // dcd_call|dcd_put|vol_sell_single_call
	NotionalUSD float64
	// O-70630 NotionalSz=venue 名义额串（notionalCcy 本位单位——BTC 锁仓
	// 产品须传 BTC 额非 USD 值；空=旧径：USD 稳定币锁仓币取 NotionalUSD，
	// crypto 锁仓币按产品快照 spot 折算 USD/spot 截 8dp）。
	NotionalSz string
	// O-99830 决策时点证据快照透传（lifecycle decidev 组装）——落
	// fin_position.reason_kv.decision_evidence；空=未组不并入。
	EvidenceSnap json.RawMessage
}

// Deps 开仓依赖面（pool=台账/gate=风控闸——产线装配同位注入）。
type Deps struct {
	Pool   *pgxpool.Pool
	Gate   *risk.Gate
	Redeem func(ctx context.Context, usdAmt float64) error // O-CAP1：储蓄可赎前置缝（nil=旧径不变）
	// O-70620 余额确认闸调参（零值=码内缺省 20s/1s——产线/simdrill
	// 装配点不动；桩测注入短窗防真睡）。
	ConfirmWait  time.Duration
	ConfirmEvery time.Duration
}

// Open dcd 产品开仓全径（产线 dcdOpen 原码搬迁——行为零漂移）。
func Open(ctx context.Context, d Deps, v Venue, spec Spec) (int64, error) {
	// O-99830 CTO 裁定②：exec.open_freeze 模板冻结闸——dcd/tier2
	// 开仓径同效生效（freeze.go 同键同语义；命中=拒开 err 上抛，
	// 不拦平仓/他模板）。
	if openFreezeHit(ctx, d.Pool, spec.Template) {
		return 0, fmt.Errorf("exec_open_freeze: 模板 %s 在 exec.open_freeze 冻结名单——dcd 增量开仓硬闸拒开（不拦平仓/他模板不受影响）",
			spec.Template)
	}
	// T-0207：notionalCcy=产品锁定币（md_dcd_product.raw 回填勿猜——
	// quote 真径三参；缺件 fail-closed 不臆造）。
	var notionalCcy string
	if err := d.Pool.QueryRow(ctx, `SELECT raw->>'notionalCcy' FROM md_dcd_product
		WHERE product_id=$1 ORDER BY ts DESC LIMIT 1`, spec.InstID).Scan(&notionalCcy); err != nil || notionalCcy == "" {
		return 0, fmt.Errorf("dcd notionalCcy 缺 fail-closed（产品 raw 无此字段）: %v", err)
	}
	// O-54613 B2 风险单位帽 active 段（DCD=premium 有界族：R_unit=premium、
	// 单位名义=R_unit 自身（UnitIsR）——帽裁 premium 计数；premium≤
	// notional 故帽名义即帽 premium 上限保守向。帽<1 份=拒开如实报）。
	wantUSD := spec.NotionalUSD // O-70630E：riskcap 前名义锚——显式
	// NotionalSz 缩水比例重算分母（rc.Eff<Want 时 sz 不得透传旧值）。
	if rc := riskcap.New(d.Pool, nil, nil).Eval(ctx, riskcap.In{
		Fam: spec.Template, Inst: spec.InstID, Venue: spec.Venue,
		SID:  fmt.Sprintf("strategy=#%d", spec.StrategyRef),
		Want: spec.NotionalUSD, UnitIsR: true, Active: true,
	}); rc.Reject {
		return 0, fmt.Errorf("风险单位帽拒开 n_cap<1 premium 份（量表行在案 fam=%s）", spec.Template)
	} else {
		spec.NotionalUSD = rc.Eff
	}
	// O-70630 币本位参数化：notionalSz=锁仓币额（venue 三参语义=币额
	// 非 USD 值——旧径 Sz(NotionalUSD) 把 USD 值当 BTC 额传=~4.7 万倍
	// 超额根修）。须在 riskcap 截量后裁定——rc.Eff 缩水后名义额与
	// 台账/闸口径一致（旧径 quote 在帽后取 Sz 同序）。裁定件=ccy.go
	// resolveNotionalSz（USD 稳定币原义零漂移/crypto spot 折算截 8dp/
	// 缺件 fail-closed；O-70630E 显式 sz 缩水比例重算脱耦——wantUSD
	// 为重算分母锚）。
	notionalSz, err := resolveNotionalSz(ctx, d.Pool, spec, notionalCcy, wantUSD)
	if err != nil {
		return 0, err
	}
	needCcy, err := parseNotionalSz(notionalSz)
	if err != nil {
		return 0, err
	}
	// 陈旧提案闸：按 spec.InstID=productId 重取 quote——产品失效=弃权如实；
	// quoteId 报价绑单径（每开必新 quote=陈旧提案不盲执语义自然保）。
	quoteID, err := v.DcdQuote(ctx, spec.InstID, notionalSz, notionalCcy)
	if err != nil {
		// T-0259：上游拦 venue 拒因落 fin_eval_reject——exec 行未建径的
		// 持久化位（容器重建毁 stdout 实证，拒码+拒文+hits 留证）。
		vc, vm := VenueErr(err)
		QuoteReject(ctx, d.Pool, spec, vc, vm)
		return 0, fmt.Errorf("dcd quote 失效弃权（陈旧提案不盲执）: %w", err)
	}
	// 风控过闸同 carry 仓（notional/exposure 谓词现行；Legs 记 dcd 单腿形——
	// T-0353：put=卖权收权利金腿标如实分记。O-70630：crypto 锁仓币 C 向
	// =covered call 卖权形如实分记 dcd_call_sell——USDT 锁仓 C 向=行权
	// 买币形 dcd_call_buy 原义不动）。
	legLabel := "dcd_call_buy"
	if spec.Template == "dcd_put" {
		legLabel = "dcd_put_sell"
	} else if cryptoNotionalCcy(notionalCcy) {
		legLabel = "dcd_call_sell"
	}
	dec := d.Gate.Check(ctx, risk.Intent{StrategyRef: spec.StrategyRef, Venue: spec.Venue,
		InstID: spec.InstID, Legs: []string{legLabel},
		NotionalUSD: spec.NotionalUSD, Leverage: 1, Kind: "open"})
	if !dec.Allow {
		return 0, fmt.Errorf("闸拒: %s", dec.Reason)
	}
	ecode, ekv, _ := posreason.OpenAttribution(ctx, d.Pool, spec.StrategyRef, dec.DecisionID,
		map[string]any{"op": "exec_open", "venue": spec.Venue, "inst_id": spec.InstID})
	var execID int64
	if err := d.Pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,decision_id,inst_id,notional_usd,state,reason_code,reason_kv)
		VALUES($1,$2,$3,$4,'open',$5,$6) RETURNING id`,
		spec.StrategyRef, dec.DecisionID, spec.InstID, spec.NotionalUSD, ecode, ekv).Scan(&execID); err != nil {
		return 0, err
	}
	// 钱径摆渡（T-0462——sfp/dcd 扣款源=funding 户实证 51736:交易户持币
	// 不够数。缺额 trading→funding 幂等摆渡；exec 行先落='open'=earn
	// 在途让位闸锚——防 sweepIdle 抢渡款买 Earn 的 ping-pong 病灶。
	// 歧态势 fail-closed：下拍重读 funding 余按新缺额自愈,禁盲动。
	// O-70630 币种泛化：摆渡域自 USDT-only 扩全部 notionalCcy——币本位
	// 算术 needCcy/ccyEps 参数化（USD 稳定币=原值零漂移；crypto=BTC 等
	// 锁仓币同律摆渡，trading 不足无赎回缝=fail-closed 不臆赎）。
	// 裁定件=ferry.go ferryIfNeeded（check-lines 拆件；O-70660 在途
	// 挂账随块迁入同件币种化——holdTransit(notionalCcy,amt)）。
	if err := d.ferryIfNeeded(ctx, v, execID, notionalCcy, needCcy); err != nil {
		return execID, err
	}
	// T-0207：venue trade 无 clOrdId 幂等键——fin_execution intent 行承幂等
	// 径照旧；歧态势=order-status?ordId/order-history 反查真态禁盲补。
	raw, err := v.DcdTrade(ctx, quoteID)
	if err != nil {
		// T-0208②：429=未执行定态分流（venue 限速拒非歧态势——trade 未
		// 落即拒可退避重试；真歧态势=请求已入未定才 ambiguous）。
		if strings.Contains(err.Error(), "429") {
			Mark(ctx, d.Pool, execID, "failed", err)
			return execID, fmt.Errorf("dcd trade 429 限速退避（exec_id=%d）: %w", execID, err)
		}
		// O-70570⑤：venue 业务终拒=定态无单（51736 实证族——envelope
		// 拒非传输败），如实 failed 不歧态势——否则幂等预算面按
		// ambiguous 保守计已部署吞 headroom（exec#1680-1738 七连
		// 幻影 3150 USDT 实证）。
		if isVenueReject(err) {
			Mark(ctx, d.Pool, execID, "failed", err)
			return execID, fmt.Errorf("dcd trade venue 终拒（exec_id=%d）: %w", execID, err)
		}
		// 传输/超时败=歧态势：禁补单——exec 行待人工/读件定真态（okx-exec 纪律）。
		Mark(ctx, d.Pool, execID, "ambiguous", err)
		return execID, fmt.Errorf("dcd trade 歧态势禁补单（exec_id=%d）: %w", execID, err)
	}
	var rows []struct {
		OrdID string `json:"ordId"`
		SCode string `json:"sCode"`
		SMsg  string `json:"sMsg"`
	}
	if uerr := json.Unmarshal(raw, &rows); uerr != nil || len(rows) == 0 {
		if uerr == nil {
			uerr = fmt.Errorf("data 空集")
		}
		Mark(ctx, d.Pool, execID, "ambiguous", uerr)
		return execID, fmt.Errorf("dcd trade 响应解析败（歧态势禁补单）: %v", uerr)
	}
	// T-0462 响应方言实证：成单返回 ordId 而 sCode 缺席（""≠"0"误走业务拒
	// 支=幻影敞口根——台账 failed 但 venue LIVE 仓真开）。拒=显式非零 sCode；
	// sCode 缺席放行由 order-status 定真态（同 T-0160 歧态势律）。
	if sc := rows[0].SCode; sc != "" && sc != "0" {
		MarkVE(ctx, d.Pool, execID, "failed", sc, rows[0].SMsg)
		return execID, fmt.Errorf("dcd 业务拒 %s: %s", sc, rows[0].SMsg)
	}
	if rows[0].OrdID == "" {
		Mark(ctx, d.Pool, execID, "ambiguous", fmt.Errorf("ordId+sCode 双缺"))
		return execID, fmt.Errorf("dcd trade 响应 ordId 缺（歧态势禁补单——exec_id=%d 待查证）", execID)
	}
	// order-status 对拍定真态（T-0160 返修①：读败/空态→ambiguous 禁默认
	// LIVE 造仓——歧态势禁补单纪律同 clOrdId 律；exec 行待查证非吞）。
	oraw, serr := v.DcdOrderStatus(ctx, rows[0].OrdID)
	var state string
	if serr == nil {
		var orows []struct {
			State string `json:"state"`
		}
		if json.Unmarshal(oraw, &orows) == nil && len(orows) > 0 {
			state = orows[0].State
		}
	}
	if serr != nil || state == "" {
		if serr == nil {
			serr = fmt.Errorf("order-status 空态无行")
		}
		Mark(ctx, d.Pool, execID, "ambiguous", serr)
		return execID, fmt.Errorf("order-status 读败/空态（歧态势禁补单——exec_id=%d 待查证非默认 LIVE 造仓）: %w", execID, serr)
	}
	// T-0160 返修⑤：exec 状态更新+position 落位同事务（position 写败→
	// exec ambiguous 标非半成——歧态势=exec 行在仓行缺=查证面不吞）。
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return execID, err
	}
	var pid int64
	// O-70530 订单归因：开仓信号族码+入场判据载荷（读败降级
	// unattributed——归因面不阻钱径同 decision.Write 律；tx 内读
	// fin_strategy 与仓行落位同事务视野一致）。
	acode, akv, aerr := posreason.OpenAttribution(ctx, tx,
		spec.StrategyRef, dec.DecisionID,
		map[string]any{"exec_template": spec.Template, "direction": spec.Direction})
	if aerr != nil {
		log.Printf("WARN [dcdexec] 仓归因装配读败（降级 unattributed）: %v", aerr)
	}
	posreason.WithDecisionEvidence(akv, spec.EvidenceSnap) // O-99830
	akvb, _ := json.Marshal(akv)
	if err := tx.QueryRow(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at,reason_code,reason_kv)
		VALUES($1,$2,$3,$4,now(),$5,$6::jsonb) RETURNING id`,
		execID, spec.StrategyRef, spec.InstID, spec.NotionalUSD, acode, string(akvb)).Scan(&pid); err != nil {
		_ = tx.Rollback(ctx)
		// T-0259 顺手根修：state='orphan' 越 0082 CHECK 集——写永静默败、行留
		// 'open' 幻影敞口；'ambiguous'=同语义合法态（exec 在仓行缺=查证面不吞）。
		Mark(ctx, d.Pool, execID, "ambiguous", err)
		return execID, fmt.Errorf("position 落位败（exec ambiguous 标——orphan 越 CHECK 静默败已修）: %w", err)
	}
	estate := ExecState(state)
	if estate == "" {
		_ = tx.Rollback(ctx)
		Mark(ctx, d.Pool, execID, "ambiguous", fmt.Errorf("order-status 态 %q 未载映射表", state))
		return execID, fmt.Errorf("order-status 态 %q 未载映射表（禁默认 open 造仓——歧态势）", state)
	}
	// 工单#22919③：ordId 持久化 venue_ord_id——结算对账确证键（旧靠
	// productId+cTime 模糊配的歧义面断根）。
	if _, err := tx.Exec(ctx, "UPDATE fin_execution SET state=$1, venue_ord_id=$2 WHERE id=$3",
		estate, rows[0].OrdID, execID); err != nil {
		_ = tx.Rollback(ctx)
		return execID, err
	}
	if err := tx.Commit(ctx); err != nil {
		return execID, err
	}
	log.Printf("[dcdexec] DCD 开仓 exec=%d pos=%d ordId=%s state=%s", execID, pid, rows[0].OrdID, state)
	return execID, nil
}
