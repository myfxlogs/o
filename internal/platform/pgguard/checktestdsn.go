package pgguard

// checktestdsn.go —— O-100014② 测试PG目标硬隔离闸（独立包放此——
// testutil/pgguard 自建池/onboard 直连池共用件，环引隔离同 GuardPool）。
//
// 实证病灶：O_TEST_PG_DSN 误指生产（SG 隧道/直连）时测试面在
// prod o 库建 t_<pkg>_<rand> schema（t_core_22464839×231 表实证）
// +ensureShardDB 可在 prod 集群建 o_test* 库——bridge-audit 假阳
// 堵链。强制 o-postgres-test 族端口白名单（5434..5438——
// gc_test_schemas.sh/testdb_lease.sh 同口径钉死）+库名 o_test 族
// （含分库 o_test_s<N>）或维护库 postgres。fail-closed——宁可全测
// 红不可静默污染。

import (
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5/pgxpool"
)

var testDSNDBRe = regexp.MustCompile(`^o_test(_s[0-9]+)?$`)

// CheckTestDSN 校验 O_TEST_PG_DSN 目标必须落在 o-postgres-test 实例
// （端口 5434-5438）且库名属 o_test 族/维护库 postgres——生产目标拒。
func CheckTestDSN(dsn string) error {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return fmt.Errorf("testdsn: dsn parse: %w", err)
	}
	port := cfg.ConnConfig.Port
	if port < 5434 || port > 5438 {
		return fmt.Errorf("testdsn: O_TEST_PG_DSN 端口 %d 出测试实例白名单 5434-5438——拒绝（prod 隧道/越界目标禁连，O-100014②）", port)
	}
	db := cfg.ConnConfig.Database
	if db != "postgres" && !testDSNDBRe.MatchString(db) {
		return fmt.Errorf("testdsn: O_TEST_PG_DSN 库名 %q 非 o_test 族——拒绝（生产 o 库禁作测试目标，O-100014②）", db)
	}
	return nil
}
