// bnwdprobe —— O-70630 Binance 提币能力取证探针（只读面）：
// ①apiRestrictions 权限九宫格（enableWithdrawals/enableInternalTransfer/
//
//	enableMargin/permitsUniversalTransfer 逐键实拍）；
//
// ②/sapi/v1/capital/config/getall BTC 行（withdraw 启用/网络表/手续费/
//
//	最小额/精度）；③/sapi/v1/capital/withdraw/address 白名单面（403=
//	权限缺席实证）；④OKX 侧 BTC 充币地址可得性（deposit-address 链）。
//
// 用法：DB_DSN=<pg> O_MASTER_KEY_FILE=<key> bnwdprobe
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
	"o/internal/trading/binanceexec"
	"o/internal/trading/okxexec"
)

func secret(ctx context.Context, pool *pgxpool.Pool, mk []byte, key string) (string, error) {
	var ct []byte
	if err := pool.QueryRow(ctx, "SELECT ciphertext FROM app_secrets WHERE key=$1", key).Scan(&ct); err != nil {
		return "", err
	}
	return cryptoutil.Open(mk, ct)
}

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
	// roster cred_ns→app_secrets（交易 key——IP 白名单锁 SG，本探针须 SG 宿主跑）
	var ns string
	if err := pool.QueryRow(ctx, `SELECT cred_ns FROM fin_venue_roster
		WHERE venue='binance' AND proto='cex' AND state NOT IN ('disabled','removed')`).Scan(&ns); err != nil {
		fmt.Println("roster cred_ns 读败:", err)
		os.Exit(1)
	}
	fmt.Println("cred_ns =", ns)
	key, err := secret(ctx, pool, mk, ns+".api_key")
	if err != nil {
		fmt.Println("api_key 解封败:", err)
		os.Exit(1)
	}
	sec, err := secret(ctx, pool, mk, ns+".api_secret")
	if err != nil {
		fmt.Println("api_secret 解封败:", err)
		os.Exit(1)
	}
	cli := binanceexec.NewClient(binanceexec.Credentials{Key: key, Secret: sec})

	// ① apiRestrictions 权限九宫格
	if m, err := cli.APIPermissions(ctx); err == nil {
		b, _ := json.MarshalIndent(m, "", "  ")
		fmt.Println("=== apiRestrictions ===")
		fmt.Println(string(b))
	} else {
		fmt.Println("apiRestrictions 读败:", err)
	}

	// ② capital config BTC 行
	if raw, err := cli.Get(ctx, "/sapi/v1/capital/config/getall", url.Values{"coin": {"BTC"}}); err == nil {
		var rows []map[string]any
		if json.Unmarshal(raw, &rows) == nil {
			for _, r := range rows {
				if r["coin"] == "BTC" {
					b, _ := json.MarshalIndent(r, "", "  ")
					fmt.Println("=== capital/config BTC ===")
					fmt.Println(string(b))
				}
			}
		}
	} else {
		fmt.Println("capital/config 读败:", err)
	}

	// ③ withdraw address 白名单面（权限缺席=403/业务拒实证）
	if raw, err := cli.Get(ctx, "/sapi/v1/capital/withdraw/address", url.Values{
		"coin": {"BTC"}, "network": {"BTC"}, "status": {"1"}, "limit": {"100"},
	}); err == nil {
		fmt.Println("=== withdraw/address ===")
		fmt.Println(string(raw)[:2000])
	} else {
		fmt.Println("withdraw/address 读败（权限缺席实证向）:", err)
	}

	// ④ OKX BTC 充币地址可得性（read 面——deposit-address 需 coin+chain）
	for _, ck := range []string{"okx.api_key", "okx.api_secret", "okx.passphrase"} {
		v, err := secret(ctx, pool, mk, ck)
		if err != nil {
			fmt.Println("okx secret miss", ck, err)
			os.Exit(1)
		}
		_ = v
	}
	ok, _ := secret(ctx, pool, mk, "okx.api_key")
	os2, _ := secret(ctx, pool, mk, "okx.api_secret")
	op, _ := secret(ctx, pool, mk, "okx.passphrase")
	ocli := okxexec.NewClient(okxexec.Credentials{Key: ok, Secret: os2, Passphrase: op}, false)
	for _, chain := range []string{"BTC-Bitcoin", "BTC"} {
		if raw, err := ocli.Get(ctx, "/api/v5/asset/deposit-address?ccy=BTC&chain="+url.QueryEscape(chain)); err == nil {
			fmt.Println("=== okx deposit-address", chain, "===")
			fmt.Println(string(raw)[:1500])
			break
		} else {
			fmt.Println("okx deposit-address", chain, "读败:", err)
		}
	}
}
