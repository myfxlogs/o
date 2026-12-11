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
# O-70550 落地守卫 autopilot——机械异常自助层（业主令 2026-12-08，
#   证=12-07~08 直部署潮外席人肉五烧：验证死手动重启×3/顶牛手动
#   rebase×5/迁移号撞车拆弹×1/脏树免疫trailer补办×2/pkill自杀×3，
#   机械异常占落地工作量80%）：
#   ⑬顶牛自闭环——末刻resync 上界耗尽不再裸 die 让位：escalate
#     升件带 diff 摘要（master 漂移面三点差集），语义裁决仍归人；
#   ⑭迁移号中央预约——fin_mig_alloc 分配表（fin_0361）+
#     scripts/mig_alloc.sh 单语句原子取号，撞车源头消失；
#   ⑮验证死自动重跑——check_all 进程亡无判词无戳（被杀/OOM/
#     外部 pkill——rc≠0 且 log 无 ❌/✅ [check-all] 终判行）自动
#     重跑，上限 O_LP_VERIFY_RERUN=2 防死循环；真红判词直通不重跑；
#   ⑯脏树/免疫trailer 验前预检——git status --porcelain 非空
#     或 check_immune 红即拒即报，把闸红从验证末端（check_all
#     全谱 ~30min 后才见）提到动手前；
#   ⑰直部署径自动消化——--digest 模式：扫 ops_event 收口绑定行
#     lane=direct 最新者，预检（已落地/支尖漂移/复审缺/尝试预算/
#     败因分类）后串行唤起本件全链——收口落账→无人接力自转。
#   ⑱票态负闸（O-100002——O-99995 aff59baa 实证：CTO 阻断后 digest
#     仍 spawn、verify 中 Land 签 rejected 靠人工杀停）——消化链
#     正面要件之外补负面要件：tickets.db 权威票态 closed|reviewing
#     =待消化放行，其余态/不可读 fail-closed；digest 扫描期+轮次序
#     （收口后 rejected 无新一轮恢复链）双闸；bind 后/push 前/
#     deploy 前三处权威态复核——不可逆外溢步前负闸 abort。
#     O-100012① deploy 步复核改走 lp_deploy_gate 专用白名单
#     （closed|reviewing|landed|deployed）——landed=已合待署正是
#     deploy 步存在意义，簿记转录先于闸读的竞态输家不再自锁
#     （O-100010 f843e4c4 实证）；bind/push 前闸语义不动。
#
# 边界：本件=会话道（lane=direct 显式声明）专属机械链——lane=train
# 归 land_queue 列车、lane 未声明 fail-closed 拒；复审过要件沿用
# O-70260 祖先语义（尖本体或其祖先证成 sha 在案）。同步段取
# merge --no-ff origin/master（deploypipe 机械重并先例）非 rebase——
# rebase 重写提交断复审祖先绑定，merge 保原尖为 M 祖先=复审绑定存活；
# 冲突即 abort+停报+升件，不自动瞎合。
#
# 用法：scripts/landpipe.sh <票号> <收口sha40> [--no-deploy]
#       scripts/landpipe.sh --digest [--dry-run] [--max N]
#   rc0=全链落成（deploy=ok|skipped）；rc2=已落成但部署段败；
#   rc1=链断于落成前（步态见 result 文件+ops_event 分步行）。
#   --digest=直部署径收口行自动消化拍（o-landpipe-digest.timer 驱；
#   每票串行唤起本件同径——预检不过跳过不烧验证）。
# 桩测缝：O_LP_REPO/O_LP_PSQL/O_LP_DSN/O_LP_ENVF/O_LP_CHECK_ALL/
#   O_LP_PUSH/O_LP_WT/O_LP_LOCK/O_LP_DEPLOY/O_LP_SG/O_LP_SSH/
#   O_LP_RESULT_DIR/O_LP_SKIP_REVIEW=1（桩测旁路复审闸）/
#   O_LP_LOGDIR（证据链日志根，缺省 $RDIR/landpipe-<票>-logs）/
#   O_LP_FETCH（bind fetch 命令串，缺省 git fetch origin -q --prune）/
#   O_LP_LSREMOTE（push 后 ls-remote 对拍命令串，缺省 git ls-remote
#   origin master）/O_LP_LSREMOTE_SLEEP（对拍重试间隔秒，缺省10）/
#   O_LP_VERIFY_RERUN（验证死重跑上限，缺省2）/O_LP_VERIFY_RERUN_SLEEP
#   （重跑间隔秒，缺省5）/O_LP_DIGEST_MAX（digest 单拍票数上限，
#   缺省3）/O_LP_DIGEST_ATTEMPTS（同票同 sha 自动尝试上限，缺省3）/
#   O_LP_DIGEST_LOCK（digest 单飞锁，缺省 /tmp/o-landpipe-digest.lock）/
#   O_LP_TDB（票态负闸 tickets.db 径，缺省 /opt/o-research/share/
#   tickets.db——O-100002 权威态面）/
#   O_LP_DIGEST_BEAT_S（LPDIG headless beat 间隔秒，缺省60）。
set -uo pipefail

DIGEST=0
if [ "${1:-}" = "--digest" ]; then DIGEST=1; shift; fi
TICKET=${1:-}
SHA_IN=${2:-}
NODEPLOY=0
LP_SELF=$(cd "$(dirname "${BASH_SOURCE[0]}")" 2>/dev/null && pwd)/$(basename "${BASH_SOURCE[0]}") # tolerate: cd 败=相对径——子件唤起仍在 $REPO 内自洽
# O-71070 分段计时账——同目录 stage_timing.sh 源入；缺席=空桩降级
# （旧树/桩测件无此件时计时静默跳，不翻主径）。
if [ -f "${LP_SELF%/*}/stage_timing.sh" ]; then . "${LP_SELF%/*}/stage_timing.sh"; else stg_begin(){ :;}; stg_mark(){ :;}; stg_end(){ :;}; fi
for a in "$@"; do [ "$a" = "--no-deploy" ] && NODEPLOY=1; done
[ "$DIGEST" = 1 ] && { TICKET=""; SHA_IN=""; } # digest 旗标占 $1——归一空票防 LOGDIR/LOCK 名污染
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
	lp_verify_state clear # O-100016⑤在飞态清——一切终态（die/正常退）verify 证伪不留陈行
}
die() { # $1=步名 $2=因由——终态物化三件套（result+ops_event+stderr）后退
	local step="$1" why="$2"
	res_line "$step" fail "$why"
	printf 'verdict=failed step=%s ts=%s\n' "$step" "$(date -Is)" >> "$RES" 2>/dev/null || true # tolerate: verdict 写败=step fail 行已在案
	ops_row "step=$step state=fail detail=$why"
	say "❌ $step 败——$why（result=$(res_path)）"
	lp_cleanup
	stg_end "fail" "step=$step $why"
	exit "${3:-1}"
}

# ── 0 参数闸（缺参/形坏=立即显式红——WOUND④静默死根修面）──────────
#    --digest 模式无票参——候选票由 lp_digest 自扫 ops_event 回执面。
if [ "$DIGEST" != 1 ]; then
	[ -n "$TICKET" ] && [ -n "$SHA_IN" ] \
		|| { echo "❌ [landpipe] 用法: landpipe.sh <票号> <收口sha40> [--no-deploy] | --digest [--dry-run] [--max N]" >&2; exit 2; }
	printf '%s' "$TICKET" | grep -qE '^O-[0-9]+$' \
		|| { echo "❌ [landpipe] 票号形坏: $TICKET（要 O-<数字>）" >&2; exit 2; }
	printf '%s' "$SHA_IN" | grep -qE '^[0-9a-f]{40}$' \
		|| { echo "❌ [landpipe] sha 形坏: ${SHA_IN:0:20}（要 40hex 全 sha）" >&2; exit 2; }
fi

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
LOCK="${O_LP_LOCK:-/tmp/o-landpipe-${TICKET:-digest}.lock}"
RDIR="${O_LP_RESULT_DIR:-/tmp}"
LOGDIR="${O_LP_LOGDIR:-$RDIR/landpipe-${TICKET:-digest}-logs}"
WT="" # tolerate: die 早于 §2 建树——lp_cleanup 空值即跳
mkdir -p "$RDIR" "$LOGDIR" 2>/dev/null || true # tolerate: 建败=/tmp 恒在案或 res/log 写败降级 stdout
res_path() { echo "$RDIR/landpipe-${TICKET:-digest}.result"; }
RES="$(res_path)"
# O-71070 分段计时起跑锚——digest 模式 TICKET 空归一 "digest"（子件
# landpipe 各自 begin 同账面，digest 拍级行与票级行同 JSONL 域）。
stg_begin landpipe "${TICKET:-digest}" "${SHA_IN:0:12}"
BR_SAFE_RE='^[A-Za-z0-9][A-Za-z0-9._/-]*$'
STAMP_FRESH_S=14400 # 4h——pre-push 6h 窗留 2h 余量（deploypipe 5h 同族取严）
res_line() { # $1=步 $2=态 $3=细节——状态物化非 stdout 依赖（WOUND②）
	printf '%s step=%s state=%s detail=%s\n' "$(date -Is)" "$1" "$2" "${3:-}" >> "$RES" 2>/dev/null \
		|| true # tolerate: result 写败=降级 stdout-only，ops_event 分步行兜底
	stg_mark "$1" "$2" "${3:-}" # O-71070：res_line=段界唯一物化点——步态行即计时 mark（fail 态经 die 同径落）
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

# ── O-100016④⑤ verify 段三问余件——在飞态可见+败回流必答 ──────────
# ⑤pipe 在飞态：ops_headless 'LPVERIFY' 行=verify 段在飞证据（pipe 面
# 与 LPDIG alive 同构）——段首写 'verify <票> <支尖12>'，verify ok/一切
# die 经 lp_cleanup 归 clear（DELETE——在飞证伪不留陈行）。resync 段
# 复验属 push 步辖不入本面（push 段自有 ops_row 分步行）。
lp_verify_state() { # $1=state|'clear'
	[ -n "$DSN" ] || return 0
	if [ "$1" = "clear" ]; then
		"$PSQL" "$DSN" -qAt -c "DELETE FROM ops_headless WHERE ticket='LPVERIFY'" >/dev/null 2>&1 # tolerate: 清败=陈行下拍覆写
	else
		"$PSQL" "$DSN" -qAt -c "INSERT INTO ops_headless(ticket,seat,state,last_activity)
			VALUES('LPVERIFY','落地件','$(sqlq "$1")',now())
			ON CONFLICT (ticket) DO UPDATE SET seat=EXCLUDED.seat,state=EXCLUDED.state,last_activity=now(),updated_at=now()" >/dev/null 2>&1 # tolerate: 写败=pipe 面缺席不阻 verify
	fi
}
# ④回流必答——verify 败三问机器答：①超时阈=O_LP_VERIFY_TIMEOUT_S
# (缺省3600s，lp_run_check_all 内 timeout 包)；②谁接盘=lp_digest 定时
# 拍自动重试(attempt≤O_LP_DIGEST_ATTEMPTS=3，票态闸负闸在案)；③是否自动
# 回流驳回=否——verify 败非复审 verdict，票态不自动改，踹原施工席裁决
# （码红=返工径/超时=环境查因径；席未解落 say 候人工）。
lp_verify_kick() { # $1=败因短述
	local seat
	seat=$(sqlite3 "$TDB" "SELECT assignee FROM tickets WHERE ticket='$TICKET'" 2>/dev/null | head -1)
	[ -n "$seat" ] || seat=$(q "SELECT seat FROM ops_headless WHERE ticket='$TICKET' LIMIT 1" | head -1)
	if [ -n "$seat" ]; then
		bash /opt/o-research/bin/seat_send.sh "$seat" \
			"[landpipe] $TICKET verify 败——$1。接盘=digest下拍重试(attempt≤3)；判词=码红返工/超时查环境，自行裁决勿改票态" >/dev/null 2>&1 \
			&& say "verify-kick→$seat 已投" || say "verify-kick→$seat 投败（digest 账行兜底）" # tolerate: 踹败不阻 die
	else
		say "verify-kick 席位未解（$TICKET assignee/headless 双空）——die 账行已落候人工"
	fi
}

# ── O-100002 票态负闸件——tickets.db 权威态/轮次序（spec 验收①②③⑥）──
# 消化链原只认正面要件（收口行+复审过祖先+绿戳+支尖绑定）；负面要件
# （rejected/返工/非待审）必须同拍核——O-99995 aff59baa 实证：CTO
# 阻断落 ops_event 后 digest 仍 spawn，verify 中 Land 签 rejected 才
# 人工杀停。权威面=tickets.db（seat_ticket 台账）：state 词表
# dispatched|accepted|building|closed|reviewing|rejected|landed|
# deployed|dropped；待消化=closed|reviewing（Land 复审签是消化链
# 正常段非接管——机械落地仍归本件）。库缺席/sqlite3 缺/查询败=
# 态不可知 fail-closed，禁默认放行。
TDB="${O_LP_TDB:-/opt/o-research/share/tickets.db}"
lp_tdb_ok() { [ -f "$TDB" ] && command -v sqlite3 >/dev/null 2>&1; }
lp_ticket_state() { # <O-N>→stdout=state（rc1=库缺席/sqlite3缺/查询败）
	lp_tdb_ok || return 1
	sqlite3 "$TDB" "SELECT state FROM tickets WHERE ticket='$1'" 2>/dev/null
}
lp_state_gate() { # <tid> <ctx> rc0=待消化放行 rc1=负闸拒/态不可读
	local st
	st=$(lp_ticket_state "$1") || { say "❌ $2 票态不可读（$TDB）——fail-closed"; return 1; }
	[ -n "$st" ] || { say "❌ $2 票台账无 $1 行——态不可知 fail-closed"; return 1; }
	case "$st" in closed|reviewing) return 0;; esac
	say "❌ $2 票态=$st 非待消化（closed/reviewing 外全拒——rejected/返工/已落地负闸）"
	return 1
}
# deploy 步专用闸（O-100012①——O-100010 f843e4c4 实证自锁：merge 已在
# master 而 deploy 步被负闸拦——簿记转录 tickets.db state=landed 先于
# deploy 闸读，landed=已合待署正是 deploy 步存在的意义，拿它当拒部署
# 理由=deploy 步永远无法在输家竞态下执行）。白名单=closed|reviewing|
# landed|deployed（消化/簿记/已署正态全放）；dispatched|accepted|
# building=返工负态、rejected|dropped=裁定负态、态不可读=fail-closed
# 照拒。bind/push 前闸仍走 lp_state_gate（closed|reviewing——防消化
# 本意不动，spec 禁区①）。
lp_deploy_gate() { # <tid> <ctx> rc0=deploy步放行 rc1=负闸拒/态不可读
	local st
	st=$(lp_ticket_state "$1") || { say "❌ $2 票态不可读（$TDB）——fail-closed"; return 1; }
	[ -n "$st" ] || { say "❌ $2 票台账无 $1 行——态不可知 fail-closed"; return 1; }
	case "$st" in closed|reviewing|landed|deployed) return 0;; esac
	say "❌ $2 票态=$st 非 deploy 步白名单（closed/reviewing/landed/deployed 外全拒——返工/裁定负态）"
	return 1
}

# ── O-70550 autopilot 件：验证死重跑径+直部署径自动消化 ──────────
# lp_run_check_all —— check_all 唤起+验证死自愈（⑮）：
#   rc≠0 且日志无 ✅/❌ [check-all] 终判行=进程亡无判词（被杀/
#   OOM/外部 pkill——机械死非码红）→自动重跑，上限 O_LP_VERIFY_
#   RERUN=2；终判在=真红真绿直通不重跑（重跑不掩码码红）。败因
#   取末跑日志 LP_CA_LOG（rerun 分件不覆写——证据链不断）。
LP_CA_LOG=""
lp_run_check_all() { # $1=日志基名（check_all/check_all.resync）
	local base="$1" attempt=0 max="${O_LP_VERIFY_RERUN:-2}" log rc
	# O-100016④verify三问①超时阈机读：check_all 无内建超时——挂死
	# verify 窗=全链最脆环无界等。O_LP_VERIFY_TIMEOUT_S 缺省3600s
	# （全谱 uncached 实测25-40min 上界外加裕量；缓存热跑远快于此）。
	# rc=124=timeout 命中——日志补标记行供上层分诊（超时≠码红：
	# 机死可重试径与判词红分流，终判行缺席时本就走重跑段）。
	while :; do
		attempt=$((attempt+1))
		if [ "$attempt" -eq 1 ]; then log="$LOGDIR/$base.log"; else log="$LOGDIR/$base.log.rerun$attempt"; fi
		LP_CA_LOG="$log"
		( cd "$WT" && timeout "${O_LP_VERIFY_TIMEOUT_S:-3600}" bash -c "$CHECK_ALL" ) >"$log" 2>&1
		rc=$?
		[ "$rc" -eq 0 ] && return 0
		[ "$rc" -eq 124 ] && printf 'lp_verify_timeout=1 limit=%ss\n' "${O_LP_VERIFY_TIMEOUT_S:-3600}" >> "$log" # tolerate: 标记写败=rc 语义仍在
		# 终判行在=check_all 自身判完——机械死与码红分流只认判词不认 rc
		grep -qE '✅ \[check-all\]|❌ \[check-all\]' "$log" 2>/dev/null && return 1
		[ "$attempt" -le "$max" ] || { say "❌ check_all 连死${attempt}跑无判词——真死非瞬死让位人工（上限重跑$max）log=$log"; return 1; }
		say "⚠️ check_all 进程亡无判词（第${attempt}跑 rc=$rc）——自动重跑第$((attempt+1))跑（上限$max）log=$log"
		sleep "${O_LP_VERIFY_RERUN_SLEEP:-5}"
	done
}

lp_postmerge_bootstrap() { # $1=步名 $2=日志基名——merge 后 gen 面按合并树再生，防 verify 绑合并 sha 用支尖陈 gen
	local step="$1" base="$2" dirty
	( cd "$WT" && bash "$REPO/scripts/bootstrap_worktree.sh" ) >"$LOGDIR/$base.log" 2>&1 \
		|| die "$step" "postmerge bootstrap_worktree 败——merge后gen再生缺则 verify 绑合并sha必假红 log=$LOGDIR/$base.log"
	dirty=$(cd "$WT" && git status --porcelain 2>/dev/null | head -5 | paste -sd'|' -) # tolerate: git 败=空串→判净
	[ -z "$dirty" ] \
		|| die "$step" "postmerge bootstrap后工树脏（porcelain 非空：$dirty）——check_all 戳闸同判据拒盖戳，先清树再验"
}

# lp_digest —— 直部署径收口行自动消化拍（⑰）：
#   候选=ops_event 收口绑定行（完工系事件词+席∉复审/落地件）每票
#   最新一行，lane=direct 且支名/sha 齐者；逐票机械预检不过即跳
#   （不写 spawn 行不烧验证）：grace 窗/已落地祖先/支尖漂移/复审
#   缺/尝试预算尽/败因终态/在途锁。过检者串行唤起本件同径全链——
#   「收口落账→无人接力自转」的消化面；语义例外（合冲突/绑定漂移/
#   lane 非 direct）仍由 landpipe die+escalate 人工裁决——digest
#   只把「该跑没跑」从人肉接力收回机械拍，不越权替判。
lp_digest() {
	local dry=0 dmax="${O_LP_DIGEST_MAX:-3}" attmax="${O_LP_DIGEST_ATTEMPTS:-3}" grace="${O_LP_DIGEST_GRACE_S:-120}"
	while [ $# -gt 0 ]; do
		case "$1" in
			--dry-run) dry=1; shift;;
			--max) dmax="${2:-$dmax}"; shift 2;;
			*) shift;;
		esac
	done
	case "$dmax" in ''|*[!0-9]*) dmax=3;; esac
	case "$attmax" in ''|*[!0-9]*) attmax=3;; esac
	case "$grace" in ''|*[!0-9]*) grace=120;; esac
	say "═══ digest 拍起跑 dry=$dry max=$dmax attmax=$attmax grace=${grace}s self=$LP_SELF ═══"
	local dlock="${O_LP_DIGEST_LOCK:-/tmp/o-landpipe-digest.lock}"
	exec 8>"$dlock" 2>/dev/null || { say "❌ digest 锁不可开 $dlock——让位"; return 1; }
	flock -n 8 || { say "他 digest 实例在途——让位（锁=$dlock）"; return 0; }
	# LPDIG headless beat——timer 起跑=单元活证（LANDQ/UNITW 同构）；
	# beat 环挂 digest 父壳存活续搏：串行子件 landpipe 长跑期照产
	# 不假死；父亡（含 SIGKILL 孤儿化）kill -0 探得即自灭不留伪活证。
	LP_DIGEST_PID=$$
	# beat 子壳三防：①exec 闭 fd8/9——后代（含 sleep 孤儿）不持 digest
	# 锁不堵下拍 flock；②stdout/stderr→/dev/null——孤儿不占调用方管道
	# （$( ) 命令替换须全 fd 关闭才返回，曾致 dry-run 假死）；③sleep
	# &+wait+TERM trap 连坐——kill beat 壳时 sleep 同灭不留 3600s 尸。
	( SLP=""; trap '[ -n "$SLP" ] && kill "$SLP" 2>/dev/null; exit 0' TERM INT
	  exec 8>&- 9>&- >/dev/null 2>&1
	  while kill -0 "$LP_DIGEST_PID" 2>/dev/null; do
		[ -n "$DSN" ] && "$PSQL" "$DSN" -qAt -c "INSERT INTO ops_headless(ticket,seat,state,last_activity)
			VALUES('LPDIG','落地件','alive',now())
			ON CONFLICT (ticket) DO UPDATE SET seat=EXCLUDED.seat,state=EXCLUDED.state,last_activity=now(),updated_at=now()" >/dev/null 2>&1
		sleep "${O_LP_DIGEST_BEAT_S:-60}" & SLP=$!
		wait "$SLP" 2>/dev/null; SLP=""
	done ) &
	LP_BEAT_PID=$!
	trap 'kill "$LP_BEAT_PID" 2>/dev/null || true' EXIT # tolerate: beat 已自灭/未起=kill 空打不阻退
	# 账面可达闸——候选面=账内事实，psql 不可达=不可知 fail-closed
	[ -n "$DSN" ] && [ -n "$(q 'SELECT 1')" ] \
		|| { say "❌ digest 账面不可达（DSN/psql）——fail-closed 本拍让位"; return 1; }
	# O-100002⑥ 票台账可达闸——tickets.db 缺席/sqlite3 缺=负闸全盲，
	# fail-closed 本拍让位（spec 禁查询失败默认放行）。
	lp_tdb_ok || { say "❌ digest 票台账不可达（$TDB/sqlite3 缺）——负闸盲 fail-closed 本拍让位"; return 1; }
	cd "$REPO" 2>/dev/null || { say "❌ digest 仓径不可达 $REPO"; return 1; }
	bash -c "$FETCH" >/dev/null 2>&1 \
		|| { sleep 3; bash -c "$FETCH" >/dev/null 2>&1; } \
		|| { say "❌ digest fetch 败×2——远端实态不可知本拍让位"; return 1; }
	# 候选扫描——每票最新收口系行（id DESC 取首）FIFO id ASC 消化；
	# cid=收口行 id 作「本 sha 活动窗」下界（旧 sha 历史行不污染判读）。
	# stderr 落盘——空集=常态零候选，语法错/库面异常须可辨（静默死防）。
	local cand
	cand=$("$PSQL" "$DSN" -qAt -c "SELECT ticket,br,bsha,lane,epoch_ts,cid FROM (
		SELECT 'O-'||tn AS ticket,
			substring(note from '支=([A-Za-z0-9._/-]+)') AS br,
			COALESCE(substring(note from '@ sha=([0-9a-f]{40})'),
				 substring(note from ' sha=([0-9a-f]{40})'),
				 substring(note from '尖=([0-9a-f]{40})')) AS bsha,
			substring(note from 'lane=([a-z]+)') AS lane,
			extract(epoch from ts)::bigint AS epoch_ts, id AS cid
		FROM (
			SELECT DISTINCT ON (tn) tn, ts, note, id FROM (
				SELECT e.id, e.ts, e.note,
					-- O-70960：ticket 列 O 号=归属键唯一（去尾锚收 O-tidR 变体归本票），
					-- 非空他票/O形值不再落 note 链；空/非O形 ticket 才走机读头→工单#→自由文本 legacy 链。
					COALESCE(substring(e.ticket from '^(?:O-|工单#)?([0-9]+)'),
						substring(e.note from '\\[施工收口:O-([0-9]+)\\]'),
						substring(e.note from '工单#([0-9]+)'),
						substring(e.note from 'O-([0-9]+)([^0-9]|$)')) AS tn
				FROM ops_event e
				WHERE e.seat NOT IN ('复审席','落地件')
				  AND (e.event ~ '完工|候审|施工收口|工单完工|回执'
				       OR e.note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)')
				  AND e.ts > now() - interval '30 days'
			) x WHERE tn ~ '^[0-9]+$'
			ORDER BY tn, id DESC
		) y
	) z ORDER BY cid ASC /* lp:digest:cand */" 2>"$LOGDIR/digest-scan.err")
	[ ! -s "$LOGDIR/digest-scan.err" ] || say "⚠️ digest 候选查询 stderr 非空——查 $LOGDIR/digest-scan.err（空集或为语法/库面异常）"
	stg_mark digest_scan ok "cand=$(printf '%s\n' "$cand" | grep -c .)" # O-71070：候选扫描段界
	# digest prio加权（业主令#20261211f②——P0件）：纯FIFO致P0合法化件
	# 排routine后（O-100023候O-71190实证）——候选集按prio ASC,cid ASC
	# 重序：prio读tickets.db剥P前缀归一（野值谱1/2/P1/P2/0/P3混杂），
	# 空/非数堕99=最低；同prio内保持cid FIFO原序。串行单链设计不变——
	# 变的是谁先上链非并发度。
	cand=$(printf '%s\n' "$cand" | while IFS='|' read -r _pt _pb _ps _pl _pe _pc; do
		[ -n "$_pt" ] || continue
		_pp=$(sqlite3 "$TDB" "SELECT prio FROM tickets WHERE ticket='$_pt'" 2>/dev/null | tr -d 'Pp' | head -1)
		case "$_pp" in ''|*[!0-9]*) _pp=99;; esac
		case "$_pc" in ''|*[!0-9]*) _pc=0;; esac
		printf '%03d|%010d|%s\n' "$_pp" "$_pc" "$_pt|$_pb|$_ps|$_pl|$_pe|$_pc"
	done | sort -t'|' -k1,1 -k2,2 | cut -d'|' -f3-)
	local spawned=0 skipped=0 now_s tid br bsha lane ets cid
	now_s=$(date +%s)
	while IFS='|' read -r tid br bsha lane ets cid; do
		[ -n "$tid" ] || continue
		printf '%s' "$tid" | grep -qE '^O-[0-9]+$' || continue
		case "$ets" in ''|*[!0-9]*) ets=0;; esac
		case "$cid" in ''|*[!0-9]*) cid=0;; esac
		# 预检① lane=direct——train 归列车/未声明 fail-closed（bind 同判据预滤）
		if [ "$lane" != "direct" ]; then say "跳 $tid——lane=${lane:-未声明} 非 direct"; skipped=$((skipped+1)); continue; fi
		[ -n "$br" ] && [ -n "$bsha" ] || { say "跳 $tid——支名/sha 绑定缺（br=${br:-?} sha=${bsha:-?}）"; skipped=$((skipped+1)); continue; }
		printf '%s' "$bsha" | grep -qE '^[0-9a-f]{40}$' || { say "跳 $tid——sha 形坏 ${bsha:0:12}"; skipped=$((skipped+1)); continue; }
		printf '%s' "$br" | grep -qE "$BR_SAFE_RE" || { say "跳 $tid——支名字符集外 $br"; skipped=$((skipped+1)); continue; }
		# 预检⓪ 票态负闸（O-100002①②——rejected/返工/非待审不 spawn
		# 不烧预算；轮次序=rejected 转移晚于收口行 epoch 且无其后新一轮
		# closed/reviewing/landed/deployed 恢复链→旧复审过不得消化本 sha）。
		local tst trej
		tst=$(lp_ticket_state "$tid") || { say "跳 $tid——票态不可读 fail-closed"; skipped=$((skipped+1)); continue; }
		case "$tst" in
			closed|reviewing) ;;
			*) say "跳 $tid——票态=${tst:-台账无行} 非待消化（负闸）"; skipped=$((skipped+1)); continue;;
		esac
		trej=$(sqlite3 "$TDB" "SELECT COUNT(*) FROM transitions t1 WHERE t1.ticket='$tid' AND t1.state='rejected' AND (t1.ts-2440587.5)*86400 > ${ets:-0} AND NOT EXISTS (SELECT 1 FROM transitions t2 WHERE t2.ticket=t1.ticket AND t2.state IN ('closed','reviewing','landed','deployed') AND (t2.ts-2440587.5)*86400 > (t1.ts-2440587.5)*86400)" 2>/dev/null) \
			|| trej="ERR"
		case "$trej" in
			0) ;;
			*) say "跳 $tid——轮次序负闸：收口后 rejected 在案无新一轮恢复链（trej=${trej:-空}）"; skipped=$((skipped+1)); continue;;
		esac
		# grace 窗——收口未满即跳（会话手动接力期不抢跑；落地后祖先判自滤）
		[ $((now_s - ${ets:-0})) -ge "$grace" ] || { say "跳 $tid——收口 grace 窗内（age=$((now_s-${ets:-0}))s<${grace}s）"; skipped=$((skipped+1)); continue; }
		# 预检② 已落地——祖先判（landed 簿记后自滤；sha 对象缺席=支未取跳过）
		git merge-base --is-ancestor "$bsha" origin/master 2>/dev/null && { say "跳 $tid——已落地（尖 ∈ origin/master）"; skipped=$((skipped+1)); continue; }
		git cat-file -e "$bsha^{commit}" 2>/dev/null || { say "跳 $tid——sha 非本地对象（支未取/GC）"; skipped=$((skipped+1)); continue; }
		# 预检③ 支尖绑定——landpipe bind 同判据预滤（本地支优先于 origin 支）
		local btip
		btip=$(git rev-parse --verify -q "refs/heads/$br" 2>/dev/null || git rev-parse --verify -q "refs/remotes/origin/$br" 2>/dev/null || true) # tolerate: 双缺=空串落下行判拒（支尖漂移跳因）
		[ "$btip" = "$bsha" ] || { say "跳 $tid——支尖漂移 tip=${btip:-无}≠收口sha（等新收口行）"; skipped=$((skipped+1)); continue; }
		# 预检③b 僵尸壳（O-99800/#81411 实证：远端支已删+本地壳残留→
		# 支尖判过→sync merge 撞「内容已上游」冲突白烧 spawn 预算）。
		# 判据=origin/$br 不可解（digest fetch --prune 后=远端真态）
		# 且本地壳在：cherry 无+=补丁集已全上游=票已落地死件跳过；
		# cherry 有+=支亡未上游——不自动续命，跳过待人工重推/结案。
		if ! git rev-parse --verify -q "origin/$br" >/dev/null 2>&1 \
			&& git rev-parse --verify -q "refs/heads/$br" >/dev/null 2>&1; then
			# cherry 输出 +/- 行：+ = 上游无等价补丁（未落），- = patch-id
			# 等价已上游；空=全祖先。无 + 行=补丁集已全上游=票已落地。
			if ! git cherry origin/master "$bsha" 2>/dev/null | grep -q '^+'; then
				say "跳 $tid——僵尸壳：远端支$br缺席且补丁集已全上游(cherry无+)=票已落地"
			else
				say "跳 $tid——僵尸壳：远端支$br缺席本地壳在(cherry有+)=支亡待人工重推/结案"
			fi
			skipped=$((skipped+1)); continue
		fi
		# 预检④ 复审过祖先预检——无复审不烧 check_all（landpipe step5 同判据预滤）
		local rok=0 rs BRE
		BRE=$(bre_esc "$br")
		for rs in $(q "SELECT DISTINCT substring(note from 'sha=([0-9a-f]{40})') FROM ops_event /* lp:digest:rok */
			WHERE note ~ '^复审过[[:space:]]*sha=[0-9a-f]{40}'
			AND note ~ '${BRE}([^0-9A-Za-z/_-]|\$)'"); do
			git merge-base --is-ancestor "$rs" "$bsha" 2>/dev/null && { rok=1; break; }
		done
		[ "$rok" = 1 ] || { say "跳 $tid——复审过未在案/非支尖祖先（等复审席）"; skipped=$((skipped+1)); continue; }
		# 预检⑤ 尝试预算+spawn 水位——同票同 sha 自动尝试上限（预算尽升件一次，
		# escalate 前缀 24h 去重兜底不刷屏）；smax=末次 spawn 行 id 作败因窗界。
		local att smax _av
		_av=$(q "SELECT count(*),COALESCE(max(id),0) FROM ops_event /* lp:digest:att */
			WHERE seat='落地件' AND ticket='$tid' AND note ~ 'landpipe_digest'
			AND note ~ 'sha=$bsha'")
		att=${_av%%|*}; smax=${_av##*|}
		case "$att" in ''|*[!0-9]*) att=0;; esac
		case "$smax" in ''|*[!0-9]*) smax=0;; esac
		if [ "$att" -ge "$attmax" ]; then
			say "跳 $tid——自动尝试预算尽 att=$att≥$attmax（等人工/新收口行）"
			bash "$REPO/scripts/cognition/escalate.sh" '探测席' '' '部署' \
				"landpipe_digest_budget_${tid}" "部署/landpipe_digest_budget/$tid" \
				"landpipe_digest $tid sha=${bsha:0:12} 自动尝试$attmax拍尽仍未落地——末态见 ops_event 分步行，人工裁决/新收口重置预算" \
				>/dev/null 2>&1 || true # tolerate: 升件末环——写败无二级径
			skipped=$((skipped+1)); continue
		fi
		# 预检⑥ 败因终态——本 sha 活动窗（cid∨末次 spawn 行 id 之后）末行
		# landpipe 步态=fail 且因由属人工裁决类→不再自动重试（语义例外保留：
		# 合冲突/绑定漂移/lane 拒——digest 不替人判）。窗界防旧 sha 败因误杀新 sha。
		local thr last
		thr=$(( ${cid:-0} > smax ? ${cid:-0} : smax ))
		last=$(q "SELECT note FROM ops_event /* lp:digest:last */
			WHERE seat='落地件' AND note ~ '^landpipe $tid ' AND id > $thr
			ORDER BY id DESC LIMIT 1")
		if printf '%s' "$last" | grep -q 'state=fail'; then
			case "$last" in
				*合冲突*|*收口sha漂移*|*支尖漂移*|*无支名/sha*|*非\ direct*|*字符集外*|*仓径不可达*|*票已落地*|*远端支*缺席*)
					say "跳 $tid——败因属人工裁决类不自动重试：${last:0:120}"; skipped=$((skipped+1)); continue;;
			esac
		fi
		# 预检⑦ 在途锁——landpipe 单飞锁探占即放（子件自取同径锁；
		# 在途=本拍让位不烧 spawn 预算）
		local tlock="${O_LP_LOCK:-/tmp/o-landpipe-$tid.lock}"
		( exec 8>"$tlock"; flock -n 8 ) 2>/dev/null \
			|| { say "跳 $tid——landpipe 在途（锁=$tlock）"; skipped=$((skipped+1)); continue; }
		[ "$dry" = 1 ] && { say "DRY 可消化 $tid br=$br 尖=${bsha:0:12} att=$((att+1))/$attmax"; spawned=$((spawned+1)); [ "$spawned" -ge "$dmax" ] && break; continue; }
		# digest_spawn 落账行——attempt 计数+审计（ticket 列=票号，
		# note 载 landpipe_digest+sha 全值=预算判据键）
		local dnote
		dnote=$(printf 'landpipe_digest 启 sha=%s attempt=%s br=%s——直部署径自动消化(O-70550)收口无人接力自转' "$bsha" "$((att+1))" "$br" | sed "s/'/''/g")
		"$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('落地件','落地','$tid','$dnote')" >/dev/null 2>&1 \
			|| say "⚠️ digest_spawn 行写败 $tid——仍唤起（预算按账面行计或少计一拍）"
		say "▶ 消化 $tid br=$br 尖=${bsha:0:12}（attempt=$((att+1))/$attmax）"
		local dlog="$LOGDIR/digest-$tid.log" xrc=0
		local cargs=("$tid" "$bsha")
		[ "$NODEPLOY" = 1 ] && cargs+=(--no-deploy)
		bash "$LP_SELF" "${cargs[@]}" >"$dlog" 2>&1 || xrc=$?
		say "■ $tid landpipe rc=$xrc log=$dlog"
		stg_mark digest_spawn "$([ "$xrc" = 0 ] && echo ok || echo fail)" "$tid rc=$xrc" # O-71070：子件唤起段界（子件自身全链另账）
		spawned=$((spawned+1))
		[ "$spawned" -ge "$dmax" ] && { say "单拍上限 $dmax 已满——余票下拍续消化"; break; }
	done <<< "$cand"
	say "═══ digest 拍讫 spawned=$spawned skipped=$skipped ═══"
	# 拍级簿记行——消化账一眼（spawn>0 才落，空拍不刷账；ticket=LPDIG
	# 与分票 spawn 行 ticket=O-N 分域——预算查询天然不混）
	if [ "$spawned" -gt 0 ] && [ "$dry" != 1 ] && [ -n "$DSN" ]; then
		local snote
		snote=$(printf 'landpipe_digest 拍讫 spawned=%s skipped=%s max=%s——直部署径自动消化(O-70550)' "$spawned" "$skipped" "$dmax" | sed "s/'/''/g")
		"$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('落地件','落地','LPDIG','$snote')" >/dev/null 2>&1 || true # tolerate: 拍级行写败=分票 spawn 行在案兜底
	fi
	return 0
}

if [ "$DIGEST" = 1 ]; then
	lp_digest "$@"
	_drc=$?
	stg_end "rc=$_drc" "digest beat spawned见digest_spawn行" # O-71070：早退径（锁让位/账不可达）亦落 _run 终态
	exit $_drc
fi

exec 9>"$LOCK"
flock -n 9 || { echo "❌ [landpipe] 他实例在途——让位（锁=$LOCK）" >&2; stg_end skip "lock busy"; exit 1; }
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
# O-70960 票关联分层（#97575 劫持实证根修——ticket=O-70930 行叙事尾
# 载 O-70870/O-70890 被 id 新者劫持 bind）：归属键优先级=
#   ①ticket 列精确本票 > ②note 机读头（[施工收口:O-tid]/工单#tid）
#   > ③note 自由文本 O-tid；②③仅当 ticket 列未显式属他票——
#   COALESCE(substring O号,'')∈{'',本票}：空/非O形（self_state/工单
#   等维度签）/同票变体（O-tidR）放行，他票 O 号拒。叙事引用合法
#   但非归属键——机器关联不把它当归属。
TID=${TICKET#O-}
# lp:bind:assoc —— 关联谓词+排序语义锚（landpipe_assoc_test 对拍本段）
ASSOC_GUARD="(COALESCE(substring(ticket from '^(?:O-|工单#)?([0-9]+)'),'') IN ('','${TID}'))"
ASSOC="(ticket ~ '^(O-|工单#)?${TID}\$'
	OR ($ASSOC_GUARD AND (note ~ 'O-${TID}([^0-9]|\$)'
	OR note ~ '工单#${TID}([^0-9]|\$)')))"
ASSOC_ORD="CASE WHEN ticket ~ '^(O-|工单#)?${TID}\$' THEN 0
	WHEN note ~ '施工收口:O-${TID}[]]' OR note ~ '工单#${TID}([^0-9]|\$)' THEN 1
	ELSE 2 END"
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
	ORDER BY $ASSOC_ORD, id DESC LIMIT 1")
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

# ── 1b 票态负闸（O-100002③前置——bind 后即审：rejected/返工/非待审
#    态早死不建树不烧验证；权威面 tickets.db，closed|reviewing=待消化）──
lp_state_gate "$TICKET" "bind后票态闸" \
	|| die ticketgate "票态负闸拒——tickets.db 权威态非待消化/不可读，不建树不烧验证"
res_line ticketgate ok
ops_row "step=ticketgate state=ok"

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

# ── 2b 验前预检（O-70550⑯）——脏树/免疫trailer 把闸红从验证末端
#    （check_all 全谱跑完才 fail，~30min 白烧）提到动手前：WT 脏=
#    戳键 HEAD sha 而测面含未提交件（check_all 尾闸同判据）；免疫
#    触件缺「免疫件:」trailer=check_immune 中段闸红——两判均秒级，
#    先死后验不烧全谱。判据与 check_all 内嵌闸逐字同（WT 内跑本树
#    副本——与 verify 段所验同一份判官）。
PC_DIRTY=$(cd "$WT" && git status --porcelain 2>/dev/null | head -5 | paste -sd'|' -) # tolerate: git 败=空串→判净
[ -z "$PC_DIRTY" ] \
	|| die precheck "工树脏（porcelain 非空：$PC_DIRTY）——check_all 戳闸同判据拒盖戳，先清树再验"
if ! ( cd "$WT" && bash scripts/check_immune.sh >"$LOGDIR/immune-pre.log" 2>&1 ); then
	ICFL=$(grep -E '❌' "$LOGDIR/immune-pre.log" 2>/dev/null | tail -3 | paste -sd'|' -) # tolerate: 败=空串不阻
	die precheck "免疫件 trailer 缺——触面 commit 未宣告「免疫件:」（check_immune 同判据预检）log=$LOGDIR/immune-pre.log fail=${ICFL:-?}"
fi
res_line precheck ok "dirty=0 immune=ok"
ops_row "step=precheck state=ok"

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
		stg_mark merge ok "M=${M:0:12}" # O-71070：sync 内 merge 段单列（spec 段名——merge vs bootstrap 分层）
		lp_postmerge_bootstrap sync bootstrap.postmerge
		stg_mark sync_bootstrap ok # O-71070：postmerge gen 再生段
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
# O-100016⑤verify 在飞态上 pipe 面——段首立 LPVERIFY 证行
lp_verify_state "verify $TICKET ${BR:-?}"
if [ "$_sage" -gt "$STAMP_FRESH_S" ]; then
	[ -n "$GD" ] && rm -f "$STAMP" 2>/dev/null || true # tolerate: 删败=check_all 戳域锁内复用旧戳下拍重估
	# O-70550③验证死自愈——进程亡无判词自动重跑（上限2），真红判词直通
	lp_run_check_all check_all \
		|| { CFL=$(grep -E 'FAIL|✗|❌' "$LP_CA_LOG" 2>/dev/null | tail -3 | paste -sd'|' -)
		     VW="check_all 红/死尽"; grep -q 'lp_verify_timeout=1' "$LP_CA_LOG" 2>/dev/null && VW="check_all 超时(${O_LP_VERIFY_TIMEOUT_S:-3600}s 杀——机死非码红)"
		     lp_verify_kick "$VW log=$LP_CA_LOG fail=${CFL:-?}" # O-100016④回流必答
		     die verify "$VW（wt=$WT M=${M:0:12}）log=$LP_CA_LOG fail=${CFL:-?}——闸不过不落地"; }
fi
[ -n "$GD" ] && [ -f "$STAMP" ] \
	|| { lp_verify_kick "裸戳缺席——check_all 绿而戳不落=戳径断"; die verify "裸戳缺席 $STAMP——check-green-<全sha> 精确路径判据（禁 glob：.mode 中途件不算戳）"; }
res_line verify ok "stamp=check-green-${M:0:12}… age=${_sage}s"
ops_row "step=verify state=ok stamp=M=${M:0:12}"
lp_verify_state clear # O-100016⑤verify 善终——在飞证伪（die 径由 lp_cleanup 同清）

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
		if [ "$LP_RESYNC" -gt 3 ]; then
			# O-70550①顶牛自闭环——上界耗尽不再裸 die 让位：升件带 master
			# 漂移 diff 摘要（三点差集 merge-base(M,origin/master)→master=
			# 窗内新增面），语义裁决仍归人/唤知；escalate 前缀 24h 去重
			# 兜底不刷屏。digest 败因分类不收「持续漂移」——属机械可重试
			# 但拍内上界已封顶，升件后等人工/下拍重试。
			DRIFT_SUM=$(git -c core.quotepath=false -C "$WT" diff --stat "$M"...origin/master 2>/dev/null | tail -8 | paste -sd'|' -) # tolerate: diff 败=空串→?兜底
			bash "$REPO/scripts/cognition/escalate.sh" '探测席' '' '部署' \
				"landpipe_resync_exhausted_${TICKET}" "部署/landpipe_resync_exhausted/$TICKET" \
				"landpipe $TICKET 支=$BR 尖=${SHA_IN:0:12} 末刻resync第${LP_RESYNC}拍窗内master持续漂移超限——diff摘要=${DRIFT_SUM:-?}——语义裁决归会话/唤知" \
				>/dev/null 2>&1 || true # tolerate: 升件末环——写败无二级径
			die push "末刻resync第${LP_RESYNC}拍窗内master持续漂移已升件 landpipe_resync_exhausted_${TICKET}（diff=${DRIFT_SUM:-?}）——让位人工"
		fi
		OLD_M=$M
		if ( cd "$WT" && git merge --no-ff -m "merge: landpipe $TICKET——末刻resync origin/master（O-70380窗内漂移共存根修）
前尖=$OLD_M；verify窗内master前进致ff断——merge --no-ff保原尖为祖先
（复审绑定经O-70260祖先语义存活）。漂移面见分步行；戳处置=态势页
单件漂移戳随树迁/他件漂移原地重验。冲突即停报不自动瞎合。

坑处置:合流机械步——判词承支尖commit体，无新坑" origin/master >/dev/null 2>&1 ); then
			M=$(git -C "$WT" rev-parse HEAD 2>/dev/null) # tolerate: 败=空串落下行判拒
			[ -n "$M" ] && [ "$M" != "$OLD_M" ] \
				|| die push "末刻resync后HEAD不可解/未变(Already-up-to-date竞动)"
			stg_mark merge ok "resync M=${M:0:12}" # O-71070：resync merge 段（同名段聚合——detail 载 resync）
			lp_postmerge_bootstrap resync bootstrap.resync
			stg_mark sync_bootstrap ok "resync" # O-71070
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
			# O-70550③验证死自愈同径——漂移重验段 check_all 亡无判词亦自动重跑
			lp_run_check_all check_all.resync \
				|| die resync "末刻resync码面漂移后check_all红/死尽（M=${M:0:12} drift=$(printf '%s' "$DRIFT" | head -1)）log=${LP_CA_LOG:-?}——闸不过不落地"
			[ -n "$GD" ] && [ -f "$GD/check-green-$M" ] \
				|| die resync "码面漂移重验后裸戳缺席 $GD/check-green-$M"
			res_line resync ok "码面漂移原地重验 old=${OLD_M:0:12} M=${M:0:12} drift=$(printf '%s' "$DRIFT" | head -1)"
			ops_row "step=resync state=ok kind=reverify old=${OLD_M:0:12} M=${M:0:12}"
		fi
		continue
	fi
	# O-100002③ push 前权威票态复核——verify/resync 窗内票态可再转负
	# （rejected/返工）：不可逆步前必复核，负闸 abort 不 push 不簿记
	# （竞态案=verify 中 Land 签 rejected 必止于 push 前）。
	lp_state_gate "$TICKET" "push前票态复核" \
		|| die push "票态负闸 abort——权威票态复核拒（rejected/返工/不可读）未 push 未簿记"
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
# O-70730 部署合批：部署点取 origin/master 最新尖而非本票 M——镜像
# 内容=尖全量（M 恒为尖祖先，他票 merge 先落则尖含本票码）；逐票
# 部署中间 sha=队列积压病灶，尖到位后他票 landpipe 证空/账已新自然
# 免重复部署。deploy_at_sha 本体仍 sha-faithful（回滚/热补径不
# 被吞——尖解析只在本调用点）。
DEP_STATE="skip"
if [ "$NODEPLOY" = 1 ]; then
	res_line deploy skip "--no-deploy"
	ops_row "step=deploy state=skip"
else
	# O-100002③ deploy 前权威票态复核——push/簿记后窗口内票态可再转负
	# （rejected/返工）：外溢步前必复核，负闸 abort 不 deploy（已合
	# master 码面留待人工裁决——rejected 码不外溢）。
	# O-100012① deploy 步走专用闸 lp_deploy_gate——landed=已合待署
	# 是本步正态（簿记转录先于闸读的竞态输家不再自锁）。
	if lp_deploy_gate "$TICKET" "deploy前票态复核"; then
		git -C "$REPO" fetch origin master -q 2>/dev/null || true # tolerate: fetch 败=沿用旧 ref（push 径已对拍过）
		DEP_SHA=$(git -C "$REPO" rev-parse origin/master 2>/dev/null || echo "$M") # tolerate: rev-parse 败=M 兜底（本拍刚推上者必是祖先面内）
		# deploy_verify 假绿根修（O-70370⑪）：DEP_STATE 显式变量追踪——
		# 原 tail-1 grep 'step=deploy' 会被后写 deploy_verify 行覆盖/掩蔽
		# deploy fail（deploy_at_sha 败后对拍 ok 反写 deploy ok=账实分叉）。
		O_DEPLOY_AT_REPO="$REPO" O_STAGE_TICKET="$TICKET" bash -c "$DEPLOY $DEP_SHA" >"$LOGDIR/deploy.log" 2>&1 \
			|| { DEP_STATE="fail"; res_line deploy fail "deploy_at_sha rc≠0（sha=${DEP_SHA:0:12} 显式实参）log=$LOGDIR/deploy.log"; ops_row "step=deploy state=fail sha=${DEP_SHA:0:12}"; say "⚠️ 落成已立但部署败——追 deploy_at_sha 输出 log=$LOGDIR/deploy.log"; }
		if [ "$DEP_STATE" != "fail" ]; then
			if grep -q '谱系证空' "$LOGDIR/deploy.log" 2>/dev/null; then
				# O-70730 证空跳径：deploy_image 判 diff 全件在 cmd/core
				# 依赖闭包外→镜像零重建（SG 镜像面本就无需动），部署义务
				# 由 tree_sync+水位行履约——如实记 clean-skip 不冒充换件
				# （O-70800 标签对齐 deploy 行 image=clean-skip 词表——
				# verdict deploy=clean-skip 与部署实况行同词，读账不误判）。
				DEP_STATE="clean-skip"
				res_line deploy clean-skip "clean-skip sha=${DEP_SHA:0:12}——镜像面证空零重建（deploy_image闸），tree_sync+水位落"
				ops_row "step=deploy state=clean-skip sha=${DEP_SHA:0:12}"
			else
			DEP_STATE="ok"
			# 部署后 SG 对拍：镜像 tag==o-core:<DEP_SHA12> ∧ 健康态∈{healthy,none}
			INS=$($SSH "$SG" "docker inspect o-core --format '{{.Config.Image}}|{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}'" 2>/dev/null || true) # tolerate: ssh 败=空串落下行判拒
			EXP="o-core:${DEP_SHA:0:12}"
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
	else
		DEP_STATE="fail"
		res_line deploy fail "票态负闸——deploy前权威态复核拒 abort不外溢"
		ops_row "step=deploy state=fail reason=票态负闸"
		say "⚠️ 落成已立但票态负闸——deploy abort（merged 码面待人工裁决）"
	fi
fi

# ── 终态 ────────────────────────────────────────────────────────
printf 'verdict=landed sha=%s merge=%s deploy=%s ts=%s\n' "$SHA_IN" "$M" "${DEP_STATE:-?}" "$(date -Is)" >> "$RES"
ops_row "verdict=landed merge=$M deploy=${DEP_STATE:-?}"
say "✅ 落成 $BR 尖=${SHA_IN:0:12} merge=${M:0:12} deploy=${DEP_STATE:-?}（result=$RES）"
stg_end "${DEP_STATE:-?}" "merge=$M deploy=${DEP_STATE:-?}" # O-71070：_run 终态行——全程 dur+终态同账
lp_cleanup
case "$DEP_STATE" in fail|verify_fail) exit 2;; esac
exit 0
