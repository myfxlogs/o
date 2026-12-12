#!/usr/bin/env bash
# deploy_tree_sync.sh —— 源码树→SG synced 树独立 reconcile 面（工单O-51896
# 根修：部署架构三面=source tree/image/OCI，tree 面原无自身 desired-state
# reconcile loop 只搭 image 尾步⑧/clean 分支便车——窗外排队/锁持/CI 待闸/
# deploy_image 败任一径谱外件（scripts/* 类「检出即生效」nondeploy）皆滞留
# SG /opt/o）。唯一实现：deploy_watch master 收敛后 reconcile、deploy_image
# 尾步、人工应急径三面同调本件（deploy_sync.sh 只剩兼容壳转发），禁各写
# 一套漂移逻辑。
#   ① HEAD 精确内容：git archive HEAD 落临时树再 rsync——/opt/o 未提交脏
#     改动结构上不泄漏 SG（部署树「应净」不押「恒净」）；
#   ② 水位幂等：ops_event 部署行 note 载 o-tree-sync:<sha12>（独立前缀，
#     禁复用 o-core:/o-core-clean:）——HEAD 已在水位内=本拍零 rsync
#     （wakebus/密集拍不放大 ssh 流量）；水位写败不伪装已同步——如实报
#     缺，下拍同 HEAD 重跑；
#   ③ 失败退避：同步败落本机退避戳，同 HEAD 退避窗内（缺省 300s，
#     app_config deploy.tree_sync_backoff_s 可裁，O_TREE_SYNC_BACKOFF_S
#     优先）零重试——防唤起面密集拍造成 rsync/ssh storm；成功或 HEAD
#     变化自然复位；
#   ④ 既有坑纪律原样（deploy-sync-stale-files 正典）：docs/态势.md 排除
#     （自我席活页非 git 真源）、internal/gen/** 防误删（生成件不入跟踪
#     清单）、禁 rsync --delete 全树（.env/logs/产物活件——陈件只定点删
#     tracked *.go/migrations/*.sql 差集，tracked 集取 HEAD 非工作树）。
# 用法：scripts/deploy_tree_sync.sh [-n 干跑]
# 测试缝：O_TREE_SYNC_RSYNC（命令名覆写可桩）/O_TREE_SYNC_BACKOFF_FILE/
#   O_TREE_SYNC_BACKOFF_S/O_SG_HOST/O_TREE_SYNC_DEST/REPORT_ENV_FILE。
set -euo pipefail
cd "$(dirname "$0")/.."
SG="${O_SG_HOST:-root@192.229.85.35}"
DEST="${O_TREE_SYNC_DEST:-/opt/o/}"
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN="${FIN_PG_DSN:-}"
if [ -z "$DSN" ]; then
	DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"' || true) # tolerate: env/键缺=DSN空——水位不可落尾段如实报，可选件不阻 rsync 本体
fi
RSYNC="${O_TREE_SYNC_RSYNC:-rsync}"
BACKOFF_FILE="${O_TREE_SYNC_BACKOFF_FILE:-/tmp/o-tree-sync-lastfail}"
OPS_ESC_SH="${O_OPS_ESC_SH:-$(pwd)/scripts/cognition/escalate.sh}"
EXTRA=(); [ "${1:-}" = "-n" ] && EXTRA=(-n)
say() { echo "[tree_sync] $*"; }

HEAD=$(git rev-parse HEAD); SHORT=${HEAD:0:12}

# 退避窗：env 覆写优先 > app_config > 缺省 300s（5min 级——spec 钦定量级；
# 拍距 15min 下单拍一败下拍自重试，密集唤起源才吃窗）。
BACKOFF_S="${O_TREE_SYNC_BACKOFF_S:-}"
if [ -z "$BACKOFF_S" ] && [ -n "$DSN" ]; then
	BACKOFF_S=$(psql "$DSN" -qAt -c "SELECT value #>> '{}' FROM app_config WHERE key='deploy.tree_sync_backoff_s'" 2>/dev/null || true) # tolerate: 查败=缺省窗——放大量级不变非静默改语义
fi
case "$BACKOFF_S" in ''|*[!0-9]*) BACKOFF_S=300;; esac

# ②水位判——HEAD 已在最近成功同步水位内=本拍零同步（幂等闸）
if [ -n "$DSN" ]; then
	WM=$(psql "$DSN" -qAt -c "SELECT (regexp_match(note,'o-tree-sync:([0-9a-f]+)'))[1] FROM ops_event WHERE seat='DEPLOY' AND event='部署' AND note LIKE '%o-tree-sync:%' ORDER BY id DESC LIMIT 1" 2>/dev/null || true) # tolerate: 查败=水位空照跑同步——漏判方向为多跑非漏跑
	if [ -n "$WM" ] && [ "${HEAD:0:${#WM}}" = "$WM" ]; then
		say "水位在案 o-tree-sync:$WM——HEAD 已同步，本拍跳过"
		exit 0
	fi
fi

# ③退避判——同 HEAD 末败窗内零重试（末败已升件显形，窗内沉默非静默）
if [ -f "$BACKOFF_FILE" ]; then
	BSHA=""; BT=0
	read -r BSHA BT < "$BACKOFF_FILE" || true # tolerate: 截行=BT 落 0 按戳陈处理
	case "$BT" in ''|*[!0-9]*) BT=0;; esac
	if [ "$BSHA" = "$HEAD" ] && [ $(( $(date +%s) - BT )) -lt "$BACKOFF_S" ]; then
		say "退避中（同 HEAD 末败 $(( $(date +%s) - BT ))s<${BACKOFF_S}s）——本拍跳过防 rsync/ssh storm"
		exit 0
	fi
fi

sync_fail() { # $1=短因——退避戳+非零退（升件归调用面载 stderr 尾段）
	printf '%s %s\n' "$HEAD" "$(date +%s)" > "$BACKOFF_FILE" 2>/dev/null || true # tolerate: 戳写败=下拍直接重试——放大方向为安全向非假同步
	say "同步败 $1——退避戳落（同 HEAD ${BACKOFF_S}s 内零重试）"
	exit 1
}

TMPD=$(mktemp -d /tmp/o-tree-sync-XXXXXX)
trap 'rm -rf "$TMPD"' EXIT

# ① HEAD 精确内容面——清单先算（空清单 rsync 会伪装已同步=fail-closed
# 拦截位），archive 解临时树再 rsync，工作树脏改动结构上不混入。
LIST=$(git -c core.quotepath=false ls-tree -r --name-only HEAD | grep -vxF 'docs/态势.md') \
	|| sync_fail "git ls-tree rc=$?"
[ -n "$LIST" ] || sync_fail "ls-tree 空——HEAD 跟踪面不可证"
git archive HEAD | tar -x -C "$TMPD" || sync_fail "git archive|tar rc=$?"

"$RSYNC" -az "${EXTRA[@]}" --files-from=<(printf '%s\n' "$LIST") "$TMPD/" "$SG:$DEST" \
	|| sync_fail "rsync rc=$?"

# 陈件 prune（纪律同 deploy-sync-stale-files 正典——禁 --delete 全树，
# 只定点删 tracked *.go/migrations/*.sql 差集；T-0372：ssh 取数败≠空集，
# 升件显报后按空差集判不删活件）。
printf '%s\n' "$LIST" | grep -E '[.]go$|^migrations/.*[.]sql$' > "$TMPD/tracked" \
	|| : > "$TMPD/tracked" # tolerate: 列败=差集按空算不删活件——与 ssh 取数败同容错面
ssh_rc=0
ssh "$SG" "cd $DEST 2>/dev/null && find . \( -name '*.go' -o -name '*.sql' -path './migrations/*' \) -type f -not -path './internal/gen/*'" 2>/dev/null | sed 's|^\./||' | sort > "$TMPD/sg" || ssh_rc=$?
if [ "$ssh_rc" -ne 0 ]; then
	"$OPS_ESC_SH" DEPLOY "" "" "" "tree_sync 取数败" "ssh find rc=$ssh_rc——SG 陈旧清单不可知按空集差集判（stale 潜伏漏清）" >/dev/null 2>&1 || true # tolerate: 自报末环——ops_esc 写径败静默退（结构性限度在案）
	: > "$TMPD/sg"
fi
comm -13 <(sort -u "$TMPD/tracked") "$TMPD/sg" > "$TMPD/stale" || : > "$TMPD/stale" # tolerate: comm 败=差集不可知按零差集判（同 T-0372 容错语义）
stale_n=$(wc -l < "$TMPD/stale")
if [ "${1:-}" = "-n" ]; then
	[ "$stale_n" -gt 0 ] && { say "干跑差集 $stale_n 件:"; cat "$TMPD/stale"; } || say "干跑零差集"
else
	if [ "$stale_n" -gt 0 ]; then
		ssh "$SG" "cd $DEST && xargs -d '\n' rm -fv --" < "$TMPD/stale" | tail -5 \
			|| sync_fail "stale-prune rc=$?"
	fi
fi

# 成功面——退避戳复位；水位落账写败如实报缺（下拍同 HEAD 重跑——
# 不得伪装已同步）。
rm -f "$BACKOFF_FILE"
if [ "${1:-}" = "-n" ]; then
	say "干跑毕→$SG:$DEST head=$SHORT（水位不落）"
	exit 0
fi
NFILES=$(printf '%s\n' "$LIST" | wc -l)
if [ -n "$DSN" ]; then
	if psql "$DSN" -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('DEPLOY','部署','','o-tree-sync:$SHORT rc=0 files=$NFILES——HEAD精确archive同步,nondeploy件归synced树')" >/dev/null 2>&1; then
		say "水位落 o-tree-sync:$SHORT（files=$NFILES）"
	else
		say "水位写败——树已同步但账未记,下拍同 HEAD 重跑（不伪装已同步）"
	fi
else
	say "DSN 缺——水位不可落,下拍重跑（不伪装已同步）"
fi
say "done→$SG:$DEST head=$SHORT"

# T-0181 漂移哨兵挂尾：同步拍对拍 fin/md 链 live version vs 登记表
# （落后即红——「已合并≠已执行」灰色态由机器报）。
if [ -x scripts/check_schema_live.sh ]; then
	bash scripts/check_schema_live.sh || say "WARN schema 漂移哨兵报红（见上——补迁=显式动作非自动）"
fi
exit 0
