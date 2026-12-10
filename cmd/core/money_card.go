// money_card.go —— 钱在哪卡面件（T-0086 ②三分卡起版；T-0095 v2 口径收紧+
// T-0096 venue 分域后=venue→分区→行三级：行组装/在册集/amt 估值）。
package main

import (
	"context"
	"encoding/json"
	"log"
	"strconv"
	"time"

	"o/internal/trading/okxexec"

	"o/internal/gen/dashboardv1"
	"o/internal/ledger"
	"o/internal/platform/capscope"
)

// moneyRow 组装（T-0095 v2：零遗留概念——集合外托管行不组装不返不渲染；
// T-0096：venue 一级+note 旁注〔读件缺等如实标注〕）。
func moneyRow(venue, section, ccy, label string, amt, usd float64) *dashboardv1.MoneyRow {
	return &dashboardv1.MoneyRow{Label: label, Amount: amt, Usd: usd,
		Venue: venue, Section: section, Ccy: ccy}
}

// fundCcy 基金的钱币种集·作用域过滤（T-0100 ①：在册集账户域作用——trading
// 域=USDT∪open 腿基币、funding/earn 域=USDT∪停泊溯源币；ledger.FundCcy
// 唯一真源——域外同币=托管尘非基金钱）。
func (c coreService) fundCcy(ctx context.Context, scope string) map[string]bool {
	out := map[string]bool{}
	set, err := ledger.FundCcy(ctx, c.pool)
	if err != nil {
		return out
	}
	for k := range set {
		if k[0] == scope {
			out[k[1]] = true
		}
	}
	return out
}

// dcdOrds dcd LIVE 单现读共用件（T-0105：钱卡/在干列表双消费——T-0101 60s
// TTL 单飞缓存已防限流撞车；读件缺/读败=(nil,false) 显形径自裁，(ords,true)=
// 在持单真值）。
func (c coreService) dcdOrds(ctx context.Context) ([]okxexec.DcdOrder, bool) {
	if c.dcdLive == nil {
		return nil, false
	}
	ords, err := c.dcdLive(ctx)
	if err != nil {
		log.Printf("WARN: dcd 持仓活读败（卡面/在干显读件缺）: %v", err)
		return nil, false
	}
	return ords, true
}

// cfdBrokerCN roster venue token→券商显示名（O-70760 钱卡 section 位——
// 域树「CFD」下行级券商标；空 token=平台级「MT5」回退，未载 token 原样
// 显不猜名——三层语义 venue=域/section=券商/label=户）。
func cfdBrokerCN(tok string) string {
	if tok == "" {
		return "MT5"
	}
	switch tok {
	case "exness":
		return "Exness"
	case "xmglobal":
		return "XM"
	case "mt5":
		return "MT5"
	}
	return tok
}

// msStamp 毫秒时戳→RFC3339（dcd cTime 开仓时点展示位——空/解析败=now）。
// msDay 毫秒时戳→YYYY-MM-DD（dcd settleTime 展示位——空/解析败=原文返回）。
// O-70760 自 nav_live.go 迁入（行数棘轮顶线——纯搬移零语义改）。
func msStamp(ms string) string {
	v, err := strconv.ParseInt(ms, 10, 64)
	if err != nil || v <= 0 {
		return time.Now().UTC().Format(time.RFC3339)
	}
	return time.UnixMilli(v).UTC().Format(time.RFC3339)
}

func msDay(ms string) string {
	v, err := strconv.ParseInt(ms, 10, 64)
	if err != nil {
		return ms
	}
	return time.UnixMilli(v).UTC().Format("2006-01-02")
}

// dcdRows 结构性持仓区行组装（T-0101：LIVE 单=已部署产品持仓=基金的钱第三
// 类别——productId/ordId/名义/行权/到期/年化全入 label〔note 位=读件缺专用，
// 非空即无额行，持仓行不占用〕；usd=名义×md_ticks 估值入 NAV；读件缺/读败
// =note 行显形不假零）。
func (c coreService) dcdRows(ctx context.Context, o *dashboardv1.OverviewResponse, scopes *capscope.Index) {
	ords, ok := c.dcdOrds(ctx)
	if !ok {
		o.Money = append(o.Money, &dashboardv1.MoneyRow{
			Venue: "okx", Section: "结构性持仓", Label: "读件缺", Note: "读件缺"})
		return
	}
	// O-99980：okx:dcd scope 计入裁定同源（excluded/retired 时持仓
	// 行显式列 excluded 不进 NavTotal——与 mt5/binance 腿同律）。
	var exclNote string
	if scopes != nil {
		if sc, ok2 := scopes.Resolve("okx:dcd"); ok2 && !sc.Included(capscope.IncludeNAV) {
			exclNote = "excluded·" + sc.Lifecycle + " scope裁定不计NAV"
		}
	}
	for _, od := range ords {
		sz := okxexec.ParseF(od.NotionalSz)
		u := valCcy(ctx, c.pool, od.NotionalCcy, sz)
		if exclNote == "" {
			o.NavTotal += u
		}
		r := moneyRow("okx", "结构性持仓", od.NotionalCcy,
			od.ProductID, sz, u)
		if exclNote != "" {
			r.Note = exclNote
			r.NoteKind = moneyNoteExcludedScope
		}
		o.Money = append(o.Money, r)
	}
}

// moneyRows NAV 与三区卡面组装（T-0100 ①② 基金的钱口径账户域作用——
// FundCcy 唯一真源：交易户=USDT∪open 腿基币、资金户/Earn=USDT∪停泊溯源
// 币，域外同币=托管尘不返不渲染不入 NAV；T-0096 MT5 户逐真实账号行；
// T-0101 dcd 结构性持仓区）。交易户=WS 帧 eqUsd，资金户/Earn=REST 活读
// amt 估值（缺户=0 不误报）；读件缺/读败=显「读件缺」不假零。
func (c coreService) moneyRows(ctx context.Context, o *dashboardv1.OverviewResponse) {
	// O-99980：资本范围 SSOT（fin_capital_scope）——各腿计入与否统一
	// 经 capscope 裁定，fin_account/roster 不再作资本判据。册读败=
	// 「读件缺」显形+按旧径全计（SSOT 缺席≠剔除证据——账面读件败
	// 不该把 NAV 打零；未登记 scope=fail-closed 不计入）。
	scopes, serr := capscope.Load(ctx, c.pool)
	if serr != nil {
		log.Printf("WARN: 资本范围册读败（scope 裁定不可得——按旧径计+显读件缺）: %v", serr)
		o.Money = append(o.Money, &dashboardv1.MoneyRow{
			Venue: "scope", Section: "资本范围", Label: "读件缺", Note: "读件缺"})
		scopes = nil
	}
	scopeOK := func(accountID string) bool {
		return scopes == nil || scopes.Included(accountID, capscope.IncludeNAV)
	}
	// T-0100 ①②：NAV 与三区卡面=基金的钱口径账户域作用（FundCcy 唯一真源）
	// ——交易户=USDT∪open 腿基币；资金户/Earn=USDT∪停泊溯源币（residual_park
	// 凭据）；域外同币（Earn 利息尘/腿基币渗漏）=托管尘不返不渲染不入 NAV。
	// 交易户=WS 帧真源 eqUsd，资金户/Earn=REST 活读 amt 估值（缺户=0 不误报）。
	fundT := c.fundCcy(ctx, "okx:trading")
	fundF := c.fundCcy(ctx, "okx:funding")
	fundE := c.fundCcy(ctx, "okx:earn")
	var frame json.RawMessage
	// 工单#24802：腿读败静默吞=nav() 闭包缺腿无感照写坏帧（部署窗
	// funding REST 挂→USDT=1014 坏帧落 md_equity_curve 实证）。各腿
	// 同 MT5/dcd「读件缺」显形形——读败落 note 行不假零不藏。
	if err := c.pool.QueryRow(ctx, `SELECT data FROM md_account_events
		WHERE channel IN ('account','balance_and_position') ORDER BY ts DESC LIMIT 1`).Scan(&frame); err != nil {
		o.Money = append(o.Money, &dashboardv1.MoneyRow{
			Venue: "okx", Section: "交易户", Label: "读件缺", Note: "读件缺"})
	} else {
		var top struct {
			Details []struct {
				Ccy   string `json:"ccy"`
				EqUsd string `json:"eqUsd"`
				Eq    string `json:"eq"` // T-0114 甲A：原生持币量（卡面量纲归一原生数非美元值）
			} `json:"details"`
		}
		if json.Unmarshal(frame, &top) == nil {
			tradingIn := scopeOK("okx:trading")
			for _, d := range top.Details {
				v, _ := strconv.ParseFloat(d.EqUsd, 64)
				if v == 0 || !fundT[d.Ccy] {
					continue
				}
				if !tradingIn {
					nat, _ := strconv.ParseFloat(d.Eq, 64)
					if nat == 0 {
						nat = v
					}
					r := moneyRow("okx", "交易户", d.Ccy, d.Ccy, nat, v)
					r.Note = "excluded·scope裁定不计NAV"
					r.NoteKind = moneyNoteExcludedScope
					o.Money = append(o.Money, r)
					continue
				}
				nat, _ := strconv.ParseFloat(d.Eq, 64)
				if nat == 0 {
					nat = v // eq 字段缺席=回退 eqUsd（帧方言兜底）
				}
				o.NavTotal += v
				o.Money = append(o.Money, moneyRow("okx", "交易户", d.Ccy,
					d.Ccy, nat, v))
			}
		}
	}
	// 资金户/Earn 行=原生代币数（展示如实）；NAV 计值=amt估值（T-0086 ①）——
	// USDT/USD 直入，其余按 md_ticks 最新价折算（无 tick=0 不入 NAV 仍上卡）。
	if c.fundingLive != nil {
		if fb, err := c.fundingLive(ctx); err == nil {
			fundingIn := scopeOK("okx:funding")
			for ccy, v := range fb {
				if v == 0 || !fundF[ccy] {
					continue
				}
				u := valCcy(ctx, c.pool, ccy, v)
				if !fundingIn {
					r := moneyRow("okx", "资金户", ccy, ccy, v, u)
					r.Note = "excluded·scope裁定不计NAV"
					r.NoteKind = moneyNoteExcludedScope
					o.Money = append(o.Money, r)
					continue
				}
				o.NavTotal += u
				o.Money = append(o.Money, moneyRow("okx", "资金户", ccy,
					ccy, v, u))
			}
		} else {
			log.Printf("WARN: 资金户活读败（钱在哪卡显读件缺）: %v", err)
			o.Money = append(o.Money, &dashboardv1.MoneyRow{
				Venue: "okx", Section: "资金户", Label: "读件缺", Note: "读件缺"})
		}
	}
	if c.earnLive != nil {
		if eb, err := c.earnLive(ctx); err == nil {
			earnIn := scopeOK("okx:earn")
			for ccy, v := range eb {
				if v == 0 || !fundE[ccy] {
					continue
				}
				u := valCcy(ctx, c.pool, ccy, v)
				if !earnIn {
					r := moneyRow("okx", "Earn", ccy, ccy, v, u)
					r.Note = "excluded·scope裁定不计NAV"
					r.NoteKind = moneyNoteExcludedScope
					o.Money = append(o.Money, r)
					continue
				}
				o.NavTotal += u
				o.Money = append(o.Money, moneyRow("okx", "Earn", ccy,
					ccy, v, u))
			}
		} else {
			log.Printf("WARN: Earn 活读败（钱在哪卡显读件缺）: %v", err)
			o.Money = append(o.Money, &dashboardv1.MoneyRow{
				Venue: "okx", Section: "Earn", Label: "读件缺", Note: "读件缺"})
		}
	}
	// O-47514：binance 现货区（归属折算见 binanceMoneyRows——行棘轮拆件）。
	c.binanceMoneyRows(ctx, o, scopes)
	// T-0096：MT5 入户（专属券商户全计）——逐真实账号一行；读件缺/读败
	// =「读件缺」行不藏（禁假零）；nav_total += MT5 净值合计。
	// O-70760 三层语义归位：venue=域「cfd」（树级——MT5 系全归 CFD 域，
	// 原 venue='exness' 域位放 broker 名错配）；section=券商名（行级——
	// Exness/XM 等 roster venue token 显名，原 section='户' 桶级泛词）；
	// label='户 <login>'=账户级不动。
	miss := &dashboardv1.MoneyRow{Venue: "cfd", Section: "MT5", Label: "读件缺", Note: "读件缺"}
	var accts []mt5Acct
	var aerr error
	if c.mt5Live != nil {
		accts, aerr = c.mt5Live(ctx)
	}
	if c.mt5Live == nil || aerr != nil {
		if aerr != nil {
			log.Printf("WARN: MT5 户活读败（钱在哪卡显读件缺）: %v", aerr)
		}
		// 工单#26999：结构死 venue（ErrVenueDead）腿注记死因——navBy 对
		// 死腿剔除照写 NAV；暂态读败照 miss 照挡不动。显形行不动（诚实）。
		if IsVenueDead(aerr) {
			miss.Note = "读件缺·" + venueDeadMark
			miss.NoteKind = moneyNoteDeadVenue
		}
		o.Money = append(o.Money, miss)
	} else {
		for _, a := range accts {
			acctID := a.Venue + ":" + a.Login // scope 键=fin_account.account_id 形
			if scopes != nil && !scopes.Included(acctID, capscope.IncludeNAV) {
				sc, _ := scopes.Resolve(acctID)
				r := moneyRow("cfd", cfdBrokerCN(a.Venue), "USD",
					"户 "+a.Login, a.Equity, a.Equity)
				markExcludedLeg(r, sc.Lifecycle)
				o.Money = append(o.Money, r)
				continue
			}
			o.NavTotal += a.Equity
			o.Money = append(o.Money, moneyRow("cfd", cfdBrokerCN(a.Venue), "USD",
				"户 "+a.Login, a.Equity, a.Equity))
		}
	}
	// T-0101：结构性持仓区（dcd LIVE 单=已部署产品持仓=基金的钱第三类别，
	// 行组装见 money_card.go dcdRows——区 0 行不误导，读件缺显形不假零）。
	c.dcdRows(ctx, o, scopes)
}
