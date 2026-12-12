#!/usr/bin/env bash
# check_all.sh — CI 同链全检（业主令 2026-10-27：绿了才推）——build→vet→
# import→gofmt→env→rejects→migrations→go test 全谱，绿后盖鲜戳
# .git/check-green-<SHA>（pre-push 验戳放行；无戳/陈戳=拒）。
# worktree 缺 gen/dist 件先跑 scripts/provision_worktree.sh。
# GW-001 A3 戳位归一：戳落 git-common-dir——linked worktree 的 --git-dir
# 是私有目录（.git/worktrees/<n>），戳须落公共仓戳面供 pre-push/mirror
# 读（worktree 盖戳与主树推/镜同域）。
# O-70680 merge-queue 语义：--fast=工树快检径——静态闸全件+测试面
#   降档（scoped/merge-scoped 照 TEST_PKGS；full 类变更面降变更
#   .go 目录包集定向测；无 .go 面=免测留痕），戳落 check-fast-<sha>
#   （非 check-green——pre-push 仅非 master ref 受理；master/落地
#   合并 sha 判据不变：landpipe/land_queue 落地 verify 照跑本件
#   自动分档，钱径域=full 钉死见 check_all_scope.sh）。bridge-audit
#   豁免（~250s 只读审计——落地 verify 照跑不省判据只省工树墙钟）。
set -uo pipefail
cd "$(git rev-parse --show-toplevel)"
FAST=0
for _a in "$@"; do [ "$_a" = "--fast" ] && FAST=1; done
# O-70180：验证链自卫件——TERM/INT/HUP 后代树自净+子件验证锁 fd 关域
# 唤起口 verify_exec（根修取证/锁谱见 scripts/verify_guard.sh 头注）。
. "$(pwd -P)/scripts/verify_guard.sh"
verify_install_term_trap
GITDIR=$(git rev-parse --git-common-dir)
STAMP="$GITDIR/check-green-$(git rev-parse HEAD)"
[ "$FAST" = 1 ] && STAMP="$GITDIR/check-fast-$(git rev-parse HEAD)"

fail() {
  echo "❌ [check-all] $1——绿了才推" >&2
  # 提案-check_all甩OCI 判据③：同 sha OCI(ARM) 绿而本盒红=分歧→升件+档复审禁静默。
  verify_exec bash "$(pwd -P)/scripts/oci_ci_divergence.sh" "$(git rev-parse HEAD 2>/dev/null || true)" || true # tolerate: 分歧探针末环（无侧档=静默退）
  exit 1
}
BRIDGE_DEFERRED=0
# O-70110 件③⑤：步级耗时画像+验证车间量表——step() 记步名+起刻,
# 下一 step() 调用时把上一步耗时落 $STEP_TSV（name\tsec）；末段
# 由 _checkall_gauge 收口出 top3+车间指标。画像=在案非估——每跑
# 全量留痕，瘦身裁定有实测谱可依（spec③「纯画像优化」钉）。
CHECKALL_T0=$(date +%s)
STEP_TSV="/tmp/o-check-all-steps-$$.tsv"; : > "$STEP_TSV"
_SPREV=""; _ST0=0
step() {
	local _n; _n=$(date +%s)
	[ -n "$_SPREV" ] && printf '%s\t%s\n' "$_SPREV" "$((_n - _ST0))" >> "$STEP_TSV"
	_SPREV="$1"; _ST0=$_n
	echo "── $1" >&2
}

# T-0409 刀①：同 checkout 全局互斥锁——锁键=git toplevel 真实路径
# 哈希（wt 与主树不同锁互不串；锁域=同一 checkout 内并发互斥，
# 非全机锁——各 wt 并发跑合法）。语义=阻塞等锁+超时上界 1800s：
# 入者即时报「等锁 holder pid」非静默睡死；超时 fail 报 holder
# 不报假绿不自杀。拿锁后才毁旧戳——等锁期不碰在途跑的戳面。
TOPKEY=$(pwd -P | sha256sum | cut -c1-16)
# T-0466 件⑦：GOCACHE 按 checkout 分家——并发跑互逐「非码面红」
# （T-0458 外审裁记实证）绝种；代价=各 wt 独立缓存目录，孤儿目录
# 孤儿目录无机扫件——wt_gc.sh 已随纪元3清扫退役（o-disk-hygiene
# unit 同退），残留缓存目录靠 /tmp 系统面自然代谢。
export GOCACHE=${GOCACHE:-/tmp/gocache-${TOPKEY}}
mkdir -p "$GOCACHE" 2>/dev/null || true # tolerate: 建败=go 自建/报错——缓存目录非硬依赖
# 工单#20165：分家尸清——wt 删/冷 >7d 的 gocache-* 尸目收（T-0466 分家留尸
# 65GB 实证；内容寻址可弃，尸清=本拍顺手不另设 unit）。mtime>7d 界保
# 活 wt 缓存不误删（每跑必触 mtime）。
# 工单#47344 孤儿即收：7d 界收速<wt 吞吐（300 目 237GB 实证盘满三连
# merge 红）——keep 集=git worktree list 全活 checkout 的 TOPKEY（与
# :33 同式 sha256 pwd -P 前16），集外=gocache 孤儿立删不等 7d。防竞态
# 双闸：mtime<1h 豁免（go build 写中/在跑缓存）+fuser 活占用不删；
# 尽力件败不 fail（tolerate 语义同前）。
_gokeep=$(git worktree list --porcelain 2>/dev/null | awk '/^worktree /{print $2}' | while IFS= read -r _w; do
	[ -d "$_w" ] && (cd "$_w" 2>/dev/null && pwd -P | sha256sum | cut -c1-16)
done | sort -u) # tolerate: worktree 枚举败=空集→全目按孤儿判——下闸 mtime/fuser 仍兜，且 7d 旧律不受影响
for _gd in /tmp/gocache-*; do
	[ -d "$_gd" ] || continue
	_gk=${_gd##*gocache-}
	printf '%s\n' "$_gokeep" | grep -qx "$_gk" && continue
	find "$_gd" -maxdepth 0 -mmin -60 2>/dev/null | grep -q . && continue
	fuser "$_gd" >/dev/null 2>&1 && continue
	rm -rf "$_gd" 2>/dev/null || true # tolerate: 孤儿删败下拍补
done
unset _gokeep _gd _gk _w
find /tmp -maxdepth 1 -name 'gocache-*' -type d -mtime +7 -exec rm -rf {} + 2>/dev/null || true # tolerate: 尸清尽力件——败下拍补
LOCK="/tmp/o-check_all-${TOPKEY}.lock"

# T-0466 件⑤：等锁面可观测——入等锁/锁到手/等锁超时各落 ops_event
# 行（seat=跑席按票面钦定；note=锁 key+holder+锁龄）。无头席撞锁
# 不再「败了重试→再撞」傻等不可见。DSN 缺席静默退（审计件非硬闸）。
oe_lock() { # $1=note
  local dsn
  dsn=$(grep '^FIN_PG_DSN=' /opt/o-research/env 2>/dev/null | cut -d= -f2- | tr -d '"')
  [ -n "$dsn" ] && verify_exec psql "$dsn" -qAt -c \
    "INSERT INTO ops_event(seat,event,ticket,note) VALUES('跑席','等锁','T-0466','$1')" \
    >/dev/null 2>&1 || true # tolerate: 等锁行写败不阻断跑——审计件非硬闸（同纪元3已退 GC 行式）
}

# O-70110 件③⑤：验证车间量表——EXIT 全径发射（GAUGE_ARM 后武装：
# 戳复用/等锁超时/闸前亡不产行；fail() 败跑 rc=1 行照发——烧车道
# 计吞吐不虚构全绿）。note 键值面：mode/rc/wall/slotwait/hold/test
# +top3 步耗时（top= 末段含空格——消费侧按 ' top=' 截尾解析）。
# hold=槽持窗秒=车道占用真值（OFD 释于进程亡，持窗≈wall 尾段）；
# slotwait=排队龄实测。写败静默退——量表件非硬闸（oe_lock 同律）。
_checkall_gauge() {
  local rc=$? # tolerate: EXIT 陷阱首取=$?=script 出口码——须先于一切判词（[ ] 会清 $?）
  [ -n "${BRIDGE_PID:-}" ] && kill "$BRIDGE_PID" 2>/dev/null || true # tolerate: 后台 bridge 已退/未起=kill 空操作（失败径不留孤儿 SSH 树）
  [ "${GAUGE_ARM:-0}" = "1" ] || return 0
  local dsn now hold test top3
  now=$(date +%s)
  hold=0; [ "${SLOT_HELD_T0:-0}" -gt 0 ] 2>/dev/null && hold=$((now - SLOT_HELD_T0))
  test=0; [ "${TEST_T1:-0}" -gt "${TEST_T0:-0}" ] 2>/dev/null && test=$((TEST_T1 - TEST_T0))
  [ -n "${_SPREV:-}" ] && printf '%s\t%s\n' "$_SPREV" "$((now - _ST0))" >> "$STEP_TSV"; _SPREV=""
  top3=$(sort -t"$(printf '\t')" -k2 -nr "$STEP_TSV" 2>/dev/null | head -3 \
    | awk -F'\t' '{printf "%s%s:%ss", (NR>1?"|":""), $1, $2}' | tr -d "'") # tolerate: 画像件败=空串如实省
  dsn=$(grep '^FIN_PG_DSN=' /opt/o-research/env 2>/dev/null | cut -d= -f2- | tr -d '"')
  [ -n "$dsn" ] && verify_exec psql "$dsn" -qAt -c \
    "INSERT INTO ops_event(seat,event,ticket,note) VALUES('跑席','量表','check_all_run','mode=${MODE:-?} rc=$rc wall=$((now - CHECKALL_T0))s slotwait=${SLOT_WAIT_S:-0}s hold=${hold}s test=${test}s p=${GO_TEST_PARALLEL:-?} top=${top3:-none}')" \
    >/dev/null 2>&1 || true # tolerate: 量表行写败不阻断收口——审计件非硬闸
  rm -f "$STEP_TSV" 2>/dev/null || true # tolerate: 尸清尽力件
}
trap _checkall_gauge EXIT

# O-69600 件②：整机互斥锁退役——#53534 fd6 全脚本串行的保守度超真实
# 约束（测绘 docs/运维/O-69600-pipeline-throughput.md：非测试段全只读
# 面=文件扫/只读 prod 查询/append-only INSERT；可变态面=test 谱资源
# 已由 N 槽信号量+testdb 租约+戳域各自隔离）。回退档=事故应急径：
# CHECK_ALL_MACHINE_LOCK=1 恢复整机串行（原 fd6 语义逐字保留）。
MLOCK="/tmp/o-checkall-machine-global.lock"
if [ "${CHECK_ALL_MACHINE_LOCK:-0}" = "1" ]; then
exec 6>"$MLOCK"
if ! flock -n 6 2>/dev/null; then
  MHOLDER=$(fuser "$MLOCK" 2>/dev/null | tr -s ' ' '\n' | grep -v "^$$\$" | head -3 | tr '\n' ' ' || true) # tolerate: 同 fd9 holder 取证形
  MHPID=$(printf '%s' "$MHOLDER" | awk '{print $1}') # tolerate: 同上
  MLOCK_AGE=$(ps -o etimes= -p "$MHPID" 2>/dev/null | tr -d ' ' || true) # tolerate: 同上
  echo "⏳ [check-all] 整机互斥等锁——前跑在途 holder pid=[${MHOLDER:-?}]（票#53534 整机串；锁龄=${MLOCK_AGE:-?}s，阻塞上界 7200s）" >&2
  oe_lock "check_all 整机互斥等锁 holder=[${MHOLDER:-?}] 锁龄=${MLOCK_AGE:-?}s"
  if ! flock -w 7200 6; then
    oe_lock "check_all 整机互斥等锁超时 holder=[${MHOLDER:-?}] 锁龄=${MLOCK_AGE:-?}s"
    fail "整机互斥锁等锁超时 7200s——holder pid=[${MHOLDER:-?}]；前跑在途过或锁泄漏,ps核查后重试"
  fi
  oe_lock "check_all 整机互斥锁到手（前跑已退续跑）"
  echo "✅ [check-all] 整机互斥锁到手（前跑已退）——续跑" >&2
fi
fi # CHECK_ALL_MACHINE_LOCK=1 回退档收口（缺省跳过整机串行）

exec 9>"$LOCK"
if ! flock -n 9 2>/dev/null; then
  HOLDER=$(fuser "$LOCK" 2>/dev/null | tr -s ' ' '\n' | grep -v "^$$\$" | head -3 | tr '\n' ' ' || true) # tolerate: fuser 败/空集=holder 未知如实报 ?
  HPID=$(printf '%s' "$HOLDER" | awk '{print $1}') # tolerate: holder 空集=?——etimes 取空落 ? 如实报
  LOCK_AGE=$(ps -o etimes= -p "$HPID" 2>/dev/null | tr -d ' ' || true) # tolerate: holder 已退/ps 败=空串落 ?
  echo "⏳ [check-all] 等锁——另一跑在途 holder pid=[${HOLDER:-?}]（锁=$LOCK；阻塞等锁上界 1800s，超时 fail 不假绿）" >&2
  oe_lock "check_all 等锁 key=${TOPKEY} holder=[${HOLDER:-?}] 锁龄=${LOCK_AGE:-?}s"
  if ! flock -w 1800 9; then
    oe_lock "check_all 等锁超时 key=${TOPKEY} holder=[${HOLDER:-?}] 锁龄=${LOCK_AGE:-?}s"
    fail "等锁超时 1800s——holder pid=[${HOLDER:-?}]（锁=$LOCK）；前跑仍在途或锁泄漏，ps 核查后重试"
  fi
  oe_lock "check_all 锁到手 key=${TOPKEY}（前跑已退续跑）"
  echo "✅ [check-all] 锁到手（前跑已退）——续跑" >&2
fi
# 同SHA戳域串行闸（纪元3根修——跨树同SHA并发跑互抹戳实证 2026-11-09）:
# TOPKEY锁按树串行(缓存域),戳域按SHA全局串行(公共gitdir同域)。
# 锁内复用:前跑同SHA已绿=同码同结果→命中即退不重跑;
# 强重跑留径 CHECK_ALL_FORCE=1(重验env/闸自身)。
STAMP_LOCK="/tmp/o-check-green-$(git rev-parse HEAD).lock"
# fd7 持戳域锁——fd8 是 testdb_lease 持锁 fd(同 shell source 径),
# fd8 旧用在此=租约 exec 8>> 重定向顶掉戳域锁 OFD→flock 静默释,
# 同SHA并发在 go test 窗内互抹 .mode/残戳=本锁要修的病灶复活
# (票#24623 审计抓出)。fd 谱:9=TOPKEY树锁/7=SHA戳域锁/8=DB租约/
# 10=全局谱锁——各司其域不互顶。
exec 7>"$STAMP_LOCK"
if ! flock -n 7 2>/dev/null; then
  echo "⏳ [check-all] 同SHA戳域等锁——前跑在途,候其绿戳(上界2400s)" >&2
  flock -w 2400 7 || fail "同SHA戳域锁等锁超时2400s——前跑在途过或锁泄漏,ps核查后重试"
fi
# 戳复用先证净树（升件#99979）：测面=已提交面∪porcelain 面——
# 脏树时旧同SHA戳不能推出当前工作树已验证；CHECK_ALL_DIRTY_OK=1
# 也只许重跑后盖 dirty-ok 戳，不许复用净树旧戳绕过显式放行语义。
DIRTY_NOW=$(verify_exec git status --porcelain 2>/dev/null) || fail "工作树态读败（git status --porcelain）——戳复用净树前提不可证，fail-closed"
if [ -n "$DIRTY_NOW" ] && [ "${CHECK_ALL_DIRTY_OK:-0}" != "1" ]; then
  fail "工作树脏（git status --porcelain 非空）——同SHA戳复用前提不成立；先 commit/stash，或 CHECK_ALL_DIRTY_OK=1 显式放行后重跑"
fi
if [ -f "$STAMP" ] && [ "${CHECK_ALL_FORCE:-0}" != "1" ] && [ -z "$DIRTY_NOW" ]; then
  echo "✅ [check-all] 同SHA绿戳已在且工作树净（porcelain 为空）——复用不重跑；强重跑 CHECK_ALL_FORCE=1" >&2
  exit 0
fi
rm -f "$STAMP" "$STAMP.mode" "$STAMP.deferred"   # 戳域锁内毁旧戳/延后标（含 mode 痕）——中途败不留残戳；并发互抹已随锁根修

# 提案-check_all甩OCI：OCI 面 SG 内容凭据窄（隧道键 restrict 仅 15433）——
# 本闸延后到本盒 accept 补跑同 sha 树（绿才落戳；延后跑本身不落戳，
# 故本环境不可用于绕闸产戳）。本地部署树正常跑不设此 env=全量。
# O-70180：闸段整体落 fd 已关子壳——子件及其后代结构性零验证锁 fd
# （孤儿/逃逸件不持锁=泄漏面根除；取证底座见 verify_guard.sh 头注）。
# BRIDGE_DEFERRED 为父壳态须壳外交——延后判定前置赋值，壳内只读。
if [ "${CHECK_ALL_DEFER_BRIDGE:-}" = 1 ]; then
  BRIDGE_DEFERRED=1
fi
# O-70280 件④：bridge-audit 与测试段并置（墙钟根修）——桥域对账=只读
# SSH 实查（SG/OCI SELECT/pg_trigger/env 对拍，固定 ~250s），与 testdb/
# go test 零共享面。旧序串行=全谱墙钟 test+bridge 相加（testdb IO 根修后
# test≈420s 仍被 250s 固定税压过 8min 线）；本件把 bridge 放后台（fd
# 6..15 全关，同免疫子壳纪律），测试段跑毕后于盖戳前 wait——审计语义
# 零变，失败仍 fail-closed，墙钟=max(test,bridge)+恒件。偶发败=测试段
# 白跑一次（正确性优先于吞吐；bridge 传输层自带退避重试）。
BRIDGE_PID=""; BRIDGE_LOG=""
if [ "$BRIDGE_DEFERRED" != 1 ] && [ "$FAST" != 1 ]; then
  BRIDGE_LOG=$(mktemp /tmp/o-checkall-bridge-XXXXXX.log) || fail "bridge-audit 日志 mktemp 败"
  (
    exec 6>&- 7>&- 8>&- 9>&- 10>&- 11>&- 12>&- 13>&- 14>&- 15>&-
    _bt0=$(date +%s)
    bash scripts/check_bridge_registry.sh
    _brc=$?
    printf 'bridge-audit(并行)\t%s\n' "$(( $(date +%s) - _bt0 ))" >> "$STEP_TSV"
    exit "$_brc"
  ) >"$BRIDGE_LOG" 2>&1 &
  BRIDGE_PID=$!
fi
(
  exec 6>&- 7>&- 8>&- 9>&- 10>&- 11>&- 12>&- 13>&- 14>&- 15>&-
  step "go build";    go build ./...                              || fail "go build 红"
  step "go vet";      go vet ./...                                || fail "go vet 红"
  step "import 方向"; bash scripts/check_import_direction.sh      || fail "import 门禁红"
  step "gofmt"
  UNFMT=$(gofmt -l . 2>/dev/null || true)
  [ -z "$UNFMT" ] || fail "gofmt 未格式件: $UNFMT"
  step "env-reads";   bash scripts/check-env-reads.sh             || fail "env 门禁红"
  step "immune";      bash scripts/check_immune.sh                || fail "免疫件闸红"
  step "hardcode";    bash scripts/check_hardcode.sh              || fail "硬编码普查闸红"
  step "rejects";     bash scripts/check_rejects_keys.sh          || fail "rejects 键红"
  step "config-write-domain"; bash scripts/check_config_write_domain.sh || fail "config 写域闸红"
  step "migrations";  bash scripts/check_migrations.sh            || fail "迁移机检红"
  step "trigger-vocab"; bash scripts/check_trigger_vocab.sh       || fail "触发词谱对拍闸红"
  step "surface-lifecycle"; bash scripts/check_surface_lifecycle.sh || fail "积面出生闸红"
  if [ "$BRIDGE_DEFERRED" = 1 ]; then
    step "bridge-audit"
    echo "⏸ [check-all] bridge-audit 延后（CHECK_ALL_DEFER_BRIDGE=1——本机无 SG 内容面凭据；本盒 accept 补跑后方落戳）" >&2
  fi
  step "tolerate-report"; bash scripts/check_tolerate_report.sh      || fail "容错必报 lint 红"
  step "ops-chain";   bash scripts/check_ops_chain.sh                || fail "ops 账链闸红"
  step "testdb-isolation"; bash scripts/check_testdb_isolation.sh    || fail "测试PG隔离对拍闸红（O-100014②）"
  step "resident-units"; bash scripts/check_resident_units.sh        || fail "常驻件登记对拍闸红"
  step "unit-execbit"; bash scripts/check_unit_execbit.sh              || fail "ExecStart 执行位对拍闸红（O-100012②）"
  step "ops-writepath"; bash scripts/check_ops_event_writepath.sh   || fail "升件写径白名单闸红"
  step "queue-birth"; bash scripts/check_queue_birth.sh              || fail "消费面出生闸红"
  step "funnel-census"; bash scripts/check_funnel_census.sh          || fail "家族普查闸红"
  step "claim-sync"; bash scripts/check_claim_sync.sh                || fail "claim面同步对拍闸红（O-53498）"
  # 子壳收口补末步耗时——_SPREV/_ST0 为壳内态父壳不可见，各 step()
  # 已把前步落 TSV，本行只结 funnel-census 悬账（原径由测试段首个
  # step() 顺带结算——子壳化后须显式收；顺带修正原归并口径：
  # 该行原吸 MODE 判定+等槽+租约时长入 funnel 名下，今归纯闸时）。
  [ -n "$_SPREV" ] && printf '%s\t%s\n' "$_SPREV" "$(( $(date +%s) - _ST0 ))" >> "$STEP_TSV"
) || exit $?
# 测谱分级（T-0409 刀②+④；T-0433 二期插 merge-scoped 档）：变更面=
# 已提交面（merge-base...HEAD）∪工作树面（status --porcelain 含
# untracked），与 docs-only 豁免同径收集不复制判据。五档——
#   docs-only：变更面全中白名单（docs/**、*.md 任意层、skills/**）→
#     免 go test 段（业主令 2026-10-31 既有语义不动）；
#   script-light（O-70110 件②——原 scripts-sh 档推广：业主令「转得太慢
#     销不及全积压」根修，docs-only 快道推广到全中性面）：变更面=
#     docs白名单∪Go 测试面零耦合中性件全域（*.sh/*.py 全域、
#     scripts/**非码件）→
#     免 go test 段——Go 对该面零耦合实证（scripts/ 在 Go 侧仅存注释+
#     tsv 数据面引用无 exec/embed 读面；*.py Go 不消费），测面=
#     变更脚本件逐件语法检+.sh→*_test.sh/.py→*_test.py 同名桩谱
#     （无桩件 INFO 在案不硬闸）；未知型（go.mod/sum/work、testdata/**、
#     Dockerfile、yaml/json 等）仍落 full fail-safe——testdata 系
#     go test 实读面不可豁；
#   scoped：变更面=.go+docs/infra（无 mig/proto）→「变更包+反向
#     依赖闭包+恒测册」定向谱（T-0409 语义零回归）；
#   merge-scoped（T-0433）：变更面=.go+migrations/*.sql+proto/*+
#     安全基建件（scripts/**、.github/**）→同 scoped 谱+迁移附加
#     种子 pgstore+proto 附加种子 internal/gen/<dir> 映射包+
#     buf build proto 闸——码迁件免全谱（merge 场景实证病灶）；
#   full：变更面含任何清单外码件（go.mod/sum、web/、Dockerfile、
#     yaml/json、tools 非 go 等）或包映射/闭包/恒测册展开任一步
#     不确定→回退全谱 fail-safe 不 fail-open。
# CHECK_ALL_FORCE_FULL=1 无条件全谱；merge-base/命令败 fail-closed
# 走全谱。戳旁 .mode 四档留痕（scoped/merge-scoped 附实测包集清单
# ——T-0397 三档审裁读戳面同形）。分档判定本体抽件
# scripts/check_all_scope.sh（工单#25798——变更样本可测；恒测册=
# 现册∪cmd/core 实算依赖闭包，判据逐字同原内联块）。
MODE=full; NCOM=0; NWT=0; MB=""; TEST_PKGS=""
if [ "${CHECK_ALL_FORCE_FULL:-}" != "1" ]; then
  MB=$(verify_exec git merge-base HEAD origin/master 2>/dev/null) \
    || MB=$(verify_exec git merge-base HEAD master 2>/dev/null) \
    || MB=$(verify_exec git rev-parse --verify HEAD~1 2>/dev/null) || MB=""
  if [ -n "$MB" ] \
    && CFILES=$(verify_exec git diff --name-only "$MB"...HEAD 2>/dev/null) \
    && WLIST=$(verify_exec git status --porcelain 2>/dev/null); then
    # 净路径集=已提交面∪工作树面（porcelain 前 3 列状态剥除；rename 取新名）
    CHANGED=$( { printf '%s\n' "$CFILES"
                printf '%s\n' "$WLIST" | while IFS= read -r l; do
                  [ -n "$l" ] || continue
                  p=${l:3}
                  [[ "$p" == *" -> "* ]] && p=${p##* -> }
                  printf '%s\n' "$p"
                done; } | grep -v '^$' | sort -u ) # tolerate: 空集=零变更合法径
    NCOM=$(printf '%s\n' "$CFILES" | grep -c . || true) # tolerate: 空集=零已提交变更合法径
    NWT=$(printf '%s\n' "$WLIST" | grep -c . || true)  # tolerate: 空集=净工作树合法径
    # 测谱分档判定抽件 check_all_scope.sh（工单#25798——判据逐字同原
    # 内联块；抽出=变更样本可测，check_all_scope_test.sh 直接喂路径集）。
    # 输出 MODE/TEST_PKGS 两行；判定件缺席/输出异常=MODE 空→case 兜 full。
    SCOPE_RES=$(printf '%s\n' "$CHANGED" | verify_exec bash scripts/check_all_scope.sh) || SCOPE_RES=""
    MODE=$(printf '%s\n' "$SCOPE_RES" | sed -n 's/^MODE=//p' | head -1)
    TEST_PKGS=$(printf '%s\n' "$SCOPE_RES" | sed -n 's/^TEST_PKGS=//p')
    case "$MODE" in docs-only|script-light|scoped|merge-scoped|full) ;; *) MODE=full; TEST_PKGS="";; esac
  fi
fi
# O-70680 --fast 测试面降档：full 类变更面（go.mod/web/Dockerfile 等
# scope 判不准集）→变更 .go 目录包集定向测（无闭包/恒测册——工树
# 快检只证码安全，落地全谱判据归 landpipe/land_queue verify 本件
# 自动分档重跑）；零 .go 变更面=免测留痕（静态闸已全跑）。scoped/
# merge-scoped 档 TEST_PKGS 照用不降——恒测册本就是 scoped 谱定义件。
# CHANGED 空集=scope 未跑（FORCE_FULL/无 merge-base/判定兜底）——
# 不降档退全谱过验（过验非欠账；快检只许降 scope 实算出全档的面）。
if [ "$FAST" = 1 ] && [ "$MODE" = full ] && [ -n "${CHANGED:-}" ]; then
  FP=$(printf '%s\n' "${CHANGED:-}" | grep '\.go$' | xargs -r -n1 dirname 2>/dev/null \
       | sort -u | while IFS= read -r d; do go list "./$d" 2>/dev/null; done \
       | sort -u | tr '\n' ' ' || true) # tolerate: go list 败=该目录滤除——快检尽力面非判据面
  if [ -n "$FP" ]; then
    MODE=fast-scoped; TEST_PKGS="$FP"
  else
    MODE=fast-nogo; TEST_PKGS=""
  fi
fi

# 坑处置（条目 pipefail-grep-q-early-exit-false-negative）：pipefail
# 下 producer|grep -q 早退收 SIGPIPE=141 假阴——docker ps 先收变量
# 再 herestring 判，两处消费面同式。
PG_NAMES=$(verify_exec docker ps --format '{{.Names}}' 2>/dev/null || true) # tolerate: docker 缺席/查询败=按无 test PG 处理（DSN 不注入）

# O-69600 件②：go test 段单槽互斥→N 槽信号量（/tmp/o-checktest-slot-*.lock，
# scripts/checktest_slot.sh）——#24623 全局串的资源约束实为「5端口×-p12
# =60测试二进制抢 CPU/IO→pgx 超时」，N=2 槽=24 二进制对 12 核 IO 主导
# 谱可承受（实测见 docs/运维/O-69600-pipeline-throughput.md）；testdb
# 租约 5 端口池天然 ≥槽数，schema 隔离不变。语义保留：①先拿槽再租
# 端口防持港等锁+持锁等港循环死锁；②等锁可观测 oe_lock 同形；③上界
# O_CHECKTEST_GLOBAL_WAIT 缺省 5400s 超时 fail 报 holder 不假绿；
# ④docs-only/script-light 不占槽；⑤失败隔离=槽独立 OFD 一路崩只放本槽。
# fd6 整机锁已退役（见上段）——非测试段并行面=文件扫/只读 prod 查询。
# O-70110 件⑤：车间量表武装点=分档判定毕（戳复用/等锁超时/闸前亡
# 不产行——非验证工消耗不占车间账；fail() 各径仍经 EXIT 发射 rc=1
# 行——败跑烧车道同样计吞吐/占用，不虚构全绿）。
GAUGE_ARM=1
CHECKTEST_SLOT_HELD=""; CHECKTEST_SLOT_FD=""; CHECKTEST_SLOT_WAITED=0
SLOT_T0=0; SLOT_HELD_T0=0; SLOT_WAIT_S=0
if [ "$MODE" != "docs-only" ] && [ "$MODE" != "script-light" ]; then
  source "$(pwd -P)/scripts/checktest_slot.sh"
  CHECKTEST_SLOT_WAIT_CB=oe_lock
  SLOT_T0=$(date +%s)
  if ! checktest_slots_acquire; then
    oe_lock "check_all go test 槽位等锁超时 ${CHECKTEST_SLOT_WAIT:-5400}s holders=[$(checktest_slots_busy_report)]"
    fail "go test 槽位等锁超时 ${CHECKTEST_SLOT_WAIT:-5400}s——holders=[$(checktest_slots_busy_report)]（槽=${CHECKTEST_SLOTS}）；前谱仍在途或锁泄漏，ps 核查后重试"
  fi
  SLOT_WAIT_S=$(( $(date +%s) - SLOT_T0 ))
  SLOT_HELD_T0=$(date +%s)
  if [ "${CHECKTEST_SLOT_WAITED:-0}" = "1" ]; then
    oe_lock "check_all go test 槽位到手 $(basename "$CHECKTEST_SLOT_HELD")（前谱已退续跑）"
    echo "✅ [check-all] go test 槽位到手 $(basename "$CHECKTEST_SLOT_HELD")（前谱已退）——续跑" >&2
  fi
fi

# T-0435 件②：测试库租约——非 docs-only 才占库（字母族池化独占领取，
# DSN 注入与租约同源禁租A注B；池空不猜不占 skip 径；详见 testdb_lease.sh 头注）。
# 老双注入块（grep -q herestring 判 5434 直注）在此归并入租约件单点。
if [ "$MODE" != "docs-only" ] && [ "$MODE" != "script-light" ]; then
  source "$(pwd -P)/scripts/testdb_lease.sh"
  testdb_lease_acquire "$PG_NAMES" || fail "测试库租约败——见上方 holder 行"
fi

# T-0435 件③：go test 红转判定——超时败（panic: test timed out）且栈卡
# DB（jackc/pgx 帧）→$STAMP.mode 附 env-contention 标（假红可区分于码红，
# 审裁读戳面 T-0397 同形；不禁真超时断言——非 pgx 栈的超时不标）。
# 输出经 tee 全吞落盘（KB pipefail-grep-q 修法②同形：下游不早退上游 rc
# 真传；标判 grep 走文件输入无管道无 SIGPIPE 雷）。
# O-70280 件③：go test 包并行度复校——testdb 持久性税+磁盘数据目录 IO
# 拆除后，-p 按 CPU 核数显式复校（Go 缺省=GOMAXPROCS，GOMAXPROCS env 漂移
# 会静默改并行度；显式 -p 钉住=同机同谱可比）。槽语义正交：槽管并行谱数
# （checktest_slot.sh），-p 管单谱内并行测试二进制数。O_CHECKTEST_GO_PARALLEL
# 应急/基准可覆写，钳 [1,64]。
_go_cores=$(nproc 2>/dev/null || echo 4) # tolerate: nproc 败=保守 4（并行度属吞吐面非正确性面）
GO_TEST_PARALLEL="${O_CHECKTEST_GO_PARALLEL:-$_go_cores}"
case "$GO_TEST_PARALLEL" in ''|*[!0-9]*) GO_TEST_PARALLEL=1 ;; esac
[ "$GO_TEST_PARALLEL" -lt 1 ] && GO_TEST_PARALLEL=1
[ "$GO_TEST_PARALLEL" -gt 64 ] && GO_TEST_PARALLEL=64

run_go_test() { # $1=fail-msg $2..=go test 参数（包集/./...）
  local msg="$1" out rc=0
  shift # fail-msg 出参数表——go test 实参从 $2 起（混入=malformed import path 假红）
  out=$(mktemp) || fail "mktemp 败——测试输出无处落"
  # O-70180：verify_exec 关域 fd6..15 全谱——租约/槽/戳/树/整机锁
  # 子件结构性不持（原显式关域 7/8/11..15 为其子集，6/9/10 同补）；
  # tee 同径——管道右端孤儿不持锁。
  # O-70280：-p 显式钉 CPU 核数并行度（见上段钳位注释）。
  verify_exec go test "$@" -p "$GO_TEST_PARALLEL" -timeout=1800s 2>&1 | verify_exec tee "$out" >&2 || rc=$?
  if [ "$rc" -ne 0 ]; then
    if grep -q 'panic: test timed out' "$out" && grep -q 'jackc/pgx' "$out"; then
      printf 'env-contention\n' >> "$STAMP.mode"
      echo "⚠️ [check-all] env-contention：go test 超时且栈卡 DB（pgx 帧）——假红标已附 .mode（重跑处置；DB 归属争议时对上方 testdb-lease 行）" >&2
    fi
    rm -f "$out"
    fail "$msg"
  fi
  # O-70260 件④：ledger 测试耗时进量表面——go test ok 行逐包耗时
  # 抽取落 ops_event（setup 税复发先于 1800s 超时可见；cached 行
  # 无实测耗时剔除如实记）。写败静默退同 _checkall_gauge 律。
  _ldur=$(grep -E '^ok[[:space:]]+o/internal/ledger.*[0-9.]+s[[:space:]]*$' "$out" \
    | sed -E 's#^ok[[:space:]]+(o/internal/ledger[^[:space:]]*)[[:space:]]+([0-9.]+)s.*#\1=\2s#' \
    | tr '\n' ' ')
  if [ -n "$_ldur" ]; then
    _ldsn=$(grep '^FIN_PG_DSN=' /opt/o-research/env 2>/dev/null | cut -d= -f2- | tr -d '"')
    [ -n "$_ldsn" ] && verify_exec psql "$_ldsn" -qAt -c \
      "INSERT INTO ops_event(seat,event,ticket,note) VALUES('跑席','量表','ledger_test_dur','${_ldur}')" \
      >/dev/null 2>&1 || true # tolerate: 量表行写败不阻断——审计件非硬闸
  fi
  rm -f "$out"
}

TEST_T0=$(date +%s) # O-70110 件⑤：验证段墙钟（分档判定→戳写前）
if [ "$MODE" = docs-only ]; then
  echo "── go test 全谱：docs-only 豁免跳过——已提交面 ${NCOM} 件+工作树面 ${NWT} 件全中白名单（docs/**、*.md、skills/**），merge-base=$MB；CHECK_ALL_FORCE_FULL=1 压过" >&2
  echo "docs-only" > "$STAMP.mode"
  step "go test 豁免 docs-only"
elif [ "$MODE" = "script-light" ]; then
  # script-light 档（O-70110 件②——Go 测试面零耦合中性件全域：*.sh/
  # *.py/scripts非码；测面=变更脚本件逐件
  # 语法检+同名桩谱——.sh→bash -n+*_test.sh，.py→ast.parse+*_test.py；
  # 无桩件 INFO 在案不硬闸；scripts 非脚本件无本地测面
  # 如实记 notest 不虚构覆盖）。
  echo "script-light" > "$STAMP.mode"
  step "script-light 桩谱"
  SH_FAIL=0; SH_RUN=0; SH_NOTEST=""
  while IFS= read -r f; do
    [ -n "$f" ] || continue
    [ -f "$f" ] || continue # 删除件无语法可检——删脚本不得反被已删文件卡红
    case "$f" in
      *.sh)
        if ! verify_exec bash -n "$f" 2>/dev/null; then
          echo "FAIL bash -n $f——语法破" >&2; SH_FAIL=1; continue
        fi
        base=${f%.sh}; stubhit=0
        for t in "${base}_test.sh" ${base}_*_test.sh; do
          [ -f "$t" ] || continue
          stubhit=1
          if verify_exec bash "$t" >/dev/null 2>&1; then
            SH_RUN=$((SH_RUN+1))
          else
            echo "FAIL 桩测 $t——$f 配套件红" >&2; SH_FAIL=1
          fi
        done
        [ "$stubhit" = 1 ] || SH_NOTEST="${SH_NOTEST} $f"
        ;;
      *.py)
        # ast.parse 语法检——py_compile 会写 __pycache__ 毒化工作树
        # （戳键=HEAD 面脏树拒盖戳同坑防），纯 parse 零落盘。
        if ! verify_exec python3 -c 'import ast,sys; ast.parse(open(sys.argv[1]).read())' "$f" 2>/dev/null; then
          echo "FAIL py ast.parse $f——语法破" >&2; SH_FAIL=1; continue
        fi
        base=${f%.py}; stubhit=0
        for t in "${base}_test.py" ${base}_*_test.py; do
          [ -f "$t" ] || continue
          stubhit=1
          if verify_exec python3 "$t" >/dev/null 2>&1; then
            SH_RUN=$((SH_RUN+1))
          else
            echo "FAIL 桩测 $t——$f 配套件红" >&2; SH_FAIL=1
          fi
        done
        [ "$stubhit" = 1 ] || SH_NOTEST="${SH_NOTEST} $f"
        ;;
      docs/*|skills/*|*.md) continue ;; # docs 桶件混入 light 面——非脚本件不记 notest 噪音
      *) SH_NOTEST="${SH_NOTEST} $f" ;; # scripts 非脚本件——无本地测面如实记
    esac
  done <<< "${CHANGED:-}"
  [ -n "$SH_NOTEST" ] && echo "ℹ️ [check-all] script-light 无桩件:${SH_NOTEST}——语法检已过（补 *_test.{sh,py} 归各件票面）" >&2
  [ "$SH_FAIL" = 0 ] || fail "script-light 面红——语法/桩测见上"
  echo "── go test：script-light 豁免跳过——变更面全中 Go 零耦合中性件（*.sh/*.py/scripts非码）；语法检+桩测 ${SH_RUN} 件绿；CHECK_ALL_FORCE_FULL=1 压过" >&2
elif [ "$MODE" = scoped ] || [ "$MODE" = merge-scoped ] || [ "$MODE" = fast-scoped ]; then
  echo "── go test：$MODE 定向谱——变更包+反向依赖闭包+恒测册（risk/ledger/trading/guard/lifecycle+cmd/core依赖闭包）$( [ "$MODE" = merge-scoped ] && echo '+迁移pgstore/proto-gen附加种子' )$( [ "$MODE" = fast-scoped ] && echo '（--fast 变更目录包集——工树快检非落地判据）' )；包集: $TEST_PKGS" >&2
  { echo "$MODE"; printf '%s\n' $TEST_PKGS; } > "$STAMP.mode"
  step "go test $MODE"
  run_go_test "go test 红（$MODE）" $TEST_PKGS
elif [ "$MODE" = fast-nogo ]; then
  # --fast full 类变更面零 .go 目录——免测留痕（静态闸全件已跑；
  # 全谱判据归落地 verify 本件自动分档重跑，工树快检不冒充）。
  echo "── go test：fast-nogo 豁免——full 类变更面无 .go 目录包可定向；静态闸全件已过，落地 verify 照跑全谱" >&2
  echo "fast-nogo" > "$STAMP.mode"
  step "go test 豁免 fast-nogo"
else
  echo "full" > "$STAMP.mode"
  step "go test 全谱"
  # T-0212：去 -count=1 放行 Go 测试缓存——同 tree 复测近零本（业主令：全量
  # uncached 25-40min/次太贵）。缓存键=文件+依赖指纹非 git 态——外部依赖型
  # （真实 PG/venue）陈判窗口钦定放行（CI 服务端仍全谱 uncached 兜真伪）。
  run_go_test "go test 红" ./...
fi
TEST_T1=$(date +%s)
# 收口末段步耗时——各分档支 step() 已落位（docs-only/script-light/
# scoped/merge-scoped/full 皆有名），戳写/脏树检耗时不入画像。
[ -n "$_SPREV" ] && printf '%s\t%s\n' "$_SPREV" "$((TEST_T1 - _ST0))" >> "$STEP_TSV"; _SPREV=""

# O-70280 件④：桥域审计收口——后台 bridge 与测试段并置，此处 wait 取真
# rc 后才许盖戳（fail-closed 与旧串行序等价；整段日志在此再现，败=测试
# 白跑一次但绝无假绿）。BRIDGE_DEFERRED=1 时无后台件，此段空过。
if [ -n "$BRIDGE_PID" ]; then
  echo "── bridge-audit 收口（与测试段并置）" >&2
  if ! wait "$BRIDGE_PID"; then
    cat "$BRIDGE_LOG" >&2
    rm -f "$BRIDGE_LOG"
    fail "桥域对账闸红（后台 bridge-audit）"
  fi
  cat "$BRIDGE_LOG" >&2
  rm -f "$BRIDGE_LOG"
  BRIDGE_PID=""
fi

# 戳键=HEAD sha 而测面=工作树（已提交面∪porcelain 面）——脏树盖戳=
# 「未验证的 HEAD commit」获绿戳可推可发（审计 audit_deploy_dirty_stamp
# RED 锚：pre-push/mirror_push→deploy_at_sha 链直通破件上线）。戳写点前
# porcelain 非空→拒落；CHECK_ALL_DIRTY_OK=1 显式放行+mode 附记留痕。
if [ -n "$(verify_exec git status --porcelain 2>/dev/null)" ]; then
  if [ "${CHECK_ALL_DIRTY_OK:-0}" = "1" ]; then
    echo "⚠️ [check-all] 工作树脏（porcelain 非空）——CHECK_ALL_DIRTY_OK=1 显式放行，戳面含未提交件（mode 附记 dirty-ok）" >&2
    printf 'dirty-ok\n' >> "$STAMP.mode"
  else
    fail "工作树脏（git status --porcelain 非空）——戳键=HEAD sha 而测面含未提交件，拒盖戳；先 commit/stash 或 CHECK_ALL_DIRTY_OK=1 显式放行"
  fi
fi

if [ "$BRIDGE_DEFERRED" = 1 ]; then
  printf 'bridge-audit-deferred\n' > "$STAMP.deferred"
  echo "⏸ [check-all] 全链绿（bridge-audit 延后未验）——不落 check-green 戳；本盒 accept 补跑该闸绿后落" >&2
  exit 0
fi
date -Is > "$STAMP.tmp.$$" && mv -f "$STAMP.tmp.$$" "$STAMP"   # 原子发布——tmp写毕rename,mirror_push/pre-push 永不见半戳
# 事件触发单文件：o-green-stamp.path 改盯此件 PathChanged。戳本体持久存在
# （pre-push 证据）不能作 Exists 触发面，否则几千旧戳恒真=10s环路。
printf '%s %s\n' "$(git rev-parse HEAD)" "$(date -Is)" > "$GITDIR/check-green-trigger"
echo "✅ [check-all] 全链绿（mode=$MODE）——戳落 $STAMP" >&2
