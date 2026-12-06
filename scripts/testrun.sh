#!/usr/bin/env bash
# testrun.sh —— 测试库租约直跑件（正式件·2026-12-05业主令「按正式件设计」）
# 用法: testrun.sh <pkg> [go test flags...]
#   例: testrun.sh ./internal/trading/okxgrid -run TestGridSnapTransitions -v
# 语义: 同 shell 经 testdb_lease_acquire 持 fd8 租约（子壳持锁禁律在案——
#   本件全程单 shell）→ O_TEST_PG_DSN 注入 → go test → 进程退租约自还。
#   租不上=排队（TESTDB_LEASE_WAIT 纪律同 check_all）非互踩。
# 设计注:lease lib 随调用树走（worktree 自带 scripts/），主仓兜底。
set -euo pipefail
[ $# -ge 1 ] || { echo "用法: testrun.sh <pkg> [go test flags...]"; exit 2; }
PKG="$1"; shift

ROOT=$(git rev-parse --show-toplevel 2>/dev/null || echo /opt/o)
LIB="$ROOT/scripts/testdb_lease.sh"
[ -f "$LIB" ] || LIB="/opt/o/scripts/testdb_lease.sh"
[ -f "$LIB" ] || { echo "❌ testdb_lease.sh 不在——租约件缺席 fail-closed"; exit 1; }

# shellcheck disable=SC1090
source "$LIB"
# O-70180：自卫件同源兜底——TERM 自净子树+子件锁 fd 关域（go test
# 原径裸持 fd8=孤儿持锁根；verify_exec 关域 fd6..15 全谱）。
GUARD="$ROOT/scripts/verify_guard.sh"
[ -f "$GUARD" ] || GUARD="/opt/o/scripts/verify_guard.sh"
if [ -f "$GUARD" ]; then
  # shellcheck disable=SC1090
  source "$GUARD"
  verify_install_term_trap
else
  verify_exec() { "$@"; } # tolerate: 自卫件双径缺席=直通（旧径语义）
fi
PG_NAMES=$(verify_exec docker ps --format '{{.Names}}' 2>/dev/null || true) # tolerate: docker 缺席/查询败=按无 test PG 处理（同 check_all 径——行界须保，压平单行会使 lease 池名 grep 永空）
testdb_lease_acquire "$PG_NAMES" || { echo "❌ 租约领取败（池空/超时）"; exit 1; }
PORT=$(echo "${O_TEST_PG_DSN:-}" | grep -oE ':[0-9]+/' | tr -dc 0-9)
echo "── 租约: port=$PORT shards=${O_TEST_SHARDS:-?} ──"
cd "$ROOT"
verify_exec go test "$PKG" "$@"
rc=$?
echo "── testrun rc=$rc（租约随进程退自还）"
exit $rc
