// money_binance.go —— binance 现货区行组装（O-99980 自 money_card.go
// 拆出——行数棘轮顶线；O-47514 语义原样：/api/v3/account 全额余额
// 活读+业主归属=全额−应付份额 fin_partner_payable 折算）。
package main

import (
	"context"
	"fmt"
	"log"

	"o/internal/gen/dashboardv1"
	legfunding "o/internal/ledger/funding"
	"o/internal/platform/capscope"
)

// binanceMoneyRows binance 现货区行组装（O-47514——/api/v3/account 全额
// 余额活读；业主归属=全额−应付份额 fin_partner_payable 有符号合计折算
// ——合伙人 2/3 不入 NAV 业主钦定口径；凭据缺席=venue 未接入零行让位，
// 读败/应付读败=「读件缺」显形不假零不藏——note 非空=navBy 缺腿闸
// 照挡 NAV 本拍不写，与 funding/Earn/MT5 腿同律）。
func (c coreService) binanceMoneyRows(ctx context.Context, o *dashboardv1.OverviewResponse, scopes *capscope.Index) {
	if c.binanceLive == nil {
		return
	}
	bb, err := c.binanceLive(ctx)
	if err != nil {
		log.Printf("WARN: binance 余额活读败（钱在哪卡显读件缺）: %v", err)
		o.Money = append(o.Money, &dashboardv1.MoneyRow{
			Venue: "binance", Section: "现货", Label: "读件缺", Note: "读件缺"})
		return
	}
	// O-99980：scope=excluded（业主 2026-12-10「暂时不参与」）——归属腿
	// （含负值污染样本 BTC=-0.0687154467）不得进 NavTotal；行仍显式
	// 列 excluded 非静默消失（spec 硬验收——快照四态明细）。
	if scopes != nil {
		if sc, ok := scopes.Resolve("binance:main"); ok && !sc.Included(capscope.IncludeNAV) {
			for ccy, full := range bb {
				if full == 0 || ccy != "BTC" {
					continue
				}
				r := moneyRow("binance", "现货", ccy,
					fmt.Sprintf("%s 全额%.8f", ccy, full), full, valCcy(ctx, c.pool, ccy, full))
				r.Note = "excluded·" + sc.Lifecycle + " scope裁定不计NAV"
				o.Money = append(o.Money, r)
			}
			return
		}
	}
	missBin := false
	for ccy, full := range bb {
		if full == 0 {
			continue
		}
		// 本 venue 面钦定域=BTC（挖矿收入币——spec「BTC 余额→money
		// tree」；他币余额/空投尘非本票面不显形，扩面另票）。
		if ccy != "BTC" {
			continue
		}
		payable, perr := legfunding.PartnerPayable(ctx, c.pool, "binance", ccy)
		if perr != nil {
			log.Printf("WARN: binance 应付读败（归属折算不可得——显读件缺）: %v", perr)
			missBin = true
			break
		}
		// NAV 归属=全额−应付（spec 钦定）；应付<0=核销超计提（出金超
		// 累计 2/3——合伙人预付/非分成出金歧义 reconcile 面显形），
		// 负应付非「合伙人钱在场内」——归属折算按 0 下限防幻影 NAV
		// （台账仍记有符号真值，PartnerPayable 读件不动）。
		payAdj := payable
		if payAdj < 0 {
			payAdj = 0
		}
		owner := full - payAdj
		u := valCcy(ctx, c.pool, ccy, owner)
		o.NavTotal += u
		o.Money = append(o.Money, moneyRow("binance", "现货", ccy,
			fmt.Sprintf("%s 全额%.8f·应付%.8f", ccy, full, payable), owner, u))
	}
	if missBin {
		o.Money = append(o.Money, &dashboardv1.MoneyRow{
			Venue: "binance", Section: "现货", Label: "读件缺", Note: "读件缺"})
	}
}
