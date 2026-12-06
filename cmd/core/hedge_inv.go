package main

// hedge_inv.go —— O-50409 挖矿库存自动推导件：hedgeBeat 拍前段调
// deriveInventory 按 venue 实读推导 mined_inventory 量表行——手工
// 报账径退役（自动行频度盖手工，业主仍可手插——hedgeInventory 取
// 最新行口径不变）。库存量=现货BTC+活期BTC−PartnerPayable BTC——
// DCI 在持 BTC 本金不入对冲基数（已带卖出call封顶，再对冲=双押
// 净偏空；业主裁 2026-11-30 半仓DCI/半仓空腿拆开;DCI 结算回款
// 落现货自动回计）（binanceAvail 同径钳零——应付 venue×ccy 台账
// 不分户合并后扣一次不得逐桶重复扣，排雷钉钦定）。写纪律：与上行
// 差<0.0001BTC 不重写防量表刷屏；12h 心跳兜底至少一行（<72h 陈旧
// 闸有充分余量）；任一读败/凭据缺席=不写行——存量行自然陈旧→
// hedge 停手 fail-closed，禁写 0 把「读不到」谎报成「库存零」。

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	legfunding "o/internal/ledger/funding"
	"o/internal/trading/binanceexec"
)

const (
	// hedgeInvEpsBTC spec 钉死：与上行差<此值不重写（防量表刷屏）。
	hedgeInvEpsBTC = 0.0001
	// hedgeInvHeartbeat spec 钉死：心跳兜底——距上行≥此时长无条件补
	// 一行（<inv_stale_h=72h 陈旧闸留 6 倍余量）。
	hedgeInvHeartbeat = 12 * time.Hour
)

// hedgeBinanceSrc binance 只读面窄缝（桩测注伪缝——生产=*binanceexec.
// Client；Account 现货+FlexiblePositions 活期+DCIPositions 在持三读
// 合一面，凭据解算在 hedgeBeat 具象层）。
type hedgeBinanceSrc interface {
	Account(context.Context) (map[string]float64, error)
	EarnFlexiblePosition(context.Context, string) ([]binanceexec.EarnPositionRow, error)
	DCIPositions(context.Context) ([]binanceexec.DCIPosition, error)
}

// hedgeDCIActive DCI 在持锁仓态（internal/ledger/funding.dciInFlight
// 同判据镜像——PENDING=申购中/PURCHASE_SUCCESS=成交/SETTLING=结算中；
// SETTLED/PURCHASE_FAIL/REFUND_* 非在持不计本金）。
func hedgeDCIActive(st string) bool {
	switch st {
	case "PENDING", "PURCHASE_SUCCESS", "SETTLING":
		return true
	}
	return false
}

// hedgeInvCalc 库存纯算件（现货+活期−应付，binanceAvail 同径
// 钳零：应付<0 钳 0、差<0 钳 0——超额占用按零库存不幻影负值）。
// DCI 在持 BTC 本金不入基数：该份额已带卖出 call 封顶结构——
// 再对冲=同一笔币双押，涨过行权价反成净空头（业主裁 2026-11-30:
// 半仓 DCI 吃息/半仓空腿对冲拆开走；DCI 结算回款落现货自动回计）。
func hedgeInvCalc(spotBTC, earnBTC, payable float64) float64 {
	if payable < 0 {
		payable = 0
	}
	if v := spotBTC + earnBTC - payable; v > 0 {
		return v
	}
	return 0
}

// hedgeInvWriteDue 写行判据纯算件（验收锚②：差<eps∧龄<心跳=不写；
// 首行/差达阈/心跳到期=写）。
func hedgeInvWriteDue(lastQty float64, lastTs, now time.Time, found bool, inv float64) bool {
	if !found {
		return true
	}
	if math.Abs(inv-lastQty) >= hedgeInvEpsBTC {
		return true
	}
	return now.Sub(lastTs) >= hedgeInvHeartbeat
}

// deriveInventory 单拍推导写行：四读全成才算数（任一败=err 上抛
// 不写行——读败≠零库存）；写后 hedgeOnce 照旧读最新行消费契约零改。
func deriveInventory(ctx context.Context, pool *pgxpool.Pool, src hedgeBinanceSrc) error {
	if src == nil {
		return nil // 凭据缺席=推导面不启零行让位（调用方已判——防御位）
	}
	spot, err := src.Account(ctx)
	if err != nil {
		return fmt.Errorf("现货余额读败: %w", err)
	}
	earnRows, err := src.EarnFlexiblePosition(ctx, "BTC")
	if err != nil {
		return fmt.Errorf("活期持仓读败: %w", err)
	}
	var earnBTC float64
	for _, r := range earnRows {
		earnBTC += r.TotalAmount.Num()
	}
	dciPos, err := src.DCIPositions(ctx)
	if err != nil {
		return fmt.Errorf("DCI 持仓读败: %w", err)
	}
	var dciBTC float64
	for _, p := range dciPos {
		// 在持锁仓态∧申购币=BTC 本金计入（PUT/USDT 档=非 BTC 库存
		// 不计——spec 排雷钉钦定；DCIPositions 单页 pageSize=100，
		// 在持仓量级小，SETTLED 史行渐积占页风险=低估方向 fail-safe）。
		if p.InvestCoin == "BTC" && hedgeDCIActive(p.PurchaseStatus) {
			dciBTC += p.SubscriptionAmt.Num()
		}
	}
	payable, err := legfunding.PartnerPayable(ctx, pool, "binance", "BTC")
	if err != nil {
		return fmt.Errorf("partner_payable BTC: %w", err)
	}
	inv := hedgeInvCalc(spot["BTC"], earnBTC, payable)
	last, lastTs, found, err := hedgeInventory(ctx, pool)
	if err != nil {
		return err // 库存账读败=不写（读败≠无账 fail-closed 同 hedgeOnce 律）
	}
	if !hedgeInvWriteDue(last, lastTs, time.Now(), found, inv) {
		return nil
	}
	// O-70240 入账感知：库存环比上行≥eps=入账事件——level≠event 根修
	// （mined_inventory 是量不是事；业主负反馈#75757「入账零响应」实证
	// 断点=②认知——入账不成事件无处置环可见）。独立 ticket=处置环/
	// 账页可查「入账到达」；对冲面检查归 hedge 拍尾照旧（hedge_gap/
	// hedge_exec 在案）。先写本行再写量行——本行写败=err 上抛下拍
	// 重试双行同出（零丢失向）；量行写败=下拍 last 未变→本行重写
	// 一次=有界重影非静默漏（重影<漏报——入账事件不许蒸发）。
	if found && inv-last >= hedgeInvEpsBTC {
		infeedNote := fmt.Sprintf("挖矿入账感知：库存 %.6f→%.6f BTC（+%.6f）——对冲面检查归 hedge 拍尾（hedge_gap/hedge_exec 在案）",
			last, inv, inv-last)
		if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('探测席','量表','mining_infeed',$1)`, infeedNote); err != nil {
			return fmt.Errorf("入账感知行落败: %w", err)
		}
	}
	sem, _ := json.Marshal(map[string]any{"btc_qty": inv, "src": "derive"})
	note := fmt.Sprintf("mined_inventory auto derive：现货 %.6f+活期 %.6f−应付 %.6f=库存 %.6f BTC（DCI在持 %.6f 不入对冲基数——已带call封顶;venue 实读推导）",
		spot["BTC"], earnBTC, payable, inv, dciBTC)
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,sem,note)
		VALUES('探测席','量表','mined_inventory',$1::jsonb,$2)`,
		string(sem), note); err != nil {
		return fmt.Errorf("库存行落败: %w", err)
	}
	return nil
}
