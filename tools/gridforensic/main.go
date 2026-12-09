// gridforensic —— OKX grid bot 仓位真相包取证件（O-99660 产出，
// 只读零写）：
// DB_DSN+masterkey 读 OKX 凭据→okxgrid Details/Pending/History +
// account balance/positions 直读。运行位=docker cp 进 o-core 容器
// exec（凭据 env 已在册）。不提交——取证一次性件。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
	"o/internal/trading/okxexec"
	"o/internal/trading/okxgrid"
)

var algoID = flag.String("algo", "", "目标 algoId（必填）")

func die(err error) { fmt.Fprintln(os.Stderr, "FAIL:", err); os.Exit(1) }

func main() {
	flag.Parse()
	if *algoID == "" {
		fmt.Fprintln(os.Stderr, "usage: gridforensic -algo <algoId>")
		os.Exit(2)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DB_DSN"))
	if err != nil {
		die(err)
	}
	defer pool.Close()
	mk, err := config.ReadMasterKey()
	if err != nil {
		die(err)
	}
	var cred okxexec.Credentials
	for k, dst := range map[string]*string{
		"okx.api_key": &cred.Key, "okx.api_secret": &cred.Secret, "okx.passphrase": &cred.Passphrase,
	} {
		var ct []byte
		if err := pool.QueryRow(ctx, "SELECT ciphertext FROM app_secrets WHERE key=$1", k).Scan(&ct); err != nil {
			die(fmt.Errorf("%s 读败: %w", k, err))
		}
		p, err := cryptoutil.Open(mk, ct)
		if err != nil {
			die(fmt.Errorf("%s 解密: %w", k, err))
		}
		*dst = p
	}
	cli := okxexec.NewClientReadOnly(cred, false)
	ad := okxgrid.NewAdapter(cli)

	fmt.Println("=== orders-algo-details algoId=" + *algoID + " ===")
	d, err := ad.Details(ctx, *algoID)
	if err != nil {
		fmt.Println("details err:", err)
	} else {
		j, _ := json.MarshalIndent(d, "", "  ")
		fmt.Println(string(j))
	}

	fmt.Println("=== orders-algo-pending（在飞 bot 全列）===")
	pend, err := ad.Pending(ctx)
	if err != nil {
		fmt.Println("pending err:", err)
	} else {
		for _, p := range pend {
			fmt.Printf("PEND algo=%s inst=%s state=%s invest=%s curBase=%s curQuote=%s pnl=%s\n",
				p.AlgoID, p.InstID, p.State, p.Investment, p.CurBaseSz, p.CurQuoteSz, p.TotalPnl)
		}
		if len(pend) == 0 {
			fmt.Println("（空——无在飞 grid bot）")
		}
	}

	fmt.Println("=== orders-algo-history（完结史——bot#1 应在列）===")
	hist, err := ad.History(ctx)
	if err != nil {
		fmt.Println("history err:", err)
	} else {
		for _, h := range hist {
			mark := ""
			if h.AlgoID == *algoID {
				mark = "  <<< bot#1"
			}
			fmt.Printf("HIST algo=%s inst=%s state=%s stopResult=%s invest=%s pnl=%s uTime=%s%s\n",
				h.AlgoID, h.InstID, h.State, h.StopResult, h.Investment, h.TotalPnl, h.UTime, mark)
		}
		if len(hist) == 0 {
			fmt.Println("（空）")
		}
	}

	fmt.Println("=== account balance（全币种非零行）===")
	bal, err := cli.Get(ctx, "/api/v5/account/balance")
	if err != nil {
		fmt.Println("balance err:", err)
	} else {
		var rows []struct {
			Details []struct {
				Ccy      string `json:"ccy"`
				CashBal  string `json:"cashBal"`
				Eq       string `json:"eq"`
				AvailBal string `json:"availBal"`
			} `json:"details"`
		}
		if err := json.Unmarshal(bal, &rows); err == nil && len(rows) > 0 {
			for _, dt := range rows[0].Details {
				f, _ := strconv.ParseFloat(dt.CashBal, 64)
				if f != 0 {
					fmt.Printf("ccy=%s cashBal=%s availBal=%s eq=%s\n", dt.Ccy, dt.CashBal, dt.AvailBal, dt.Eq)
				}
			}
		} else {
			fmt.Println(string(bal)[:min(2000, len(bal))])
		}
	}

	fmt.Println("=== BTC-USDT SPOT position ===")
	pos, err := cli.Get(ctx, "/api/v5/account/positions?instType=SPOT&instId=BTC-USDT")
	if err != nil {
		fmt.Println("positions err:", err)
	} else {
		fmt.Println(string(pos))
	}

	fmt.Println("=== BTC-USDT ticker（标记价对拍）===")
	tk, err := cli.Get(ctx, "/api/v5/market/ticker?instId=BTC-USDT")
	if err != nil {
		fmt.Println("ticker err:", err)
	} else {
		fmt.Println(string(tk))
	}

	billsFee(ctx, cli, d)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// billsFee BTC-USDT 现货 trade 类账单费合计——窗=目标 bot cTime→uTime
// （details 拉取败=nil 不跑；account 级账单 per-bot 不可分，输出注记在案）。
func billsFee(ctx context.Context, cli *okxexec.Client, d *okxgrid.Details) {
	if d == nil {
		return
	}
	cT, _ := strconv.ParseInt(d.CTime, 10, 64)
	uT, _ := strconv.ParseInt(d.UTime, 10, 64)
	// bills API limit=100/页，after 翻页；本函数单次调用上限 20 页防失控。
	type bill struct {
		BillID string `json:"billId"`
		Type   string `json:"type"`
		Fee    string `json:"fee"`
		Ts     string `json:"ts"`
	}
	var rows []bill
	after := ""
	for pg := 0; pg < 20; pg++ {
		q := fmt.Sprintf("/api/v5/account/bills?instType=SPOT&instId=%s&type=2&limit=100&begin=%d&end=%d", d.InstID, cT, uT)
		if after != "" {
			q += "&after=" + after
		}
		raw, err := cli.Get(ctx, q)
		if err != nil {
			fmt.Println("bills err:", err)
			return
		}
		var env []bill // okxexec.Get 已剥信封——data 数组直出
		if err := json.Unmarshal(raw, &env); err != nil {
			fmt.Println("bills unmarshal err:", err)
			return
		}
		if len(env) == 0 {
			break
		}
		rows = append(rows, env...)
		after = env[len(env)-1].BillID
		if len(env) < 100 {
			break
		}
	}
	feeSum := 0.0
	inWin := 0
	for _, b := range rows {
		f, _ := strconv.ParseFloat(b.Fee, 64)
		feeSum += f
		ts, _ := strconv.ParseInt(b.Ts, 10, 64)
		if ts >= cT && ts <= uT {
			inWin++
		}
	}
	fmt.Printf("=== bills %s trade 抓取 %d 行 fee合计=%.4f 窗内行=%d（account级含同期他bot不可分）===\n", d.InstID, len(rows), feeSum, inWin)
}
