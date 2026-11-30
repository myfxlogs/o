// btcdisp.go —— 挖矿 BTC 多策略比价面拍（O-49274）：四策略期望收益
// 评分+敞口标注落 ops_event 量表行——供业主裁定，裁定前零处置腿
// （本拍只读 md_*/余额面+写一行量表，交易权限面零调用——「零处置」
// 由结构保证非声明：本文件无任何下单/划转/提案写径）。
// 拍距=research.btc_disp.interval_min 热启（默认 30min——比价面慢
// 周期研究产出非钱径巡检；binanceLive 余额读=既有 live 径复用，
// venue 轮询频次远低于簿记拍 sched-exempt-ok）。
package main

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	researchdcd "o/internal/research/dcd"
)

// btcDispBeat 比价面周期拍（pool=fin 正本池 md_* 同库读面；
// binanceLive=nil=测试径/凭据缺席让位——评分仍产 per-unit 口径
// BTCAmount=0 时 USD 分量归零 APR 分量仍显）。
func btcDispBeat(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client,
	binanceLive func(context.Context) (map[string]float64, error)) {
	iv := 30 * time.Minute
	if v, err := cfg.GetFloat("research.btc_disp.interval_min"); err == nil && v > 0 {
		iv = time.Duration(v) * time.Minute
	}
	if v, err := cfg.GetFloat("research.btc_disp.enabled"); err == nil && v == 0 {
		return // 显式停用让位（缺省=在岗——业主令比价面常驻）
	}
	beat := func(ctx context.Context) { btcDispOnce(ctx, pool, cfg, binanceLive) }
	beat(ctx)               // 起拍首扫
	t := time.NewTicker(iv) // sched-exempt-ok：比价面=md_* 表只读计算拍非 venue 轮询（binanceLive 余额读 30min 一次远低于簿记拍频；裁定前供给面无推送事件可订）
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			beat(ctx)
		}
	}
}

// btcDispOnce 单拍执行体（读败只 log 下拍重试——比价面非钱径
// fail-closed 不炸宿主）。
func btcDispOnce(ctx context.Context, pool *pgxpool.Pool, cfg *config.Client,
	binanceLive func(context.Context) (map[string]float64, error)) {
	in := researchdcd.DispInput{HorizonDays: 30, Sigma: 0.6, FeeBps: 10}
	if v, err := cfg.GetFloat("research.btc_disp.horizon_days"); err == nil && v > 0 {
		in.HorizonDays = v
	}
	if v, err := cfg.GetFloat("research.btc_disp.sigma"); err == nil && v > 0 {
		in.Sigma = v
	}
	if v, err := cfg.GetFloat("research.btc_disp.fee_bps"); err == nil && v > 0 {
		in.FeeBps = v
	}
	// 现价=md_ticks BTC-USDT 最新（venue<>'sim' 同 mtm 径）。
	_ = pool.QueryRow(ctx, `SELECT last FROM md_ticks
		WHERE inst_id='BTC-USDT' AND venue<>'sim' ORDER BY ts DESC LIMIT 1`).
		Scan(&in.Spot)
	// 挖矿 BTC 量=币安现货 BTC 余额（live 径复用——读败=0 显形
	// USD 分量归零不臆造持仓）。
	if binanceLive != nil {
		if m, err := binanceLive(ctx); err == nil {
			in.BTCAmount = m["BTC"]
		} else {
			log.Printf("[btcdisp] binance 余额读败（USD 分量按 0 出）: %v", err)
		}
	}
	// DCD call 候选=md_dcd_product 在册 C 向 BTC-USD 族（键域全量
	// 在架集——期限=expiry−now 折天）。
	rows, err := pool.Query(ctx, `SELECT product_id,strike,annualized_yield,expiry
		FROM md_dcd_product
		WHERE venue='okx' AND direction='C' AND uly LIKE 'BTC-USD%'
		  AND strike IS NOT NULL AND annualized_yield IS NOT NULL
		  AND expiry IS NOT NULL AND expiry>now()`)
	if err != nil {
		log.Printf("[btcdisp] DCD 产品读败（下拍重试）: %v", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var l researchdcd.DispLeg
		var strike, apr float64
		var expiry time.Time
		var pid string
		if err := rows.Scan(&pid, &strike, &apr, &expiry); err != nil {
			continue
		}
		l = researchdcd.DispLeg{ProductID: pid, Strike: strike, APR: apr,
			TermDays: time.Until(expiry).Hours() / 24}
		in.Legs = append(in.Legs, l)
	}
	// 资金费率=md_funding BTC-USDT-SWAP 最新（SWAP→现货对回落）。
	var f8 *float64
	for _, inst := range []string{"BTC-USDT-SWAP", "BTC-USDT"} {
		var f float64
		if err := pool.QueryRow(ctx, `SELECT funding_rate FROM md_funding
			WHERE inst_id=$1 ORDER BY ts DESC LIMIT 1`, inst).Scan(&f); err == nil {
			f8 = &f
			break
		}
	}
	in.Funding8h = f8
	// BTC 活期理财率=md_earn_rate ccy='BTC'（缺席=nil→unevaluable）。
	var eb *float64
	var r float64
	if err := pool.QueryRow(ctx, `SELECT rate FROM md_earn_rate
		WHERE venue='okx' AND ccy='BTC' ORDER BY ts DESC LIMIT 1`).Scan(&r); err == nil {
		eb = &r
	}
	in.EarnBTC = eb

	out := researchdcd.ScoreDisp(in)
	body := map[string]any{
		"spot": in.Spot, "btc_amount": in.BTCAmount,
		"horizon_days": in.HorizonDays, "dcd_legs": len(in.Legs),
		"disposition": "none_pre_ruling", // 裁定前零处置腿实证锚
		"rows":        out,
	}
	note, _ := json.Marshal(body)
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('core/btcdisp','量表','btc_disp_compare',$1)`, string(note)); err != nil {
		log.Printf("[btcdisp] 量表行写败（下拍重试）: %v", err)
	}
}
