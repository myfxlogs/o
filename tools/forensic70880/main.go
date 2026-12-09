// forensic70880 —— O-70880 账实差疤取证探针（只读）：
// OKX venue 侧 SATS/OKB 全谱流水+现存对拍素材——bills(全type)/asset bills/
// balance 现读。凭据=app_secrets 密文轨（hex 行文件+master key 本地解）。
// 用法：O_MASTER_KEY_FILE=<key> go run ./tools/forensic70880 <secrets_hex_file>
package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
	"o/internal/trading/okxexec"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: forensic70880 <secrets_hex_file>")
		os.Exit(2)
	}
	mk, err := config.ReadMasterKey()
	if err != nil {
		panic(err)
	}
	ct := map[string][]byte{}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	for _, ln := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		kv := strings.SplitN(ln, "|", 2)
		if len(kv) != 2 {
			continue
		}
		b, err := hex.DecodeString(strings.TrimSpace(kv[1]))
		if err != nil {
			panic(err)
		}
		ct[kv[0]] = b
	}
	cred := okxexec.Credentials{}
	for k, dst := range map[string]*string{
		"okx_read.api_key":    &cred.Key,
		"okx_read.api_secret": &cred.Secret,
		"okx_read.passphrase": &cred.Passphrase,
	} {
		p, err := cryptoutil.Open(mk, ct[k])
		if err != nil {
			panic(fmt.Sprintf("decrypt %s: %v", k, err))
		}
		*dst = p
	}
	cli := okxexec.NewClientReadOnly(cred, false)

	// ①现存 balance（cli.Get 已解 data 包——裸数组；ccy 过滤打印侧）
	if raw, err := cli.Get(ctx, "/api/v5/account/balance"); err == nil {
		var accts []struct {
			Details []map[string]any `json:"details"`
		}
		if json.Unmarshal(raw, &accts) == nil {
			for _, a := range accts {
				for _, d := range a.Details {
					if c, _ := d["ccy"].(string); c == "SATS" || c == "OKB" {
						b, _ := json.Marshal(d)
						fmt.Printf("BALDETAIL %s\n", b)
					}
				}
			}
			fmt.Printf("BAL accts=%d\n", len(accts))
		} else {
			fmt.Println("BAL-PARSE-ERR", string(raw)[:300])
		}
	} else {
		fmt.Println("BAL-ERR", err)
	}

	// ②/asset/bills（funding 户账单——转移/出入金面）ccy 过滤
	for _, ccy := range []string{"SATS", "OKB"} {
		pullAssetBills(ctx, cli, ccy)
	}

	// ②b/asset/balances（funding 户现存——SATS 若泊资应见此）
	for _, ccy := range []string{"SATS", "OKB"} {
		raw, err := cli.Get(ctx, fmt.Sprintf("/api/v5/asset/balances?ccy=%s", ccy))
		if err != nil {
			fmt.Printf("ASSETBAL %s ERR %v\n", ccy, err)
			continue
		}
		fmt.Printf("ASSETBAL %s %s\n", ccy, string(raw))
	}

	// ③/account/bills 全 type（type 不过滤=全谱）ccy 过滤翻页
	for _, ccy := range []string{"SATS", "OKB"} {
		pullBills(ctx, cli, ccy, "/api/v5/account/bills")
	}

	// ④/account/bills-archive（老窗补盲——化石疤可能老于 bills 窗）
	for _, ccy := range []string{"SATS", "OKB"} {
		pullBills(ctx, cli, ccy, "/api/v5/account/bills-archive")
	}
}

func pullAssetBills(ctx context.Context, cli *okxexec.Client, ccy string) {
	after := ""
	for page := 0; page < 20; page++ {
		q := fmt.Sprintf("/api/v5/asset/bills?ccy=%s&limit=100", ccy)
		if after != "" {
			q += "&after=" + after
		}
		raw, err := cli.Get(ctx, q)
		if err != nil {
			fmt.Printf("ASSETBILL %s ERR %v\n", ccy, err)
			return
		}
		var rows []map[string]any
		if err := json.Unmarshal(raw, &rows); err != nil {
			fmt.Printf("ASSETBILL %s PARSE %v\n", ccy, err)
			return
		}
		if len(rows) == 0 {
			return
		}
		for _, r := range rows {
			b, _ := json.Marshal(r)
			fmt.Printf("ASSETBILL %s %s\n", ccy, b)
		}
		last, _ := rows[len(rows)-1]["billId"].(string)
		if len(rows) < 100 || last == "" || last == after {
			return
		}
		after = last
	}
}

func pullBills(ctx context.Context, cli *okxexec.Client, ccy, base string) {
	after := ""
	type agg struct {
		n      int
		balSum float64
	}
	tot := map[string]*agg{}
	var rowsOut []map[string]any
	for page := 0; page < 50; page++ {
		q := fmt.Sprintf("%s?ccy=%s&limit=100", base, ccy)
		if after != "" {
			q += "&after=" + after
		}
		raw, err := cli.Get(ctx, q)
		if err != nil {
			fmt.Printf("BILL %s %s ERR %v\n", base, ccy, err)
			return
		}
		var rows []map[string]any
		if err := json.Unmarshal(raw, &rows); err != nil {
			fmt.Printf("BILL %s %s PARSE %v\n", base, ccy, err)
			return
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			rowsOut = append(rowsOut, r)
			t := fmt.Sprint(r["type"])
			st := fmt.Sprint(r["subType"])
			key := t + "/" + st
			if tot[key] == nil {
				tot[key] = &agg{}
			}
			tot[key].n++
			var bc float64
			fmt.Sscanf(fmt.Sprint(r["balChg"]), "%g", &bc)
			tot[key].balSum += bc
		}
		last, _ := rows[len(rows)-1]["billId"].(string)
		if len(rows) < 100 || last == "" || last == after {
			break
		}
		after = last
	}
	keys := make([]string, 0, len(tot))
	for k := range tot {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("BILLAGG %s %s type/sub=%s n=%d balChgSum=%g\n", base, ccy, k, tot[k].n, tot[k].balSum)
	}
	for _, r := range rowsOut {
		b, _ := json.Marshal(r)
		fmt.Printf("BILLROW %s %s %s\n", base, ccy, b)
	}
}
