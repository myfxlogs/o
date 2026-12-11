// disposalbeat —— O-100015 机制面(b) type27/28 处置当日简报拍壳
// （hunger 探针族 models 宿主径，同 intakecapbeat 先例）：日扫
// fin_venue_bill convert 对→归册聚合→≥$1 落 ops_event 观测行
// （业主视野面）；无处置日零行。败=stderr+exit 1（下拍自愈）。
// 用法：FIN_PG_DSN=... disposalbeat [YYYY-MM-DD]（缺省=昨日 UTC）。
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger/disposal"
)

func main() {
	ctx := context.Background()
	dsn := os.Getenv("FIN_PG_DSN")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "disposalbeat: FIN_PG_DSN 缺——账面不可达 fail-closed")
		os.Exit(1)
	}
	day := time.Now().UTC().AddDate(0, 0, -1)
	if len(os.Args) > 1 {
		d, err := time.Parse("2006-01-02", os.Args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "disposalbeat: 日期形错 %q——须 YYYY-MM-DD\n", os.Args[1])
			os.Exit(2)
		}
		day = d
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "disposalbeat: pool 连败: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()
	ok, err := disposal.Beat(ctx, pool, day)
	if err != nil {
		fmt.Fprintf(os.Stderr, "disposalbeat: 拍败: %v\n", err)
		os.Exit(1)
	}
	if ok {
		fmt.Printf("disposalbeat: %s 简报行已落\n", day.Format("2006-01-02"))
	}
}
