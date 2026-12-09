// ferry.go —— dcd 开仓钱径摆渡全径（自 dcdexec.go 拆出=check-lines
// 棘轮；O-70630 币种泛化落地件）。
//
// 序=T-0462 钉死：sfp/dcd 扣款源=funding 户实证 51736:交易户持币不够数
// →缺额 trading→funding 幂等摆渡；exec 行先落='open'=earn 在途让位闸
// 锚——防 sweepIdle 抢渡款买 Earn 的 ping-pong 病灶。歧态势 fail-closed：
// 下拍重读 funding 余按新缺额自愈,禁盲动。
// O-70630 币种泛化：摆渡域自 USDT-only 扩全部 notionalCcy——币本位
// 算术 needCcy/ccyEps 参数化（USD 稳定币=原值零漂移；crypto=BTC 等
// 锁仓币同律摆渡，trading 不足无赎回缝=fail-closed 不臆赎）。
package dcdexec

import (
	"context"
	"fmt"
	"log"
)

// ferryIfNeeded funding 户不足额 trading→funding 幂等摆渡+余额确认闸
// （O-70620 竞速根修含在内——摆渡终态确认后 funding 落账迟滞窗内
// avail 未必已含到账额，发单前重读实余闸）。全径败=Mark 定态+
// error 上抛（调用侧 return execID,err——订单未发无歧态）。
func (d Deps) ferryIfNeeded(ctx context.Context, v Venue, execID int64, notionalCcy string, needCcy float64) error {
	avail, aerr := v.FundingAvail(ctx, notionalCcy)
	if aerr != nil {
		Mark(ctx, d.Pool, execID, "failed", aerr)
		return fmt.Errorf("funding 户余读败 fail-closed: %w", aerr)
	}
	deficit := needCcy - avail - ferryTriggerEps(notionalCcy)
	if deficit <= 0 {
		return nil // funding 已覆盖——直通径（下拍自愈同律）
	}
	// O-70570④ 摆渡额顶高+trading 自足判据——avail 浮点尘埃+
	// fmtAmt 8dp 截断曾致 funding 恒低于 notional→51736 死循环
	// （exec#1731-38 实证：桥入 449.99999999 落账 449.99999999758
	// <450；exec#1725-34 实证尘额 redeem 0.0000 撞 venue 51000）。
	// amt=deficit+buffer 顶高缓冲（落账≥notional 自愈向——多余
	// 缓冲滞 funding 户下拍 deficit 收敛自然归集）；trading
	// 够数免走 Earn 赎回绕行（赎回最小面额以下尘额 redeem
	// 注定废单——钱径半成不摆）。
	amt := deficit + ferryBufferAmt(notionalCcy)
	tradAvail, terr := v.TradingAvailBal(ctx, notionalCcy)
	if terr != nil {
		Mark(ctx, d.Pool, execID, "failed", terr)
		return fmt.Errorf("trading 户余读败 fail-closed: %w", terr)
	}
	if tradAvail < amt {
		if notionalCcy != "USDT" {
			// 非 USDT 锁仓币无储蓄赎回缝（Deps.Redeem=w.RedeemToTrading
			// =w.ccy=USDT Simple Earn 专用单本位）——trading 不足=
			// 资金面真缺口 fail-closed 如实败，禁臆赎他币/禁盲摆
			// （O-70630：BTC 等 crypto 锁仓币赎回缝=另票缺口留档）。
			Mark(ctx, d.Pool, execID, "failed",
				fmt.Errorf("非 USDT 锁仓币 %s trading 余不足且无赎回缝（avail=%.8f need=%.8f）", notionalCcy, tradAvail, amt))
			return fmt.Errorf("非 USDT 锁仓币 trading 余不足 fail-closed: %s avail=%.8f amt=%.8f", notionalCcy, tradAvail, amt)
		}
		if rerr := d.preRedeem(ctx, execID, amt-tradAvail); rerr != nil {
			return rerr
		}
	}
	clTID, transID, terr := v.AssetTransfer(ctx, notionalCcy, amt, AcctTrading, AcctFunding)
	switch {
	case terr == nil:
		log.Printf("[dcdexec] 摆渡成 clTId=%s transId=%s 缺额=%.8f %s", clTID, transID, amt, notionalCcy)
	case isVenueReject(terr): // venue 业务终拒→禁补,如实败（581xx/5xxxx 族）
		MarkVE(ctx, d.Pool, execID, "failed", "", terr.Error())
		return fmt.Errorf("摆渡终拒（clTId=%s）: %w", clTID, terr)
	default: // 传输名败→transfer-state 仲裁定真态
		st, qerr := v.AssetTransferState(ctx, notionalCcy, clTID)
		switch {
		case qerr == nil && st == "success":
			log.Printf("[dcdexec] 摆渡传输败实成 clTId=%s", clTID)
		case qerr == nil && st == "failed":
			Mark(ctx, d.Pool, execID, "failed", terr)
			return fmt.Errorf("摆渡 state=failed（clTId=%s）: %w", clTID, terr)
		default:
			Mark(ctx, d.Pool, execID, "ambiguous", terr)
			return fmt.Errorf("摆渡歧态势禁盲动（clTId=%s）: %w / %v", clTID, terr, qerr)
		}
	}
	// O-70660 在途挂账：摆渡受理→funding 落账间三分量非原子读
	// 瞬盲根修——币量 NAV 权益读面回加在途额（TTL 自过期）。
	// O-70630 币种化随块迁入：ccy=notionalCcy/amt=币本位——币量
	// 本位 NAV 逐币计数口径同构（USDT 径原值零漂移）。
	holdTransit(ctx, d.Pool, notionalCcy, amt, "dcd_ferry")
	// O-70620 摆渡竞速根修：摆渡终态确认（直发成/传输败实成）后
	// funding 落账迟滞窗内 avail 未必已含到账额——发单前余额确认
	// 闸（51736 三连 Insufficient balance 实证：摆渡成同秒订单仍歧）。
	// 窗满未达=failed 如实败订单未发，下拍 avail 达标 deficit≤eps
	// 直通径自愈。
	if cerr := d.ferryBalanceConfirm(ctx, v, notionalCcy, needCcy); cerr != nil {
		Mark(ctx, d.Pool, execID, "failed", cerr)
		return fmt.Errorf("摆渡后余额确认闸拦（exec_id=%d clTId=%s）: %w", execID, clTID, cerr)
	}
	return nil
}
