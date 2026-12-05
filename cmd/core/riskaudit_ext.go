package main

// riskaudit_ext.go —— O-69300 册外仓原子源+矿存敞口装配
// （riskaudit_book.go 棘轮拆件——同源读段语义零动）：
//   raExternalAtoms=fin_external_position open/stale→审计原子
//     （venue 实读快照字段直引——imr/liq/lever 登记面在册）；
//   raMiningExposure=mining.* config 外生输入×atoms 实测合成
//     MiningExposure——净敞口=库存多−对冲空−系统内净多，
//     quality=exogenous_input 防误当实测（canonical §四词表扩展位）。

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"o/internal/gen/dashboardv1"
	"o/internal/portfolio/riskaudit"
)

// raExternalAtoms 册外登记仓原子——state open/stale 入原子（stale 带
// stale_source 质量标显形不藏）；closed 不入（已平仓实结）。
// dir=long/short 单腿 perp 语义（SWAP/FUTURES）→net=±gross 精确；
// 余型（OPTION/MARGIN 多腿构型）net=NaN+direction_unmeasured 不虚构。
// margin：imr_usd venue 实读在案=margin_exact；缺→名义/杠杆 proxy
// （杠杆亦缺=1x 名义保守上限——raPositionAtoms 同径）。
func (c coreService) raExternalAtoms(ctx context.Context) ([]riskaudit.RawAtom, error) {
	rows, err := c.pool.Query(ctx, `SELECT id,venue,inst_id,inst_type,dir,state,
		notional_usd::float8,imr_usd::float8,lever::float8,last_seen
		FROM fin_external_position WHERE state IN ('open','stale')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []riskaudit.RawAtom
	for rows.Next() {
		var id int64
		var venue, inst, ityp, dir, state string
		var usd, imr, lever *float64
		var asof time.Time
		if err := rows.Scan(&id, &venue, &inst, &ityp, &dir, &state, &usd, &imr, &lever, &asof); err != nil {
			return nil, err
		}
		gross := math.NaN()
		if usd != nil {
			gross = *usd
		}
		net := math.NaN()
		if ityp == "SWAP" || ityp == "FUTURES" {
			switch dir {
			case "short":
				net = -gross
			case "long":
				net = gross
			}
		}
		mq := riskaudit.QMarginProxy
		margin := math.NaN()
		switch {
		case imr != nil && *imr > 0:
			mq, margin = riskaudit.QMarginExact, *imr
		case lever != nil && *lever > 0 && !math.IsNaN(gross):
			margin = gross / *lever // 杠杆 proxy——低估方向保守
		case !math.IsNaN(gross):
			margin = gross // 1x 名义保守上限（raPositionAtoms 同径）
		}
		out = append(out, riskaudit.RawAtom{
			Key: fmt.Sprintf("ext#%d", id), Kind: "external_enrolled", RefID: fmt.Sprint(id),
			Venue: venue, Inst: inst, Coin: rcpBaseCoin(inst),
			Dir: dir, State: state, Gross: gross, Net: net,
			Asof: asof, Stale: state == "stale",
			Margin: margin, MarginQ: mq,
		})
	}
	return out, rows.Err()
}

// raMining 账最新库存实测（mined_inventory 量表行——hedgeInventory
// 同件复用：sem->>'btc_qty' 主读 note 兜底；读败/缺席=ok=false 不虚构）。
func (c coreService) raMiningLedger(ctx context.Context) (float64, bool) {
	qty, _, found, err := hedgeInventory(ctx, c.pool)
	if err != nil || !found {
		return 0, false
	}
	return qty, true
}

// raMiningExposure 矿存敞口合成——config 外生输入（mining.* owner 类
// 键裁定面维护）×atoms 实测。净敞口=库存多−对冲空−系统内净多：
//
//	库存多=est_btc×BTC 最新价（ccyPxUSD 单源——md_ticks∪md_mark_index
//	  ∪REST index 鲜度优先）；
//	对冲空=external_enrolled∧inst=hedge.inst_id∧net<0 原子 gross 和
//	  （venue 实读册内值——对冲覆盖腿机械识别不靠命名约定）；
//	系统内净多=交易面 atoms（position/bot/cmc_pos/external_enrolled
//	  非对冲腿）net 可测和——trx/holding 停泊 Earn 非交易敞口剔出；
//	净敞口三源齐才落值（缺一腿=字段缺席不虚构 0）。
//
// quality_flags：exogenous_input 恒带；est_ledger_diverge=估计与
//
//	mined_inventory 账末值偏差>0.005BTC（裁定面校准提示）；
//	mining_config_missing=est_btc 键不可读（输入未登记显式标）。
func (c coreService) raMiningExposure(ctx context.Context,
	atoms []riskaudit.Atom) *dashboardv1.MiningExposure {
	hedgeInst := ""
	if c.cfg != nil {
		if v, err := c.cfg.GetString("hedge.inst_id"); err == nil {
			hedgeInst = v
		}
	}
	getF := func(k string) (float64, bool) {
		if c.cfg == nil {
			return 0, false
		}
		v, err := c.cfg.GetFloat(k)
		return v, err == nil
	}
	estBTC, estOK := getF("mining.est_btc")
	share, shareOK := getF("mining.owner_share")
	yieldB, yieldOK := getF("mining.daily_yield_btc")
	if !estOK && hedgeInst == "" {
		return nil // 矿存键未登记且无对冲腿语境——区缺席不空响
	}
	out := &dashboardv1.MiningExposure{QualityFlags: []string{"exogenous_input"}}
	if !estOK {
		out.QualityFlags = append(out.QualityFlags, "mining_config_missing")
	} else {
		out.InventoryBtc = &estBTC
	}
	if shareOK && share >= 0 && share <= 1 {
		out.OwnerShare = &share
	}
	if yieldOK && yieldB >= 0 {
		out.DailyYieldBtc = &yieldB
	}
	if ledger, ok := c.raMiningLedger(ctx); ok {
		out.LedgerBtc = &ledger
		if estOK && math.Abs(estBTC-ledger) > 0.005 {
			out.QualityFlags = append(out.QualityFlags, "est_ledger_diverge")
		}
	}
	// BTC 现价——库存 USD 估值输入（键缺/无价=inventory_usd 缺席）。
	var invUSD float64
	invUSDOk := false
	if estOK {
		if px, ok := ccyPxUSD(ctx, c.pool, "BTC"); ok && px > 0 {
			invUSD, invUSDOk = estBTC*px, true
			out.InventoryUsd = &invUSD
		}
	}
	// 对冲空+系统内净多——atoms 实测合成（hedge 腿识别=inst 命中
	// hedge.inst_id∧kind=external_enrolled∧net<0；防双减=对冲腿
	// 不入系统内净多和）。
	var hedgeUSD, sysNet float64
	hedgeOk := hedgeInst != ""
	for _, a := range atoms {
		if math.IsNaN(a.Net) {
			continue
		}
		isHedgeLeg := a.Kind == "external_enrolled" && hedgeInst != "" && a.Inst == hedgeInst && a.Net < 0
		if isHedgeLeg {
			hedgeUSD += -a.Net // gross=|net|（short_perp 语义 net=-gross）
			continue
		}
		switch a.Kind {
		case "trx_liquid", "trx_stake":
			continue // 链上本金非交易敞口
		}
		if strings.HasPrefix(a.Kind, "holding_") {
			continue // 停泊/Earn 非交易敞口
		}
		sysNet += a.Net
	}
	if hedgeOk {
		out.HedgeShortUsd = &hedgeUSD
	}
	out.SystemNetUsd = &sysNet
	if invUSDOk && hedgeOk {
		v := invUSD - hedgeUSD - sysNet
		out.NetExposureUsd = &v
	}
	return out
}

// raMiningFp 矿存指纹元——optional double→量化串（缺席=na 哨兵，
// 禁 0 冒充；千分位 USD 粒度——价微动不翻指纹，敞口真变必翻）。
func raMiningFp(v *float64) string {
	if v == nil {
		return "na"
	}
	return fmt.Sprintf("%.0f", math.Round(*v/10)*10)
}

// raOptNum optional double→量表 note 串（缺席=na——禁 0 冒充不可测）。
func raOptNum(v *float64) string {
	if v == nil {
		return "na"
	}
	return fmt.Sprintf("%.4g", *v)
}
