#!/usr/bin/env bash
# docker_prune_test.sh —— O-70250 桩测：docker/psql 全桩零真触。
# 钉死五案：①builder prune 正确旗标+回收落账 ②禁面零触（volume/镜像本体/
# 容器/system prune/rm 全不出现）③零回收不落账防刷屏 ④DRY 不调 docker
# ⑤prune 败 rc=1 透传+cap 环境覆写生效。
set -uo pipefail
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
PASS=0; FAIL=0
ok()  { PASS=$((PASS+1)); echo "  ok $1"; }
bad() { FAIL=$((FAIL+1)); echo "  FAIL $1"; }
ck()  { if eval "$2"; then ok "$1"; else bad "$1"; fi; }

# ── 桩件 ────────────────────────────────────────────────────
cat > "$T/docker" <<'EOF'
#!/usr/bin/env bash
echo "$@" >> "$DOCKER_LOG"
[ "${DOCKER_FAIL:-0}" = 1 ] && { echo "mock prune boom" >&2; exit 1; }
printf 'Total:\t%s\n' "${DOCKER_RECLAIM:-0B}"
exit 0
EOF
chmod +x "$T/docker"
cat > "$T/psql" <<'EOF'
#!/usr/bin/env bash
echo "$@" >> "$PSQL_LOG"
exit 0
EOF
chmod +x "$T/psql"

export DOCKER_LOG="$T/docker.log" PSQL_LOG="$T/psql.log"
: > "$DOCKER_LOG"; : > "$PSQL_LOG"
SUT="$(dirname "$0")/docker_prune.sh"
BASE_ENV="O_DP_DOCKER=$T/docker O_DP_PSQL=$T/psql O_DP_DSN=x O_DP_LOCK=$T/lock"

# ── ① 正常回收：旗标+落账 ────────────────────────────────────
DOCKER_RECLAIM=1.5GB eval "$BASE_ENV bash $SUT" >/dev/null 2>&1
ck "rc0+builder prune 被调" "grep -q 'builder prune' '$DOCKER_LOG'"
ck "--max-used-space 封顶旗标在（默认30gb）" "grep -q -- '--max-used-space=30gb' '$DOCKER_LOG'"
ck "-af 全量清扫旗标在" "grep -q -- '-af' '$DOCKER_LOG'"
ck "回收>0 落簿记行（docker清场）" "grep -q 'docker清场' '$PSQL_LOG'"

# ── ② 禁面零触：只许 builder prune ───────────────────────────
# docker 桩记全部调用行——断言无第二行且行内无禁面词。
LINES=$(wc -l < "$DOCKER_LOG")
ck "docker 仅被调一次（单命令单子径）" "[ '$LINES' = 1 ]"
ck "无 volume/image/container/system prune/rm 词" \
	"! grep -qE 'volume|image|container|system| rm |rmi' '$DOCKER_LOG'"

# ── ③ 零回收不落账 ──────────────────────────────────────────
: > "$PSQL_LOG"
DOCKER_RECLAIM=0B eval "$BASE_ENV bash $SUT" >/dev/null 2>&1
ck "零回收 rc0 但零簿记行（防刷屏）" "[ ! -s '$PSQL_LOG' ]"

# ── ④ DRY=1 不调 docker ─────────────────────────────────────
: > "$DOCKER_LOG"
DOCKER_RECLAIM=9GB O_DP_DRY=1 eval "$BASE_ENV bash $SUT" >/dev/null 2>&1
ck "DRY=1 docker 零调用" "[ ! -s '$DOCKER_LOG' ]"

# ── ⑤ prune 败 rc 透传 + cap 覆写 ───────────────────────────
: > "$DOCKER_LOG"
DOCKER_FAIL=1 eval "$BASE_ENV bash $SUT" >/dev/null 2>&1
RC=$?
ck "docker 败→rc1" "[ '$RC' = 1 ]"
DOCKER_RECLAIM=2GB O_DP_CAP=5gb eval "$BASE_ENV bash $SUT" >/dev/null 2>&1
ck "O_DP_CAP 覆写生效（--max-used-space=5gb）" "grep -q -- '--max-used-space=5gb' '$DOCKER_LOG'"

echo "── 结果: $PASS 过 / $FAIL 败"
[ "$FAIL" = 0 ]
