package main

// restlive.go —— REST 保留面活性戳+funding/savings 现读聚（自 venue_readers.go
// 拆出——棘轮 300 行顶线）。

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/trading/okxexec"
)

// restOKAt REST 保留面末次成功读戳（T-0088 真源钉：earn_parking 帧稀疏
// 3min~5h 一跳当活性=假红灯——对拍环每拍实调 funding/savings，成功戳才真）。
var restOKAt atomic.Int64

// tradingFundMap 交易户逐币原生现金（O-34287 验收②+工单#58664 现金基
// 对拍根修+工单#59431 stgyEq 漏读根修：details[].cashBal+stgyEq 逐 ccy
// 求和——upl 浮盈两侧同不入对账，trading bot 权益是 venue 可见钱须入。
// OKX 当前账户形（无逐仓/期权/计息/负债分量）与官例、产线帧闭合
// eq=cashBal+upl+stgyEq，故此形下 cashBal+stgyEq=eq-upl：原取 eq 含
// upl=venue 帧时刻浮盈 vs 台账 mtm 重算时刻错位，volatile 小币仓
// ±2~4 振荡假差实证（#58544/#58645 反向振荡而现金侧残差 +0.31 两拍一字不差）；#54944 cfd 现基化同哲学
// 延伸——cross 保证金制下 cashBal 开仓不动/平仓 realized+fee+funding
// 才动=簿记同基不变量，upl 浮盈面归权益闸/NAV 径非对账径。
// eqUsd=USD 估值字段禁入簿记径；全币种收——对账白名单/基线凭据层
// 裁域，venue 真值不藏）。帧 details 逐 ccy 聚，帧缺/零和→REST
// /account/balance 兜底同口径（fail-closed 上抛禁静默跳腿）。
// okxBalDetail 帧 details/REST balance 行公共形（cashBal+stgyEq 口径——
// O-97743 后对账缺席币种 REST 兜底取证与帧缺兜底同源单产）。
type okxBalDetail struct {
	Ccy     string `json:"ccy"`
	CashBal string `json:"cashBal"`
	StgyEq  string `json:"stgyEq"`
}

// sumBalDetails 逐 ccy cashBal+stgyEq 求和（v!=0 才入图——零行不入键，
// 「缺席」与「真零」同果下游口径不变）。
func sumBalDetails(rows []okxBalDetail) map[string]float64 {
	out := map[string]float64{}
	for _, d := range rows {
		if v := parseNum(d.CashBal) + parseNum(d.StgyEq); v != 0 {
			out[d.Ccy] += v
		}
	}
	return out
}

// okxBalanceREST REST /account/balance 现读（tradingFundMap 帧缺/零和
// 兜底与 O-97743 对账缺席币种取证同口径单源——fail-closed 上抛）。
func okxBalanceREST(ctx context.Context, okcli *okxexec.Client) (map[string]float64, error) {
	if okcli == nil {
		return nil, fmt.Errorf("REST 兜底件缺席")
	}
	raw, err := okcli.Get(ctx, "/api/v5/account/balance")
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Details []okxBalDetail `json:"details"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("balance parse: %v", err)
	}
	return sumBalDetails(rows[0].Details), nil
}

func tradingFundMap(ctx context.Context, pool *pgxpool.Pool, okcli *okxexec.Client) (map[string]float64, error) {
	var data json.RawMessage
	if err := pool.QueryRow(ctx, `SELECT data FROM md_account_events
		WHERE channel IN ('account','balance_and_position') ORDER BY ts DESC LIMIT 1`).Scan(&data); err == nil {
		var top struct {
			Details []okxBalDetail `json:"details"`
		}
		if json.Unmarshal(data, &top) == nil && len(top.Details) > 0 {
			if m := sumBalDetails(top.Details); len(m) > 0 {
				return m, nil
			}
		}
	}
	return okxBalanceREST(ctx, okcli)
}

// okxCoinsFor 交易户逐币可动余量现读件（T-0095 v3 残币归口判据源——帧先 REST
// 兜底，availBal>0 逐币；读败=err 上抛 fail-closed 归口让位）。
func okxCoinsFor(pool *pgxpool.Pool, okcli *okxexec.Client) func(context.Context) (map[string]float64, error) {
	return func(ctx context.Context) (map[string]float64, error) {
		out := map[string]float64{}
		var data json.RawMessage
		if err := pool.QueryRow(ctx, `SELECT data FROM md_account_events
			WHERE channel IN ('account','balance_and_position') ORDER BY ts DESC LIMIT 1`).Scan(&data); err == nil {
			var top struct {
				Details []struct {
					Ccy      string `json:"ccy"`
					AvailBal string `json:"availBal"`
				} `json:"details"`
			}
			if json.Unmarshal(data, &top) == nil {
				for _, d := range top.Details {
					if v := okxexec.ParseF(d.AvailBal); v > 0 {
						out[d.Ccy] = v
					}
				}
			}
		}
		if len(out) > 0 {
			addSavingsUSDT(ctx, okcli, out)
			return out, nil
		}
		if okcli == nil {
			return nil, fmt.Errorf("coins 判据源缺席（凭据缺）")
		}
		raw, err := okcli.Get(ctx, "/api/v5/account/balance")
		if err != nil {
			return nil, err
		}
		var rows []struct {
			Details []struct {
				Ccy      string `json:"ccy"`
				AvailBal string `json:"availBal"`
			} `json:"details"`
		}
		if json.Unmarshal(raw, &rows) != nil || len(rows) == 0 {
			return nil, fmt.Errorf("balance parse")
		}
		for _, d := range rows[0].Details {
			if v := okxexec.ParseF(d.AvailBal); v > 0 {
				out[d.Ccy] = v
			}
		}
		addSavingsUSDT(ctx, okcli, out)
		return out, nil
	}
}

// addSavingsUSDT USDT 可赎储蓄并入可动余量（工单#20484①：T+0 赎回原语
// earn.RedeemToTrading 在案、dcdexec.Open preRedeem 前置缝已接——余量面
// 不并储蓄=eval 拒 insufficient_balance 而 savings USDT 躺资金户实证
// trading avail=$232/savings=$1014）。读败=fail-open 不并入（保守低估
// 不误放大——eval 面宁缺不混；开仓径 preRedeem 真赎时 venue 二次实判）。
func addSavingsUSDT(ctx context.Context, okcli *okxexec.Client, out map[string]float64) {
	if okcli == nil {
		return
	}
	sav, err := okcli.SavingsBalance(ctx)
	if err != nil {
		return
	}
	var rows []struct {
		Ccy string `json:"ccy"`
		Amt string `json:"amt"`
	}
	if json.Unmarshal(sav, &rows) != nil {
		return
	}
	for _, r := range rows {
		if r.Ccy == "USDT" {
			if v := okxexec.ParseF(r.Amt); v > 0 {
				out["USDT"] += v
			}
		}
	}
}
