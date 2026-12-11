// dustop —— O-100010③尘埃核销驱动件（会话工具）：easy-convert/asset-transfer/
// savings-redeem/余额复读 一把抓。凭据零落盘零回显。
// 用法：DB_DSN=… O_MASTER_KEY_FILE=… dustop <cmd> [args]
//
//	list [src]            easy-convert 可兑清单 src=1 trading|2 funding
//	econvert <src> <to> <ccy,ccy...>   闪兑小额→主流币（≤5币/单）
//	xfer <ccy> <amt> <from> <to>       asset/transfer from/to=6 funding|18 trading
//	xferstate <ccy> <clientId>
//	sredeem <ccy> <amt>                savings 赎回→funding
//	econhist                  easy-convert 近7日历史
//	tbal|fbal|sbal            trading/funding/savings 余额快照
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger/disposal"
	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
	"o/internal/trading/okxexec"
)

// O-100015 阈值闸接线：-ruling=<ops_event裁决id> -usd=<每币USD估>
// （easy-convert 币额<$10 venue硬顶→缺省10=保守上界；asset/convert
// 无顶——convtrade 按 szCcy 推估或必须显式 -usd，fail-closed）。
var rulingRef, usdEst string

func init() {
	// 手工参解析——抽出闸旗再走原位置参
	var rest []string
	for _, a := range os.Args[1:] {
		switch {
		case strings.HasPrefix(a, "-ruling="):
			rulingRef = strings.TrimPrefix(a, "-ruling=")
		case strings.HasPrefix(a, "-usd="):
			usdEst = strings.TrimPrefix(a, "-usd=")
		default:
			rest = append(rest, a)
		}
	}
	os.Args = append([]string{os.Args[0]}, rest...)
}

// gateEach 逐币过处置闸——任一拒=die（fail-closed，章法第一/二条）。
func gateEach(ctx context.Context, pool *pgxpool.Pool, ccys []string, usd float64) {
	g := disposal.New(pool)
	for _, c := range ccys {
		if _, err := g.Authorize(ctx, disposal.Req{
			Venue: "okx", Asset: c, USDEst: usd, RulingRef: rulingRef,
		}); err != nil {
			die(err)
		}
	}
}

func die(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: dustop <cmd>")
		os.Exit(2)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DB_DSN"))
	die(err)
	defer pool.Close()
	mk, err := config.ReadMasterKey()
	die(err)
	var cred okxexec.Credentials
	for k, dst := range map[string]*string{"okx.api_key": &cred.Key, "okx.api_secret": &cred.Secret, "okx.passphrase": &cred.Passphrase} {
		var ct []byte
		die(pool.QueryRow(ctx, "SELECT ciphertext FROM app_secrets WHERE key=$1", k).Scan(&ct))
		p, err := cryptoutil.Open(mk, ct)
		die(err)
		*dst = p
	}
	cli := okxexec.NewClient(cred, false)
	if cli == nil {
		fmt.Fprintln(os.Stderr, "okx 凭据缺席")
		os.Exit(1)
	}
	args := os.Args[2:]
	switch os.Args[1] {
	case "list":
		src := "1"
		if len(args) > 0 {
			src = args[0]
		}
		raw, err := cli.Get(ctx, "/api/v5/trade/easy-convert-currency-list?source="+src)
		die(err)
		fmt.Println(string(raw))
	case "econvert":
		// econvert <src> <toCcy> <ccy,...>
		if len(args) < 3 {
			die(fmt.Errorf("econvert src to ccy,..."))
		}
		ccys := strings.Split(args[2], ",")
		if len(ccys) > 5 {
			die(fmt.Errorf("easy-convert 单限5币"))
		}
		// O-100015 闸：币额<$10 venue硬顶→缺省每币估$10（保守上界，
		// 恒落 brief 档内）；-usd= 覆写每币估（须数值）。
		usdEach := 10.0
		if usdEst != "" {
			v, err := strconv.ParseFloat(usdEst, 64)
			die(err)
			usdEach = v
		}
		gateEach(ctx, pool, ccys, usdEach)
		body, _ := json.Marshal(map[string]any{"fromCcy": ccys, "toCcy": args[1], "source": args[0]})
		raw, err := cli.Post(ctx, "/api/v5/trade/easy-convert", body)
		die(err)
		fmt.Println(string(raw))
	case "econhist":
		raw, err := cli.Get(ctx, "/api/v5/trade/easy-convert-history")
		die(err)
		fmt.Println(string(raw))
	case "xfer":
		if len(args) < 4 {
			die(fmt.Errorf("xfer ccy amt from to"))
		}
		amt, err := strconv.ParseFloat(args[1], 64)
		die(err)
		clTID, transID, err := cli.AssetTransfer(ctx, args[0], amt, args[2], args[3])
		if err != nil {
			fmt.Fprintln(os.Stderr, "transfer 败:", err)
			os.Exit(1)
		}
		fmt.Printf("clTID=%s transID=%s\n", clTID, transID)
	case "xferstate":
		if len(args) < 2 {
			die(fmt.Errorf("xferstate ccy clientId"))
		}
		st, err := cli.AssetTransferState(ctx, args[0], args[1])
		die(err)
		fmt.Println("state:", st)
	case "sredeem":
		if len(args) < 2 {
			die(fmt.Errorf("sredeem ccy amt"))
		}
		amt, err := strconv.ParseFloat(args[1], 64)
		die(err)
		die(cli.SavingsRedeem(ctx, args[0], amt))
		fmt.Println("redeem ok", args[0], amt)
	case "tbal":
		raw, err := cli.Get(ctx, "/api/v5/account/balance")
		die(err)
		fmt.Println(string(raw))
	case "fbal":
		raw, err := cli.Get(ctx, "/api/v5/asset/balances")
		die(err)
		fmt.Println(string(raw))
	case "sbal":
		raw, err := cli.SavingsBalance(ctx)
		die(err)
		fmt.Println(string(raw))
	case "convquote":
		// convquote <baseCcy> <quoteCcy> <side> <sz> <szCcy>
		if len(args) < 5 {
			die(fmt.Errorf("convquote base quote side sz szCcy"))
		}
		body, _ := json.Marshal(map[string]any{
			"baseCcy": args[0], "quoteCcy": args[1], "side": args[2],
			"rfqSz": args[3], "rfqSzCcy": args[4]})
		raw, err := cli.Post(ctx, "/api/v5/asset/convert/estimate-quote", body)
		die(err)
		fmt.Println(string(raw))
	case "convtrade":
		// convtrade <quoteId> <baseCcy> <quoteCcy> <side> <sz> <szCcy>
		if len(args) < 6 {
			die(fmt.Errorf("convtrade quoteId base quote side sz szCcy"))
		}
		// O-100015 闸：asset/convert 无 venue 顶——szCcy=quoteCcy 时
		// sz 即 USD 估；szCcy=baseCcy 或他币须 -usd=<USD估> 显式给，
		// 缺省 fail-closed（闸不替调用侧发明价格）。
		var usd float64
		szF, _ := strconv.ParseFloat(args[4], 64)
		if args[5] == args[2] {
			usd = szF
		} else if usdEst != "" {
			v, err := strconv.ParseFloat(usdEst, 64)
			die(err)
			usd = v
		} else {
			die(fmt.Errorf("convtrade szCcy=%s 非 quote 币——须 -usd=<USD估> 显式给（fail-closed）", args[5]))
		}
		body, _ := json.Marshal(map[string]any{
			"quoteId": args[0], "baseCcy": args[1], "quoteCcy": args[2],
			"side": args[3], "sz": args[4], "szCcy": args[5]})
		g := disposal.New(pool)
		raw, err := g.ExecuteConvert(ctx, cli, "asset-convert", disposal.Req{
			Venue: "okx", Asset: args[1], USDEst: usd, RulingRef: rulingRef,
		}, body)
		if err != nil {
			die(err)
		}
		fmt.Println(string(raw))
	default:
		fmt.Fprintln(os.Stderr, "unknown cmd", os.Args[1])
		os.Exit(2)
	}
}
