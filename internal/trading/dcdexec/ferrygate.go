// ferrygate.go —— O-70620 tier2 摆渡竞速根修：venue 余额确认闸。
//
// 实证链在案（ops_event 取证行）：05:27 ZEC-USDT-270101-700.0-P
// $450 开仓 venue 51736 Insufficient balance 歧态→05:32 摆渡成
// （缺额 450 精确到账 transId=3452342418）同秒 LINK-USDT-261218-6.8-P
// 仍歧同因——摆渡成功≠venue 可下单：funding 户落账迟滞窗内订单
// 必败（51736 三连 1735/1731/1727 全 ambiguous 同形）。
//
// 闸位=摆渡终态确认后、DcdTrade 前：重读 FundingAvail 实余，
// ≥订单额（同 deficit 尘埃容差 0.01）才许发；未达=秒级有据重查
// ——每拍 FundingAvail=venue 实况读（证据驱动停止），非盲发非
// 定时延迟；窗满未达=exec failed 如实败（订单未发=无歧态——资金
// 已在 funding 户，下拍 avail 达标走 deficit≤0.01 直通径自愈）。
// 歧态势纪律不动：本闸只读不重发不补单。
package dcdexec

import (
	"context"
	"fmt"
	"time"
)

const (
	// 余额确认窗缺省：实测落账迟滞=亚秒~秒级，20s 界=迟滞覆盖+防
	// venue 读面持续病态时 opener 无限占（有界重查非长定时）。
	// 容差本体=ccy.go ferryConfirmEps（币种化——USDT 0.01/crypto 1e-9）。
	ferryDefConfirmWait  = 20 * time.Second
	ferryDefConfirmEvery = time.Second
)

// ferryBalanceConfirm 摆渡后 funding 余额确认闸——avail≥need-eps
// 返 nil；窗满未达/读败/ctx 断=error（调用侧 Mark failed 如实败，
// 订单未发无歧态）。读败即退不重试——读面病态=证据链断，fail-closed
// 同初读径（下拍 Open 全链重试自愈）。
// O-70630 币种化：ccy/need=锁仓币本位（USDT 径原值零漂移——
// eps=0.01/need=NotionalUSD；crypto=eps=1e-9 8dp 下噪声界）。
func (d Deps) ferryBalanceConfirm(ctx context.Context, v Venue, ccy string, need float64) error {
	wait := d.ConfirmWait
	if wait <= 0 {
		wait = ferryDefConfirmWait
	}
	every := d.ConfirmEvery
	if every <= 0 {
		every = ferryDefConfirmEvery
	}
	eps := ferryConfirmEps(ccy)
	deadline := time.Now().Add(wait)
	var avail float64
	var polls int
	for {
		a, err := v.FundingAvail(ctx, ccy)
		if err != nil {
			return fmt.Errorf("摆渡后 funding 余复读败 fail-closed（ccy=%s polls=%d）: %w", ccy, polls, err)
		}
		avail, polls = a, polls+1
		if need-avail <= eps {
			return nil
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("摆渡后 funding 余额确认窗满未达（ccy=%s avail=%.8f need=%.8f 短=%.8f polls=%d wait=%s）——订单未发 fail-closed",
				ccy, avail, need, need-avail, polls, wait)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("摆渡后 funding 余额确认 ctx 断（ccy=%s avail=%.8f need=%.8f polls=%d）: %w",
				ccy, avail, need, polls, ctx.Err())
		case <-time.After(every): // sched-exempt-ok：venue 落账迟滞证据重查节拍（openprobe 同径注记）
		}
	}
}
