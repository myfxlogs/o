// binance.go —— O-47514 binance venue 装配件：凭据解算（roster cred_ns→
// app_secrets 密文列解）+binanceexec 源适配+验连摘要+入金/出金巡检钩+
// NAV live 余额面。只读面——禁交易/下单/划转（spec 边界钦定）。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	legfunding "o/internal/ledger/funding"
	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
	"o/internal/platform/signutil"
	"o/internal/trading/binanceexec"
)

// binanceVenueToken binance 族 venue token（roster venue='binance'——
// CexVenueFor 前缀归族同 token；proto='cex'）。
const binanceVenueToken = "binance"

// errBinanceNoVenue venue 未接入哨兵（roster 无 cex 户=凭据向导未提交
// ——让位零行非误报；DB 读败/解封败=真 err 显形走读件缺径不混）。
var errBinanceNoVenue = errors.New("binance venue 未接入（roster 无 cex 户）")

// binanceCreds roster cred_ns→app_secrets 两键解封（api_key/api_secret——
// binance 无 passphrase；行缺/解封败=err 显形——调用方让位非猜键）。
func binanceCreds(ctx context.Context, pool *pgxpool.Pool) (signutil.Credentials, error) {
	var ns string
	err := pool.QueryRow(ctx, `SELECT cred_ns FROM fin_venue_roster
		WHERE venue=$1 AND proto='cex' AND state NOT IN ('disabled','removed')`,
		binanceVenueToken).Scan(&ns)
	if errors.Is(err, pgx.ErrNoRows) {
		return signutil.Credentials{}, errBinanceNoVenue
	}
	if err != nil {
		return signutil.Credentials{}, err
	}
	mk, err := config.ReadMasterKey()
	if err != nil {
		return signutil.Credentials{}, fmt.Errorf("master key: %w", err)
	}
	var key, sec string
	var kct, sct []byte
	if err := pool.QueryRow(ctx, `SELECT ciphertext FROM app_secrets WHERE key=$1`,
		ns+".api_key").Scan(&kct); err != nil {
		return signutil.Credentials{}, fmt.Errorf("%s.api_key 读: %w", ns, err)
	}
	if err := pool.QueryRow(ctx, `SELECT ciphertext FROM app_secrets WHERE key=$1`,
		ns+".api_secret").Scan(&sct); err != nil {
		return signutil.Credentials{}, fmt.Errorf("%s.api_secret 读: %w", ns, err)
	}
	if key, err = cryptoutil.Open(mk, kct); err != nil {
		return signutil.Credentials{}, fmt.Errorf("%s.api_key 解封: %w", ns, err)
	}
	if sec, err = cryptoutil.Open(mk, sct); err != nil {
		return signutil.Credentials{}, fmt.Errorf("%s.api_secret 解封: %w", ns, err)
	}
	return signutil.Credentials{Key: key, Secret: sec}, nil
}

// binanceClientFor 凭据→client（缺席=err——调用方判让位）。
func binanceClientFor(ctx context.Context, pool *pgxpool.Pool) (*binanceexec.Client, error) {
	creds, err := binanceCreds(ctx, pool)
	if err != nil {
		return nil, err
	}
	return binanceexec.NewClient(creds), nil
}

// binanceVerifyNote CexVenue verify 注入（O-47514——/api/v3/account 只读
// 实测=凭据有效判据同 okx 形；凭据零回显——摘要只载资产数+BTC 面值）。
func binanceVerifyNote(ctx context.Context, creds signutil.Credentials) (string, error) {
	m, err := binanceexec.NewClient(creds).Account(ctx)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("balance ok assets=%d btc=%.8f", len(m), m["BTC"]), nil
}

// binanceLiveFor NAV money tree live 余额面（venue='binance' 全额余额——
// 业主归属=全额−应付份额在 moneyRows 消费侧折算；凭据缺席=空 map
// 让位零行非误报——venue 未接入=面不启，与 fundingLive nil 律同形）。
func binanceLiveFor(pool *pgxpool.Pool) func(context.Context) (map[string]float64, error) {
	return func(ctx context.Context) (map[string]float64, error) {
		c, err := binanceClientFor(ctx, pool)
		if errors.Is(err, errBinanceNoVenue) {
			return nil, nil // venue 未接入=面不启零行让位；余 err=读败显形
		}
		if err != nil {
			return nil, err
		}
		return c.Account(ctx)
	}
}

// binanceDepSrc funding 域源适配（binanceexec 行→ledger 自有型——账本域
// 不反向依赖交易域，cmd 装配层转换同 depSrc 律）。
type binanceDepSrc struct{ c *binanceexec.Client }

// DCIPositions O-49274 双币赢持仓读面适配（positions 全态——结算承接
// 簿记源；数值字段 Num() 归一）。
func (s binanceDepSrc) DCIPositions(ctx context.Context) ([]legfunding.BinanceDCIPosition, error) {
	rows, err := s.c.DCIPositions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]legfunding.BinanceDCIPosition, 0, len(rows))
	for _, r := range rows {
		out = append(out, legfunding.BinanceDCIPosition{
			Ref: string(r.ID), InvestCoin: r.InvestCoin, ExercisedCoin: r.ExercisedCoin,
			SubAmt: r.SubscriptionAmt.Num(), Strike: r.StrikePrice.Num(),
			DurationDays: r.Duration.Num(), APR: r.APR.Num(),
			Status:      r.PurchaseStatus,
			OptionType:  r.OptionType,
			SettleDate:  time.UnixMilli(int64(r.SettleDate.Num())).UTC(),
			PurchaseEnd: time.UnixMilli(int64(r.PurchaseEndTime.Num())).UTC(),
			Raw:         mustRaw(r)})
	}
	return out, nil
}

func (s binanceDepSrc) DepositHistory(ctx context.Context, coin string) ([]legfunding.BinanceDepositRow, error) {
	rows, err := s.c.DepositHistory(ctx, coin)
	if err != nil {
		return nil, err
	}
	out := make([]legfunding.BinanceDepositRow, 0, len(rows))
	for _, r := range rows {
		amt, err := r.Amt()
		if err != nil {
			continue // 金额形坏=弃行（簿记侧 bad_binance_amt 闸同兜——此处不丢源）
		}
		ref := r.TxID
		if ref == "" {
			ref = fmt.Sprintf("id%s", string(r.ID)) // 内部划转形 txId 空——hisrec 行 id 幂等键
		}
		out = append(out, legfunding.BinanceDepositRow{
			Ref: ref, Ccy: r.Coin, Amt: amt, Status: string(r.Status),
			Ts: time.UnixMilli(r.InsertTime), Network: r.Network,
			Address: r.Address, Pool: "f2pool",
			Raw: mustRaw(r)})
	}
	return out, nil
}

func (s binanceDepSrc) WithdrawHistory(ctx context.Context, coin string) ([]legfunding.BinanceWithdrawRow, error) {
	rows, err := s.c.WithdrawHistory(ctx, coin)
	if err != nil {
		return nil, err
	}
	out := make([]legfunding.BinanceWithdrawRow, 0, len(rows))
	for _, r := range rows {
		amt, err := r.Amt()
		if err != nil {
			continue
		}
		fee, _ := binanceexec.ParseF(r.TransactionFee)
		out = append(out, legfunding.BinanceWithdrawRow{
			Ref: r.ID, Ccy: r.Coin, Amt: amt, Fee: fee,
			Status: string(r.Status), Ts: time.UnixMilli(r.ApplyTime),
			Address: r.Address, TxID: r.TxID, Raw: mustRaw(r)})
	}
	return out, nil
}

// mustRaw 行原文 JSON（bill.raw 证据列——json.Marshal 败=nil 不毁主径）。
func mustRaw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// binanceScanEvery 巡检拍距（var=桩测覆写锚同 rosterPollEvery 律——
// REST 面 60s 拍：hisrec/withdraw 各一签名 GET×2，幂等重扫零成本）。
var binanceScanEvery = 60 * time.Second

// binanceLedgerBeat binance 簿记独立拍（O-47514——venue 隔离律：REST
// 巡检不挂 OKX 私流 bills 帧，OKX 凭据/私流缺席不盲 binance 账；起拍
// 首扫+周期续扫，读败下拍重试幂等不双账）。
func binanceLedgerBeat(ctx context.Context, pool *pgxpool.Pool) {
	hook := binanceLedgerHook(pool)
	hook(ctx)                             // 起拍首扫
	t := time.NewTicker(binanceScanEvery) // sched-exempt-ok：SAPI capital hisrec/withdraw 无 WS 推送面——REST 轮询=venue 能力边界唯一簿记源（无事件可订）
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			hook(ctx)
		}
	}
}

// binanceLedgerHook 入金/出金巡检钩（单拍执行体——凭据缺席=client nil
// 让位静默，读败下拍重试幂等不双账）。巡检成败=roster 自报接管
// （connecting→active/degraded——REST 径无 WS 会话环，簿记读成功即活证）。
func binanceLedgerHook(pool *pgxpool.Pool) func(context.Context) {
	return func(ctx context.Context) {
		c, err := binanceClientFor(ctx, pool)
		if errors.Is(err, errBinanceNoVenue) {
			return // 凭据缺席=venue 未接入——让位非误报（同 DepositScanner nil src 律）
		}
		if err != nil {
			log.Printf("[ledger] binance 凭据解算败（下帧重试）: %v", err)
			reportBinanceState(ctx, pool, "degraded", err)
			return
		}
		sc := legfunding.NewBinanceScanner(pool, binanceDepSrc{c: c})
		_, serr := sc.Scan(ctx)
		if serr != nil {
			log.Printf("[ledger] binance 巡检读败（下帧重试）: %v", serr)
			reportBinanceState(ctx, pool, "degraded", serr)
			return
		}
		reportBinanceState(ctx, pool, "active", nil)
	}
}

// reportBinanceState roster state 自报（UPDATE 限 state/last_error/
// updated_at 域——disabled/removed 人工停用守卫不覆写，同
// okxpriv.reportVenueState 律镜像；败径不炸巡检主径）。
func reportBinanceState(ctx context.Context, pool *pgxpool.Pool, state string, lastErr error) {
	var prev string
	if err := pool.QueryRow(ctx,
		`SELECT state FROM fin_venue_roster WHERE venue=$1`, binanceVenueToken).Scan(&prev); err != nil {
		return
	}
	if prev == "disabled" || prev == "removed" {
		return
	}
	var le any
	if lastErr != nil {
		le = lastErr.Error()
	}
	if _, err := pool.Exec(ctx, `UPDATE fin_venue_roster
		SET state=$2,last_error=$3,updated_at=now()
		WHERE venue=$1 AND state NOT IN ('disabled','removed')`,
		binanceVenueToken, state, le); err != nil {
		log.Printf("[ledger] binance roster 自报败: %v", err)
	}
}
