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
	if rc := riskcap.New(d.Pool, nil, nil).Eval(ctx, riskcap.In{
		Fam: spec.Template, Inst: spec.InstID, Venue: spec.Venue,
		SID:  fmt.Sprintf("strategy=#%d", spec.StrategyRef),
		Want: spec.NotionalUSD, UnitIsR: true, Active: true,
	}); rc.Reject {
		return 0, fmt.Errorf("风险单位帽拒开 n_cap<1 premium 份（量表行在案 fam=%s）", spec.Template)
	} else {
		spec.NotionalUSD = rc.Eff
	}
	// 陈旧提案闸：按 spec.InstID=productId 重取 quote——产品失效=弃权如实；
	// quoteId 报价绑单径（每开必新 quote=陈旧提案不盲执语义自然保）。
	quoteID, err := v.DcdQuote(ctx, spec.InstID, Sz(spec.NotionalUSD), notionalCcy)
	if err != nil {
		// T-0259：上游拦 venue 拒因落 fin_eval_reject——exec 行未建径的
		// 持久化位（容器重建毁 stdout 实证，拒码+拒文+hits 留证）。
		vc, vm := VenueErr(err)
		QuoteReject(ctx, d.Pool, spec, vc, vm)
		return 0, fmt.Errorf("dcd quote 失效弃权（陈旧提案不盲执）: %w", err)
	}
	// 风控过闸同 carry 仓（notional/exposure 谓词现行；Legs 记 dcd 单腿形——
	// T-0353：put=卖权收权利金腿标如实分记）。
	legLabel := "dcd_call_buy"
	if spec.Template == "dcd_put" {
		legLabel = "dcd_put_sell"
	}
	dec := d.Gate.Check(ctx, risk.Intent{StrategyRef: spec.StrategyRef, Venue: spec.Venue,
		InstID: spec.InstID, Legs: []string{legLabel},
		NotionalUSD: spec.NotionalUSD, Leverage: 1, Kind: "open"})
	if !dec.Allow {
		return 0, fmt.Errorf("闸拒: %s", dec.Reason)
	}
	var execID int64
	if err := d.Pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,decision_id,inst_id,notional_usd,state)
		VALUES($1,$2,$3,$4,'open') RETURNING id`,
		spec.StrategyRef, dec.DecisionID, spec.InstID, spec.NotionalUSD).Scan(&execID); err != nil {
		return 0, err
	}
	// 钱径摆渡（T-0462——sfp/dcd 扣款源=funding 户实证 51736:交易户持币
	// 不够数。缺额 trading→funding 幂等摆渡；exec 行先落='open'=earn
	// 在途让位闸锚——防 sweepIdle 抢渡款买 Earn 的 ping-pong 病灶。
	// 歧态势 fail-closed：下拍重读 funding 余按新缺额自愈,禁盲动。
	// 域界：摆渡只覆 USDT 锁仓——非 USDT 锁仓币直通交 venue 仲裁
	// （ccy 计价尺度换算另票,禁拿 NotionalUSD 当异币额充数）。
	if notionalCcy == "USDT" {
		avail, aerr := v.FundingAvail(ctx, "USDT")
		if aerr != nil {
			Mark(ctx, d.Pool, execID, "failed", aerr)
			return execID, fmt.Errorf("funding 户余读败 fail-closed: %w", aerr)
		}
		if deficit := spec.NotionalUSD - avail; deficit > 0 {
			// O-70570④ 摆渡额顶高+trading 自足判据——avail 浮点尘埃+
			// fmtAmt 8dp 截断曾致 funding 恒低于 notional→51736 死循环
			// （exec#1731-38 实证：桥入 449.99999999 落账 449.99999999758
			// <450；exec#1725-34 实证尘额 redeem 0.0000 撞 venue 51000）。
			// amt=deficit+0.01 顶高缓冲（落账≥notional 自愈向——多余
			// 缓冲滞 funding 户下拍 deficit 收敛自然归集）；trading
			// 够数免走 Earn 赎回绕行（赎回最小面额以下尘额 redeem
			// 注定废单——钱径半成不摆）。
			amt := deficit + 0.01
			tradAvail, terr := v.TradingAvailBal(ctx, "USDT")
			if terr != nil {
				Mark(ctx, d.Pool, execID, "failed", terr)
				return execID, fmt.Errorf("trading 户余读败 fail-closed: %w", terr)
			}
			if tradAvail < amt {
				if rerr := d.preRedeem(ctx, execID, amt-tradAvail); rerr != nil {
					return execID, rerr
				}
			}
			clTID, transID, terr := v.AssetTransfer(ctx, "USDT", amt, AcctTrading, AcctFunding)
			switch {
			case terr == nil:
				log.Printf("[dcdexec] 摆渡成 clTId=%s transId=%s 缺额=%.4f USDT", clTID, transID, amt)
			case isVenueReject(terr): // venue 业务终拒→禁补,如实败（581xx/5xxxx 族）
				MarkVE(ctx, d.Pool, execID, "failed", "", terr.Error())
				return execID, fmt.Errorf("摆渡终拒（clTId=%s）: %w", clTID, terr)
			default: // 传输名败→transfer-state 仲裁定真态
				st, qerr := v.AssetTransferState(ctx, "USDT", clTID)
				switch {
				case qerr == nil && st == "success":
					log.Printf("[dcdexec] 摆渡传输败实成 clTId=%s", clTID)
				case qerr == nil && st == "failed":
					Mark(ctx, d.Pool, execID, "failed", terr)
					return execID, fmt.Errorf("摆渡 state=failed（clTId=%s）: %w", clTID, terr)
				default:
					Mark(ctx, d.Pool, execID, "ambiguous", terr)
					return execID, fmt.Errorf("摆渡歧态势禁盲动（clTId=%s）: %w / %v", clTID, terr, qerr)
				}
			}
			// O-70660 在途挂账：摆渡受理→funding 落账间三分量非原子读
			// 瞬盲根修——币量 NAV 权益读面回加在途额（TTL 自过期）。
			holdTransit(ctx, d.Pool, "USDT", amt, "dcd_ferry")
			// O-70620 摆渡竞速根修：摆渡终态确认（直发成/传输败实成）
			// 后 funding 落账迟滞窗内 avail 未必已含到账额——发单前
			// 余额确认闸（51736 三连 Insufficient balance 实证：摆渡
			// 成同秒订单仍歧）。窗满未达=failed 如实败订单未发，
			// 下拍 avail 达标 deficit≤eps 直通径自愈。
			if cerr := d.ferryBalanceConfirm(ctx, v, spec.NotionalUSD); cerr != nil {
				Mark(ctx, d.Pool, execID, "failed", cerr)
				return execID, fmt.Errorf("摆渡后余额确认闸拦（exec_id=%d clTId=%s）: %w", execID, clTID, cerr)
			}
		}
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
