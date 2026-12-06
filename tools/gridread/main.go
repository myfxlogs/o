// gridread —— O-68900 网格bot直读件（业主/外席径）：DB_DSN+masterkey
// 读凭据→okxexec 签名客户端→okxgrid 读面→在跑 bot 全表打印。
// 列：区间/投资/库存量/库存成本/标记价/浮亏/out_of_range/回本所需涨幅。
// 口径：mark=ticker 活价（O-69210 根修——原 runPx 运行参考价冒充市价假阴实证）；inv_cost=investment−cur_quote_sz（转基币段
// quote 计价成本）；unit_cost=inv_cost/cur_base_sz；回本涨幅=
// (unit_cost/mark−1)×100——仅下破区间（裸多暴露）有意义，上破=全
// quote 无敞口、带内=网格自循环，均显 "—"。
package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
	"o/internal/trading/okxexec"
	"o/internal/trading/okxgrid"
)

func pf(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func main() {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DB_DSN"))
	if err != nil {
		panic(err)
	}
	defer pool.Close()
	mk, err := config.ReadMasterKey()
	if err != nil {
		panic(err)
	}
	var cred okxexec.Credentials
	for k, dst := range map[string]*string{"okx.api_key": &cred.Key, "okx.api_secret": &cred.Secret, "okx.passphrase": &cred.Passphrase} {
		var ct []byte
		if err := pool.QueryRow(ctx, "SELECT ciphertext FROM app_secrets WHERE key=$1", k).Scan(&ct); err != nil {
			panic(err)
		}
		p, err := cryptoutil.Open(mk, ct)
		if err != nil {
			panic(err)
		}
		*dst = p
	}
	ad := okxgrid.NewAdapter(okxexec.NewClient(cred, false))

	pend, err := ad.Pending(ctx)
	if err != nil {
		fmt.Println("pending err:", err)
		os.Exit(1)
	}
	if len(pend) == 0 {
		fmt.Println("在跑网格 bot：0")
		return
	}
	fmt.Printf("%-22s %-14s %-9s %10s %10s %8s %10s %10s %8s %8s %10s %s\n",
		"algoId", "instId", "state", "minPx", "maxPx", "gridNum", "invest", "库存量", "库存成本", "标记价", "浮亏", "out_of_range/回本涨幅")
	for _, d := range pend {
		minPx, maxPx := pf(d.MinPx), pf(d.MaxPx)
		// O-69210 同病面根修：mark=ticker 活价非 runPx（runPx=运行参考价
		// 曾冒充市价——BTC44.6k 破地板时躺 60.5k 报假阴）；读败=不可判显?
		mark, terr := ad.TickerPx(ctx, d.InstID)
		if terr != nil {
			mark = 0
		}
		inv, cb, cq := pf(d.Investment), pf(d.CurBaseSz), pf(d.CurQuoteSz)
		invCost := inv - cq
		unitCost := 0.0
		if cb > 0 {
			unitCost = invCost / cb
		}
		oorKnown := minPx > 0 && maxPx > minPx && mark > 0
		below, above := oorKnown && mark < minPx, oorKnown && mark > maxPx
		floatPnl := pf(d.FloatProfit)
		oor := "in"
		switch {
		case !oorKnown:
			oor = "?"
		case below || above:
			oor = "OUT"
		}
		be := "—"
		if below && unitCost > 0 && mark > 0 {
			be = fmt.Sprintf("%+.2f%%", (unitCost/mark-1)*100)
		}
		fmt.Printf("%-22s %-14s %-9s %10s %10s %8s %10.2f %10.4f %10.2f %10.4f %10.2f %s %s\n",
			d.AlgoID, d.InstID, d.State, d.MinPx, d.MaxPx, d.GridNum,
			inv, cb, invCost, mark, floatPnl, oor, be)
	}
}
