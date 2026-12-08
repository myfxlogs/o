#!/usr/bin/env bash
# landpipe.sh —— O-70320 验证→落地→簿记→部署链式固化（会话道机械件）：
# 输入票号+收口sha，一键跑完「worktree→同步→check_all→裸戳→ff推→
# ls-remote对拍→落成簿记→deploy_at_sha→SG镜像对拍」全链零人工接力。
#
# 五坑根修（2026-12-07 伤谱实证）：
#   ①假戳——戳判据=精确路径 -f $GITDIR/check-green-<全sha>，禁 glob
#     （.mode 伴生件测试中途即写，glob 匹配=假戳落→70310 提前 merge
#     +假簿记实证，免疫闸守推送红线）；
#   ②守望静默——每步状态物化 /tmp/landpipe-<票>.result（非 stdout
#     依赖）+ops_event 分步行，循环/会话死=账在；
#   ③ff未验先簿记——落成行只在 push rc=0 ∧ git ls-remote 对拍远端
#     master==M 双实证后落，物理不可能假账；
#   ④部署假启动——deploy_at_sha 显式 sha 实参+部署后 SG docker
#     inspect 镜像 tag+健康态对拍（SG 白跑 15h 旧件实证面）；
#   ⑤手工接力——链式单入口，worktree/bootstrap/同步/簿记/部署全机械。
#
# 七坑硬化（O-70370——实证伤谱：70340/70360 worktree add 败×4/
#   check_all红零证据/push拒因不可分诊/簿记写败静默/deploy_verify
#   假绿/result截断灭迹/bind fetch单发毙/孤儿壳堆积）：
#   ⑥残壳自清理——die/终态统一 lp_cleanup（worktree remove+prune
#     +父目录 rmdir），起跑孤儿扫 $WTBASE/*>24h 残壳+prune 注册表；
#   ⑦失败证据链——易败步输出落 $RDIR/landpipe-<票>-logs/*.log
#     （check_all/push/deploy/bootstrap/merge），die detail 载 log=
#     径；result 截断前归档 .prev——上跑败因不灭迹；
#   ⑧免疫闸静默拒防呆——push rc≠0 按 push.log 拒因分类
#     （戳拒/形闸/远端拒/网阻/未分诊）入 detail 非「闸拒/网阻」笼统；
#   ⑨bind fetch 单发毙——首败 sleep3 重试一次再 die（瞬时网络
#     抖动不再整链死于 step0）；
#   ⑩簿记写败静默——落成 INSERT 败 escalate 升件（master 已合而
#     无落成行=§4.5 僵尸票/拒配对断病灶面，say 断流警不够）；
#   ⑪deploy_verify 假绿——DEP_STATE 改显式变量追踪（原 tail-1
#     grep 'step=deploy' 会被后写的 deploy_verify 行覆盖/掩蔽
#     deploy fail——账实分叉面）；
#   ⑫孤儿壳扫描——会话死/超时杀留下的 $WTBASE/* wt 注册表+目录
#     双尸，>24h 且无活进程才清（并发在跑件不碰）。
# 窗内漂移根修（O-70380——70360实证push步非ff形败）：
#   cognition解冻后每拍推master尖（自我席态势页簿记commit），
#   verify窗内尖必漂移=ff形必坏——落地段取末刻resync：推前fetch
#   +祖先判，漂移则工树末刻再合origin/master（merge --no-ff同
#   sync段径保祖先链）；漂移面全中docs/态势.md（自我席簿记页
#   =check_all零消费面——全谱闸/go测试/桥审计均不读本件实证）
#   →戳随树迁（码面逐比特同=绿判定不变，land_queue快径同判据）；
#   含他件→原地重跑check_all再验（窗缩到推前秒级——不赌窗不裸迁）。
#   末刻合冲突=abort+升件停报同sync径；resync上界3拍仍漂移=显式
#   败让位人工。推败分辨：fetch后远端仍非M祖先=窗内再漂移回环，
#   是祖先=真闸拒/网阻die——簿记仍只在ls-remote对拍后落。
# O-70450 ls-remote 瞬断杀链根修（70380 实证：push 成而验证器
#   返空 remote=? 对拍步 die=§4.5 僵尸票人工补账救回）——返空/
#   未含重试 3 拍×10s 再 die，同⑨ bind fetch 重试径；远端可见
#   性传播延迟+瞬断常态，单次对拍即死=可用性自残。簿记仍只在
#   对拍实证后落——重试不改 WOUND③ 语义只消瞬断假死。
#
# 边界：本件=会话道（lane=direct 显式声明）专属机械链——lane=train
# 归 land_queue 列车、lane 未声明 fail-closed 拒；复审过要件沿用
# O-70260 祖先语义（尖本体或其祖先证成 sha 在案）。同步段取
# merge --no-ff origin/master（deploypipe 机械重并先例）非 rebase——
# rebase 重写提交断复审祖先绑定，merge 保原尖为 M 祖先=复审绑定存活；
# 冲突即 abort+停报+升件，不自动瞎合。
#
# 用法：scripts/landpipe.sh <票号> <收口sha40> [--no-deploy]
#   rc0=全链落成（deploy=ok|skipped）；rc2=已落成但部署段败；
#   rc1=链断于落成前（步态见 result 文件+ops_event 分步行）。
# 桩测缝：O_LP_REPO/O_LP_PSQL/O_LP_DSN/O_LP_ENVF/O_LP_CHECK_ALL/
#   O_LP_PUSH/O_LP_WT/O_LP_LOCK/O_LP_DEPLOY/O_LP_SG/O_LP_SSH/
#   O_LP_RESULT_DIR/O_LP_SKIP_REVIEW=1（桩测旁路复审闸）/
#   O_LP_LOGDIR（证据链日志根，缺省 $RDIR/landpipe-<票>-logs）/
#   O_LP_FETCH（bind fetch 命令串，缺省 git fetch origin -q --prune）/
#   O_LP_LSREMOTE（push 后 ls-remote 对拍命令串，缺省 git ls-remote
#   origin master）/O_LP_LSREMOTE_SLEEP（对拍重试间隔秒，缺省10）。
set -uo pipefail

TICKET=${1:-}
SHA_IN=${2:-}
NODEPLOY=0
for a in "$@"; do [ "$a" = "--no-deploy" ] && NODEPLOY=1; done
say() { echo "[landpipe] $*"; }
wt_busy() { local p c; for p in /proc/[0-9]*/cwd; do c=$(readlink "$p" 2>/dev/null) || continue; case "$c" in "$1"|"$1"/*) return 0;; esac; done; return 1; }
# 残壳自清理（O-70370⑥）：die/终态统一收工树——wt 拆+注册表
# prune+父目录 rmdir；WT 空（die 早于建树）即跳。证据链日志在
# $LOGDIR（$RDIR 域）不随工树灭。
lp_cleanup() {
	[ -n "$WT" ] || return 0
	if wt_busy "$WT"; then
		say "⚠️ 工树 $WT 有活进程——清理让位（/tmp 代谢兜底）"
	else
		git -C "$REPO" worktree remove --force "$WT" >/dev/null 2>&1 || true # tolerate: 拆败=prune/rm 兜底
		rm -rf "$WT" 2>/dev/null || true # tolerate: rm 败=/tmp 代谢兜底
	fi
	git -C "$REPO" worktree prune >/dev/null 2>&1 || true # tolerate: prune 败=注册表残留下拍再清
	rmdir "$WTBASE/$TICKET" 2>/dev/null || true # tolerate: 非空=logs等留存不强删
}
die() { # $1=步名 $2=因由——终态物化三件套（result+ops_event+stderr）后退
	local step="$1" why="$2"
	res_line "$step" fail "$why"
	printf 'verdict=failed step=%s ts=%s\n' "$step" "$(date -Is)" >> "$RES" 2>/dev/null || true # tolerate: verdict 写败=step fail 行已在案
	ops_row "step=$step state=fail detail=$why"
	say "❌ $step 败——$why（result=$(res_path)）"
	lp_cleanup
	exit "${3:-1}"
}

# ── 0 参数闸（缺参/形坏=立即显式红——WOUND④静默死根修面）──────────
[ -n "$TICKET" ] && [ -n "$SHA_IN" ] \
	|| { echo "❌ [landpipe] 用法: landpipe.sh <票号> <收口sha40> [--no-deploy]" >&2; exit 2; }
printf '%s' "$TICKET" | grep -qE '^O-[0-9]+$' \
	|| { echo "❌ [landpipe] 票号形坏: $TICKET（要 O-<数字>）" >&2; exit 2; }
printf '%s' "$SHA_IN" | grep -qE '^[0-9a-f]{40}$' \
	|| { echo "❌ [landpipe] sha 形坏: ${SHA_IN:0:20}（要 40hex 全 sha）" >&2; exit 2; }

REPO="${O_LP_REPO:-/opt/o}"
ENVF="${REPORT_ENV_FILE:-${O_LP_ENVF:-/opt/o-research/env}}"
DSN="${O_LP_DSN:-${FIN_PG_DSN:-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')}}"
PSQL="${O_LP_PSQL:-psql}"
CHECK_ALL="${O_LP_CHECK_ALL:-bash scripts/check_all.sh}"
PUSH_CMD="${O_LP_PUSH:-bash scripts/git_push.sh}"
BOOTSTRAP="${O_LP_BOOTSTRAP:-bash scripts/bootstrap_worktree.sh}"
DEPLOY="${O_LP_DEPLOY:-bash scripts/deploy_at_sha.sh}"
SG="${O_LP_SG:-root@192.229.85.35}"
SSH="${O_LP_SSH:-ssh}"
FETCH="${O_LP_FETCH:-git fetch origin -q --prune}"
LSREMOTE="${O_LP_LSREMOTE:-git ls-remote origin master}"
WTBASE="${O_LP_WT:-/tmp/o-landpipe}"
LOCK="${O_LP_LOCK:-/tmp/o-landpipe-$TICKET.lock}"
RDIR="${O_LP_RESULT_DIR:-/tmp}"
LOGDIR="${O_LP_LOGDIR:-$RDIR/landpipe-$TICKET-logs}"
WT="" # tolerate: die 早于 §2 建树——lp_cleanup 空值即跳
mkdir -p "$RDIR" "$LOGDIR" 2>/dev/null || true # tolerate: 建败=/tmp 恒在案或 res/log 写败降级 stdout
res_path() { echo "$RDIR/landpipe-$TICKET.result"; }
RES="$(res_path)"
BR_SAFE_RE='^[A-Za-z0-9][A-Za-z0-9._/-]*$'
STAMP_FRESH_S=14400 # 4h——pre-push 6h 窗留 2h 余量（deploypipe 5h 同族取严）
res_line() { # $1=步 $2=态 $3=细节——状态物化非 stdout 依赖（WOUND②）
	printf '%s step=%s state=%s detail=%s\n' "$(date -Is)" "$1" "$2" "${3:-}" >> "$RES" 2>/dev/null \
		|| true # tolerate: result 写败=降级 stdout-only，ops_event 分步行兜底
}
ops_row() { # $1=note尾——seat=落地件 event=落地 同 deploypipe/land_queue 事实行族
	[ -n "$DSN" ] || return 0
	local n; n=$(printf '%s' "$1" | sed "s/'/''/g")
	"$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('落地件','落地','$TICKET','landpipe $TICKET $n')" >/dev/null 2>&1 \
		|| say "ops_event 分步行写败（不阻断）——$1" # tolerate: 账写败下拍补，主径不依账
}
sqlq() { printf '%s' "$1" | sed "s/'/''/g"; }
q() { [ -n "$DSN" ] || return 0; "$PSQL" "$DSN" -qAt -c "$1" 2>/dev/null; }
bre_esc() { printf '%s' "$1" | sed 's/[][\\.*^$()+?{}|]/\\&/g'; }

exec 9>"$LOCK"
flock -n 9 || { echo "❌ [landpipe] 他实例在途——让位（锁=$LOCK）" >&2; exit 1; }
# 上跑 result 归档（O-70370⑦——:> 截断灭迹：败跑证据链不断）
[ -s "$RES" ] && mv "$RES" "$RES.prev" 2>/dev/null || true # tolerate: mv 败=旧档仍在原位被截断，下拍再归
: > "$RES" # tolerate: 截断败=append 续写，旧行仍在案
res_line "start" ok "sha=$SHA_IN nodeploy=$NODEPLOY"

cd "$REPO" || die bind "仓径不可达 $REPO"
# 孤儿壳起跑扫（O-70370⑫）：会话死/超时杀留 $WTBASE/* wt 双尸——
# >24h 且目录内无活进程才清（并发在跑件不碰；git worktree prune
# 清「目录已无注册表尚存」反向尸）。
find "$WTBASE" -mindepth 1 -maxdepth 1 -type d -mmin +1440 2>/dev/null \
	| while IFS= read -r _od; do
		wt_busy "$_od" && continue # tolerate: 活进程占用=让位不碰
		[ -d "$_od/wt" ] && git worktree remove --force "$_od/wt" >/dev/null 2>&1 || true # tolerate: 拆败=rm 兜底+下拍再扫
		git worktree remove --force "$_od" >/dev/null 2>&1 || true # tolerate: _od 本体即 wt 形兼容
		rm -rf "$_od" 2>/dev/null || true # tolerate: rm 败=孤儿留存下拍再扫（非失败面=清扫尽力径）
	done
git worktree prune >/dev/null 2>&1 || true # tolerate: prune 败=注册表残留下拍再清
# bind fetch 单发毙根修（O-70370⑨）：瞬时网络抖动 sleep3 重试一次
bash -c "$FETCH" 2>/dev/null \
	|| { sleep 3; bash -c "$FETCH" 2>/dev/null; } \
	|| die bind "fetch 败——远端真态不可知（重试一次仍败）"
GD=$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null) # tolerate: 败=空→戳判恒缺 fail-closed

# go 工具径自足（同 land_queue/deploypipe#25880 径）。
if ! command -v go >/dev/null 2>&1; then
	for _gobin in /usr/local/go/bin /usr/lib/go/bin /snap/go/current/bin \
		"$HOME/go/bin" "$HOME/sdk/go/bin" /opt/go/bin; do
		[ -x "$_gobin/go" ] && { PATH="$_gobin:$PATH"; export PATH; break; }
	done
	unset _gobin
fi

# ── 1 绑定：票号→支名+收口sha+lane（ops_event 回执行机读——同
#    review_diag 关联键族：ticket 列∨note 票号词）─────────────────
TID=${TICKET#O-}
ASSOC="(ticket ~ '^(O-|工单#)?${TID}\$' OR note ~ 'O-${TID}([^0-9]|\$)'
	OR note ~ '工单#${TID}([^0-9]|\$)')"
BIND=$(q "SELECT substring(note from '支=([A-Za-z0-9._/-]+)'),
	COALESCE(substring(note from '@ sha=([0-9a-f]{40})'),
		 substring(note from ' sha=([0-9a-f]{40})'),
		 substring(note from '尖=([0-9a-f]{40})')),
	substring(note from 'lane=([a-z]+)')
	FROM ops_event
	WHERE $ASSOC
	  AND (event ~ '完工|候审|施工收口|工单完工|回执'
	       OR note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)')
	  AND seat NOT IN ('复审席','落地件')
	ORDER BY id DESC LIMIT 1")
BR=$(printf '%s' "$BIND" | cut -d'|' -f1)
BSHA=$(printf '%s' "$BIND" | cut -d'|' -f2)
BLANE=$(printf '%s' "$BIND" | cut -d'|' -f3)
[ -n "$BR" ] && [ -n "$BSHA" ] \
	|| die bind "票 $TICKET 无支名/sha 绑定回执行——先落施工收口/候审回执"
[ "$BSHA" = "$SHA_IN" ] \
	|| die bind "收口sha漂移：入参=$SHA_IN 最新回执绑定=$BSHA——以回执为准重报或核票"
[ "$BLANE" = "direct" ] \
	|| die bind "lane=${BLANE:-未声明} 非 direct——train 归 land_queue 列车/未声明 fail-closed（D-70220 分区）"
printf '%s' "$BR" | grep -qE "$BR_SAFE_RE" \
	|| die bind "支名字符集外: $BR"
TIP=$(git rev-parse --verify -q "refs/heads/$BR" 2>/dev/null \
	|| git rev-parse --verify -q "origin/$BR" 2>/dev/null || true) # tolerate: 双缺=空串落下行判拒
[ "$TIP" = "$SHA_IN" ] \
	|| die bind "支尖漂移=${TIP:-无}≠收口sha——外部改写/新推未带回执"
res_line bind ok "br=$BR lane=$BLANE"
ops_row "step=bind state=ok br=$BR lane=$BLANE"

# ── 2 工树：本件专属 detached wt（不碰会话在制树——支不双 checkout）─
WT="$WTBASE/$TICKET/wt"
if [ -d "$WT" ]; then
	wt_busy "$WT" && die sync "工树 $WT 有活进程——让位人工"
	git worktree remove --force "$WT" >/dev/null 2>&1 || true # tolerate: 拆旧树败=下行 add 撞径显报
	rm -rf "$WTBASE/$TICKET" 2>/dev/null || true # tolerate: rm 败=tmp 代谢兜底
fi
# 「目录亡注册表在」反向尸——prune 后 add 不再撞 already registered
# （O-70370⑥：70340/70360 worktree add 败×4 实证面）。
git worktree prune >/dev/null 2>&1 || true # tolerate: prune 败=add 自显报
mkdir -p "$WTBASE/$TICKET" 2>/dev/null || die sync "wt 基目录建败 $WTBASE/$TICKET"
git worktree add --detach "$WT" "$SHA_IN" >"$LOGDIR/wt.log" 2>&1 \
	|| die sync "worktree add 败 $WT @ ${SHA_IN:0:12} log=$LOGDIR/wt.log"
( cd "$WT" && bash "$REPO/scripts/bootstrap_worktree.sh" >"$LOGDIR/bootstrap.log" 2>&1 ) \
	|| die sync "bootstrap_worktree 败——gen/dist 缺则 check_all 必炸 log=$LOGDIR/bootstrap.log"
res_line wt ok "$WT"

# ── 3 同步：origin/master 非 TIP 祖先→merge --no-ff（冲突即停报）───
M="$SHA_IN"
if ! git merge-base --is-ancestor origin/master "$SHA_IN" 2>/dev/null; then
	SMSG="merge: landpipe $TICKET——机械同步 origin/master（O-70320 链式固化）
前尖=$SHA_IN；master 前进致 ff 断——merge --no-ff 保原尖为祖先
（复审绑定经 O-70260 祖先语义存活；rebase 重写提交断绑定故不用）。
冲突即停报不自动瞎合。

坑处置:合流机械步——判词承支尖commit体，无新坑"
	if ( cd "$WT" && git merge --no-ff -m "$SMSG" origin/master >"$LOGDIR/sync-merge.log" 2>&1 ); then
		M=$(git -C "$WT" rev-parse HEAD 2>/dev/null) # tolerate: 败=空串落下行判拒
		[ -n "$M" ] && [ "$M" != "$SHA_IN" ] \
			|| die sync "重并后 HEAD 不可解/未变(Already-up-to-date 竞动)"
	else
		( cd "$WT" && git merge --abort >/dev/null 2>&1 ) || true # tolerate: abort 败=本不在 merge 态
		CONFL=$(cd "$WT" && git diff --name-only --diff-filter=U 2>/dev/null | paste -sd, -) # tolerate: 败=空串不阻
		bash "$REPO/scripts/cognition/escalate.sh" '探测席' '' '部署' \
			"landpipe_conflict_${TICKET}" "部署/landpipe_conflict/$TICKET" \
			"landpipe $TICKET 支=$BR 尖=${SHA_IN:0:12} 对 origin/master 机械合冲突 files=${CONFL:-?}——语义裁决归会话/唤知" \
			>/dev/null 2>&1 || true # tolerate: 升件末环——写败无二级径
		die sync "对 origin/master 合冲突已 abort+升件 files=${CONFL:-?} log=$LOGDIR/sync-merge.log——语义裁决归会话"
	fi
fi
res_line sync ok "M=$M"
ops_row "step=sync state=ok M=$M"

# ── 4 验证：check_all + 裸戳精确路径（WOUND①——-f 全路径禁 glob，
#    .mode 伴生件中途即写不产戳）──────────────────────────────────
STAMP="$GD/check-green-$M"
_sage=999999999
if [ -f "$STAMP" ]; then
	_sage=$(( $(date +%s) - $(stat -c %Y "$STAMP" 2>/dev/null || echo 0) )) # tolerate: stat 败=0→age 巨大判陈
fi
if [ "$_sage" -gt "$STAMP_FRESH_S" ]; then
	[ -n "$GD" ] && rm -f "$STAMP" 2>/dev/null || true # tolerate: 删败=check_all 戳域锁内复用旧戳下拍重估
	( cd "$WT" && bash -c "$CHECK_ALL" >"$LOGDIR/check_all.log" 2>&1 ) \
		|| { CFL=$(grep -E 'FAIL|✗|❌' "$LOGDIR/check_all.log" 2>/dev/null | tail -3 | paste -sd'|' -); die verify "check_all 红（wt=$WT M=${M:0:12}）log=$LOGDIR/check_all.log fail=${CFL:-?}——闸不过不落地"; }
fi
[ -n "$GD" ] && [ -f "$STAMP" ] \
	|| die verify "裸戳缺席 $STAMP——check-green-<全sha> 精确路径判据（禁 glob：.mode 中途件不算戳）"
res_line verify ok "stamp=check-green-${M:0:12}… age=${_sage}s"
ops_row "step=verify state=ok stamp=M=${M:0:12}"

# ── 5 复审要件（O-70260 祖先语义——尖本体或祖先证成 sha 在案；
#    M 之祖先集含原尖，复审钉原尖经 merge-base 证成存活）──────────
if [ "${O_LP_SKIP_REVIEW:-0}" != "1" ] && [ -n "$DSN" ]; then
	BRE=$(bre_esc "$BR")
	ROK=""
	for rs in $(q "SELECT DISTINCT substring(note from 'sha=([0-9a-f]{40})') FROM ops_event /* lp:rok */
		WHERE note ~ '^复审过[[:space:]]*sha=[0-9a-f]{40}'
		AND note ~ '${BRE}([^0-9A-Za-z/_-]|\$)'"); do
		git merge-base --is-ancestor "$rs" "$M" 2>/dev/null && ROK="$rs" && break
		done
	[ -n "$ROK" ] || die review "复审过行缺/sha 非 M 祖先——分席闸不归本件裁（D-70220）"
fi
res_line review ok "rok=${ROK:-stubbed}"
ops_row "step=review state=ok"

# ── 6 落地：末刻resync→ff推→ls-remote对拍（WOUND③——簿记在对拍后；
#    O-70380窗内漂移根修——推前fetch+祖先判，漂移工树末刻再合，
#    docs/态势.md单件漂移戳随树迁、他件漂移原地重验，上界3拍；O-70370⑧拒因分诊嵌环内）─────
LP_RESYNC=0
while :; do
	git fetch origin master -q 2>/dev/null || true # tolerate: fetch败=沿用旧ref——push远端自拒兜底
	if ! git merge-base --is-ancestor origin/master "$M" 2>/dev/null; then
		LP_RESYNC=$((LP_RESYNC+1))
		[ "$LP_RESYNC" -le 3 ] \
			|| die push "末刻resync第${LP_RESYNC}拍窗内master持续漂移——让位人工"
		OLD_M=$M
		if ( cd "$WT" && git merge --no-ff -m "merge: landpipe $TICKET——末刻resync origin/master（O-70380窗内漂移共存根修）
前尖=$OLD_M；verify窗内master前进致ff断——merge --no-ff保原尖为祖先
（复审绑定经O-70260祖先语义存活）。漂移面见分步行；戳处置=态势页
单件漂移戳随树迁/他件漂移原地重验。冲突即停报不自动瞎合。

坑处置:合流机械步——判词承支尖commit体，无新坑" origin/master >/dev/null 2>&1 ); then
			M=$(git -C "$WT" rev-parse HEAD 2>/dev/null) # tolerate: 败=空串落下行判拒
			[ -n "$M" ] && [ "$M" != "$OLD_M" ] \
				|| die push "末刻resync后HEAD不可解/未变(Already-up-to-date竞动)"
		else
			( cd "$WT" && git merge --abort >/dev/null 2>&1 ) || true # tolerate: abort败=本不在merge态
			bash "$REPO/scripts/cognition/escalate.sh" '探测席' '' '部署' \
				"landpipe_resync_conflict_${TICKET}" "部署/landpipe_resync_conflict/$TICKET" \
				"landpipe $TICKET 支=$BR 尖=${SHA_IN:0:12} 末刻resync对origin/master合冲突——语义裁决归会话/唤知" \
				>/dev/null 2>&1 || true # tolerate: 升件末环——写败无二级径
			die push "末刻resync合origin/master冲突已abort+升件——语义裁决归会话"
		fi
		DRIFT=$(git -c core.quotepath=false -C "$WT" diff --name-only "$OLD_M" "$M" 2>/dev/null | sort -u) # tolerate: diff败=空串→落重验保守向（quotepath=false——CJK径裸文对态势页判据，quotepath 转义形永不等=假重验）
		if [ "$DRIFT" = "docs/态势.md" ]; then
			cp "$GD/check-green-$OLD_M" "$GD/check-green-$M" 2>/dev/null \
				|| die resync "态势页漂移戳迁写败（$GD/check-green-${OLD_M:0:12}…→${M:0:12}…）"
			res_line resync ok "态势页漂移戳随树迁 old=${OLD_M:0:12} M=${M:0:12}"
			ops_row "step=resync state=ok kind=statepage old=${OLD_M:0:12} M=${M:0:12}"
		else
			( cd "$WT" && bash -c "$CHECK_ALL" ) >/dev/null 2>&1 \
				|| die resync "末刻resync码面漂移后check_all红（M=${M:0:12} drift=$(printf '%s' "$DRIFT" | head -1)）——闸不过不落地"
			[ -n "$GD" ] && [ -f "$GD/check-green-$M" ] \
				|| die resync "码面漂移重验后裸戳缺席 $GD/check-green-$M"
			res_line resync ok "码面漂移原地重验 old=${OLD_M:0:12} M=${M:0:12} drift=$(printf '%s' "$DRIFT" | head -1)"
			ops_row "step=resync state=ok kind=reverify old=${OLD_M:0:12} M=${M:0:12}"
		fi
		continue
	fi
	if ( cd "$REPO" && bash -c "$PUSH_CMD origin $M:master" ) >"$LOGDIR/push.log" 2>&1; then
		break
	fi
	git fetch origin master -q 2>/dev/null || true # tolerate: 同上——败按旧ref判
	if git merge-base --is-ancestor origin/master "$M" 2>/dev/null; then
		PWHY="未分诊"
		if grep -qE '无绿戳|绿戳已陈|check-green' "$LOGDIR/push.log" 2>/dev/null; then PWHY="戳拒(无/陈绿戳)"
		elif grep -qE '形闸|票号|支名字符' "$LOGDIR/push.log" 2>/dev/null; then PWHY="形闸拒"
		elif grep -qE 'non-fast-forward|fetch first|stale|behind' "$LOGDIR/push.log" 2>/dev/null; then PWHY="远端拒(非ff)"
		elif grep -qE 'Could not resolve|timed out|Connection refused|Network is unreachable|Temporary failure' "$LOGDIR/push.log" 2>/dev/null; then PWHY="网阻"
		fi
		PLAST=$(tail -2 "$LOGDIR/push.log" 2>/dev/null | paste -sd'|' -)
		die push "git_push rc≠0 拒因=$PWHY（M=${M:0:12}→master）远端未漂移 last=${PLAST:-?} log=$LOGDIR/push.log——未簿记"
	fi
	# 推败且窗内再漂移——回环顶走漂移分支（LP_RESYNC 上界兜死循环）
done
# ls-remote 瞬断根修（O-70450——70380 实证 push 成而验证器返空
# remote=? 单拍即 die=僵尸票）：返空/未含重试 3 拍×10s 再 die，
# 同⑨ bind fetch 重试径——传播延迟/瞬断不再杀已成 push 的链。
REMOTE_M=""
for _lsr in 1 2 3; do
	REMOTE_M=$(bash -c "$LSREMOTE" 2>/dev/null | awk '{print $1}')
	[ "$REMOTE_M" = "$M" ] && break
	[ "$_lsr" -lt 3 ] && sleep "${O_LP_LSREMOTE_SLEEP:-10}"
done
[ "$REMOTE_M" = "$M" ] \
	|| die push "ls-remote 对拍不符 remote=${REMOTE_M:-?}≠M=${M:0:12}（3拍×${O_LP_LSREMOTE_SLEEP:-10}s 重试毕）——推报成功但远端未含，簿记拒落（WOUND③实证面）"
git fetch origin master -q 2>/dev/null || true # tolerate: fetch 败=沿用旧 ref，落成行照写
res_line push ok "remote_master=$M"
ops_row "step=push state=ok remote_master=${M:0:12}"

# ── 7 簿记：落成行——只在 ls-remote 实证后（物理不可能假账）───────
N=$(printf '%s' "落成 支=$BR 尖=$SHA_IN merge=$M 径=landpipe(O-70320链式固化)——ff合master+ls-remote对拍实证,会话零陪跑" | sed "s/'/''/g")
if [ -n "$DSN" ] && ! "$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
	VALUES('落地件','落地','$TICKET','$N')" >/dev/null 2>&1; then
	# 簿记写败静默根修（O-70370⑩）：远端已合而落成行缺=§4.5 僵尸票/
	# landq 拒配对断病灶——say 断流警不够，escalate 升件逼会话补账。
	bash "$REPO/scripts/cognition/escalate.sh" '探测席' '' '部署' \
		"landpipe_bookfail_${TICKET}" "部署/landpipe_bookfail/$TICKET" \
		"landpipe $TICKET merge=${M:0:12} 已上 master 但落成行 INSERT 败——簿记欠账须补落成支=$BR 尖=$SHA_IN merge=$M" \
		>/dev/null 2>&1 || true # tolerate: 升件末环——写败无二级径
	say "⚠️ 落成行写败已升件——远端已合,簿记欠账"
fi
res_line book ok "merge=$M"
ops_row "step=book state=ok merge=$M"

# ── 8 部署：deploy_at_sha 显式 sha+SG 镜像/健康对拍（WOUND④）───────
DEP_STATE="skip"
if [ "$NODEPLOY" = 1 ]; then
	res_line deploy skip "--no-deploy"
	ops_row "step=deploy state=skip"
else
	# deploy_verify 假绿根修（O-70370⑪）：DEP_STATE 显式变量追踪——
	# 原 tail-1 grep 'step=deploy' 会被后写 deploy_verify 行覆盖/掩蔽
	# deploy fail（deploy_at_sha 败后对拍 ok 反写 deploy ok=账实分叉）。
	O_DEPLOY_AT_REPO="$REPO" bash -c "$DEPLOY $M" >"$LOGDIR/deploy.log" 2>&1 \
		|| { DEP_STATE="fail"; res_line deploy fail "deploy_at_sha rc≠0（sha=$M 显式实参）log=$LOGDIR/deploy.log"; ops_row "step=deploy state=fail sha=$M"; say "⚠️ 落成已立但部署败——追 deploy_at_sha 输出 log=$LOGDIR/deploy.log"; }
	if [ "$DEP_STATE" != "fail" ]; then
		DEP_STATE="ok"
		# 部署后 SG 对拍：镜像 tag==o-core:<M12> ∧ 健康态∈{healthy,none}
		INS=$($SSH "$SG" "docker inspect o-core --format '{{.Config.Image}}|{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}'" 2>/dev/null || true) # tolerate: ssh 败=空串落下行判拒
		EXP="o-core:${M:0:12}"
		case "$INS" in
			"$EXP|healthy"|"$EXP|none")
				res_line deploy ok "image=$EXP health=${INS##*|}"
				ops_row "step=deploy state=ok image=$EXP";;
			"")
				DEP_STATE="verify_fail"
				res_line deploy_verify fail "ssh 对拍无回包"
				ops_row "step=deploy_verify state=fail";;
			*)
				DEP_STATE="verify_fail"
				res_line deploy_verify fail "SG 实况=$INS 期望=$EXP|healthy——白跑旧件实证面"
				ops_row "step=deploy_verify state=fail actual=$INS";;
		esac
	fi
fi

# ── 终态 ────────────────────────────────────────────────────────
printf 'verdict=landed sha=%s merge=%s deploy=%s ts=%s\n' "$SHA_IN" "$M" "${DEP_STATE:-?}" "$(date -Is)" >> "$RES"
ops_row "verdict=landed merge=$M deploy=${DEP_STATE:-?}"
say "✅ 落成 $BR 尖=${SHA_IN:0:12} merge=${M:0:12} deploy=${DEP_STATE:-?}（result=$RES）"
lp_cleanup
case "$DEP_STATE" in fail|verify_fail) exit 2;; esac
exit 0
