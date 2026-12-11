// dustsweep 粉尘归集件（T-0080：venue 非 USDT 小额余额→USDT——mutating
// 一次性运营动作非周期环；PENGU 业主令豁免不进单）。
// O-100010③根修：convert-dust-assets 2024-10-17 已下线，改走钦定替代
// Easy convert（/trade/easy-convert，单限5币/币额<$10，source=1 trading
// |2 funding——src=2 funding 尘免划转直兑，proceeds 恒落 trading 户）。
// 超额币须先 asset/transfer 摆交易户再走 asset/convert（dustop 件）。
// 账行=venue_bill sync 自动捕 type=27/28 账腿（2026-12-10 实证在跑），
// 本件不再手工落行防双计。
// 用法：DB_DSN=… O_MASTER_KEY_FILE=… dustsweep [-ccy ETC,TRX] [-src 1|2] [-to USDT] [-dry=false]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger/disposal"
	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
	"o/internal/trading/okxexec"
)

func main() {
	ccyList := flag.String("ccy", "ETC,TRX", "粉尘币清单（逗号分——PENGU 豁免不进）")
	src := flag.String("src", "1", "资金源 1=trading 2=funding")
	toCcy := flag.String("to", "USDT", "兑入主流币")
	dry := flag.Bool("dry", true, "默认干跑——-dry=false 真扫（mutating 二次确认）")
	ruling := flag.String("ruling", "", "O-100015 超阈值裁决行=ops_event裁决id（strategic/strategy册永拒不受裁决豁免）")
	usdEach := flag.Float64("usd", 10, "O-100015 每币USD估——easy-convert 币额<$10 venue硬顶，缺省10=保守上界")
	flag.Parse()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DB_DSN"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "db:", err)
		os.Exit(1)
	}
	defer pool.Close()
	mk, _ := config.ReadMasterKey()
	cred := okxCreds(ctx, pool, mk)
	cli := okxexec.NewClient(cred, false)
	if cli == nil {
		fmt.Fprintln(os.Stderr, "okx 凭据缺席——fail-closed 不扫")
		os.Exit(1)
	}
	ccys := strings.Split(*ccyList, ",")
	if *dry {
		fmt.Printf("[dry] easy-convert 干跑——src=%s to=%s ccy=%v（-dry=false 真扫）\n", *src, *toCcy, ccys)
		return
	}
	var total float64
	gate := disposal.New(pool)
	for i := 0; i < len(ccys); i += 5 {
		chunk := ccys[i:min(i+5, len(ccys))]
		// O-100015 闸：逐币过册别+阈值——拒币剔出本批（fail-closed
		// 语义=拒不静默放行；整批全拒则跳批）。strategic/strategy
		// 册永拒，ambiguous>$1 拒，brief 档放行（简报义务=beat 面）。
		var okCcy []string
		for _, c := range chunk {
			if _, err := gate.Authorize(ctx, disposal.Req{
				Venue: "okx", Asset: c, USDEst: *usdEach, RulingRef: *ruling,
			}); err != nil {
				fmt.Fprintf(os.Stderr, "闸拒 %s: %v\n", c, err)
				continue
			}
			okCcy = append(okCcy, c)
		}
		if len(okCcy) == 0 {
			continue
		}
		chunk = okCcy

		body, _ := json.Marshal(map[string]any{"fromCcy": chunk, "toCcy": *toCcy, "source": *src})
		raw, err := cli.Post(ctx, "/api/v5/trade/easy-convert", body)
		if err != nil {
			fmt.Fprintf(os.Stderr, "easy-convert %v 败: %v\n", chunk, err)
			continue
		}
		var resp struct {
			Data []struct {
				FromCcy    string `json:"fromCcy"`
				FillFromSz string `json:"fillFromSz"`
				FillToSz   string `json:"fillToSz"`
				Status     string `json:"status"`
			} `json:"data"`
		}
		if uerr := json.Unmarshal(raw, &resp); uerr != nil {
			fmt.Fprintln(os.Stderr, "回包解败:", uerr, string(raw))
			continue
		}
		for _, d := range resp.Data {
			fmt.Printf("%s %s → %s %s (%s)\n", d.FromCcy, d.FillFromSz, d.FillToSz, *toCcy, d.Status)
			if d.Status == "filled" || d.Status == "running" {
				total += okxexec.ParseF(d.FillToSz)
			}
		}
	}
	fmt.Printf("归集名义 %.4f %s——账行由 venue_bill sync 自动捕（type=28/27）\n", total, *toCcy)
}

func okxCreds(ctx context.Context, pool *pgxpool.Pool, mk []byte) okxexec.Credentials {
	var cred okxexec.Credentials
	for k, dst := range map[string]*string{"okx.api_key": &cred.Key, "okx.api_secret": &cred.Secret, "okx.passphrase": &cred.Passphrase} {
		var ct []byte
		if err := pool.QueryRow(ctx, "SELECT ciphertext FROM app_secrets WHERE key=$1", k).Scan(&ct); err != nil {
			fmt.Fprintln(os.Stderr, k, err)
			os.Exit(1)
		}
		p, _ := cryptoutil.Open(mk, ct)
		*dst = p
	}
	return cred
}
