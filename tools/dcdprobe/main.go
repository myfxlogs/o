// dcdprobe —— O-68301 取证探针：DCD 结算回款 venue 侧实拍三件——
// ①/account/bills ccy=BTC 区间全量（type 谱+subType+balChg）；
// ②/asset/bills ccy=BTC 区间全量（funding 户账单面）；
// ③/finance/sfp/dcd/order-history 全谱（ordId 在册态实证）。
// 用法：DB_DSN=<pg> O_MASTER_KEY_FILE=<key> dcdprobe
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/cryptoutil"
	"o/internal/trading/okxexec"
)

// 2026-11-28 .. 2026-12-06 UTC ms 窗（12-04 平仓±3d）。
const (
	winBegin = int64(1795824000000) // 2026-11-28T00:00:00Z
	winEnd   = int64(1796515200000) // 2026-12-06T00:00:00Z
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

	// ③ dcd order-history 全谱——ordId 11448262/11594773 在册态实证
	raw, err := cli.Get(ctx, "/api/v5/finance/sfp/dcd/order-history?limit=100")
	if err != nil {
		panic(err)
	}
	var ords []map[string]any
	if err := json.Unmarshal(raw, &ords); err != nil {
		panic(err)
	}
	fmt.Printf("=== DCD order-history rows=%d ===\n", len(ords))
	for _, r := range ords {
		fmt.Printf("DCD ordId=%v state=%v productId=%v notional=%v %v settleSz=%v settleCcy=%v settleTime=%v settledTime=%v cTime=%v\n",
			r["ordId"], r["state"], r["productId"], r["notionalSz"], r["notionalCcy"],
			r["settleSz"], r["settleCcy"], r["settleTime"], r["settledTime"], r["cTime"])
	}

	// ① /account/bills ccy=BTC —— after 游标新→老翻页至窗下限
	pullBills(ctx, cli, "/api/v5/account/bills?ccy=BTC&limit=100", "ACCT")
	// ② /asset/bills ccy=BTC
	pullBills(ctx, cli, "/api/v5/asset/bills?ccy=BTC&limit=100", "ASSET")
	// ④ bills-archive 双端点 10-21 购仓窗取证（账档缺口窗——fin_venue_bill
	//    采集起点~10-24 之前的 venue 真账在此面仍可考）；/asset/bills
	//    同步全量回拉至 10-20（funding 扣款面——无 archive 端点时的唯一史源）
	archBegin := int64(1791504000000) // 2026-10-09T00:00:00Z
	pullBillsRange(ctx, cli, "/api/v5/account/bills-archive?ccy=BTC&limit=100", "ACCT-ARCH", archBegin)
	pullBillsRange(ctx, cli, "/api/v5/asset/bills?ccy=BTC&limit=100", "ASSET-DEEP", archBegin)
}

// pullBillsRange bills 全量回拉——after 游标新→老翻页至 ts<beginMs 整页
// 越界即停；逐行原样打印（判别素材）。
func pullBillsRange(ctx context.Context, cli *okxexec.Client, base, tag string, beginMs int64) {
	after := ""
	for page := 0; page < 200; page++ {
		q := base
		if after != "" {
			q += "&after=" + after
		}
		raw, err := cli.Get(ctx, q)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s PULL-ERR page=%d: %v\n", tag, page, err)
			break
		}
		var rows []map[string]any
		if err := json.Unmarshal(raw, &rows); err != nil {
			panic(err)
		}
		if len(rows) == 0 {
			break
		}
		pageMin := int64(1 << 62)
		for _, r := range rows {
			b, _ := json.Marshal(r)
			fmt.Printf("%s %s\n", tag, b)
			if ts, ok := r["ts"].(string); ok {
				if ms, err := strconv.ParseInt(ts, 10, 64); err == nil && ms < pageMin {
					pageMin = ms
				}
			}
		}
		if pageMin < beginMs {
			break // 整页已老于取证窗下限
		}
		last, _ := rows[len(rows)-1]["billId"].(string)
		if len(rows) < 100 || last == "" || last == after {
			break
		}
		after = last
	}
}

func pullBills(ctx context.Context, cli *okxexec.Client, base, tag string) {
	type row struct {
		BillID  string `json:"billId"`
		Type    string `json:"type"`
		SubType string `json:"subType"`
		Ccy     string `json:"ccy"`
		BalChg  string `json:"balChg"`
		Ts      string `json:"ts"`
		Extra   string `json:"-"`
	}
	var all []row
	after := ""
	for page := 0; page < 100; page++ {
		q := base
		if after != "" {
			q += "&after=" + after
		}
		raw, err := cli.Get(ctx, q)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s PULL-ERR page=%d: %v\n", tag, page, err)
			break
		}
		var rows []map[string]any
		if err := json.Unmarshal(raw, &rows); err != nil {
			panic(err)
		}
		if len(rows) == 0 {
			break
		}
		pageMin := int64(1 << 62)
		for _, r := range rows {
			var rw row
			b, _ := json.Marshal(r)
			_ = json.Unmarshal(b, &rw)
			all = append(all, rw)
			if ts, ok := r["ts"].(string); ok {
				if ms, err := strconv.ParseInt(ts, 10, 64); err == nil && ms < pageMin {
					pageMin = ms
				}
			}
		}
		if pageMin < winBegin {
			break
		}
		last, _ := rows[len(rows)-1]["billId"].(string)
		if len(rows) < 100 || last == "" || last == after {
			break
		}
		after = last
	}
	sort.Slice(all, func(i, j int) bool {
		ai, _ := strconv.ParseInt(all[i].Ts, 10, 64)
		aj, _ := strconv.ParseInt(all[j].Ts, 10, 64)
		return ai < aj
	})
	fmt.Printf("=== %s bills rows=%d ===\n", tag, len(all))
	for _, r := range all {
		if r.Ts == "" {
			continue
		}
		ms, _ := strconv.ParseInt(r.Ts, 10, 64)
		if ms < winBegin || ms > winEnd {
			continue
		}
		fmt.Printf("%s billId=%s type=%s sub=%s ccy=%s balChg=%s ts=%s\n",
			tag, r.BillID, r.Type, r.SubType, r.Ccy, r.BalChg, r.Ts)
	}
}
