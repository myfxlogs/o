// binance_dci.go —— O-49818 binance DCI 面装配件：凭据解算（roster
// cred_ns→finCfg.Secret 两键——cmd/core binanceCreds 同径窄面复用，
// research 域零 trading 依赖红线不破：binanceexec=trading 域读面件，
// cmd 装配层闭包落地同 okxcli 先例）+产品目录 feed 投影+dcd Coins
// venue 分派（binance=venue 现货+活期earn 全额−fin_partner_payable
// 应付合计 =业主 1/3 可动份额——O-47514 合伙分账口径钉死；O-50409
// 活期并入——资金默认躺活期只读现货=可动虚低）。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger/funding"
	"o/internal/platform/config"
	"o/internal/research/dcd"
	"o/internal/trading/binanceexec"
)

// binanceClientFor roster cred_ns→app_secrets 两键解封（api_key/api_secret
// ——binance 无 passphrase；finCfg.Secret 按次直读+master key 同九处惯例；
// 行缺/解败=err 显形调用方让位非猜键）。boot 一次性取——key 轮换=重启生效
// （与 okx readcred boot 取同生命周期口径）。
// binance.ro 优先（业主令 2026-11-30：OCI 研究臂走专用只读 key——交易 key
// ipRestrict 锁 SG，OCI 出口 -2015 实勘；binance.ro 两键在 app_secrets=启用，
// 缺=回退 roster cred_ns 守恒）。
func binanceClientFor(ctx context.Context, finPool *pgxpool.Pool, finCfg *config.Client) (*binanceexec.Client, error) {
	var ns string
	if _, err := finCfg.Secret(ctx, "binance.ro.api_key"); err == nil {
		ns = "binance.ro"
	} else if err := finPool.QueryRow(ctx, `SELECT cred_ns FROM fin_venue_roster
		WHERE venue='binance' AND proto='cex' AND state NOT IN ('disabled','removed')`).Scan(&ns); err != nil {
		return nil, fmt.Errorf("binance roster cred_ns: %w", err)
	}
	k, err := finCfg.Secret(ctx, ns+".api_key")
	if err != nil {
		return nil, err
	}
	s, err := finCfg.Secret(ctx, ns+".api_secret")
	if err != nil {
		return nil, err
	}
	return binanceexec.NewClient(binanceexec.Credentials{Key: string(k), Secret: string(s)}), nil
}

// binanceDCIPairs 对清单读件（research.dcd.binance_pairs="BTC-USDT,..."——
// 缺省/缺键=BTC-USDT 单对钉死不瘫；每对产 CALL+PUT 两向产品）。
func binanceDCIPairs(cfg *config.Client) []string {
	v, err := cfg.GetString("research.dcd.binance_pairs")
	if err != nil {
		return []string{"BTC-USDT"}
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		p = strings.Trim(strings.TrimSpace(p), `"`)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{"BTC-USDT"}
	}
	return out
}

// dciProductToDCD binance DCI 目录行→dcd.Product 投影（venue 方言归一：
// optionType CALL/PUT→C/P；apr=百分数串→年化小数 ÷100 对齐 OKX
// annualizedYield 口径；inst 命名空间 bnd-dci- 前缀防 fin_opp_eval.
// inst_id 与 OKX productId 撞键；Uly=base-quote 规范对使 spot/方向叠
// 闸复用同径；锁仓币 CALL=investCoin=base、PUT=investCoin=quote——
// QuoteCcy 恒 quote 使 lockedCcyOf 两向归位）。
func dciProductToDCD(p binanceexec.DCIProduct, uly, quoteCcy string) (dcd.Product, bool) {
	if !p.CanPurchase {
		return dcd.Product{}, false // 不可申购=不可执行候选——不入评估宇宙
	}
	dir := ""
	switch p.OptionType {
	case "CALL":
		dir = "C"
	case "PUT":
		dir = "P"
	default:
		return dcd.Product{}, false
	}
	expiry := p.SettleDate.Num() // 结算日=产品寿元终点（期限闸判据）
	if expiry <= 0 {
		expiry = p.PurchaseEndTime.Num()
	}
	raw, _ := json.Marshal(p)
	prod := dcd.Product{
		ProductID:       "bnd-dci-" + string(p.ID),
		Uly:             uly,
		QuoteCcy:        quoteCcy,
		Direction:       dir,
		Strike:          p.StrikePrice.Num(),
		AnnualizedYield: p.APR.Num() / 100, // 百分数→小数（2.8853→0.028853）
		MinSize:         p.MinAmount.Num(),
		MaxSize:         p.MaxAmount.Num(),
		Raw:             raw,
	}
	if expiry > 0 {
		prod.Expiry = time.UnixMilli(int64(expiry)).UTC()
	}
	return prod, true
}

// binanceDCIFeed DCI 产品目录枚举（每对两向：CALL exercised=quote/
// invest=base 高卖锁基币；PUT exercised=base/invest=quote 低买锁计价币
// ——O-52057 OCI 实探钉死：参名 optionType/双向语义/包络{total,list}
// /pageSize 上限 100 全谱实证）。败因携 venue/surface/pair/方向/
// exercised/invest 三段——无面归属的裸错曾误混 okx/dcd 失败日志。
func binanceDCIFeed(bcli *binanceexec.Client, pairs []string) dcd.Feed {
	return func(ctx context.Context, s dcd.Surface) ([]dcd.Product, error) {
		if bcli == nil {
			return nil, fmt.Errorf("dcd binance feed 缺席（凭据缺）")
		}
		var out []dcd.Product
		for _, pair := range pairs {
			seg := strings.SplitN(pair, "-", 2)
			if len(seg) != 2 || seg[0] == "" || seg[1] == "" {
				continue
			}
			base, quote := seg[0], seg[1]
			for _, q := range []struct{ opt, ex, inv string }{
				{"CALL", quote, base}, {"PUT", base, quote},
			} {
				rows, err := bcli.DCIProductList(ctx, q.opt, q.ex, q.inv)
				if err != nil {
					return nil, fmt.Errorf("binance/dci pair=%s %s exercised=%s invest=%s: %w",
						pair, q.opt, q.ex, q.inv, err)
				}
				for _, pr := range rows {
					if dp, ok := dciProductToDCD(pr, pair, quote); ok {
						out = append(out, dp)
					}
				}
			}
		}
		return out, nil
	}
}

// binanceAvail 纯算件（对抗锚验收面：full−payable 钳零——spec 钦定
// 「BTC 可动=venue 全额余额−fin_partner_payable 应付合计」；负应付
// 钳 0 同 cmd/core money_card 先例；余额−应付<0=超额占用按零可动）。
func binanceAvail(bal, payable float64) float64 {
	if payable < 0 {
		payable = 0
	}
	if v := bal - payable; v > 0 {
		return v
	}
	return 0
}

// binanceStreamSpot 用户数据流余额缓存读件（md_account_events
// venue='binance' channel='user_stream' inst_id='balance'——o-core 流宿主
// 落账面；鲜度窗 10min 内信流值，陈旧/缺席回落 REST Account() 兜底——
// 传输纪律 REST 残量面：流断供不饿评估臂）。
func binanceStreamSpot(ctx context.Context, finPool *pgxpool.Pool) (map[string]float64, bool, error) {
	var raw []byte
	err := finPool.QueryRow(ctx, `SELECT data FROM md_account_events
		WHERE venue='binance' AND channel='user_stream' AND inst_id='balance'
		AND ts > now() - interval '10 minutes'
		ORDER BY ts DESC LIMIT 1`).Scan(&raw)
	if err != nil {
		return nil, false, nil // 无鲜行=回落 REST
	}
	var d struct {
		Balances map[string]struct {
			Free   float64 `json:"free"`
			Locked float64 `json:"locked"`
		} `json:"balances"`
	}
	if json.Unmarshal(raw, &d) != nil || len(d.Balances) == 0 {
		return nil, false, nil
	}
	out := make(map[string]float64, len(d.Balances))
	for ccy, b := range d.Balances {
		if v := b.Free + b.Locked; v > 0 {
			out[ccy] = v
		}
	}
	return out, true, nil
}

// binanceEarnHoldings Simple Earn 活期持仓读件（O-50205 avail=spot+earn
// −payable——挖矿进账默认活期，earn 腿与 spot 同权计入可动份额；
// canRedeem 行求和=赎回可用口径）。REST 残量面——earn 持仓拍间静态，
// 30min 级新鲜度足够评估臂判据。败=err 显形（不静默按零——avail 闸
// fail-closed 方向）。
func binanceEarnHoldings(ctx context.Context, bcli *binanceexec.Client) (map[string]float64, error) {
	rows, err := bcli.EarnFlexiblePosition(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("earn position: %w", err)
	}
	out := map[string]float64{}
	for _, r := range rows {
		if r.CanRedeem {
			out[r.Asset] += r.TotalAmount.Num()
		}
	}
	return out, nil
}

// binanceAvailMerge 现货+活期合并可动余量纯算件（O-50409——活期 earn
// 并入合并余额后对一笔应付扣一次：partner_payable venue×ccy 台账不分
// 户，逐桶重复扣=双扣幻影，排雷钉钦定）。
func binanceAvailMerge(spot, earn, pay map[string]float64) map[string]float64 {
	ccys := map[string]bool{}
	for c := range spot {
		ccys[c] = true
	}
	for c := range earn {
		ccys[c] = true
	}
	out := make(map[string]float64, len(ccys))
	for c := range ccys {
		if a := binanceAvail(spot[c]+earn[c], pay[c]); a > 0 {
			out[c] = a
		}
	}
	return out
}

// binanceCoins venue='binance' 可动余量读件（O-50205 avail=spot+earn
// −fin_partner_payable 应付合计=业主 1/3 份额——spot 优先用户数据流
// 缓存鲜值回落 REST Account()；earn=活期持仓 REST 残量；PartnerPayable
// 复用不重算——应付币种集一查 DISTINCT 后逐币 SUM；现货+活期合并扣付
// 单源=binanceAvailMerge）。
func binanceCoins(ctx context.Context, finPool *pgxpool.Pool, bcli *binanceexec.Client) (map[string]float64, error) {
	if bcli == nil {
		return nil, fmt.Errorf("binance coins 判据源缺席（凭据缺）")
	}
	bal, streamOK, err := binanceStreamSpot(ctx, finPool)
	if err != nil {
		return nil, err
	}
	if !streamOK {
		bal, err = bcli.Account(ctx)
		if err != nil {
			return nil, err
		}
	}
	earn, err := binanceEarnHoldings(ctx, bcli)
	if err != nil {
		return nil, err
	}
	rows, err := finPool.Query(ctx, `SELECT DISTINCT ccy FROM fin_partner_payable WHERE venue='binance'`)
	if err != nil {
		return nil, fmt.Errorf("partner_payable 币种集: %w", err)
	}
	var ccys []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			return nil, err
		}
		ccys = append(ccys, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	pay := map[string]float64{}
	for _, c := range ccys {
		v, err := funding.PartnerPayable(ctx, finPool, "binance", c)
		if err != nil {
			return nil, fmt.Errorf("partner_payable %s: %w", c, err)
		}
		pay[c] = v
	}
	return binanceAvailMerge(bal, earn, pay), nil
}

// venueCoinsFor dcd Coins venue 分派（O-49818 臂装配分源——okx=既有
// okxCoinsFor 读件原样；binance=现货+活期−应付；未登记 venue=err
// fail-closed 不臆造判据）。
func venueCoinsFor(pool *pgxpool.Pool, okcli authGetter, finPool *pgxpool.Pool,
	bcli *binanceexec.Client) dcd.Coins {
	okxCoins := okxCoinsFor(pool, okcli)
	return func(ctx context.Context, venue string) (map[string]float64, error) {
		switch venue {
		case "binance":
			return binanceCoins(ctx, finPool, bcli)
		case "okx", "":
			return okxCoins(ctx)
		default:
			return nil, fmt.Errorf("coins venue 未登记: %s", venue)
		}
	}
}
