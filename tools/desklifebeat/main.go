// desklifebeat —— O-70300 票桌落地配对祖先语义拍壳（hunger 探针族
// models 宿主径）：land_queue 拍内唤起——git+/opt/o 证据域全在本机，
// o-core 容器无 git 无 /opt/o（constarve/intakecap 同病实证），
// hungerTick 内嵌径由宿主能力闸静默退字面匹配；本壳=同函数
// ProbeDeskLandBeat 的真实拍点（交付实据销扫——祖先配对生效面；
// O-70330 追加 dangling 销票免疫闸+在飞探同拍）。
// 败=stderr+exit 1（land_queue 侧 say 记不阻断，下拍自愈重试）；
// 探针写径=ops_event 唯一径，壳零直写。
// -dry-run=O-70330 全账 dangling 检出只读报告（验收/巡检面——
// 不落 act/升件，打印检出行后退出）。
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/portfolio/hunger"
)

func main() {
	ctx := context.Background()
	dsn := os.Getenv("FIN_PG_DSN")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "desklifebeat: FIN_PG_DSN 缺——账面不可达 fail-closed")
		os.Exit(1)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "desklifebeat: pool 连败: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "desklifebeat: config 装载败: %v\n", err)
		os.Exit(1)
	}
	s := hunger.New(pool, cfg)
	if len(os.Args) > 1 && os.Args[1] == "-dry-run" {
		lines, err := s.DeskDanglingDryRun(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "desklifebeat: dangling dry-run 败: %v\n", err)
			os.Exit(1)
		}
		for _, ln := range lines {
			fmt.Println(ln)
		}
		fmt.Printf("desklifebeat dry-run: %d dangling hit(s)\n", len(lines))
		return
	}
	if err := s.ProbeDeskLandBeat(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "desklifebeat: 探针拍败: %v\n", err)
		os.Exit(1)
	}
}
