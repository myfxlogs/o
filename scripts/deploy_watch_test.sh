#!/usr/bin/env bash
# deploy_watch_test.sh —— o-core 换件部署窗+源码树 reconcile 桩测
# （工单#25760/O-51896 验收）：桩 psql/ssh/rsync/go + 本地 bare origin+
# clone——真 deploy_watch.sh+真 deploy_tree_sync.sh 拷入夹具跑。
# 七态：①窗外谱系证内→入窗队列不换 ②窗内→照换 ③谱系证空→水位跳部署
# 不回归 ④水位在案→跳部署 ⑤越窗未放→升件 ⑥跨午夜窗判据 ⑦窗配置非法
# →fail-closed 不换钱径+升件。O-51896 增六案：script-only clean diff→
# tree-sync+水位落零换件；同 HEAD 二拍水位在案零重复 rsync；mixed diff
# 窗外仍先 sync；锁持/CI待闸 early-exit 仍先 sync；sync 败升件+无水+
# 退避+恢复；脏树 tracked 修改不泄漏。桩 deploy_image 只在换件时落痕
# （CALL_LOG），桩 rsync 映 dest→T_SYNC_DEST 本地树真拷供内容断言。
# 用法：bash scripts/deploy_watch_test.sh
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
DW="$HERE/deploy_watch.sh"
T=$(mktemp -d /tmp/dw-test-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

# ── 桩件铺装 ──
mkdir -p "$T/bin"
cat > "$T/bin/psql" <<'EOF'
#!/usr/bin/env bash
# psql 桩：按 -c SQL 词面应答；查询全落 PSQL_LOG 供断言。
# INSERT 走词法级校验（工单#29766）：剥合法串字面量后剩余裸词
# 只许 INSERT 结构词表——note 内嵌未转义 ' 会截断字面量产裸词
# （conclusion='failure'→failure 裸词）=真 psql 同款语法错→rc1
# 不落 PSQL_OK；''转义对合法不产裸词→落 PSQL_OK=「行落账」断言面。
# 引号计数偶/奇判不可信（嵌入引号恒成对——病灶恰在位置不在数量）。
# T_HB_FAIL=1 心跳写败径不变。-qAt 标志区分 esc() 主径（无）与
# escalate.sh 径（有）——T_ESC_PRI_FAIL 注败只咬主径,FB_FAIL_SCOPE 咬指定
# scope 的 escalate 径 INSERT;败件 rc1 不落 PSQL_OK=「行未落账」。
# 升件 dedup/pending 改有态——按 PSQL_OK 已落行应答（esc 兜底/自审案要
# 「写成败有后果」桩——静态 echo 0 验不出径差）。
sql=""; prev=""; qat=0; scp_v=""; pre_v=""; det_v=""
for a in "$@"; do
  [ "$a" = "-qAt" ] && qat=1
  [ "$prev" = "-c" ] && sql="$a"
  if [ "$prev" = "-v" ]; then
    case "$a" in
      scp=*) scp_v=${a#scp=};; prefix=*) pre_v=${a#prefix=};; detail=*) det_v=${a#detail=};;
    esac
  fi
  prev="$a"
done
# stdin 喂串径（-c 修件后 esc 双径皆走此——psql -c 不做 -v 插值病灶
# 根修）：无 -c 参时 SQL 自 stdin 到，读之与 -c 面同断言。
[ -z "$sql" ] && sql=$(cat)
pok="${PSQL_OK:-/dev/null}"
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
  INSERT*)
    if printf '%s' "$sql" | grep -q '心跳' && [ "${T_HB_FAIL:-0}" = 1 ]; then exit 1; fi
    if [ "${T_ESC_PRI_FAIL:-0}" = 1 ] && [ "$qat" = 0 ] \
      && printf '%s' "$sql" | grep -q 'esc_class,esc_scope'; then exit 1; fi
    if [ -n "${T_ESC_FB_FAIL_SCOPE:-}" ] && [ "$qat" = 1 ] \
      && printf '%s' "$sql" | grep -q ",'$T_ESC_FB_FAIL_SCOPE')"; then exit 1; fi
    stripped=$(printf '%s' "$sql" | sed -E "s/'([^']|'')*'//g")
    badbw=$(printf '%s\n' "$stripped" | tr -c 'A-Za-z_' '\n' \
      | grep -E '^[A-Za-z_]+$' | sort -u \
      | grep -vE '^(INSERT|INTO|ops_event|seat|event|ticket|note|esc_class|esc_scope|VALUES)$')
    [ -z "$badbw" ] || exit 1
    printf '%s\n' "$sql" >> "$pok"
    exit 0;;
  *deploy.ocore_window_utc*)  printf '%s\n' "${T_WIN:-19:00-21:00}";;
  *deploy.ocore_window_max_hold_h*) printf '%s\n' "${T_MAXH:-26}";;
  *hb_anchor_min*) printf '%s\n' "${T_HB_ANCHOR_MIN:-}";;
  *o-core-clean:*) printf '%s\n' "${T_CLEANWM:-}";;
  *o-tree-sync:*)
    # 水位有态（O-51896）：PSQL_OK 已落行末条 o-tree-sync:<sha> 应答——
    # 同库语义（最新成功同步 sha 驱动幂等跳），桩库即真账。
    grep -oE 'o-tree-sync:[0-9a-f]+' "$pok" 2>/dev/null | tail -1 | cut -d: -f2;;
  *deploy-oci*) : ;;
  *ocore-window\ 入窗*) printf '%s\n' "${T_QUEUED:-0}";;
  *deploy-gate*) printf '%s\n' "${T_DIRTYN:-0}";;
  *regexp_match*o-core:*) printf '%s\n' "${T_DEPLOYED:-}";;
  *SELECT\ id*o-core:*) : ;;
  *ops_esc*)
    printf '%s' "$det_v" | iconv -f UTF-8 -t UTF-8 >/dev/null 2>&1 || exit 1
    # 升件函件径（工单#30514）：deploy_watch esc() 主径用分立旗
    # -q -A -t（无整词 -qAt→qat=0）；兜底 escalate.sh 薄壳 -qAt
    # （qat=1）。T_ESC_PRI_FAIL 咬主径写败；T_ESC_FB_FAIL_SCOPE 咬
    # 兜底径指定 scope。桩按 -v 重建函件语义行（note=prefix——detail）
    # 落 PSQL_OK——esc_pending/销件消费面不变；函件内部 24h 前缀去重
    # 归真库 PG 不在桩面。
    if [ "${T_ESC_PRI_FAIL:-0}" = 1 ] && [ "$qat" = 0 ]; then exit 1; fi
    if [ -n "${T_ESC_FB_FAIL_SCOPE:-}" ] && [ "$qat" = 1 ] \
      && [ "$scp_v" = "$T_ESC_FB_FAIL_SCOPE" ]; then exit 1; fi
    # -v 值不进 SQL 文本——桩补记 scp/pre/det 到 PSQL_LOG 供断言面
    # （scope/note 内容可见性等价旧直写 INSERT 字面量面）。
    printf 'OPS_ESC scp=%s pre=%s det=%s\n' "$scp_v" "$pre_v" "$det_v" \
      >> "${PSQL_LOG:-/dev/null}"
    printf "INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope) VALUES('探测席','升件','','%s——%s','部署','%s')\n" \
      "$pre_v" "$det_v" "$scp_v" >> "$pok"
    echo 99001; exit 0;;
  *event=\'升件\'*note\ LIKE*)
    pre=$(printf '%s' "$sql" | sed -n "s/.*note LIKE '\([^']*\)%.*/\1/p")
    { [ -n "$pre" ] && grep 'VALUES' "$pok" 2>/dev/null | grep -qF "$pre"; } \
      && echo 1 || echo 0;;
  *IN*\'升件\',\'候票\',\'观测\'*esc_scope=*)
    # O-99800 三桶化 esc_pending（#99259 实证：ops_esc 分诊落候票/观测
    # 桶，event='升件' 单词判据漏计=esc缺假火）——桩面同词面应答。
    scp=$(printf '%s' "$sql" | sed -n "s/.*esc_scope='\([^']*\)'.*/\1/p")
    { grep 'VALUES' "$pok" 2>/dev/null || true; } | grep -c ",'$scp')" || true;; # tolerate: pok 首拍未建/零 VALUES 行=正常空面,吞 grep rc1 取零计数
  *event=\'升件\'*esc_scope=*)
    scp=$(printf '%s' "$sql" | sed -n "s/.*esc_scope='\([^']*\)'.*/\1/p")
    { grep 'VALUES' "$pok" 2>/dev/null || true; } | grep -c ",'$scp')" || true;; # tolerate: pok 首拍未建/零 VALUES 行=正常空面,吞 grep rc1 取零计数
  *event=\'升件\'*) echo 0;;
  *split_part*note*event=\'心跳\'*) printf '%s|%s\n' "${T_HB_LAST_STATE:-}" "${T_HB_LAST_AGE:-999999}";;
  *) : ;;
esac
exit 0
EOF
chmod +x "$T/bin/psql"
cat > "$T/bin/ssh" <<'EOF'
#!/usr/bin/env bash
# ssh 桩：缺省全败（SG 不可达面）；T_SSH_LOCK=1 只对部署锁探活应答
# 持锁——deploy_watch 锁持让位径注桩（O-51896 early-exit 案④）。
# tree-sync 面按 T_SYNC_DEST 本地 SG 替身真扫/真删：find 输出与远端
# 同形 './path'；prune 按 stdin 相对径删替身件。T_SSH_FIND_GHOST=1
# 额外报一件不存在 ghost.go，模拟并发重删/已删差集——远端 rm 是否
# 幂等由命令词面判别（无 rm -f 且件缺席=rc1，与真远端同语义）。
case "$*" in
  *"test -d /opt/o/.deploy-lock"*)
    [ "${T_SSH_LOCK:-0}" = 1 ] && exit 0 || exit 1;;
  *"find ."*)
    [ "${T_SSH_FIND_STALE:-0}" = 1 ] && { echo './stale.go'; exit 0; }
    [ -n "${T_SYNC_DEST:-}" ] || exit 1
    (cd "$T_SYNC_DEST" 2>/dev/null && find . \( -name '*.go' -o -name '*.sql' -path './migrations/*' \) -type f -not -path './internal/gen/*' 2>/dev/null) || exit 1
    [ "${T_SSH_FIND_GHOST:-0}" = 1 ] && echo './ghost.go'
    exit 0;;
  *"xargs -d"*)
    [ "${T_SSH_PRUNE_FAIL:-0}" = 1 ] && exit 1
    [ -n "${T_SYNC_DEST:-}" ] || exit 1
    missing=0
    while IFS= read -r rel; do
      [ -n "$rel" ] || continue
      if [ -e "$T_SYNC_DEST/$rel" ]; then
        rm -v -- "$T_SYNC_DEST/$rel" >/dev/null 2>&1 || exit 1
      else
        case "$*" in
          *"rm -f"*|*"rm -fv"*) : ;;
          *) missing=1;;
        esac
      fi
    done
    [ "$missing" = 0 ] || exit 1
    exit 0;;
esac
exit 1
EOF
chmod +x "$T/bin/ssh"
cat > "$T/bin/rsync" <<'EOF'
#!/usr/bin/env bash
# rsync 桩（O-51896 tree-sync 真件夹具）：调用次数落 RSYNC_LOG；
# T_RSYNC_FAIL=1 注败；--files-from=<list> 真拷 src→T_SYNC_DEST
# （目的地强制显式注入，缺失 fail-closed——本地树当 SG synced 树替身，内容级断言
# HEAD 精确同步面）。
echo rsync >> "${RSYNC_LOG:-/dev/null}"
[ "${T_RSYNC_FAIL:-0}" = 1 ] && { echo "rsync: stub fail" >&2; exit 1; }
ff=""; pos=()
for a in "$@"; do
  case "$a" in
    --files-from=*) ff=${a#--files-from=};;
    -*) ;;
    *) pos+=("$a");;
  esac
done
src=${pos[0]}; dst=${pos[1]}
# T_SYNC_DEST 缺失=夹具装配败，必须 fail-closed；严禁回退剥 host 写
# 调用机真实 /opt/o（O-51896 实证：心跳写败案漏注 T_SYNC_DEST，rsync 桩
# 把夹具 stub deploy_image/arm_faces/docs 拷进部署树=测试反向污染生产面）。
[ -n "${T_SYNC_DEST:-}" ] || { echo "rsync stub: T_SYNC_DEST missing" >&2; exit 2; }
dst="$T_SYNC_DEST"
[ -n "$ff" ] || exit 1
while IFS= read -r f; do
  [ -n "$f" ] || continue
  mkdir -p "$dst/$(dirname "$f")"
  cp "$src$f" "$dst/$f"
done < "$ff"
exit 0
EOF
chmod +x "$T/bin/rsync"
cat > "$T/bin/go" <<'EOF'
#!/usr/bin/env bash
# go list -deps 桩：cmd/core 闭包只留主件+一包（diff 落 cmd/core/ 即证内）。
# 工单O-35463④ gorun 依赖闭包面：./tools/*|./cmd/feishubridge 各回
# 「本包+internal/platform/config 共享依赖」——config 变更=全户命中
# 实证面；其余包径回落 cmd/core 答案（image_face_clean 面不变）。
for a in "$@"; do
  case "$a" in
    ./tools/*|./cmd/feishubridge)
      printf 'o/%s\no/internal/platform/config\n' "${a#./}"; exit 0;;
  esac
done
printf 'o/cmd/core\no/internal/platform/config\n'
EOF
chmod +x "$T/bin/go"
cat > "$T/bin/systemctl" <<'EOF'
#!/usr/bin/env bash
# systemctl 桩（工单O-35463④ gorun 重启面）：调用全落 SYSTEMCTL_LOG；
# is-active 应答=T_SVC_INACTIVE 名单内=inactive 余=active；
# restart=T_SVC_FAIL 名单内=rc1 否则 rc0。
echo "$*" >> "${SYSTEMCTL_LOG:-/dev/null}"
case "$1 $2" in
  "--user is-active")
    u=${3%.service}
    case " ${T_SVC_INACTIVE:-} " in *" $u "*) echo inactive;; *) echo active;; esac;;
  "--user restart")
    u=${3%.service}
    case " ${T_SVC_FAIL:-} " in *" $u "*) exit 1;; esac
    exit 0;;
esac
exit 0
EOF
chmod +x "$T/bin/systemctl"
cat > "$T/bin/gh" <<'EOF'
#!/usr/bin/env bash
# gh 桩：build-test check-runs 应答面——deploy_watch 取 --jq 后形
# 「status|conclusion|started_at」（O-68534 三段；缺省绿；T_CIV 注入
# 红/待闸态重放；T_CIV_RC=1 模拟查询败 rc≠0——O-68534 不升 pending 面）。
case "$*" in
  *check-runs*) [ "${T_CIV_RC:-0}" = 1 ] && exit 1
    printf '%s\n' "${T_CIV:-completed|success|}";;
esac
exit 0
EOF
chmod +x "$T/bin/gh"

# ── 夹具：bare origin + master 对齐 clone（真 git；脚本/stub 入 base commit）──
new_repo() {
	rm -rf "$T/o" "$T/origin.git" "$T/psql.log" "$T/psql_ok.log" "$T/calls.log" "$T/out" "$T/systemctl.log" "$T/rsync.log" "$T/sg" "$T/backoff"
	git init --bare -q "$T/origin.git"
	git init -q -b master "$T/o"
	git -C "$T/o" config user.email t@t
	git -C "$T/o" config user.name t
	git -C "$T/o" remote add origin "$T/origin.git"
	mkdir -p "$T/o/docs" "$T/o/scripts/cognition" "$T/sg"
	cp "$DW" "$T/o/scripts/deploy_watch.sh"
	# O-70730：deploy_watch source image_face_lib（证空判抽库同源件）
	cp "$HERE/image_face_lib.sh" "$T/o/scripts/image_face_lib.sh"
	# O-51896：tree-sync 面拷真件（archive/水位/退避行为即被测对象，
	# 非仿写）——rsync/ssh/psql 三外缘由桩接管。
	cp "$HERE/deploy_tree_sync.sh" "$T/o/scripts/deploy_tree_sync.sh"
	cp "$HERE/deploy_sync.sh" "$T/o/scripts/deploy_sync.sh"
	cp "$HERE/cognition/escalate.sh" "$T/o/scripts/cognition/escalate.sh"
	cat > "$T/o/scripts/arm_faces_lib.sh" <<'EOF'
arm_stale() { return 1; }
EOF
	cat > "$T/o/scripts/deploy_image.sh" <<'EOF'
#!/usr/bin/env bash
echo called >> "${CALL_LOG:-/dev/null}"
[ -z "${T_DI_OUT:-}" ] || printf '%s\n' "$T_DI_OUT"
exit "${T_DI_RC:-0}"
EOF
	echo base > "$T/o/docs/base.md"
	git -C "$T/o" add -A
	git -C "$T/o" commit -qm init
	git -C "$T/o" push -qu origin master
	BASE=$(git -C "$T/o" rev-parse --short=12 master)
}
second_commit() { # $1=path $2=content [$3=commit date ISO]
	mkdir -p "$T/o/$(dirname "$1")"
	echo "$2" > "$T/o/$1"
	git -C "$T/o" add -A
	if [ -n "${3:-}" ]; then
		GIT_AUTHOR_DATE="$3" GIT_COMMITTER_DATE="$3" git -C "$T/o" commit -qm second
	else
		git -C "$T/o" commit -qm second
	fi
	git -C "$T/o" push -qu origin master
	HEAD2=$(git -C "$T/o" rev-parse --short=12 master)
}
gorun_units() { # 工单O-35463④夹具：deploy/*.service go-run 面入仓同步 origin
	mkdir -p "$T/o/deploy"
	cat > "$T/o/deploy/o-wakebus.service" <<'EOF'
[Service]
ExecStart=/usr/local/go/bin/go run ./tools/wakebus
EOF
	cat > "$T/o/deploy/o-feishu-bridge.service" <<'EOF'
[Service]
ExecStart=/bin/bash -c 'exec /usr/local/go/bin/go run ./cmd/feishubridge'
EOF
	cat > "$T/o/deploy/o-mech.service" <<'EOF'
[Service]
ExecStart=/usr/local/go/bin/go run ./tools/mechwake
EOF
	git -C "$T/o" add -A; git -C "$T/o" commit -qm gorun-units
	git -C "$T/o" push -qu origin master
	UNITS=$(git -C "$T/o" rev-parse master)
}
gorun_ff() { # 本地回 UNITS、origin 已在变更尖 → deploy_watch ff 径
	git -C "$T/o" reset --hard -q "$UNITS"
}
run_dw() { # $1=now epoch [$2=T_WIN] [$3=T_MAXH] [$4=T_CLEANWM] [$5=T_QUEUED] [$6=T_CIV]
	( cd "$T/o" && env PATH="$T/bin:$PATH" FIN_PG_DSN=stub REPORT_ENV_FILE="$T/envfile" \
		PSQL_LOG="$T/psql.log" PSQL_OK="$T/psql_ok.log" CALL_LOG="$T/calls.log" \
		RSYNC_LOG="$T/rsync.log" T_SYNC_DEST="$T/sg" \
		O_TREE_SYNC_BACKOFF_FILE="$T/backoff" \
		O_TREE_SYNC_BACKOFF_S="${T_BACKOFF:-300}" \
		T_RSYNC_FAIL="${T_RSYNC_FAIL:-0}" T_SSH_LOCK="${T_SSH_LOCK:-0}" \
		T_HB_FAIL="${T_HB_FAIL:-0}" \
		T_SSH_FIND_STALE="${T_SSH_FIND_STALE:-0}" T_SSH_FIND_GHOST="${T_SSH_FIND_GHOST:-0}" \
		T_SSH_PRUNE_FAIL="${T_SSH_PRUNE_FAIL:-0}" \
		O_DEPLOY_NOW_EPOCH="$1" T_DEPLOYED="$BASE" \
		T_WIN="${2:-19:00-21:00}" T_MAXH="${3:-26}" \
		T_CLEANWM="${4:-}" T_QUEUED="${5:-0}" T_DIRTYN="${T_DIRTYN:-0}" \
		T_CIV="${6:-completed|success|}" T_CIV_RC="${T_CIV_RC:-0}" \
		T_DI_OUT="${T_DI_OUT:-}" T_DI_RC="${T_DI_RC:-0}" \
		T_ESC_PRI_FAIL="${T_ESC_PRI_FAIL:-0}" \
		T_ESC_FB_FAIL_SCOPE="${T_ESC_FB_FAIL_SCOPE:-}" \
		T_HB_LAST_STATE="${T_HB_LAST_STATE:-}" T_HB_LAST_AGE="${T_HB_LAST_AGE:-999999}" \
		T_HB_ANCHOR_MIN="${T_HB_ANCHOR_MIN:-}" \
		SYSTEMCTL_LOG="$T/systemctl.log" \
		T_SVC_INACTIVE="${T_SVC_INACTIVE:-}" T_SVC_FAIL="${T_SVC_FAIL:-}" \
		bash scripts/deploy_watch.sh >"$T/out" 2>&1 )
}
now_of() { date -u -d "$1" +%s; }
has() { grep -q "$1" "$2" 2>/dev/null; }
# envfile——escalate.sh 兜底径只读 env 文件不读 env 变量,夹具共一件。
printf 'FIN_PG_DSN=stub\n' > "$T/envfile"

# ═══ ① 窗外谱系证内 → 入窗队列，不换 ═══
echo "== ① 窗外入窗队列 =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 10:00:00')"
has 'ocore-window 入窗' "$T/psql.log" && ok "入窗队列行在账" || bad "入窗队列行缺"
[ ! -s "$T/calls.log" ] && ok "窗外未调 deploy_image" || bad "窗外竟换件"
has '窗外（窗=19:00-21:00 UTC）' "$T/out" && ok "窗外判词" || bad "窗外判词缺"

# ═══ ② 窗内 → 照换，不排队 ═══
echo "== ② 窗内照换 =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 19:30:00')"
[ -s "$T/calls.log" ] && ok "窗内调 deploy_image" || bad "窗内未换件"
has 'ocore-window 入窗' "$T/psql.log" && bad "窗内竟入窗队列" || ok "窗内不入窗队列"
has '起部署' "$T/out" && ok "窗内起部署判词" || bad "窗内起部署判词缺"

# ═══ ③ 谱系证空 → 水位跳部署不回归 ═══
echo "== ③ 谱系证空水位 =="
new_repo; second_commit docs/note.md "doc" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 10:00:00')"
has 'o-core-clean:' "$T/psql.log" && ok "o-core-clean 水位落" || bad "o-core-clean 水位缺"
[ ! -s "$T/calls.log" ] && ok "证空零换件" || bad "证空竟换件"
has 'ocore-window 入窗' "$T/psql.log" && bad "证空竟入窗队列" || ok "证空不入窗队列"
[ -s "$T/rsync.log" ] && ok "收敛段 tree-sync 先跑（谱外件归树 O-51896）" || bad "收敛段 tree-sync 缺"
has 'o-tree-sync:' "$T/psql_ok.log" && ok "o-tree-sync 水位落" || bad "o-tree-sync 水位缺"

# ═══ ④ 水位在案 → 跳部署 ═══
echo "== ④ 水位在案跳部署 =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 10:00:00')" 19:00-21:00 26 "$HEAD2"
has '谱系证空水位在案' "$T/out" && ok "水位在案判词" || bad "水位在案判词缺"
[ ! -s "$T/calls.log" ] && ok "水位在案零换件" || bad "水位在案竟换件"
[ -s "$T/rsync.log" ] && ok "水位在案径 tree-sync 先跑" || bad "水位在案径 tree-sync 缺"

# ═══ ⑤ 越窗未放 → 升件 ═══
echo "== ⑤ 越窗未放升件 =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-19T04:00:00"
run_dw "$(now_of '2026-11-20 10:00:00')"
has 'deploy_ocore_window_overdue' "$T/psql.log" && ok "越窗升件在账" || bad "越窗升件缺"
[ ! -s "$T/calls.log" ] && ok "越窗仍未换件" || bad "越窗竟换件"

# ═══ ⑥ 跨午夜窗内判据 ═══
echo "== ⑥ 跨午夜窗 =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-21 00:30:00')" 23:00-01:00
[ -s "$T/calls.log" ] && ok "跨午夜窗内照换" || bad "跨午夜窗内未换"

# ═══ ⑦ 窗配置非法 → fail-closed+升件 ═══
echo "== ⑦ 窗配置非法 =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 10:00:00')" bogus
has 'deploy_ocore_window_config' "$T/psql.log" && ok "配置非法升件在账" || bad "配置非法升件缺"
[ ! -s "$T/calls.log" ] && ok "配置非法不换钱径" || bad "配置非法竟换件"

# ═══ ⑧ 心跳面（工单#25803）：每拍写 ops_event seat=DEPLOY event=心跳 ═══
echo "== ⑧ 心跳面 =="
new_repo; second_commit docs/note.md "doc" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 10:00:00')"
has "VALUES('DEPLOY','心跳'" "$T/psql.log" && ok "心跳行落账" || bad "心跳行缺"
has "心跳 证空跳部署" "$T/psql.log" && ok "判词随行（证空跳部署）" || bad "判词随行缺"
has '心跳: 证空跳部署' "$T/out" && ok "say 心跳判词" || bad "say 心跳缺"
# 写败容忍：psql 桩 INSERT 败→脚本仍 rc0（心跳非钱径不翻部署判）
new_repo; second_commit docs/note.md "doc" "2026-11-20T03:00:00"
T_HB_FAIL=1 run_dw "$(now_of '2026-11-20 10:00:00')"; rc=$?
[ "$rc" = 0 ] && ok "心跳写败不翻部署判 rc=0" || bad "心跳写败翻判 rc=$rc"
has '心跳写败' "$T/out" && ok "写败如实报" || bad "写败静默"

# ═══ ⑨ 脏树连拍升件（工单#25903）：deploy-gate 行 45min≥2→deploy_blocked ═══
echo "== ⑨ 脏树连拍升件 =="
new_repo; second_commit docs/note.md "doc" "2026-11-20T03:00:00"
T_DIRTYN=2 run_dw "$(now_of '2026-11-20 10:00:00')"
has 'deploy_blocked' "$T/psql.log" && has '脏树连拍拒部 2 次' "$T/psql.log"   && has 'stray=' "$T/psql.log" && ok "连拍2次→deploy_blocked 载 stray" || bad "连拍升件缺/载面不全"

# ═══ ⑩ 单拍不升（连拍阈防瞬时脏误报——单拍即升被否在案）═══
echo "== ⑩ 单拍不升 =="
new_repo; second_commit docs/note.md "doc" "2026-11-20T03:00:00"
T_DIRTYN=1 run_dw "$(now_of '2026-11-20 10:00:00')"
has '脏树连拍拒部' "$T/psql.log" && bad "单拍竟升件" || ok "单拍零升件"

# ═══ ⑪ CI红断升件引号面（工单#29766）：conclusion='failure' 嵌入
# 单引号曾断 SQL 字面量→INSERT 每拍写败被 tolerate 吞（deploy_ci_red
# 升件 0 行 vs CI红断心跳 1594 行/9h=信号面假净根因）。验收径=
# CIV=failure 重放→升件 INSERT 引号转义后落 PSQL_OK。═══
echo "== ⑪ CI红断引号面 =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 19:30:00')" 00:00-23:59 26 "" 0 "completed|failure|"
has 'deploy_ci_red' "$T/psql_ok.log" && ok "CI红断升件落账" || bad "CI红断升件缺/SQL破"
# O-30514 引号面升级：note/scope 走 psql -v 参数化——值不进 SQL 文本
# （引号断径结构性绝根），桩记 det 原文 conclusion='failure' 单引号
# 原样=内容保真实证（旧 QC() 双写 ''failure'' 断言随径退役）。
has "conclusion='failure'" "$T/psql.log" && ok "引号内容经 -v 保真" || bad "引号内容失真"
has 'ops_esc' "$T/psql.log" && ok "函件径在账" || bad "函件径缺"
has 'CI红断' "$T/out" && ok "CI红断判词" || bad "CI红断判词缺"

# ═══ ⑫ esc 主径写败→escalate.sh 第二径兜底+心跳载 esc写败（工单#30086）═══
# 夹具 escalate.sh 用真件（scripts/cognition/ 拷入）——验的是真实第二径互
# 操作不是仿写;envfile 供 escalate 自取 DSN（它只读 env 文件不读 env 变量）。
echo "== ⑫ esc主径断兜底 =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
T_ESC_PRI_FAIL=1 run_dw "$(now_of '2026-11-20 19:30:00')" 00:00-23:59 26 "" 0 "completed|failure|"
has '部署/deploy_ci_red:——' "$T/psql_ok.log" && ok "兜底升件落账" || bad "兜底升件缺"
has '心跳 CI红断 esc写败' "$T/psql.log" && ok "心跳载 esc写败" || bad "心跳载败缺"
has 'esc缺' "$T/psql.log" && bad "兜底在案竟误补火" || ok "兜底在案零误补"

# ═══ ⑬ esc 全径断→态/实劈差自审 deploy_esc_missing 补火+心跳载 esc缺（工单#30087）═══
# FB_FAIL_SCOPE=deploy_ci_red：escalate 兜底径同 scope INSERT 败（词法合法
# 而写败——主径以外的第二断点注桩）→态/实劈差自审捕获补火。
echo "== ⑬ esc全径断自审 =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
T_ESC_PRI_FAIL=1 T_ESC_FB_FAIL_SCOPE=deploy_ci_red \
	run_dw "$(now_of '2026-11-20 19:30:00')" 00:00-23:59 26 "" 0 "completed|failure|"
has 'deploy_esc_missing' "$T/psql_ok.log" && ok "自审补火落账" || bad "自审补火缺"
has '心跳 CI红断 esc缺' "$T/psql.log" && ok "心跳载 esc缺" || bad "心跳 esc缺缺"
has 'esc写败' "$T/psql.log" && ok "心跳载 esc写败" || bad "esc写败缺"

# ═══ ⑭ 心跳「态变+锚拍」降噪（工单#30514）：同态∧末行龄<锚距→
# 跳写零增量（态恒同时复读行零信息）；末行态龄由 T_HB_LAST_STATE/
# T_HB_LAST_AGE 桩注（psql 桩 split_part 心跳末行查询应答面）。═══
echo "== ⑭ 心跳同态新鲜跳写 =="
new_repo; second_commit docs/note.md "doc" "2026-11-20T03:00:00"
T_HB_LAST_STATE="证空跳部署" T_HB_LAST_AGE=300 run_dw "$(now_of '2026-11-20 10:00:00')"
has "VALUES('DEPLOY','心跳'" "$T/psql.log" && bad "同态新鲜竟写心跳" || ok "同态新鲜跳写零增量"
has '同态跳写' "$T/out" && ok "跳写判词" || bad "跳写判词缺"

echo "== ⑮ 心跳锚距到照写 =="
new_repo; second_commit docs/note.md "doc" "2026-11-20T03:00:00"
T_HB_LAST_STATE="证空跳部署" T_HB_LAST_AGE=999999 run_dw "$(now_of '2026-11-20 10:00:00')"
has "VALUES('DEPLOY','心跳'" "$T/psql.log" && ok "锚距到心跳照写" || bad "锚距到竟跳写"
has '心跳: 证空跳部署' "$T/out" && ok "锚拍判词" || bad "锚拍判词缺"

echo "== ⑯ 心跳态变照写（末行龄新鲜亦写）==="
new_repo; second_commit docs/note.md "doc" "2026-11-20T03:00:00"
T_HB_LAST_STATE="让位盖戳" T_HB_LAST_AGE=10 run_dw "$(now_of '2026-11-20 10:00:00')"
has "VALUES('DEPLOY','心跳'" "$T/psql.log" && ok "态变心跳照写" || bad "态变竟跳写"

echo "== ⑰ 锚距可裁（app_config deploy.hb_anchor_min=1→龄5min照写）==="
new_repo; second_commit docs/note.md "doc" "2026-11-20T03:00:00"
T_HB_LAST_STATE="证空跳部署" T_HB_LAST_AGE=300 T_HB_ANCHOR_MIN=1 \
	run_dw "$(now_of '2026-11-20 10:00:00')"
has "VALUES('DEPLOY','心跳'" "$T/psql.log" && ok "锚裁剪生效照写" || bad "锚裁剪失效"

# ═══ ⑱ gorun ff 本包径命中重启（工单O-35463④）：tools/wakebus 变更
# →o-wakebus restart+部署事实行；feishu/mech 依赖闭包不含→零踢 ═══
echo "== ⑱ gorun ff 本包径命中 =="
new_repo; gorun_units
second_commit tools/wakebus/main.go "package main" "2026-11-20T03:00:00"
gorun_ff
run_dw "$(now_of '2026-11-20 10:00:00')"
has 'restart o-wakebus.service' "$T/systemctl.log" && ok "wakebus 重启在案" || bad "wakebus 未重启"
has 'restart o-feishu-bridge.service' "$T/systemctl.log" && bad "feishu 误重启" || ok "feishu 零命中"
has 'restart o-mech.service' "$T/systemctl.log" && bad "mech 误重启" || ok "mech 零命中"
has 'gorun-restart unit=o-wakebus' "$T/psql.log" && ok "部署事实行在账" || bad "事实行缺"
has 'gorun ff 重启 o-wakebus' "$T/out" && ok "重启判词" || bad "重启判词缺"

# ═══ ⑲ gorun ff 零命中零重启：docs-only 变更→无 systemctl 调用 ═══
echo "== ⑲ gorun ff 零命中 =="
new_repo; gorun_units
second_commit docs/note.md "doc" "2026-11-20T03:00:00"
gorun_ff
run_dw "$(now_of '2026-11-20 10:00:00')"
[ ! -s "$T/systemctl.log" ] && ok "零命中零 systemctl 调用" || bad "零命中竟调 systemctl"

# ═══ ⑳ gorun ff service 件本身变更→该户重启（限 go-run 户）═══
echo "== ⑳ gorun ff service 件变更 =="
new_repo; gorun_units
printf '[Service]\nExecStart=/usr/local/go/bin/go run ./tools/wakebus\n# touched\n' \
	> "$T/o/deploy/o-wakebus.service"
git -C "$T/o" add -A; git -C "$T/o" commit -qm svc-change
git -C "$T/o" push -qu origin master
gorun_ff
run_dw "$(now_of '2026-11-20 10:00:00')"
has 'restart o-wakebus.service' "$T/systemctl.log" && ok "service 变更重启在案" || bad "service 变更未重启"
has 'restart o-mech.service' "$T/systemctl.log" && bad "mech 误重启" || ok "mech 零命中"

# ═══ ㉑ gorun ff 依赖闭包命中：internal/platform/config 变更（桩共享
# 依赖）→全 go-run 户重启 ═══
echo "== ㉑ gorun ff 依赖闭包命中 =="
new_repo; gorun_units
second_commit internal/platform/config/x.go "package config" "2026-11-20T03:00:00"
gorun_ff
run_dw "$(now_of '2026-11-20 10:00:00')"
for u in o-wakebus o-feishu-bridge o-mech; do
	has "restart $u.service" "$T/systemctl.log" && ok "$u 闭包命中重启" || bad "$u 闭包命中未重启"
done

# ═══ ㉒ gorun ff 非活件跳过：is-active=inactive→零踢+判词 ═══
echo "== ㉒ gorun ff 非活件跳过 =="
new_repo; gorun_units
second_commit tools/wakebus/main.go "package main" "2026-11-20T03:00:00"
gorun_ff
T_SVC_INACTIVE="o-wakebus" run_dw "$(now_of '2026-11-20 10:00:00')"
has 'restart o-wakebus.service' "$T/systemctl.log" && bad "非活件竟重启" || ok "非活件零踢"
has '非活件跳过' "$T/out" && ok "跳过判词" || bad "跳过判词缺"

# ═══ ㉓ gorun ff 重启败→deploy_gorun_restart 升件不静默 ═══
echo "== ㉓ gorun ff 重启败升件 =="
new_repo; gorun_units
second_commit tools/wakebus/main.go "package main" "2026-11-20T03:00:00"
gorun_ff
T_SVC_FAIL="o-wakebus" run_dw "$(now_of '2026-11-20 10:00:00')"
has 'restart o-wakebus.service' "$T/systemctl.log" && ok "重启尝试在案" || bad "重启未尝试"
has 'deploy_gorun_restart' "$T/psql.log" && ok "升件在账" || bad "升件缺"
has 'gorun ff 重启 o-wakebus 败' "$T/out" && ok "败判词" || bad "败判词缺"

# ═══ ㉔ tree-sync 败 → deploy_tree_sync_fail 升件+不翻部署面判 ═══
echo "== ㉔ tree-sync 败升件 =="
new_repo; second_commit docs/note.md "doc" "2026-11-20T03:00:00"
T_RSYNC_FAIL=1 run_dw "$(now_of '2026-11-20 10:00:00')"
has 'deploy_tree_sync_fail' "$T/psql.log" && ok "sync 败升件在账" || bad "sync 败升件缺"
[ ! -s "$T/calls.log" ] && ok "sync 败仍零换件（跳部署判不翻）" || bad "sync 败竟换件"
has 'o-core-clean:' "$T/psql_ok.log" && ok "sync 败 clean 水位照落（部署面判独立）" || bad "sync 败竟阻 clean 水位"

# ═══ O-51896 源码树 reconcile 六案 ═══
# ①script-only clean diff→tree-sync+水位落+零换件（旧 358faa449 只补
# clean 出径；本面=收敛段先行同步，非 clean 分支补丁）。
echo "== ㉕ tree-sync案① script-only diff 先sync+零换件 =="
new_repo; second_commit scripts/x_probe.sh "probe" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 10:00:00')"
[ -s "$T/rsync.log" ] && ok "收敛段 tree-sync 实跑" || bad "tree-sync 未跑"
[ -f "$T/sg/scripts/x_probe.sh" ] && ok "scripts 件归 synced 树" || bad "scripts 件未归树"
has 'o-tree-sync:' "$T/psql_ok.log" && ok "o-tree-sync 水位落账" || bad "水位缺"
[ ! -s "$T/calls.log" ] && ok "script-only 零 image 换件" || bad "script-only 竟换件"

# ②同 HEAD 第二拍水位在案零重复 rsync（wakebus/密集拍不放大）。
echo "== ㉖ tree-sync案② 同HEAD二拍水位在案零重复 =="
new_repo; second_commit scripts/x_probe.sh "probe" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 10:00:00')"
run_dw "$(now_of '2026-11-20 10:15:00')" 19:00-21:00 26 "$HEAD2"
[ "$(grep -c . "$T/rsync.log" 2>/dev/null)" = 1 ] && ok "二拍零重复 rsync" || bad "二拍竟重复 rsync"
has '水位在案 o-tree-sync' "$T/out" && ok "水位在案判词" || bad "水位在案判词缺"

# ③cmd/core+scripts mixed diff 窗外仍先 sync 且不换 image（旧构窗外
# 排队→sync 便车断——本票核心病灶径）。
echo "== ㉗ tree-sync案③ mixed diff 窗外先sync =="
new_repo
mkdir -p "$T/o/cmd/core" "$T/o/scripts"
echo "package main" > "$T/o/cmd/core/main.go"
echo "tool" > "$T/o/scripts/y_tool.sh"
git -C "$T/o" add -A; git -C "$T/o" commit -qm mixed
git -C "$T/o" push -qu origin master
HEAD2=$(git -C "$T/o" rev-parse --short=12 master)
run_dw "$(now_of '2026-11-20 10:00:00')"
has 'ocore-window 入窗' "$T/psql.log" && ok "mixed 窗外入窗队列" || bad "入窗队列缺"
[ ! -s "$T/calls.log" ] && ok "mixed 窗外零换件" || bad "窗外竟换件"
[ -f "$T/sg/scripts/y_tool.sh" ] && ok "mixed 窗外 scripts 面先归树" || bad "窗外 scripts 件滞树回潮"
[ -f "$T/sg/cmd/core/main.go" ] && ok "mixed diff core 件随树同步" || bad "core 件未归树"

# ④a 部署锁持 early-exit 仍先 sync（锁持让位径不再绕开 tree 面）。
echo "== ㉘ tree-sync案④a 锁持让位先sync =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
T_SSH_LOCK=1 run_dw "$(now_of '2026-11-20 19:30:00')"
has '锁持让位' "$T/out" && ok "锁持让位判词" || bad "锁持让位判词缺"
[ -s "$T/rsync.log" ] && ok "锁持径 tree-sync 先跑" || bad "锁持径 tree-sync 被绕开"
[ ! -s "$T/calls.log" ] && ok "锁持零换件" || bad "锁持竟换件"

# ④b CI 待闸 early-exit 仍先 sync。
echo "== ㉙ tree-sync案④b CI待闸先sync =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 19:30:00')" 00:00-23:59 26 "" 0 "queued||"
has 'build-test 未绿' "$T/out" && ok "CI待闸判词" || bad "CI待闸判词缺"
[ -s "$T/rsync.log" ] && ok "CI待闸径 tree-sync 先跑" || bad "CI待闸径 tree-sync 被绕开"
[ ! -s "$T/calls.log" ] && ok "CI待闸零换件" || bad "CI待闸竟换件"

# ⑤sync 败升件+水位不落+本地退避；恢复后可成功（退避防 storm,
# HEAD 同才压窗——败拍升件显形不静默）。
echo "== ㉚ tree-sync案⑤ 败升件+退避+恢复 =="
new_repo; second_commit docs/note.md "doc" "2026-11-20T03:00:00"
T_RSYNC_FAIL=1 run_dw "$(now_of '2026-11-20 10:00:00')"
has 'deploy_tree_sync_fail' "$T/psql.log" && ok "败升件在账" || bad "败升件缺"
has 'o-tree-sync:' "$T/psql_ok.log" && bad "sync 败竟落水位" || ok "败拍水位不落"
[ -f "$T/backoff" ] && ok "退避戳落" || bad "退避戳缺"
T_RSYNC_FAIL=1 run_dw "$(now_of '2026-11-20 10:01:00')"
[ "$(grep -c . "$T/rsync.log" 2>/dev/null)" = 1 ] && ok "退避窗内零重试" || bad "退避窗内竟重试"
has '退避中' "$T/out" && ok "退避判词" || bad "退避判词缺"
T_RSYNC_FAIL=0 T_BACKOFF=0 run_dw "$(now_of '2026-11-20 10:02:00')"
[ "$(grep -c . "$T/rsync.log" 2>/dev/null)" = 2 ] && ok "退避过后恢复同步" || bad "恢复未同步"
has 'o-tree-sync:' "$T/psql_ok.log" && ok "恢复水位落" || bad "恢复水位缺"
[ ! -f "$T/backoff" ] && ok "成功退避戳复位" || bad "退避戳未复位"

# ⑤b stale-prune 败也入退避（失败径全覆盖——不只 rsync 主步；
# 否则 ssh/rm 尾步败绕开 sync_fail，密集拍仍可 storm）。
echo "== ㉚b stale-prune败退避 =="
new_repo; second_commit docs/note.md "doc" "2026-11-20T03:00:00"
T_SSH_FIND_STALE=1 T_SSH_PRUNE_FAIL=1 run_dw "$(now_of '2026-11-20 10:00:00')"
[ -f "$T/backoff" ] && ok "prune败退避戳落" || bad "prune败退避戳缺"
has 'stale-prune' "$T/out" && ok "prune败因显形" || bad "prune败因缺"
has 'o-tree-sync:' "$T/psql_ok.log" && bad "prune败竟落水位" || ok "prune败水位不落"

# ⑥本地未提交 tracked 修改不得进同步内容（git archive HEAD 精确径——
# 「应净」不押「恒净」）。
echo "== ㉛ tree-sync案⑥ 脏树内容不泄漏 =="
new_repo; second_commit scripts/keep.sh "v1" "2026-11-20T03:00:00"
echo 'dirty-leak' >> "$T/o/docs/base.md"
run_dw "$(now_of '2026-11-20 10:00:00')"
[ -f "$T/sg/docs/base.md" ] && ok "tracked 件归树" || bad "tracked 件未归树"
has 'dirty-leak' "$T/sg/docs/base.md" && bad "脏树内容泄漏进 synced 树" || ok "脏树内容零泄漏"
cmp -s <(git -C "$T/o" show HEAD:docs/base.md) "$T/sg/docs/base.md" \
	&& ok "synced 件=HEAD 精确内容" || bad "synced 件非 HEAD 内容"

# ㉛c O-79344 真实 find/prune 夹具：tracked 集从 HEAD 全量清单派生——
# cmd/core/main.go 与 migrations SQL 同步后仍在 SG 替身；预置真 stale.go
# 被定点删。旧 pathspec '*.go' 不跨目录→tracked 空→本夹具两件反被删红。
echo "== ㉛c tree-sync真实find/prune存真删陈 =="
new_repo
mkdir -p "$T/o/cmd/core" "$T/o/migrations"
echo "package main" > "$T/o/cmd/core/main.go"
echo "select 1;" > "$T/o/migrations/fin_9999_test.sql"
git -C "$T/o" add -A; git -C "$T/o" commit -qm tree-sync-prune-fixture
git -C "$T/o" push -qu origin master
echo stale > "$T/sg/stale.go"
run_dw "$(now_of '2026-11-20 10:00:00')"
[ -f "$T/sg/cmd/core/main.go" ] && ok "cmd/core/main.go 同步后存活" || bad "cmd/core/main.go 被反删/未同步"
[ -f "$T/sg/migrations/fin_9999_test.sql" ] && ok "migrations SQL 同步后存活" || bad "migrations SQL 被反删/未同步"
[ ! -e "$T/sg/stale.go" ] && ok "真 stale.go 定点删" || bad "真 stale.go 残留"
has 'o-tree-sync:' "$T/psql_ok.log" && ok "prune 后水位照落" || bad "prune 后水位缺"

# ㉛d ghost 差集幂等：find 报出已不存在件（并发重删/竞态差集）——
# rm -f 令已删径零失败，水位仍落；旧 rm 无 -f 在本替身桩下 rc1 红。
echo "== ㉛d tree-sync并发重删幂等 =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
T_SSH_FIND_GHOST=1 run_dw "$(now_of '2026-11-20 10:00:00')"
has 'stale-prune' "$T/out" && bad "ghost 差集竟 prune 假败" || ok "ghost 差集幂等零假败"
has 'o-tree-sync:' "$T/psql_ok.log" && ok "ghost 径水位照落" || bad "ghost 径水位缺"
[ -f "$T/sg/cmd/core/main.go" ] && ok "ghost 径 tracked go 仍存活" || bad "ghost 径 tracked go 被反删"

# ㉜ O-68534 待闸龄根修——#68231 误火重放：commit 龄 16.5h>90min
# 但 check-run started_at 仅 30min 前（merge commit 提交时戳早于
# 推送窗——CI 真实在飞时长未达阈）→ 不得升 deploy_ci_pending。
echo "== ㉜ CI待闸龄=started_at 实证（误火重放） =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 19:30:00')" 00:00-23:59 26 "" 0 "in_progress||2026-11-20T19:00:00Z"
has 'build-test 未绿' "$T/out" && ok "CI待闸让位判词" || bad "CI待闸判词缺"
! has 'deploy_ci_pending' "$T/psql.log" \
	&& ok "started_at 30min<90min→不误升 pending（#68231 根修）" \
	|| bad "commit 龄误火仍在: $(grep -o 'deploy_ci_pending' "$T/psql.log" | head -1)"
[ ! -s "$T/calls.log" ] && ok "待闸零换件" || bad "待闸竟换件"

# ㉜b CI 真实滞闸>90min 仍须升——started_at 2.5h 前在飞未绿。
echo "== ㉜b CI真滞>90min仍升pending =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 19:30:00')" 00:00-23:59 26 "" 0 "in_progress||2026-11-20T17:00:00Z"
has 'deploy_ci_pending' "$T/psql.log" \
	&& ok "started_at 150min>90min→真滞仍升 pending" || bad "真滞闸漏升"
has '待闸 150min>90' "$T/psql.log" \
	&& ok "pending note 载 started_at 实龄 150min" || bad "pending note 龄不实"

# ㉜c gh 查询败 rc≠0 不升 pending——无 check-run 实证不误报
# （#60086 '查询败/缺席' 同族误火面根修）。
echo "== ㉜c gh查询败不升pending =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
T_CIV_RC=1 run_dw "$(now_of '2026-11-20 19:30:00')" 00:00-23:59 26 "" 0 ""
has 'build-test 查询败' "$T/out" && ok "查询败判词" || bad "查询败判词缺"
! has 'deploy_ci_pending' "$T/psql.log" \
	&& ok "查询败→不升 pending（无实证不误报）" || bad "查询败竟升 pending"
[ ! -s "$T/calls.log" ] && ok "查询败零换件" || bad "查询败竟换件"

# ㉜d 缺席 check-run（rc0 但空集→null||）旧 commit 龄兜底仍升——
# queued-forever/缺席面覆盖不丢（started_at 缺=末位兜底语义）。
echo "== ㉜d 缺席check-run兜底仍升 =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
run_dw "$(now_of '2026-11-20 19:30:00')" 00:00-23:59 26 "" 0 "null||"
has 'deploy_ci_pending' "$T/psql.log" \
	&& ok "缺席+commit龄>90min→兜底升 pending（覆盖不丢）" || bad "缺席面漏升"

echo "== ㉝ deploy败尾串 UTF-8 保界 =="
new_repo; second_commit cmd/core/main.go "package main" "2026-11-20T03:00:00"
T_DI_RC=1 T_DI_OUT=$'❌ [deploy_image] 工作树脏（git status 非空）——commit/stash 后再部署\n[deploy_image] 完工投件败（回执缺，不影响部署 rc=1）' \
	run_dw "$(now_of '2026-11-20 19:30:00')" 00:00-23:59
has ",'deploy_blocked')" "$T/psql_ok.log" && ok "utf8尾串升件落账" || bad "utf8尾串升件缺/esc写败"
! has 'esc写败' "$T/psql.log" && ok "utf8尾串零esc写败" || bad "utf8尾串仍esc写败"

echo "== 汇总: PASS=$PASS FAIL=$FAILN =="
[ "$FAILN" -eq 0 ]
