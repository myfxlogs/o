// billrecon —— O-70820 账实核销环·日级对账探（fin_venue_bill 源行
// ↔fin_cashflow 逐笔核销）：窗内（默认 72h）无 cashflow 子行的账单
// 源行按 projectBill 同一分派律重投影——黑洞伤（源行幂等键先占+
// 投影写败=永久漏记，审计#85597 同根）自愈；分派判零写=合法空
// （划转排除/覆盖/闭集外）如实计数。日报行落 ops_event（对账族），
// healed/failed>0 追加升件——疤形成即见不隔夜。
//
// 用法：DB_DSN=... billrecon [-since=72h]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	legfunding "o/internal/ledger/funding"
	"o/internal/platform/escpost"
	"o/internal/store/pgstore"
)

func main() {
	since := flag.Duration("since", 72*time.Hour, "重投影回看窗")
	flag.Parse()
	if err := run(*since); err != nil {
		log.Fatalf("billrecon FAIL: %v", err)
	}
}

func run(window time.Duration) error {
	ctx := context.Background()
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		return fmt.Errorf("DB_DSN 未设（唯一 bootstrap env——缺件 fail-closed）")
	}
	pool, err := pgstore.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		return err
	}
	ing := legfunding.NewIngester(pool, nil)
	st, err := ing.ReprojectMissing(ctx, time.Now().Add(-window))
	if err != nil {
		return err
	}
	// O-70850：/asset/bills 双径同构补扫（ab- 前缀源行——审计#85597
	// 双径同根，acct 单扫留 asset 黑洞域）。
	aing := legfunding.NewAssetBillIngester(pool, nil)
	ast, aerr := aing.ReprojectMissingAsset(ctx, time.Now().Add(-window))
	if aerr != nil {
		return fmt.Errorf("asset bills 重投影扫: %w", aerr)
	}
	st.Scanned += ast.Scanned
	st.Healed += ast.Healed
	st.Empty += ast.Empty
	st.Failed += ast.Failed
	for k, v := range ast.ByCcy {
		st.ByCcy[k+":asset"] += v
	}
	payload, _ := json.Marshal(st)
	// 日报行——心跳面（每日本拍一行，healed=0=窗内无疤如实零）。
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测','对账','O-70820',$1)`,
		fmt.Sprintf("账单↔现金流日对账：窗=%s scanned=%d healed=%d empty=%d failed=%d byCcy=%s",
			window, st.Scanned, st.Healed, st.Empty, st.Failed, payload)); err != nil {
		return fmt.Errorf("日报行写败: %w", err)
	}
	// 疤形成/愈败即升——黑洞伤自愈成功也要留痕（漏记曾发生=根因侧
	// 有崩溃/写败实证，静默自愈=病灶隐身）。
	if st.Healed > 0 || st.Failed > 0 {
		note := fmt.Sprintf("账单投影缺口日对账命中：healed=%d（重投影补写）failed=%d（待下拍）scanned=%d byCcy=%s——黑洞伤实证在案（O-70820）",
			st.Healed, st.Failed, st.Scanned, payload)
		if _, err := escpost.Insert(ctx, pool, "对账", "bill_projection_gap", note, 24*time.Hour); err != nil {
			log.Printf("WARN billrecon 升件写败（日报已落）: %v", err)
		}
	}
	fmt.Printf("billrecon ok: %+v\n", st)
	return nil
}
