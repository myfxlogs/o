// allocin_dcd.go —— dcd:<venue>:tier2 引擎输入卡六维装配（O-71170）：
// net=归因腿日 USD 净额（evladder 证据直引同 earn usd_day 口径）；
// risk=worst_loss（单仓名义上界=Tier2Spec.WorstLoss=NotionalUSD 设计
// 钉——全额抵押买入归零上界，非无风险利息）；cap/corr=族类无采集面
// 钦定 na；liq=dcd_expiry（资金锁仓至产品到期——活期赎回即时语义
// 不适用，expiry 取 md_dcd_product 最新行）；cost=窗归因腿 USD 净额
// （毛=净无成本层，conversion 杂币腿不入 USD 合计）。
// shadow/观测 only——零闸接零决策（spec 禁线）。
package main

import (
	"context"
	"math"
	"time"

	"o/internal/portfolio/allocin"
)

// ainDcdTier2In dcd:okx:tier2 六维装配。
func (c coreService) ainDcdTier2In(ctx context.Context, s evlSubj, in *allocin.In,
	cfg ainCfg, evlCfg evladderCfg) {
	ev, evErr := c.ainEvidence(ctx, s, evlCfg, time.Now().UTC())
	if evErr != nil {
		in.NetState = "error" // 成本维独立读面不被证据败连坐
	} else {
		in.NetMean, in.NetUnit, in.NetN, in.NetDenom, in.NetState = ainNetFields(s, ev)
	}
	// cost=窗归因腿 USD 净额合计（stable ccy；窗内零腿→missing 不虚构 0）。
	legs, lerr := c.dcdTier2Legs(ctx, evlCfg.windowDay)
	if lerr != nil {
		in.CostState = "error"
	} else {
		var net float64
		for _, l := range legs {
			if l.ccy == "USDT" || l.ccy == "USD" {
				net += l.amt
			}
		}
		if len(legs) == 0 {
			in.CostState = "missing"
		} else {
			in.CostNet, in.CostGross = net, net
			in.CostUnit, in.CostWindow, in.CostState = "usd", evlCfg.windowDay, ""
		}
	}
	// risk=worst_loss：非终态仓最大单仓名义（全额抵押买入归零上界）；
	// dep=非终态名义合计=本金占用。
	pos, perr := c.dcdTier2Positions(ctx)
	if perr != nil {
		in.RiskState, in.LiqState = "error", "error"
	} else {
		var dep, dw float64
		npos := 0
		var insts []string
		for _, p := range pos {
			if p.state == "closed" || p.state == "orphaned" {
				continue
			}
			dep += p.notional
			npos++
			insts = append(insts, p.instID)
			if p.notional > dw {
				dw = p.notional
			}
		}
		in.RUnitUSD, in.UnitNotionalUSD = dw, dep
		in.ResolveSrc, in.RiskState = "dcd_worst_loss", ""
		if dw <= 0 {
			in.RiskState = "missing" // 零在仓=无风险单元不虚构
		}
		// liq=dcd_expiry：在仓产品最早到期日→退出天数（venue 产品锁仓
		// 语义——赎回不适用，worst case=持有至 expiry）。
		in.LiqExitCostBps = math.NaN() // 申购/结算成本 venue 侧未拆分如实缺
		in.LiqMethod = "dcd_expiry"
		if npos == 0 {
			in.LiqState = "missing"
		} else {
			days, ok := c.dcdTier2EarliestExpiry(ctx, insts, time.Now().UTC())
			if !ok {
				in.LiqState = "missing"
			} else {
				in.LiqExitDays, in.LiqState = days, ""
			}
		}
	}
	in.CapMethod, in.CapState = "", "na" // 产品帽无采集面钦定 unknown（同 earn）
	in.CorrState = "na"                  // 无独立组件钦定 unknown（同 earn）
}

// dcdTier2EarliestExpiry 在仓产品最早 expiry→距今天数（md_dcd_product
// 最新行 expiry 钉——venue 产品事实源非 inst_id 方言解析）。
func (c coreService) dcdTier2EarliestExpiry(ctx context.Context, insts []string,
	now time.Time) (float64, bool) {
	if len(insts) == 0 {
		return 0, false
	}
	rows, err := c.pool.Query(ctx, `SELECT DISTINCT ON (product_id) expiry
		FROM md_dcd_product WHERE product_id = ANY($1)
		ORDER BY product_id, ts DESC`, insts)
	if err != nil {
		return 0, false
	}
	defer rows.Close()
	var minExp *time.Time
	for rows.Next() {
		var e *time.Time
		if err := rows.Scan(&e); err != nil {
			return 0, false
		}
		if e != nil && (minExp == nil || e.Before(*minExp)) {
			t := *e
			minExp = &t
		}
	}
	if minExp == nil {
		return 0, false
	}
	d := minExp.Sub(now).Hours() / 24
	if d < 0 {
		d = 0 // 已过期未结=退出即时（如实 0 不虚构负天）
	}
	return d, true
}
