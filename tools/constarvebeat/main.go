// constarvebeat —— O-69700 在制死亡判官拍壳（hunger 探针族 models
// 宿主径）：land_queue 15min 拍内自闸 ~6h 节奏唤起——物理证据域
// （worktree/git//proc/绿戳）全在本机，o-core 容器无 git 无 /opt/o
// （intakecap #68720 同病实证），hungerTick 内嵌径由宿主能力闸静默
// 让位；本壳=同函数 ProbeConstructionStarve 的真实拍点。
// 败=stderr+exit 1（land_queue 侧 say 记不阻断，下拍自愈重试）；
// 探针写径=ops_event 量表+escpost 升件唯一径，壳零直写。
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
		fmt.Fprintln(os.Stderr, "constarvebeat: FIN_PG_DSN 缺——账面不可达 fail-closed")
		os.Exit(1)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "constarvebeat: pool 连败: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "constarvebeat: config 装载败: %v\n", err)
		os.Exit(1)
	}
	if err := hunger.New(pool, cfg).ProbeConstructionStarve(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "constarvebeat: 探针拍败: %v\n", err)
		os.Exit(1)
	}
}
