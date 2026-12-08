// dcdforensic —— O-70570 取证探针：tier2 DCD 51736 Insufficient balance
// 根因四面实拍——
// ① funding(/asset/balances)+trading(/account/balance acctType=18) USDT 双户余；
// ② transfer-state 定 clTId=phT283dd3980a4c0（exec#1736 摆渡）真态；
// ③ /asset/bills + /account/bills USDT 近 100 行（划转落账面对拍）；
// ④ DCD order-history 全谱（51736 拒后有无幽灵单落地）。
// 用法：DB_DSN=<pg> O_MASTER_KEY_FILE=<key> dcdforensic
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
	"o/internal/trading/okxexec"
)

func main() {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DB_DSN"))
	if err != nil {
		panic(err)
	}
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
	cli := okxexec.NewClientReadOnly(cred, false)

	// ① 双户余
	fmt.Println("=== ① balances ===")
	if ab, err := cli.AssetBalances(ctx); err != nil {
		fmt.Println("asset/balances ERR:", err)
	} else {
		for _, r := range ab {
			if r.Ccy == "USDT" || r.Ccy == "USDC" || r.Ccy == "BTC" || r.Ccy == "ETH" {
				fmt.Printf("FUNDING %s bal=%s avail=%s frozen=%s\n", r.Ccy, r.Bal, r.AvailBal, r.FrozenBal)
			}
		}
	}
	if fav, err := cli.FundingAvail(ctx, "USDT"); err != nil {
		fmt.Println("FundingAvail ERR:", err)
	} else {
		fmt.Printf("FundingAvail USDT=%.10f\n", fav)
	}
	if raw, err := cli.Get(ctx, "/api/v5/account/balance?acctType=18"); err != nil {
		fmt.Println("account/balance acctType=18 ERR:", err)
	} else {
		var rows []struct {
			Details []struct {
				Ccy      string `json:"ccy"`
				Bal      string `json:"bal"`
				AvailBal string `json:"availBal"`
				EqUsd    string `json:"eqUsd"`
			} `json:"details"`
		}
		if json.Unmarshal(raw, &rows) == nil && len(rows) > 0 {
			for _, d := range rows[0].Details {
				if d.Ccy == "USDT" || d.Ccy == "BTC" || d.Ccy == "ETH" {
					fmt.Printf("TRADING18 %s bal=%s avail=%s eqUsd=%s\n", d.Ccy, d.Bal, d.AvailBal, d.EqUsd)
				}
			}
		}
	}
	if raw, err := cli.Get(ctx, "/api/v5/account/balance"); err == nil {
		var rows []struct {
			AcctType string `json:"acctType"`
			Details  []struct {
				Ccy      string `json:"ccy"`
				AvailBal string `json:"availBal"`
			} `json:"details"`
		}
		if json.Unmarshal(raw, &rows) == nil {
			for _, r := range rows {
				for _, d := range r.Details {
					if d.Ccy == "USDT" {
						fmt.Printf("ACCTTYPE=%s USDT avail=%s\n", r.AcctType, d.AvailBal)
					}
				}
			}
		}
	}

	// ② 划转真态
	fmt.Println("=== ② transfer-state ===")
	for _, clTID := range []string{"phT283dd3980a4c0"} {
		st, err := cli.AssetTransferState(ctx, "USDT", clTID)
		fmt.Printf("clTId=%s state=%s err=%v\n", clTID, st, err)
	}

	// ③ 双面账单近 100 行
	fmt.Println("=== ③ asset/bills USDT ===")
	pullBills(ctx, cli, "/api/v5/asset/bills?ccy=USDT&limit=100", "ASSET")
	fmt.Println("=== ③ account/bills USDT ===")
	pullBills(ctx, cli, "/api/v5/account/bills?ccy=USDT&limit=100", "ACCT")

	// ⑤ USDT minInternal 最小划转面额
	fmt.Println("=== ⑤ currencies minInternal ===")
	if raw, err := cli.Get(ctx, "/api/v5/asset/currencies?ccy=USDT"); err != nil {
		fmt.Println("currencies ERR:", err)
	} else {
		var rows []map[string]any
		if json.Unmarshal(raw, &rows) == nil {
			for _, r := range rows {
				b, _ := json.Marshal(r)
				fmt.Printf("CCY %s\n", b)
			}
		}
	}

	// ④ DCD order-history 全谱
	fmt.Println("=== ④ dcd order-history ===")
	raw, err := cli.Get(ctx, "/api/v5/finance/sfp/dcd/order-history?limit=100")
	if err != nil {
		fmt.Println("order-history ERR:", err)
		return
	}
	var ords []map[string]any
	if err := json.Unmarshal(raw, &ords); err != nil {
		fmt.Println("order-history parse ERR:", err)
		return
	}
	for _, r := range ords {
		b, _ := json.Marshal(r)
		fmt.Printf("DCD %s\n", b)
	}
}

func pullBills(ctx context.Context, cli *okxexec.Client, base, tag string) {
	raw, err := cli.Get(ctx, base)
	if err != nil {
		fmt.Printf("%s ERR: %v\n", tag, err)
		return
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		fmt.Printf("%s parse ERR: %v\n", tag, err)
		return
	}
	fmt.Printf("%s rows=%d\n", tag, len(rows))
	for _, r := range rows {
		b, _ := json.Marshal(r)
		fmt.Printf("%s %s\n", tag, b)
	}
}
