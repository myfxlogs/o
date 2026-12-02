// reconview —— 对账自助面（手工SQL退休件）：
// 三段印全——①账本净额按 (账户,ccy) 分解（O-39440 账户级——工单#53947
// 根修：旧版 venue×ccy 键组账/判白名单，FundCcy/reconRows 账户级后
// wl[k] 永不中=「白名单外—不报」全量误印+parked/dcdBase 组件全零显示）；
// ②venue 现读同径归户（trading 帧→trading 户/funding→funding 户/
// savings→earn 户/dcd LIVE→dcd 户——compAccount 归户规则与
// Runner.reconRows 同口径，ledger.CompAccount 单源消费）；③对拍 diff
// +账户精确豁免扣减（fin_known_residual.account_id——static/quantity/
// earn_accrual_gap 三型 resolver 与 trackedExempt 同语义：未知 resolver
// 回退锚/破带贡献零；本件只读——破带不升件只按零计）+ambiguous 腿
// 待仲裁面+live 策略真敞口（live 而零仓零动=僵尸甄别）。
// 只读零写。凭据=app_secrets 密文轨（config.ReadMasterKey+cryptoutil，
// okxread/mt5wrap 同径）。用法：DB_DSN=... O_SECRET_KEY=<mk> go run ./tools/reconview
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger"
	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
	"o/internal/trading/okxexec"
)

func pf(s string) float64 { return okxexec.ParseF(s) }

func main() {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DB_DSN"))
	if err != nil {
		panic(err)
	}

	accts, err := ledger.AccountRows(ctx, pool, "active")
	if err != nil {
		panic(err)
	}
	okxAcct := func(sub string) string { return ledger.CompAccount(accts, "okx", sub) }

	// ── venue 现读归户（venue_readers.go 同径：trading=md_account_events 最新
	// account 快照帧基金口径 eqUsd 求和——T-0123 状态表下跨频道取最新行会
	// 采到 balance_and_position 帧（data 无 details[]→trading 整量漏算零，
	// 假差≈trading 全额）;帧缺/读败→REST /account/balance 兜底
	// （tradingFundEq 同径,双径俱败显名 venErr 非静默）;
	// funding/savings/dcd=REST 活读,usd=false 原币量；
	// 非本位币走 FundCcy 白名单闸——托管尘不键）。键={account_id,ccy}。
	ven := map[[2]string]float64{}
	fset, _ := ledger.FundCcy(ctx, pool)
	emitOK := func(acct, ccy string) bool {
		return ccy == "USDT" || ccy == "USD" || fset[[2]string{acct, ccy}]
	}
	addVen := func(sub, ccy string, v float64) {
		a := okxAcct(sub)
		if a == "" || !emitOK(a, ccy) {
			return
		}
		ven[[2]string{a, ccy}] += v
	}
	var venErr []string
	var data json.RawMessage
	type detailRow struct {
		Ccy   string `json:"ccy"`
		EqUsd string `json:"eqUsd"`
	}
	tradingSum := func(rows []detailRow) float64 {
		var sum float64
		for _, d := range rows {
			if emitOK(okxAcct("trading"), d.Ccy) {
				sum += pf(d.EqUsd)
			}
		}
		return sum
	}
	tradingRead := false
	var top struct {
		Details []detailRow `json:"details"`
	}
	if err := pool.QueryRow(ctx, `SELECT data FROM md_account_events
		WHERE channel='account' ORDER BY ts DESC LIMIT 1`).Scan(&data); err == nil &&
		json.Unmarshal(data, &top) == nil && tradingSum(top.Details) > 0 {
		if a := okxAcct("trading"); a != "" {
			ven[[2]string{a, "USDT"}] += tradingSum(top.Details)
		}
		tradingRead = true
	}
	var cred okxexec.Credentials
	var cli *okxexec.Client
	mk, mkErr := config.ReadMasterKey()
	for k, dst := range map[string]*string{
		"okx.api_key": &cred.Key, "okx.api_secret": &cred.Secret, "okx.passphrase": &cred.Passphrase} {
		var ct []byte
		if err := pool.QueryRow(ctx, "SELECT ciphertext FROM app_secrets WHERE key=$1", k).Scan(&ct); err != nil {
			mkErr = err
			break
		}
		p, err := cryptoutil.Open(mk, ct)
		if err != nil {
			mkErr = err
			break
		}
		*dst = p
	}
	if mkErr != nil {
		venErr = append(venErr, "凭据读败(仅账本面印出): "+mkErr.Error())
	} else {
		cli = okxexec.NewClient(cred, false)
		if bals, err := cli.AssetBalances(ctx); err != nil {
			venErr = append(venErr, "funding 读败: "+err.Error())
		} else {
			for _, b := range bals {
				if v := pf(b.Bal); v != 0 {
					addVen("funding", b.Ccy, v)
				}
			}
		}
		if sav, err := cli.SavingsBalance(ctx); err != nil {
			venErr = append(venErr, "savings 读败: "+err.Error())
		} else {
			var rows []struct {
				Ccy string `json:"ccy"`
				Amt string `json:"amt"`
			}
			_ = json.Unmarshal(sav, &rows)
			for _, r := range rows {
				if v := pf(r.Amt); v != 0 {
					addVen("earn", r.Ccy, v)
				}
			}
		}
		if ords, err := cli.DcdLiveOrders(ctx); err != nil {
			venErr = append(venErr, "dcd 读败: "+err.Error())
		} else {
			for _, od := range ords {
				addVen("dcd", od.NotionalCcy, pf(od.NotionalSz))
			}
		}
		if !tradingRead {
			// 帧缺/读败→REST /account/balance 兜底（tradingFundEq 同径;
			// Get 已剥 data 壳）——禁静默归零,双径俱败显名上账。
			raw, err := cli.Get(ctx, "/api/v5/account/balance")
			var rows []struct {
				Details []detailRow `json:"details"`
			}
			var sum float64
			if err == nil && json.Unmarshal(raw, &rows) == nil && len(rows) > 0 {
				sum = tradingSum(rows[0].Details)
			}
			if sum > 0 {
				if a := okxAcct("trading"); a != "" {
					ven[[2]string{a, "USDT"}] += sum
				}
			} else if err != nil {
				venErr = append(venErr, "trading 读败(帧缺+REST兜底俱败,分量缺读数偏低): "+err.Error())
			} else {
				venErr = append(venErr, "trading 分量缺: account 帧+REST 均无 details 行")
			}
		}
	}

	// ── 账本净额分解+对拍（账户级——reconRows/exemptOf 同口径装配）：
	wl, parked, dcdBase, nativeBase, err := ledger.ReconSets(ctx, pool)
	if err != nil {
		panic(err)
	}
	mtmCache := map[string]float64{}
	mtmOfV := func(venue string) float64 {
		if m, ok := mtmCache[venue]; ok {
			return m
		}
		m := mtmOf(ctx, pool, cli, [2]string{venue, "USDT"})
		mtmCache[venue] = m
		return m
	}
	rs, err := assembleRows(ctx, pool, accts, ven, wl, parked, dcdBase, nativeBase, mtmOfV)
	if err != nil {
		panic(err)
	}
	fmt.Printf("%-14s %-6s %14s %12s %10s %12s | %14s %10s %12s %s\n",
		"账户", "ccy", "cashflow净", "组件归户", "mtm", "账本净", "venue现读", "diff币量", "豁免后USD", "白名单")
	for _, r := range rs {
		uex, qex, exErr := exemptOf(ctx, pool, r.venue, r.ccy, r.acct)
		if exErr != nil {
			venErr = append(venErr, fmt.Sprintf("豁免读败 %s/%s: %v", r.acct, r.ccy, exErr))
		}
		// 豁免扣减口径=Runner.reconAccounts：非本位币量先扣 qty 残量折价,
		// 本位直接扣 USD 豁免—— residUSD=对容差判差面（诊断印出非告警）。
		base := r.ccy == "USDT" || r.ccy == "USD"
		var resid float64
		if base {
			resid = r.diffQty - uex
		} else {
			rq := r.diffQty - qex
			if rq <= 1e-9*math.Max(math.Abs(r.net), math.Abs(r.eq)) {
				rq = 0
			}
			var px float64
			_ = pool.QueryRow(ctx, `SELECT v FROM (SELECT last v,ts FROM md_ticks WHERE inst_id=$1||'-USDT' AND venue<>'sim'
				UNION ALL SELECT px,ts FROM md_mark_index WHERE inst_id=$1||'-USDT') q
				ORDER BY ts DESC LIMIT 1`, r.ccy).Scan(&px)
			resid = rq*px - uex // USD豁免折价后扣（Runner over=usd>tol+exempt 同口径）——无鲜价 px=0 印出（诊断面不 fail-closed 报警——Runner 判据面自报）
		}
		r.residUSD = resid
		eqs := "—— n/a"
		if r.eqPresent {
			eqs = fmt.Sprintf("%14.4f", r.eq)
		}
		wlv := ""
		if !r.inWL {
			wlv = "（白名单外—不报）"
		}
		fmt.Printf("%-14s %-6s %14.4f %12.4f %10.4f %12.4f | %s %10.4f %12.2f %s\n",
			r.acct, r.ccy, r.cf, r.comp, r.mtm, r.net, eqs, r.diffQty, r.residUSD, wlv)
	}
	for _, e := range venErr {
		fmt.Println("venue 读缺:", e)
	}

	// ── ambiguous 腿待仲裁面
	fmt.Println("\n== ambiguous 腿（venue 回报歧态势——禁补单,待 venue 实录仲裁）")
	legs, _ := pool.Query(ctx, `SELECT id,execution_id,leg_no,inst_id,side,sz,ts,venue_err_code
		FROM fin_order_leg WHERE state='ambiguous' ORDER BY ts`)
	defer legs.Close()
	for legs.Next() {
		var id, execID, no int64
		var inst, side string
		var sz float64
		var ts time.Time
		var vc *string
		_ = legs.Scan(&id, &execID, &no, &inst, &side, &sz, &ts, &vc)
		vcv := ""
		if vc != nil {
			vcv = *vc
		}
		fmt.Printf("  leg#%d exec=%d %s %s %.4f @%s err=%s\n", id, execID, inst, side, sz, ts.Format("2006-01-02"), vcv)
	}

	// ── live 策略真敞口（live 而零开仓腿零近动=僵尸候选）
	fmt.Println("\n== live 策略敞口甄别（live≠敞口——开仓腿=真敞口铁证,零腿=armed 待信号）")
	srows, _ := pool.Query(ctx, `SELECT id,inst_id,template_ref,entered_at FROM fin_strategy
		WHERE state='live' ORDER BY id`)
	defer srows.Close()
	for srows.Next() {
		var id int64
		var inst, tpl string
		var entered time.Time
		_ = srows.Scan(&id, &inst, &tpl, &entered)
		var openLegs, act7d int
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_order_leg l
			JOIN fin_position p ON p.execution_id=l.execution_id
			WHERE p.state<>'closed' AND l.state='filled' AND l.inst_id=$1`, inst).Scan(&openLegs)
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM fin_order_leg WHERE inst_id=$1
			AND ts>now()-interval '7 days'`, inst).Scan(&act7d)
		tag := ""
		if openLegs == 0 && act7d == 0 {
			tag = "  ←零敞口（armed 待信号,非僵尸——funding-hedge 设计态）"
		} else if openLegs == 0 {
			tag = "  ←零敞口但近7d有腿动（刚平或新开）"
		}
		fmt.Printf("  #%d %-18s %-22s 开仓腿=%d 近7d腿动=%d 入场=%s%s\n",
			id, inst, tpl, openLegs, act7d, entered.Format("2006-01-02"), tag)
	}
}
