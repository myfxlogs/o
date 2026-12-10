// intakecapbeat —— O-99940 WIP帽背压探针拍壳（hunger 探针族
// models 宿主径，同 constarvebeat/desklifebeat 先例）：
// o-core 容器无 git 无 /opt/o（intakecap #68720 同病实证），
// lifecycle.intakeCapLoop 内嵌径由宿主能力闸每拍静默让位=死环；
// 本壳=同函数 ProbeIntakeCap 的真实拍点（land_queue 15min 拍
// 每拍唤——探针设计拍距 15min 同构）。
// 败=stderr+exit 1（land_queue 侧 say 记不阻断，下拍自愈重试）；
// 探针写径=ops_event 观测信号行（intake_freeze/resume+三辅数）
// 唯一径 escpost.Observe，壳零直写。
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
		fmt.Fprintln(os.Stderr, "intakecapbeat: FIN_PG_DSN 缺——账面不可达 fail-closed")
		os.Exit(1)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "intakecapbeat: pool 连败: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "intakecapbeat: config 装载败: %v\n", err)
		os.Exit(1)
	}
	if err := hunger.New(pool, cfg).ProbeIntakeCap(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "intakecapbeat: 探针拍败: %v\n", err)
		os.Exit(1)
	}
}
