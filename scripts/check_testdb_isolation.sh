#!/usr/bin/env bash
# check_testdb_isolation.sh —— O-100014② 测试PG目标硬隔离对拍闸。
#
# 实证病灶：O_TEST_PG_DSN 误指生产（SG 隧道/直连）时 testutil
# 在 prod o 库建 t_<pkg>_<rand> 测试 schema（t_core_22464839×231
# 表实证）+ ensureShardDB 可在 prod 集群建 o_test* 库——bridge-audit
# 假阳堵链。修法双件：testutil.checkTestDSN fail-closed（端口
# 5434-5438 白名单+o_test 族库名）+本闸对拍 prod 零测试形残留。
#
# 覆盖面：
#   ① fin 'o' 库 pg_namespace t_* 前缀 schema（测试 schema 命名
#      形=t_<pkg>_<rand>，testutil.poolIsolated/shared 同构）
#   ② fin 集群 pg_database o_test 族（o_test/o_test_s<N>——生产
#      集群出现=测试目标误指实证，testdb 族只许在 5434-5438
#      o-postgres-test 实例）
#   ③ md 'o' 库同①（同一 testutil 径可指 md 实例——同型不漏）
#
# 无 SG/OCI 内容面凭据盒=CHECK_ALL_DEFER_BRIDGE=1 时跳过（同
# bridge-audit 延后语义——本盒 accept 补跑方落戳）。
set -uo pipefail
cd "$(dirname "$0")/.."

SG_HOST="${SG_HOST:-root@192.229.85.35}"
MD_HOST="${MD_HOST:-ubuntu@149.118.58.98}"
source "$(dirname "$0")/oci_ssh_route.sh" "$MD_HOST" # OCI 路由自愈(直连死→SG跳板)

fail=0
sg_q() { timeout 25 ssh -o BatchMode=yes -o ConnectTimeout=8 "$SG_HOST" \
	"docker exec o-postgres psql -U o -d ${2:-o} -qAtc \"$1\"" 2>/dev/null; }
md_q() { timeout 25 ssh -o BatchMode=yes -o ConnectTimeout=8 $O_OCI_JARG "$MD_HOST" \
	"sudo docker exec o-postgres-md psql -U o -d ${2:-o} -qAtc \"$1\"" 2>/dev/null; }

if [ "${CHECK_ALL_DEFER_BRIDGE:-0}" = "1" ]; then
	echo "⏸ [testdb-isolation] 延后（CHECK_ALL_DEFER_BRIDGE=1——无 SG/OCI 内容面凭据，本盒 accept 补跑）"
	exit 0
fi

# ①② fin 侧
n=$(sg_q "SELECT count(*) FROM pg_namespace WHERE nspname ~ '^t_'")
if [ -z "$n" ]; then
	echo "FAIL[testdb-isolation] fin 'o' t_* schema 探测读空（SSH/查询败——fail-closed 不吞）" >&2; fail=1
elif [ "$n" != "0" ]; then
	sg_q "SELECT nspname FROM pg_namespace WHERE nspname ~ '^t_' ORDER BY 1" | \
		sed 's/^/  污染schema: /' >&2
	echo "FAIL[testdb-isolation] prod o 库存在 $n 个 t_* 测试 schema——测试目标误指生产实证（O-100014②）" >&2; fail=1
fi
m=$(sg_q "SELECT count(*) FROM pg_database WHERE datname ~ '^o_test(_s[0-9]+)?\$'" postgres)
if [ -z "$m" ]; then
	echo "FAIL[testdb-isolation] prod o_test* 库探测读空（fail-closed）" >&2; fail=1
elif [ "$m" != "0" ]; then
	sg_q "SELECT datname FROM pg_database WHERE datname ~ '^o_test(_s[0-9]+)?\$' ORDER BY 1" postgres | \
		sed 's/^/  污染库: /' >&2
	echo "FAIL[testdb-isolation] prod 集群存在 $m 个 o_test* 测试库——生产集群禁存测试库族（O-100014②）" >&2; fail=1
fi

# ③ md 侧同型
n2=$(md_q "SELECT count(*) FROM pg_namespace WHERE nspname ~ '^t_'")
if [ -z "$n2" ]; then
	echo "FAIL[testdb-isolation] md 'o' t_* schema 探测读空（fail-closed）" >&2; fail=1
elif [ "$n2" != "0" ]; then
	md_q "SELECT nspname FROM pg_namespace WHERE nspname ~ '^t_' ORDER BY 1" | \
		sed 's/^/  污染schema(md): /' >&2
	echo "FAIL[testdb-isolation] prod md o 库存在 $n2 个 t_* 测试 schema（O-100014②）" >&2; fail=1
fi
m2=$(md_q "SELECT count(*) FROM pg_database WHERE datname ~ '^o_test(_s[0-9]+)?\$'" postgres)
if [ -z "$m2" ]; then
	echo "FAIL[testdb-isolation] md o_test* 库探测读空（fail-closed）" >&2; fail=1
elif [ "$m2" != "0" ]; then
	md_q "SELECT datname FROM pg_database WHERE datname ~ '^o_test(_s[0-9]+)?\$' ORDER BY 1" postgres | \
		sed 's/^/  污染库(md): /' >&2
	echo "FAIL[testdb-isolation] prod md 集群存在 $m2 个 o_test* 测试库（O-100014②）" >&2; fail=1
fi

[ "$fail" = "0" ] && echo "OK[testdb-isolation] prod fin/md 零 t_* schema+零 o_test* 库——测试目标硬隔离在案（O-100014②）"
exit "$fail"
