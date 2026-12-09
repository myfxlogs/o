package main

// venue_qty.go —— O-70660 币量本位 NAV 判据读面（业主令 2026-12-08 +
// 复审驳回#83781①裁决 Q1=B 成本本位 proxy-dd）：
//   - 判决面 equity={ccy:qty} 全币种向量（okxQtyNAV——BTC/OKB 等
//     非稳定币数量必入，非只计稳定币）；
//   - dd 硬线判据标量=成本本位 proxy（okxQtyProxy=Σ稳定币量+
//     Σ非稳定币量×成本本位——USDT→BTC 换仓 stable−X 与 BTC_cost+X
//     同额对冲 proxy 不动无假回撤；低卖=proxy 降=真损经成本结转
//     捕获；持仓市价波动不动数量不动成本=价噪结构性免疫 BTC±5%
//     dd 不动）；
//   - 分母类消费（riskGate 集中度闸等五分母，业主裁 Q2 全确认）=
//     稳定币量合计 okxStableQtyNAV——USDT 保证金本位，分母无峰值
//     比对无假回撤问题；
//   - 成本引擎 spotCostBasis：fin_order_leg venue='okx' state='filled'
//     现货腿（inst_id 两段式 BASE-QUOTE，SWAP/PERP/MT5 CFD 排除）
//     均价法回放——零成本币贡献 0（业主裁 Q3）；成本缺失币数量
//     损失盲区=另票 O-70700（Q4 不带本票）；守成核验=另票
//     O-70700（选项 C 内核不带本票）。
//
// NAV 消费方对账（业主裁决后口径）：
//   - guard dd 硬线（AttachEquity）→ okxQtyProxy（判决序列
//     src='guard_dd_qty'——proxy 单位=稳定币面值，列 ccy='USDT'
//     如实标稳定单位口径；旧 USD 折算序列 guard_dd_bar 退役判读面）；
//   - riskGate 集中度闸 okx 支 → okxStableQtyNAV 稳定币量（名义仓位
//     USD÷稳定币量≈USDT 本位——保证金口径语义正确）；
//   - dirline/shapegate/riskcap/annualJudgment NAV 回退分母 →
//     md_equity_curve ledger|report_daily 稳定币种行和（ccy IN
//     USDT/USDC/USD——按币簿记行正本，nav_gate.go:40 钦定「USD
//     聚合读面续供——按币簿记行另载」同源）；
//   - md_equity_curve ccy='NAV' USD 聚合读面（展示/ops/对账面）→
//     续供不动——业主令「USD 折算仅留展示面不入判决」；
//   - mt5 CFD 支 equity → venue 原生 USD 权益不动（域外——币量
//     本位令域=okx 币本簿）。
//
// 在途挂账 fin_transit_hold 语义不变沿用（业主续作令）：
// until>now() 未到期额按 ccy 维回加进向量——proxy 与各币数量
// 同步回加，摆渡在途窗瞬盲结构性归零。

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/trading/okxexec"
)

// stableCcyNAV 判决本位稳定币集（USDT/USDC/USD≈1:1 归一——币本位
// 资产只计数量，价波不入判决）。
var stableCcyNAV = map[string]bool{"USDT": true, "USDC": true, "USD": true}

// okxQtyNAV okx 币量本位权益向量={ccy:qty} 全币种（判决面原料——
// 复审驳回#83781①：非稳定币数量必入向量）：交易户=tradingFundMap
// 原生币量（cashBal+stgyEq——与对拍径同源零双口径）；funding/earn/
// dcd=fundSaveBalances usd=false 原币量；在途划转=fin_transit_hold
// until>now() 未到期额按 ccy 回加。任一分量读败=err 上抛
// fail-closed（okxEq 三分量律同）。
func okxQtyNAV(ctx context.Context, pool *pgxpool.Pool, okcli *okxexec.Client) (map[string]float64, error) {
	if okcli == nil {
		return nil, fmt.Errorf("okx 凭据缺席")
	}
	nat, err := tradingFundMap(ctx, pool, okcli)
	if err != nil {
		return nil, fmt.Errorf("trading 币量读败: %w", err)
	}
	fs := map[[2]string]float64{}
	if err := fundSaveBalances(ctx, pool, okcli, fs, false, nil); err != nil {
		return nil, fmt.Errorf("fundsave 币量读败: %w", err)
	}
	qty := make(map[string]float64, len(nat)+len(fs))
	for ccy, v := range nat {
		qty[ccy] += v
	}
	for k, v := range fs {
		qty[k[1]] += v
	}
	if err := foldTransitHold(ctx, pool, qty); err != nil {
		return nil, err
	}
	return qty, nil
}

// foldTransitHold 在途划转挂账按 ccy 维回加进 {ccy:qty} 向量
// （fin_transit_hold until>now() 未到期额——摆渡窗 venue 侧已扣
// 数量、账侧挂账未核销期间的对称回加：同币种进出同额=proxy 序列
// 连续无 >1% 假柱；O-71020 验收锚抽出单测面）。pool=nil=无账面
// 宿主让位（同 okxQtyNAV 原内联语义）。读败 err 上抛 fail-closed。
func foldTransitHold(ctx context.Context, pool *pgxpool.Pool, qty map[string]float64) error {
	if pool == nil {
		return nil
	}
	rows, err := pool.Query(ctx, `SELECT ccy, COALESCE(sum(amt),0) FROM fin_transit_hold
		WHERE until>now() GROUP BY ccy`)
	if err != nil {
		return fmt.Errorf("transit 挂账读败: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var ccy string
		var amt float64
		if err := rows.Scan(&ccy, &amt); err != nil {
			return fmt.Errorf("transit 挂账扫败: %w", err)
		}
		qty[ccy] += amt
	}
	return rows.Err()
}

// okxStableQtyNAV 稳定币量合计=分母类消费口径（业主裁 Q2 五分母
// 确认——USDT 保证金本位：非稳定币非可交易保证金；分母无峰值
// 比对=无假回撤问题，驳回版函数本体对分母合格沿用）。零读=
// fail-closed 不虚构判据。
func okxStableQtyNAV(ctx context.Context, pool *pgxpool.Pool, okcli *okxexec.Client) (float64, error) {
	qty, err := okxQtyNAV(ctx, pool, okcli)
	if err != nil {
		return 0, err
	}
	var total float64
	for ccy, v := range qty {
		if stableCcyNAV[ccy] {
			total += v
		}
	}
	if total == 0 {
		return 0, fmt.Errorf("稳定币量零读（分量全缺——fail-closed 不虚构判据）")
	}
	return total, nil
}

// stableQtyNAV 分母类消费公共读面（业主裁 Q2 五分母迁稳定币量）：
// md_equity_curve ledger|report_daily 按币簿记行稳定币种和——
// nav_gate.go:40 钦定「USD 聚合读面续供——按币簿记行另载」同源；
// 48h 鲜窗同旧 ccy='NAV' 判据（rcpNAV 原无鲜窗——陈分母不驱帽
// 与读败让位同语义，organ_esc navStale 探守供面）。零读=0 由
// 消费方各自 fail-closed/让位判。
func stableQtyNAV(ctx context.Context, pool *pgxpool.Pool) (float64, error) {
	var total float64
	err := pool.QueryRow(ctx, `SELECT COALESCE(sum(eq),0) FROM (
		SELECT DISTINCT ON (ccy) equity AS eq FROM md_equity_curve
		WHERE venue='ledger' AND src='report_daily'
		  AND ccy IN ('USDT','USDC','USD')
		  AND ts>now()-interval '48 hours'
		ORDER BY ccy, ts DESC) t`).Scan(&total)
	return total, err
}

// spotCost 成本本位条目：avg=当前腿账持仓加权平均成本（稳定币面值/
// 单位），covered=腿账推导的净持仓量（venue 实读超出部分=零成本
// 来源——业主裁 Q3 贡献 0；venue 少于腿账=全量按均价计）。
type spotCost struct {
	avg     float64
	covered float64
}

// spotCostBasis 现货腿成本本位引擎（业主裁 Q1=B）：fin_order_leg
// venue='okx' state='filled' 现货腿均价法回放——inst_id 两段式
// BASE-QUOTE（SWAP/PERP 衍生品腿与 MT5/CFD venue 腿结构性排除：
// 衍生品头寸非币量不入成本引擎）。quote 限 stableCcyNAV——非稳定
// 报价对成本不可稳定单位化=不入本引擎（Q3 边界：此类取得币成本
// 记 0）。量纲守 fin_0047 消歧律：qty_base=venue 实填币量唯一真源；
// 缺席按 sz_unit 消歧（base→sz/quote→sz÷px）；sz_unit NULL=未消歧
// 或 px 缺=跳腿（成本欠记=proxy 偏低=dd 偏高=fail-safe 向，禁猜）。
func spotCostBasis(ctx context.Context, pool *pgxpool.Pool) (map[string]spotCost, error) {
	acc := map[string]*struct{ qty, cost float64 }{}
	rows, err := pool.Query(ctx, `SELECT inst_id, side, sz, qty_base, px,
		COALESCE(sz_unit,'')
		FROM fin_order_leg
		WHERE venue='okx' AND state='filled'
		  AND inst_id !~ 'SWAP|PERP|#'
		ORDER BY ts, id`)
	if err != nil {
		return nil, fmt.Errorf("成本腿读败: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var instID, side, szUnit string
		var sz float64
		var qtyBase, px *float64
		if err := rows.Scan(&instID, &side, &sz, &qtyBase, &px, &szUnit); err != nil {
			return nil, fmt.Errorf("成本腿扫败: %w", err)
		}
		parts := strings.Split(instID, "-")
		if len(parts) != 2 {
			continue // 非两段式 inst 不入现货成本面
		}
		base, quote := parts[0], parts[1]
		if stableCcyNAV[base] || !stableCcyNAV[quote] {
			continue // 稳定币基座对/非稳定报价对=成本不可稳定单位化
		}
		// 基币量：qty_base 权威；缺席按 sz_unit 消歧推导（未消歧
		// NULL/contract=禁猜跳腿——fin_0047 消费面 fail-closed 同律）。
		var bq float64
		switch {
		case qtyBase != nil:
			bq = *qtyBase
		case szUnit == "base":
			bq = sz
		case szUnit == "quote" && px != nil && *px > 0:
			bq = sz / *px
		default:
			continue
		}
		if bq <= 0 || px == nil || *px <= 0 {
			continue // 成本=实得币量×实成交价——px 缺成本不可计=跳腿
		}
		qa := bq * *px // 报价额=实际成交基币量×价（sz 可能是请求量禁当成交）
		a := acc[base]
		if a == nil {
			a = &struct{ qty, cost float64 }{}
			acc[base] = a
		}
		switch side {
		case "buy":
			a.qty += bq
			a.cost += qa
		case "sell":
			if a.qty > 0 {
				a.cost -= a.cost / a.qty * bq // 均价结转 relief
			}
			a.qty -= bq
			if a.qty <= 1e-12 {
				a.qty, a.cost = 0, 0 // 全退清零——残差尘不污染均价
			}
		default:
			continue
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("成本腿行读败: %w", err)
	}
	out := make(map[string]spotCost, len(acc))
	for ccy, a := range acc {
		if a.qty > 0 && a.cost > 0 {
			out[ccy] = spotCost{avg: a.cost / a.qty, covered: a.qty}
		}
	}
	return out, nil
}

// okxQtyProxy dd 硬线判据标量=成本本位 proxy（业主裁 Q1=B）：
// proxy=Σ稳定币量 + Σ非稳定币 min(venueQty,coveredQty)×avgCost——
// 换仓 USDT→BTC=stable−X 与 BTC_cost+X 同额对冲 proxy 不动（无假
// 回撤）；低卖=stable 实收<成本→proxy 降=真损捕获；持仓市价波动
// 不动数量不动成本=价噪结构性免疫。零成本币（空投/未入账来源）
// 贡献 0（业主裁 Q3）；venue 实读超腿账部分不计成本（covered 封顶）。
// proxy≤0=fail-closed 不虚构判据。
func okxQtyProxy(ctx context.Context, pool *pgxpool.Pool, okcli *okxexec.Client) (float64, error) {
	qty, err := okxQtyNAV(ctx, pool, okcli)
	if err != nil {
		return 0, err
	}
	cost, err := spotCostBasis(ctx, pool)
	if err != nil {
		return 0, err
	}
	proxy := qtyProxyOf(qty, cost)
	if proxy <= 0 {
		return 0, fmt.Errorf("proxy 零读（向量+成本分量全缺——fail-closed 不虚构判据）")
	}
	return proxy, nil
}

// qtyProxyOf proxy 纯计算（判据核——向量+成本表→稳定币面值标量；
// 抽出供桩测锚，venue 读面不入判据语义）。
func qtyProxyOf(qty map[string]float64, cost map[string]spotCost) float64 {
	var proxy float64
	for ccy, q := range qty {
		if stableCcyNAV[ccy] {
			proxy += q
			continue
		}
		if c, ok := cost[ccy]; ok {
			if q > c.covered {
				q = c.covered // 腿账外数量=零成本来源不入 proxy
			}
			proxy += q * c.avg
		}
		// 成本缺席币=贡献 0（业主裁 Q3）
	}
	return proxy
}
