#!/usr/bin/env bash
# testdb_provision.sh —— O-70280 testdb 族供给/体检件（5434..5438 五实例）。
#
# 背景：全谱 go test 的 PG IO 税（O-70280 病灶）——testdb 持久性三关全关
# +数据目录 tmpfs 之后，容器若被旧法重建（磁盘卷/持久性开）性能静默回潮。
# 本件把「正确形态」做成机械径：声明面=docker-compose.yml x-testdb-common
# （单一真源），本件只做体检/重建+活体 GUC 断言。
#
# 用法：scripts/testdb_provision.sh [--check|--recreate]
#   --check（缺省） = 只体检不动：五实例缺席/未跑/数据目录非 tmpfs/
#                     持久性未关/health 非 healthy → 逐件报 + rc1。
#   --recreate      = 体检后重建漂移件（测试库 disposable，数据即弃）；
#                     先过两道 fail-closed 闸：
#                       ①在途租约：五端口 flock 有 holder → 拒（禁踩在跑测试）；
#                       ②端口冲突：宿主端口被非本族容器发布 → 拒（5435 在 OCI
#                         与生产 o-postgres-md 冲突，误建=注错库）。
#
# 常量（禁散落硬编码）：族名/端口与 scripts/testdb_lease.sh 映射同源；
# tmpfs 上限与 docker-compose.yml x-testdb-common 同值（漂移=体检红）。
# compose 项目名钉 o（部署树惯例）——worktree 跑本件也管理同一批容器，
# 不按目录名另立 project。
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1

MODE=check
case "${1:-}" in
  ""|--check) MODE=check ;;
  --recreate) MODE=recreate ;;
  *)
    echo "用法: scripts/testdb_provision.sh [--check|--recreate]" >&2
    exit 2
    ;;
esac

# 族映射（与 scripts/testdb_lease.sh 端口池同源——改此表须同改租约件）。
TESTDB_NAMES=(o-postgres-test o-postgres-test-b o-postgres-test-c o-postgres-test-d o-postgres-test-e)
TESTDB_PORTS=(5434 5435 5436 5437 5438)
TESTDB_TMPFS_PATH=/var/lib/postgresql
TESTDB_TMPFS_SIZE="${TESTDB_TMPFS_SIZE:-4g}" # 须与 docker-compose.yml x-testdb-common 同值
TESTDB_COMPOSE_PROJECT="${TESTDB_COMPOSE_PROJECT:-o}"
TESTDB_LEASE_LOCKDIR="${TESTDB_LEASE_LOCKDIR:-/tmp}"
TESTDB_HEALTH_WAIT="${TESTDB_HEALTH_WAIT:-90}" # 建后 health 轮询上界（秒）

say() { echo "[testdb-provision] $*" >&2; }
die() { say "❌ $*"; exit 1; }

# _family_has <name> —— 名字是否本族（端口冲突闸/体检共用）
_family_has() {
  local n
  for n in "${TESTDB_NAMES[@]}"; do [ "$n" = "$1" ] && return 0; done
  return 1
}

# _drift <i> —— 体检单实例；stdout=漂移原因（空=绿）；rc0=绿，rc1=漂移。
# 判据三层：①容器层面（存在/运行/健康）②inspect 声明面（tmpfs 挂点+
# command 持久性三关）③活体 GUC（SQL 实查=最强证据，防 ALTER SYSTEM 抵消）。
_drift() {
  local i="$1" name="${TESTDB_NAMES[$1]}" port="${TESTDB_PORTS[$1]}" reasons="" running tmpfs cmd gucs health pb
  if ! docker inspect "$name" >/dev/null 2>&1; then
    printf '缺席（容器不存在）'
    return 1
  fi
  running=$(docker inspect -f '{{.State.Running}}' "$name" 2>/dev/null || true) # tolerate: inspect 瞬败=空→按未运行报
  [ "$running" = true ] || reasons+="未运行 "
  tmpfs=$(docker inspect -f '{{json .HostConfig.Tmpfs}}' "$name" 2>/dev/null || true) # tolerate: 同上
  case "$tmpfs" in
    *"\"$TESTDB_TMPFS_PATH\""*) ;;
    *) reasons+="数据目录非tmpfs " ;;
  esac
  case "$tmpfs" in
    *"size=$TESTDB_TMPFS_SIZE"*) ;;
    *) reasons+="tmpfs上限非$TESTDB_TMPFS_SIZE " ;;
  esac
  pb=$(docker inspect -f '{{json .HostConfig.PortBindings}}' "$name" 2>/dev/null || true) # tolerate: 同上
  case "$pb" in
    *"\"HostPort\":\"$port\""*) ;;
    *) reasons+="宿主端口非$port " ;;
  esac
  cmd=$(docker inspect -f '{{json .Config.Cmd}}' "$name" 2>/dev/null || true) # tolerate: 同上
  case "$cmd" in *fsync=off*) ;; *) reasons+="缺fsync=off " ;; esac
  case "$cmd" in *synchronous_commit=off*) ;; *) reasons+="缺synchronous_commit=off " ;; esac
  case "$cmd" in *full_page_writes=off*) ;; *) reasons+="缺full_page_writes=off " ;; esac
  health=$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$name" 2>/dev/null || true) # tolerate: 同上
  [ "$health" = healthy ] || reasons+="health=$health "
  if [ "$running" = true ]; then
    # 活体断言（psql 不在/查败=漂移——体检件要判准，不静默放行）。
    gucs=$(docker exec "$name" psql -U o -d o_test -qAt -c \
      "SELECT current_setting('fsync')||'|'||current_setting('synchronous_commit')||'|'||current_setting('full_page_writes')" \
      2>/dev/null || true) # tolerate: 查败=空→下方比对报漂移
    [ "$gucs" = "off|off|off" ] || reasons+="活体GUC=${gucs:-查败} "
  fi
  printf '%s' "${reasons% }"
  [ -z "$reasons" ]
}

# _lease_holders —— 在途租约 holder 串（五端口；空=全闲）
_lease_holders() {
  local p out="" h
  for p in "${TESTDB_PORTS[@]}"; do
    h=$(fuser "$TESTDB_LEASE_LOCKDIR/o-testdb-lease-$p.lock" 2>/dev/null | tr -d ' ' || true) # tolerate: 锁件缺/fuser 败=空=无 holder
    [ -n "$h" ] && out+="port$p=[$h] "
  done
  printf '%s' "${out% }"
}

# _lock_family —— 重建窗持全族租约锁（fd 18..22，进程退自动释）：
# 与 check_all/testdb_lease 同一批锁件，拿齐后才动容器——防「体检闸过、
# 重建半途他跑进场租到旧库」的 TOCTOU。任一锁忙=在途测试，fail-closed。
_lock_family() {
  local idx=0 p fd
  for p in "${TESTDB_PORTS[@]}"; do
    fd=$((18 + idx))
    idx=$((idx + 1))
    eval "exec $fd>>\"\$TESTDB_LEASE_LOCKDIR/o-testdb-lease-$p.lock\"" 2>/dev/null \
      || die "租约锁面开不了（$TESTDB_LEASE_LOCKDIR 不可写？）——判不准不动"
    flock -n "$fd" 2>/dev/null \
      || die "在途测试持租约 port=$p（holders=[$(_lease_holders)]）——禁重建，等跑毕再试"
  done
}

# _port_conflicts —— 宿主端口被非本族容器发布（空=无冲突）
_port_conflicts() {
  local p out="" n names
  for p in "${TESTDB_PORTS[@]}"; do
    names=$(docker ps --filter "publish=$p" --format '{{.Names}}' 2>/dev/null || true) # tolerate: docker 查询败=空→重建径随后 docker compose 自报
    while IFS= read -r n; do
      [ -n "$n" ] || continue
      _family_has "$n" || out+="port$p=<$n> "
    done <<< "$names"
  done
  printf '%s' "${out% }"
}

# ── 体检 ──────────────────────────────────────────────────────────
say "体检 testdb 族（${#TESTDB_NAMES[@]} 实例；tmpfs=$TESTDB_TMPFS_PATH size=$TESTDB_TMPFS_SIZE）"
drift_idx=()
for i in "${!TESTDB_NAMES[@]}"; do
  name="${TESTDB_NAMES[$i]}"
  if why=$(_drift "$i"); then
    say "✅ $name:${TESTDB_PORTS[$i]} 形态正确（tmpfs+持久性关+healthy）"
  else
    say "❌ $name:${TESTDB_PORTS[$i]} 漂移：$why"
    drift_idx+=("$i")
  fi
done
if [ "${#drift_idx[@]}" -eq 0 ]; then
  say "全族绿——无漂移"
  exit 0
fi
if [ "$MODE" = check ]; then
  say "漂移 ${#drift_idx[@]} 件；择空窗跑 scripts/testdb_provision.sh --recreate 重建（测试库 disposable）"
  exit 1
fi

# ── 重建径（仅 --recreate）────────────────────────────────────────
_lock_family
conflicts=$(_port_conflicts)
[ -z "$conflicts" ] || die "宿主端口被非本族容器占用（$conflicts）——先下线冲突容器（OCI: o-postgres-md 占 5435）再重建"

for i in "${drift_idx[@]}"; do
  name="${TESTDB_NAMES[$i]}"
  say "重建 $name:${TESTDB_PORTS[$i]}（compose 声明面 x-testdb-common）"
  # 旧 ad-hoc 容器（非 compose 管理）同名时 compose 拒建——测试库
  # disposable，先 rm -f 再按声明面起（租约锁已持，窗口内他跑进不来）。
  docker rm -f "$name" >/dev/null 2>&1 || true # tolerate: 容器本就不存在=空操作
  docker compose -p "$TESTDB_COMPOSE_PROJECT" --profile testdb up -d --force-recreate "$name" \
    || die "$name 重建败（docker compose 见上）"
done

# 建后 health 轮询+活体复检（重建失败不得静默收口）。
deadline=$(( $(date +%s) + TESTDB_HEALTH_WAIT ))
while :; do
  pending=0
  for i in "${drift_idx[@]}"; do
    name="${TESTDB_NAMES[$i]}"
    _drift "$i" >/dev/null || pending=$((pending + 1))
  done
  [ "$pending" -eq 0 ] && break
  [ "$(date +%s)" -ge "$deadline" ] && die "重建后 ${TESTDB_HEALTH_WAIT}s 内仍有 $pending 件未达形态（逐件状见 scripts/testdb_provision.sh --check）"
  sleep 2
done
say "✅ 重建毕：${#drift_idx[@]} 件全达形态（tmpfs+持久性关+healthy）"
