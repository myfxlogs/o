#!/usr/bin/env bash
# deploypipe.sh —— 直部署接力细胞（工单O-70030/D-cog1② 免陪跑架构）：
# 「推支+回执+check_all起手」即施工收口点——会话不陪跑等戳，本件机器
# 接力完成「戳→推支→复审→ff合master→落成簿记→清场」全程零LLM。
#
# 扫描面：ops_event 近 7d 内 lane=direct 绑定行——施工回执族
# （完工|候审|施工收口|工单完工|回执 事件族∨note行首窗∨处置取证形，
# 与 land_queue review_ok/autoclose 同口径）+ 本件「直部署续」行；
# 逐支取最新绑定（id DESC 首见=现行尖），无配对「落成」行者入列。
#
# 逐支要件（票面钉死——缺一不动）：
#   a) check-green-<绑定sha> 戳在且龄≤5h（pre-push 6h 窗留 1h 余量；
#      缺席/陈→本件自起 detached check_all 重验，会话起手件亡亦自愈）；
#   b) ops_event「复审过 sha=<绑定sha>」闸形行在案（复审独立性不归本件
#      裁——review_pass.sh 写侧已验分席，本件只认行在案事实）；
#   c) 本地支尖 refs/heads/<支> == 绑定sha（未漂移——外部改写即拒）。
# 要件齐→推支（origin/<支> 缺席/落后即推 <sha>:refs/heads/<支>——
# pre-push 戳闸天然过，本件只补缺）→ff push <sha>:master
# （推径=/opt/o 部署树 git_push.sh——pre-push master 只许部署树径）。
#
# ff 败/预检非 ff（master 前进）→机械重并：独立工树 merge --no-ff
# origin/master 进支尖→update-ref 本地支→「直部署续」行载新绑定→
# systemd-run detached check_all 起手→下拍按新绑定走同循环；
# 合并冲突∨同支 24h 内重并≥2 轮→升件归会话（语义问题才配用 LLM）。
# 回执龄>STUCK_S 仍无戳且无在途 check_all=起手径断→本件自起
# check_all（自愈），自起连败≥3→升件 deploypipe_stamp_dead。
#
# 幂等钉死：同一 (支,sha) 只落一次 master——「落成」行在案即终态；
# 落成后远端支删除+本地支删+worktree 若无活即清（/proc cwd 实证非
# 登记依赖）。master 已含绑定 sha（他径先落）→按落成结本支生命周期。
#
# 用法：scripts/deploypipe.sh（无参；o-deploypipe.timer 每 5min 唤）
# 桩测缝：O_DP_REPO/O_DP_PSQL/O_DP_DSN/O_DP_PUSH/O_DP_WT/O_DP_LOCK/
#   O_DP_SYSTEMD_RUN（缺省 systemd-run——桩测注入记账壳）。
set -uo pipefail

REPO="${O_DP_REPO:-/opt/o}"
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN="${O_DP_DSN:-${FIN_PG_DSN:-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')}}"
PSQL="${O_DP_PSQL:-psql}"
PUSH_CMD="${O_DP_PUSH:-bash scripts/git_push.sh}"
WTBASE="${O_DP_WT:-/tmp/o-deploypipe}"
LOCK="${O_DP_LOCK:-/tmp/o-deploypipe.lock}"
SYSTEMD_RUN="${O_DP_SYSTEMD_RUN:-systemd-run}"
BR_SAFE_RE='^[A-Za-z0-9][A-Za-z0-9._/-]*$'
MAX_ROUNDS=2          # 同支 24h 重并轮数上界——两轮不成升件（票面钉死）
STAMP_FRESH_S=18000   # 戳龄>5h 即重验（pre-push 6h 窗留 1h 余量跑谱）
STUCK_S=5400          # 回执龄>90min 无戳且无在途 check_all=起手径断自愈
FAIL_MAX=3            # 同绑定推败/补验连败上界——超限升件
SCAN_WINDOW="7 days"  # 绑定扫描窗=land_queue 候选窗同界

say() { echo "[deploypipe] $*"; }
sqlq() { printf '%s' "$1" | sed "s/'/''/g"; } # tolerate: sed 恒 rc0——纯转义器非闸
q() { # $1=sql → stdout（DSN/psql 败=空——调用方按空判不猜）
	[ -n "$DSN" ] || return 0
	"$PSQL" "$DSN" -qAt -c "$1" 2>/dev/null
}
fact() { # 落地事实行——seat=落地件 event=落地（与 land_queue 同族）
	local n; n=$(sqlq "$1")
	[ -n "$DSN" ] || { say "（无DSN——事实行未落账）$1"; return 0; }
	"$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('落地件','落地','','$n')" >/dev/null 2>&1 \
		|| say "事实行写败（不阻断）——$1" # tolerate: 事实行写败下拍补，主径不依账
}
reject() { # 结构化拒行——event=落地拒（land_queue 同事件族；24h 同支
	# 同尖同因节流——新尖/因变=新行正当）。$1=支 $2=sha全量 $3=因 $4=证
	local br="$1" sha="$2" cause="$3" ev="$4" n bre
	[ -n "$DSN" ] || return 0
	bre=$(bre_esc "$br")
	q "SELECT 1 FROM ops_event WHERE event='落地拒' /* dp:dedup */
		AND note ~ '支=${bre}([^0-9A-Za-z/_-]|\$)' AND note ~ '尖=${sha}'
		AND note ~ '因=${cause}([^0-9A-Za-z_]|\$)'
		AND ts>now()-interval '24 hours' LIMIT 1" | grep -q . && return 0
	n=$(sqlq "落地拒 支=$br 尖=$sha rc=1 因=$cause 证=$ev")
	"$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('落地件','落地拒','','$n')" >/dev/null 2>&1 \
		|| say "落地拒行写败（断流警——拒因将再入 journal-only）支=$br 因=$cause"
}
esc() { # 升件唯一径=escalate.sh→ops_esc()（check_ops_event_writepath
	# 闸不入册——本件零直写 esc 行）。$1=scope $2=detail
	bash "$REPO/scripts/cognition/escalate.sh" '探测席' '' '部署' "$1" \
		"部署/${1}:" "$2" >/dev/null 2>&1 || true # tolerate: 升件末环——写败无二级径，下拍重估
}
bre_esc() { printf '%s' "$1" | sed 's/[][\\.*^$()+?{}|]/\\&/g'; } # tolerate: sed 恒 rc0——纯转义器非闸（同 land_queue）
dp_count() { # $1=支 $2=sha $3=note词 [$4=0|1 按支计] → stdout=24h 内本件
	# 落地行计数——缺省按 (支,尖) 对；$4=1 时按支全计（重并轮数=支级账）
	local bre tipred; bre=$(bre_esc "$1")
	if [ "${4:-0}" = "1" ]; then tipred="1"; else tipred="AND note ~ '尖=$2'"; fi
	[ -n "$DSN" ] || { echo 0; return 0; }
	q "SELECT count(*) FROM ops_event WHERE event='落地' AND seat='落地件'
		AND note ~ '$3' AND note ~ '支=${bre}([^0-9A-Za-z/_-]|\$)'
		$tipred AND ts>now()-interval '24 hours'" | tr -d '[:space:]'
}
num_or0() { case "${1:-0}" in ''|*[!0-9]*) echo 0;; *) echo "$1";; esac; }

exec 9>"$LOCK"
flock -n 9 || { say "他实例在途——让位本拍"; exit 0; }

cd "$REPO" || { say "仓径不可达 $REPO"; exit 0; }
git fetch origin -q --prune 2>/dev/null || { say "fetch 败——远端真态不可知退出"; exit 0; }
# go 工具径自足（同 land_queue.sh#25880 径——transient/手工唤起面
# PATH 缺 go 位时补齐，禁依赖外部 unit env 声明在场）。
if ! command -v go >/dev/null 2>&1; then
	for _gobin in /usr/local/go/bin /usr/lib/go/bin /snap/go/current/bin \
		"$HOME/go/bin" "$HOME/sdk/go/bin" /opt/go/bin; do
		[ -x "$_gobin/go" ] && { PATH="$_gobin:$PATH"; export PATH; break; }
	done
	unset _gobin
fi

GD=$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null) # tolerate: 败=空→戳判恒缺 fail-closed
stamp_age_s() { # $1=sha → stdout=绿戳秒龄；戳缺席=rc1
	[ -n "$GD" ] && [ -f "$GD/check-green-$1" ] || return 1
	echo $(( $(date +%s) - $(stat -c %Y "$GD/check-green-$1" 2>/dev/null || echo 0) )) # tolerate: stat 败=0→age 巨大判陈 fail-closed
}
review_ok() { # $1=br $2=sha全量 → rc0=闸形复审过行在案（sha 钉同尖
	# 或其祖先——O-70260 祖先语义：直部署 ff 链 rebase/merge 移位常态，
	# 复审钉内容祖先非字面尖；复审 sha 与绑定尖无关仍拒）
	[ -n "$DSN" ] || return 1
	q "SELECT 1 FROM ops_event
		WHERE note ~ '^复审过[[:space:]]*sha=[[:space:]]*$2' LIMIT 1" | grep -q . && return 0
	local bre rs
	bre=$(bre_esc "$1")
	for rs in $(q "SELECT DISTINCT substring(note from 'sha=([0-9a-f]{40})') FROM ops_event /* dp:rok */
		WHERE note ~ '^复审过[[:space:]]*sha=[0-9a-f]{40}'
		AND note ~ '${bre}([^0-9A-Za-z/_-]|\$)'"); do
		[ "$rs" = "$2" ] && continue
		git merge-base --is-ancestor "$rs" "$2" 2>/dev/null && return 0
	done
	return 1
}
landed() { # $1=支 $2=sha → rc0=「落成」行在案（同支尖只落一次）
	local bre; [ -n "$DSN" ] || return 1; bre=$(bre_esc "$1")
	q "SELECT 1 FROM ops_event WHERE event='落地' AND note ~ '落成'
		AND note ~ '支=${bre}([^0-9A-Za-z/_-]|\$)' AND note ~ '尖=$2' LIMIT 1" | grep -q .
}
checkall_running() { # $1=sha → rc0=detached check_all 在途（unit 名
	# o-dpcheck-<sha12>——施工会话起手件与本件重验件同名约定，契约见
	# worker_runbook；同 sha 戳域锁内 check_all 自去重，重复唤无害）。
	local u="o-dpcheck-${1:0:12}"
	systemctl --user is-active --quiet "$u.service" 2>/dev/null && return 0
	return 1
}
wt_busy() { # $1=worktree径 → rc0=有活进程 cwd 居内（/proc 实证）
	local p c
	for p in /proc/[0-9]*/cwd; do
		c=$(readlink "$p" 2>/dev/null) || continue # tolerate: 进程消失竞态=跳过
		case "$c" in "$1"|"$1"/*) return 0;; esac
	done
	return 1
}
wt_path() { echo "$WTBASE/$(printf '%s' "$1" | tr '/' '_')"; } # tolerate: tr 恒 rc0——支名净化仅路径用
wt_head() { git -C "$1/wt" rev-parse HEAD 2>/dev/null; } # tolerate: 败=空串落下行判拒
ensure_wt() { # $1=支 $2=sha → rc0=本件工树就位（HEAD==sha，已 bootstrap）
	local br="$1" sha="$2" w; w=$(wt_path "$br")
	if [ -d "$w/wt" ]; then
		[ "$(wt_head "$w")" = "$sha" ] && return 0
		wt_busy "$w/wt" && { say "工树 $w/wt 有活进程——让位不拆"; return 1; }
		git -C "$REPO" worktree remove --force "$w/wt" >/dev/null 2>&1 || true # tolerate: 拆旧树败=下行 add 撞径显报
		rm -rf "$w" 2>/dev/null || true # tolerate: rm 败=tmp 面系统代谢兜底
	fi
	mkdir -p "$w" 2>/dev/null || return 1
	git -C "$REPO" worktree add --detach "$w/wt" "$sha" >/dev/null 2>&1 || return 1
	( cd "$w/wt" && bash scripts/bootstrap_worktree.sh >/dev/null 2>&1 ) || return 1
	return 0
}
launch_checkall() { # $1=支 $2=sha $3=wt径 → rc0=detached check_all 已起手
	local br="$1" sha="$2" w="$3" unit="o-dpcheck-${sha:0:12}"
	checkall_running "$sha" && return 0 # 在途即复用——check_all 戳域锁内本就去重
	systemctl --user reset-failed "$unit.service" >/dev/null 2>&1 || true # tolerate: reset 败=新名不撞即无碍
	"$SYSTEMD_RUN" --user --unit="$unit" --collect \
		--setenv=PATH="$PATH" \
		--property=Description="deploypipe check_all $br@${sha:0:9}" \
		--property=RuntimeMaxSec=7200 \
		--property=WorkingDirectory="$w/wt" \
		bash scripts/check_all.sh >/dev/null 2>&1 || return 1
	return 0
}
branch_push() { # $1=支 $2=sha → rc0=支尖已推 origin；rc2=远端分叉漂移
	local br="$1" sha="$2" rt
	rt=$(git rev-parse --verify -q "origin/$br" 2>/dev/null || true) # tolerate: 无远端支=空串→须推
	[ "$rt" = "$sha" ] && return 0
	# 远端支异尖：其尖是 sha 祖先=ff 可推；非祖先=分叉漂移拒推（不force）
	if [ -n "$rt" ] && ! git merge-base --is-ancestor "$rt" "$sha" 2>/dev/null; then
		return 2
	fi
	# pre-push 戳闸：支推同样要 check-green-<sha>≤6h——戳龄闸在前置
	# 要件已验，此处只补推；败=rc1 落下行由调用方判。
	( cd "$REPO" && bash -c "$PUSH_CMD origin $sha:refs/heads/$br" >/dev/null 2>&1 )
}
branch_live() { # $1=支 → rc0=支被某 worktree checkout 且有活进程——
	# update-ref/删支前的活物闸（物理证=/proc cwd，非登记依赖）
	local br="$1" line wtpath wbr
	while IFS=' ' read -r wtpath _wthead wbr; do
		[ "$wbr" = "$br" ] || continue
		wt_busy "$wtpath" && return 0
	done < <(git -C "$REPO" worktree list --porcelain 2>/dev/null \
		| awk '/^worktree /{w=$2} /^HEAD /{h=$2} /^branch /{br=$2; sub("refs/heads/","",br)} /^$/{print w,h,br; w=h=br=""} END{if(w!="")print w,h,br}')
	return 1
}
cleanup_branch() { # $1=支 $2=sha ——落成后清场：远端支删+本地支删+
	# worktree 无活即清。幂等可重入。
	local br="$1" sha="$2" wtpath wthead wbr
	git -C "$REPO" push origin ":refs/heads/$br" >/dev/null 2>&1 || true # tolerate: 删支败=残支待下拍/人工——落成事实已立不翻
	while IFS=' ' read -r wtpath wthead wbr; do
		[ -n "$wtpath" ] || continue
		[ "$wtpath" = "$REPO" ] && continue # 主部署树恒豁免——master ff后HEAD==落成sha,不得因候选谓词自伤
		# 本件工树径前缀恒可清（本件自建自收）
		if [ "${wtpath#$WTBASE/}" != "$wtpath" ]; then
			wt_busy "$wtpath" || git -C "$REPO" worktree remove --force "$wtpath" >/dev/null 2>&1 || true # tolerate: 拆败=残件待 prune
			continue
		fi
		# 他树：仅当持本支或 HEAD==sha 才入清场候选
		{ [ "$wbr" = "$br" ] || [ "$wthead" = "$sha" ]; } || continue
		wt_busy "$wtpath" && { say "worktree 有活进程占用不拆 $wtpath"; continue; }
		checkall_running "$sha" && { say "worktree 内 check_all 在途不拆 $wtpath"; continue; }
		git -C "$REPO" worktree remove --force "$wtpath" >/dev/null 2>&1 || true # tolerate: 拆败=残件待人工
	done < <(git -C "$REPO" worktree list --porcelain 2>/dev/null \
		| awk '/^worktree /{w=$2} /^HEAD /{h=$2} /^branch /{br=$2; sub("refs/heads/","",br)} /^$/{print w,h,br; w=h=br=""} END{if(w!="")print w,h,br}')
	git -C "$REPO" worktree prune >/dev/null 2>&1 || true # tolerate: prune 败=登记残件无碍
	branch_live "$br" || git -C "$REPO" branch -D "$br" >/dev/null 2>&1 || true # tolerate: 占用拒删=留支下拍幂等
	rm -rf "$(wt_path "$br")" 2>/dev/null || true # tolerate: rm 败=tmp 代谢兜底
}

# ── 绑定扫描：lane=direct 最新行/支（7d 窗）─────────────────────────
# 绑定行两族：①施工回执族（land_queue review_ok/autoclose 同谓词——
# 完工|候审|施工收口|工单完工|回执 事件族∨note行首窗∨处置取证形，
# seat 排除复审/落地件，复审过行自排除）；②本件「直部署续」行
# （seat=落地件 event=落地——重并轮新绑定载体）。sha 提取=note 内
# 首个「@ sha=<40>」或「 sha=<40>」（前sha=/尖= 不命中——前缀界）。
BINDINGS=$(q "WITH cand AS (
		SELECT id, note FROM ops_event
		WHERE ts>now()-interval '$SCAN_WINDOW' AND note ~ 'lane=direct'
		  AND ( (event ~ '完工|候审|施工收口|工单完工|回执'
		         OR note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)'
		         OR (event='处置' AND note ~ '^O-[0-9]+[^@]*@[0-9a-f]{9,40}'))
		        AND note !~ '^复审过[[:space:]]*sha='
		        AND seat NOT IN ('复审席','落地件')
		    OR (event='落地' AND seat='落地件' AND note ~ '直部署续') )
	), parsed AS (
		SELECT id,
		  substring(note from '支=([A-Za-z0-9._/-]+)') AS br,
		  COALESCE(substring(note from '@ sha=([0-9a-f]{40})'),
		           substring(note from ' sha=([0-9a-f]{40})'),
		           substring(note from '尖=([0-9a-f]{40})')) AS sha
		FROM cand
	)
	SELECT DISTINCT ON (br) br, sha, id FROM parsed
	WHERE br IS NOT NULL AND sha IS NOT NULL
	ORDER BY br, id DESC")

while IFS='|' read -r br sha rid; do
	[ -n "$br" ] && [ -n "$sha" ] || continue
	printf '%s' "$br" | grep -qE "$BR_SAFE_RE" || {
		reject "$br" "$sha" receipt_format "支名字符集外——绑定行支=值不可机读安全消费"
		continue; }
	# 落成幂等：同支尖已落=本支生命周期终结——清场补遗（上拍败件
	# 重入）后跳；补清行 dedup 防每拍刷屏。
	if landed "$br" "$sha"; then
		q "SELECT 1 FROM ops_event WHERE event='落地' AND note ~ '落成补清'
			AND note ~ '尖=$sha' LIMIT 1" | grep -q . \
			|| fact "落成补清 支=$br 尖=$sha——落成行在案补清场（幂等重入）"
		cleanup_branch "$br" "$sha"
		continue
	fi
	# O-70390 祖先结案（land_queue landed_closed 同判据——docstring
	# 「master 已含绑定 sha→按落成结本支生命周期」前置兑现比）：
	# 绑定 sha 已系 origin/master 祖先=他径先落——落成结本支生命周期，
	# 不进要件闸不写落地拒（已落地绑定空转要件/重并径自伤根修）。
	if git merge-base --is-ancestor "$sha" origin/master 2>/dev/null; then
		fact "落成 支=$br 尖=$sha merge=$(git rev-parse origin/master 2>/dev/null || echo '?') 径=直部署(他径并入先落 sha系master祖先 O-70390)——按落成结本支生命周期"
		cleanup_branch "$br" "$sha"
		continue
	fi

	# ── 要件三查 ──
	# c) 支尖==绑定sha（本地 refs/heads——会话/本件合并写面；缺席
	#    回退 origin/<支>——远端先行形）
	local_tip=$(git rev-parse --verify -q "refs/heads/$br" 2>/dev/null \
		|| git rev-parse --verify -q "origin/$br" 2>/dev/null || true) # tolerate: 双缺=空串→漂移判
	if [ "$local_tip" != "$sha" ]; then
		reject "$br" "$sha" receipt_sha_drift "支尖=${local_tip:-无}≠回执尖——外部改写/新推未带回执,等新绑定行"
		continue
	fi
	# a) 戳：缺席→在途件/回执龄定让位/自起/升件；陈→自起重验
	if ! stamp_age_s "$sha" >/dev/null 2>&1; then
		if checkall_running "$sha"; then
			say "等 $br@${sha:0:9}——check_all 在途（戳未落）"
			continue
		fi
		# 无在途件：回执龄<STUCK_S=会话起手窗内让位；超窗=起手径断自愈
		_rage=$(num_or0 "$(q "SELECT extract(epoch from now()-ts)::int FROM ops_event WHERE id=$rid" | tr -d '[:space:]')")
		if [ "$_rage" -lt "$STUCK_S" ]; then
			say "等 $br@${sha:0:9}——回执龄${_rage}s<${STUCK_S}s 起手窗内"
			continue
		fi
		_nf=$(num_or0 "$(dp_count "$br" "$sha" '直部署补验')")
		if [ "$_nf" -ge "$FAIL_MAX" ]; then
			esc "deploypipe_stamp_dead_${br//\//_}" \
				"deploypipe_stamp_dead: 支=$br 尖=$sha 回执>90min 无戳——deploypipe 自起 check_all 连败${_nf}次,归会话查 worktree/gen/systemd 面"
			continue
		fi
		if ensure_wt "$br" "$sha" && launch_checkall "$br" "$sha" "$(wt_path "$br")"; then
			fact "直部署补验 支=$br 尖=$sha——回执龄>90min 无戳且无在途件,deploypipe 自起 check_all（会话起手径断自愈 第$((_nf+1))次）"
		else
			say "补验起手败 $br@${sha:0:9}——下拍重试"
		fi
		continue
	fi
	_sage=$(stamp_age_s "$sha")
	if [ "$_sage" -gt "$STAMP_FRESH_S" ]; then
		# 戳陈：删旧戳自起重验（check_all 同 sha 戳域锁内跑——删戳后
		# 再唤不撞「戳已在复用」捷径；重验产新戳绑新时戳）
		[ -n "$GD" ] && rm -f "$GD/check-green-$sha" 2>/dev/null || true # tolerate: 删败=下拍重估
		_rf=$(num_or0 "$(dp_count "$br" "$sha" '直部署重验')")
		if [ "$_rf" -ge "$FAIL_MAX" ]; then
			esc "deploypipe_stamp_dead_${br//\//_}" \
				"deploypipe_stamp_dead: 支=$br 尖=$sha 戳陈重验连败${_rf}次——check_all 反复红/环境死,归会话查"
			continue
		fi
		if ensure_wt "$br" "$sha" && launch_checkall "$br" "$sha" "$(wt_path "$br")"; then
			fact "直部署重验 支=$br 尖=$sha——戳龄${_sage}s>${STAMP_FRESH_S}s 自起 check_all 重验（pre-push 6h 窗前移 第$((_rf+1))次）"
		else
			say "重验起手败 $br@${sha:0:9}——下拍重试"
		fi
		continue
	fi
	# b) 复审过行在案（尖本体或祖先证成——O-70260）
	if ! review_ok "$br" "$sha"; then
		say "等 $br@${sha:0:9}——戳在复审未至（唤知③b/复审席消费面在案）"
		continue
	fi

	# ── 推支面：origin/<支> 非绑定尖即补推（复审面须见新尖）──
	bp_rc=0; branch_push "$br" "$sha" || bp_rc=$?
	if [ "$bp_rc" = 2 ]; then
		reject "$br" "$sha" review_sha_drift "远端支尖异本地绑定且非祖先——分叉漂移须会话裁"
		continue
	elif [ "$bp_rc" != 0 ]; then
		say "支推 $br@${sha:0:9} 败——下拍重试（pre-push 戳闸/网阻）"
		continue
	fi

	# ── ff 推 master ──
	# 预检：origin/master 非 sha 祖先=必非 ff——直走重并径不烧推送
	if git merge-base --is-ancestor origin/master "$sha" 2>/dev/null; then
		if ( cd "$REPO" && bash -c "$PUSH_CMD origin $sha:master" >/dev/null 2>&1 ); then
			git fetch origin master -q 2>/dev/null || true # tolerate: fetch 败=沿用旧 ref 判——落成行照写
			if git merge-base --is-ancestor "$sha" origin/master 2>/dev/null \
				|| [ "$(git rev-parse origin/master 2>/dev/null)" = "$sha" ]; then
				fact "落成 支=$br 尖=$sha merge=$sha 径=直部署(deploypipe机械接力 O-70030)——ff合master实证,会话零陪跑"
				cleanup_branch "$br" "$sha"
				say "落成 $br@${sha:0:9} → master"
			else
				fact "落地暂缓 支=$br 尖=$sha 因=推报成功但远端未含——下拍重估"
			fi
			continue
		fi
		# 推败——对拍真态分流
		git fetch origin master -q 2>/dev/null || true # tolerate: fetch 败=按旧 ref 判
		if git merge-base --is-ancestor "$sha" origin/master 2>/dev/null; then
			# 他径先落（land_queue 列车/会话直推）——内容已上 master，
			# 按落成结本支生命周期（幂等——同 (支,尖) 只落一次账）。
			fact "落成 支=$br 尖=$sha merge=$(git rev-parse origin/master 2>/dev/null || echo '?') 径=直部署(他径并入先落 O-70030)——ff推撞已合,按落成结生命周期"
			cleanup_branch "$br" "$sha"
			continue
		fi
		if git merge-base --is-ancestor origin/master "$sha" 2>/dev/null; then
			# ff 可推而推败=闸拒/网阻（非分叉）——落地败行计次，
			# 连败 FAIL_MAX 升件；不烧重并轮（无分叉可并）。
			_pf=$(num_or0 "$(dp_count "$br" "$sha" '落地败')")
			fact "落地败 支=$br 尖=$sha 因=ff可推而推败(闸拒/网阻 第$((_pf+1))次)——pre-push 戳闸/远端查因"
			[ "$_pf" -ge "$((FAIL_MAX-1))" ] && esc "deploypipe_push_fail_${br//\//_}" \
				"deploypipe_push_fail: 支=$br 尖=$sha ff可推而推败连${_pf}次(闸拒/网阻)——归会话查 pre-push 戳闸/远端/git_push 径"
			continue
		fi
		# origin/master 非 sha 祖先=真分叉——落入下方重并段
	else
		: # 预检非 ff——直走重并段
	fi

	# ── 机械重并：merge --no-ff origin/master 进支尖 ──
	# 轮数账=支级（24h 内「直部署续」行数——跨尖累计防竞速死循环）
	_rc=$(num_or0 "$(dp_count "$br" "$sha" '直部署续' 1)")
	if [ "$_rc" -ge "$MAX_ROUNDS" ]; then
		esc "deploypipe_remerge_cap_${br//\//_}" \
			"deploypipe_remerge_cap: 支=$br 尖=$sha 24h 重并${_rc}轮≥${MAX_ROUNDS}仍非ff——master 推进竞速超限,归会话人工重基/裁"
		continue
	fi
	if ! ensure_wt "$br" "$sha"; then
		fact "落地暂缓 支=$br 尖=$sha 因=重并工树/bootstrap 败——下拍重试"
		continue
	fi
	if branch_live "$br"; then
		say "支 $br 有活 worktree 占用——重并让位下拍"
		continue
	fi
	_w=$(wt_path "$br")
	MSG="merge: deploypipe $br——机械重并 origin/master（直部署接力 O-70030）
前尖=$sha；master 前进致 ff 败——机器重并零 LLM（会话已退场）。

坑处置:合流机械步——判词承支尖commit体，无新坑"
	if ( cd "$_w/wt" && git merge --no-ff -m "$MSG" origin/master >/dev/null 2>&1 ); then
		M2=$(git -C "$_w/wt" rev-parse HEAD 2>/dev/null) # tolerate: 败=空串落下行判拒
		[ -n "$M2" ] && [ "$M2" != "$sha" ] || {
			fact "落地暂缓 支=$br 尖=$sha 因=重并后 HEAD 不可解/未变(Already-up-to-date竞动)——下拍重估"; continue; }
		# 本地支尖推进到 M2（共享 refs——会话树/本件树同见；支被他树
		# checkout 时 update-ref 只移 ref 不动树，清场段按无活实证收）。
		git -C "$REPO" update-ref "refs/heads/$br" "$M2" 2>/dev/null \
			|| git -C "$REPO" branch -f "$br" "$M2" >/dev/null 2>&1 || true # tolerate: ref 移败=续行记旧尖下拍重估
		fact "直部署续 支=$br 尖=$M2 sha=$M2 lane=direct 前sha=$sha 因=master前进机械重并——check_all 重起手在途,复审须钉新尖"
		launch_checkall "$br" "$M2" "$_w" \
			|| say "重并后 check_all 起手败 $br@${M2:0:9}——下拍重试"
		say "重并 $br ${sha:0:9}→${M2:0:9}——check_all 起手,等戳+复审"
	else
		( cd "$_w/wt" && git merge --abort >/dev/null 2>&1 ) || true # tolerate: abort 败=本不在 merge 态
		esc "deploypipe_merge_conflict_${br//\//_}" \
			"deploypipe_merge_conflict: 支=$br 尖=$sha 对 origin/master 机械重并冲突——语义裁决归会话/唤知,支候人工"
		fact "落地暂缓 支=$br 尖=$sha 因=重并冲突——升件已落,会话处置"
	fi
done <<< "$BINDINGS"

say "本拍毕"
exit 0
