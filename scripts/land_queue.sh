#!/usr/bin/env bash
# land_queue.sh —— 落地队列（工单#22577 / D-0048 裁定③）：
# 「复审过的支→master」机械化——models 定时件（deploy/o-land-queue.timer，
# 与 deploy_watch 同拍 15min）。候选支（fix|feat|t|audit|revfix|hotfix|canon/*，
# 尖 7d 内由 for-each-ref--no-merged 域界）三件事实齐即落：
#   (a) 支尖 check_all 绿戳：鲜戳龄≤6h，或「列车入列」入队快照在
#       7d 候选窗内（O-54606 戳龄冻结——入队时戳必鲜、排队不计龄；
#       快径跳验径另要末支尖鲜戳≤6h，陈戳退合并点全验不裸迁）；
#   (b) ops_event 有「复审过 sha=<尖全sha>」行且写行席≠该支完工回执席——
#       docs-only 差分支（diff ⊆ docs/**|skills/**|*.md，check_all
#       docs-only 同口径）免 b；
#   (c) 对 origin/master 可净合（merge-tree 预检+工树 merge --no-ff 实证；
#       净合前另过 depends_on 时序闸——支新增迁移所依须已在
#       origin/master 或同支自带，未合跳支不占落地账，工单#25800）。
# 落法=独立工树（非部署树）merge --no-ff→合并点跑 check_all→盖戳→
# 部署树发 <merge_sha>:master（pre-push master 只许 /opt/o 径）→清工树；
# deploy_watch 照旧 ff+部署。单写者=本件。
# 列车形（工单O-32267）：一拍取全部要件齐支（上界 TRAIN_MAX=5，
# committerdate 升序）串成一列——master 依次 --no-ff 合各支尖→
# 单棵树→一次合并点 check_all/一次推/一次 CI/一次部署；列内任支
# 合不净=剔出该支（landq_merge_conflict 升件径复用）其余支重列续走，
# 迁移依赖列车感知（列内先序支自带迁移计已合面，合并时对实合 HEAD
# 复核兜底——前序支被剔则依赖落空支同剔不合缺依迁移）；每支落成行
# 照旧载支名+尖+merge sha 审计粒度不丢；单支列车退化为现行一支一落。
# 红/冲突=不落+落地事实行（不升件不立票）；同尖败冷却 24h（落地行自载账）。
#
# 用法：scripts/land_queue.sh（无参；o-land-queue.timer 每 15min 唤）
# 桩测缝：O_LAND_REPO（仓径，缺省 /opt/o）/O_LAND_PSQL/O_LAND_DSN/
#   O_LAND_CHECK_ALL（合并点闸命令，缺省 bash scripts/check_all.sh）/
#   O_LAND_BOOTSTRAP/O_LAND_PUSH/O_LAND_WT。
set -uo pipefail

REPO="${O_LAND_REPO:-/opt/o}"
# O-100016 桩测缝：票台账/席位工具径可注（缺省生产真件）——
# chain_continue/rework-sign/stall-probe 三面同缝，桩测零触真账。
TDB_LQ="${O_LAND_TDB:-/opt/o-research/share/tickets.db}"
SEAT_TICKET="${O_LAND_SEAT_TICKET:-/opt/o-research/bin/seat_ticket.sh}"
TICKET_DONE="${O_LAND_TICKET_DONE:-/opt/o-research/bin/ticket_done.sh}"
SEAT_SEND="${O_LAND_SEAT_SEND:-/opt/o-research/bin/seat_send.sh}"
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN="${O_LAND_DSN:-${FIN_PG_DSN:-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')}}"
PSQL="${O_LAND_PSQL:-psql}"
CHECK_ALL="${O_LAND_CHECK_ALL:-bash scripts/check_all.sh}"
BOOTSTRAP="${O_LAND_BOOTSTRAP:-bash scripts/bootstrap_worktree.sh}"
PUSH_CMD="${O_LAND_PUSH:-bash scripts/git_push.sh}"
WTBASE="${O_LAND_WT:-/tmp}"
# O-70210 神经判据根修：每拍 headless beat——timer 起跑=单元活证
# （空转/冻结期照产；ops_headless 有界覆写零增长，unit_watch UNITW 同构）。
"$PSQL" "$DSN" -qAt -c "INSERT INTO ops_headless(ticket,seat,state,last_activity)
	VALUES('LANDQ','落地件','alive',now())
	ON CONFLICT (ticket) DO UPDATE SET seat=EXCLUDED.seat,state=EXCLUDED.state,last_activity=now(),updated_at=now()" \
	>/dev/null 2>&1 || true # tolerate: beat=尽力径——写败不阻主径，下拍覆写自愈
LOCK="${O_LAND_LOCK:-/tmp/o-land-queue.lock}"
TRAIN_MAX=5 # 列车上界写死（工单O-32267 spec——N 封顶防一拍巨列放大爆炸半径）
WT="" PROV_F=""

# go 工具径自足（工单#25880）：合并点 check_all 的唤起面不定——正式
# systemd 单元 Environment 有 go 径，transient systemd-run/手工径最小
# PATH 缺 /usr/local/go/bin（实证 o-land-drain 2026-11-20 05:42Z 四支
# merge_red 同因 check_all.sh:87 go:command not found，非支病灶）。
# PATH 缺口在唤起面自足补齐——禁依赖外部 unit env 声明在场。
if ! command -v go >/dev/null 2>&1; then
	for _gobin in /usr/local/go/bin /usr/lib/go/bin /snap/go/current/bin 		"$HOME/go/bin" "$HOME/sdk/go/bin" /opt/go/bin; do
		if [ -x "$_gobin/go" ]; then PATH="$_gobin:$PATH"; export PATH; break; fi
	done
	unset _gobin
fi

say() { echo "[land_queue] $*"; }
sqlq() { printf '%s' "$1" | sed "s/'/''/g"; } # tolerate: sed 恒 rc0——纯转义器非闸
q() { # $1=sql → stdout（DSN/psql 败=空——调用方按空判不猜）
	[ -n "$DSN" ] || return 0
	"$PSQL" "$DSN" -qAt -c "$1" 2>/dev/null
}
fact() { # 落地事实行——seat=落地件 event=落地；$1=note（不升件不立票）
	local n; n=$(sqlq "$1")
	[ -n "$DSN" ] || { say "（无DSN——事实行未落账）$1"; return 0; }
	"$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('落地件','落地','','$n')" >/dev/null 2>&1 \
		|| say "事实行写败（不阻断）——$1" # tolerate: 事实行写败下拍补，主径不依账
}
esc() { # 可处置败类升件——无头世界静默晾死根修（工单#deploy-pipe-tax②）：
	# 同 deploy_watch escEdgeU dedup 语义（同 scope 24h 内未销才抑）。
	# $1=scope（按支分词——多支同卡各自升件不互抑） $2=note
	# O-99800 写径归一（#99258/99259 实证）：原直插 event='升件' 绕过
	# ops_triage_event 三桶分诊——部署类机判件错投「升件」业主桶，且与
	# ops_esc 径（候票/观测）同 scope 双写径 dedup 互盲。改走 ops_esc()
	# 库内函件（deploy_watch esc() 同式——分诊/去重/cooldown/budget 闸
	# 全继承）；scope 级未销预检保留且三桶化（候票/观测桶同权在案）。
	local scope="$1" note="$2" s n
	s=$(sqlq "$scope"); n=$(sqlq "$note")
	[ -n "$DSN" ] || return 0
	q "SELECT count(*) FROM ops_event e WHERE e.event IN ('升件','候票','观测') AND e.esc_scope='$s'
		AND e.ts>now()-interval '24 hours'
		AND NOT EXISTS (SELECT 1 FROM ops_event x2 WHERE x2.ts>e.ts
			AND x2.note ~ ('升件#'||e.id::text||'([^0-9]|$)'))" | grep -qx 0 \
	&& "$PSQL" "$DSN" -qAt -c "SELECT ops_esc('探测席','','部署','$s','部署/${s}:','$n')" >/dev/null 2>&1 || true # tolerate: 升件写败只剩下拍重试，无二级径
}
lq_cut_chars() { # $1=字符上限——GNU cut -c 即使 C.utf8 仍按字节切
	# （实证 ❌ 被切成非法 UTF-8 半成品）；gawk substr 在 UTF-8 locale 按字符界。
	LC_ALL=C.utf8 awk -v n="$1" 'NR==1{print substr($0,1,n)}'
}
lq_fail_digest() { # $1=check_all 全量输出 → stdout 单行 digest：
	# 首个关键失败行（FAIL/❌/panic/fatal/error 类）+末 2 行——「首因可读」
	# 非全量入库（O-51979：旧 tail-3/tail-2 把真 FAIL 行截掉，机器只能
	# 重跑定性）。ANSI/控制字符剥除；720 字符上限按字符界截（❌/⏎ 多字节
	# 不断字——PG text 非法 UTF-8 会整句拒插，digest 行反而丢失）。
	local clean key last d
	clean=$(printf '%s\n' "$1" | sed "s/$(printf '\033')\[[0-9;?]*[a-zA-Z]//g" \
		| tr -d '\000-\010\013-\037\177')
	key=$(printf '%s\n' "$clean" | grep -m1 -iE 'FAIL|❌|panic|fatal|error' || true) # tolerate: 无关键行=空合法
	last=$(printf '%s\n' "$clean" | tail -2 | awk '{printf "%s%s", (NR>1?" ⏎ ":""), $0}')
	key=$(printf '%s' "$key" | lq_cut_chars 220)
	last=$(printf '%s' "$last" | lq_cut_chars 440)
	d="首败=[${key:-<无关键行>}] 尾=[${last}]"
	printf '%s' "$d" | lq_cut_chars 720
}

cleanup() {
	[ -n "$WT" ] || { [ -n "$PROV_F" ] && rm -f "$PROV_F"; PROV_F=""; return 0; }
	git -C "$REPO" worktree remove --force "$WT/wt" >/dev/null 2>&1 || true # tolerate: 清树败=残件待 prune，不阻断收口
	rm -rf "$WT" 2>/dev/null || true # tolerate: rm 败=tmp 面系统代谢兜底
	WT=""
	[ -n "$PROV_F" ] && rm -f "$PROV_F" 2>/dev/null; PROV_F="" # tolerate: 临时件残留无害
}
trap cleanup EXIT

# O-69090 急诊 break-glass 挂账（spec①门本体——破门行机读豁免对应闸；
# 绕=词表见 breakglass_lib.sh 头注：戳/复审/合并验 三 token 供本件）。
# DSN 对齐本件 O_LAND_DSN 注入面（桩测同源——禁租A注B同 testdb 律）。
# shellcheck source=breakglass_lib.sh
. "$(dirname "$0")/breakglass_lib.sh" 2>/dev/null || true # tolerate: 库缺席=破门判无人——fail-closed 常态径
export O_BG_DSN="${O_BG_DSN:-$DSN}"

exec 9>"$LOCK"
flock -n 9 || { say "他实例在途——让位本拍"; exit 0; }

cd "$REPO" || { say "仓径不可达 $REPO"; exit 0; }
git fetch origin -q --prune 2>/dev/null || { say "fetch 败——远端真态不可知退出"; exit 0; }

# 部署树基线闸：本地 master 须=origin/master——部署树尖未上岸时推
# sha:master 必造 deploy_diverged 自伤（双席并推竞态面），让位下拍。
LOCAL_M=$(git rev-parse master 2>/dev/null) # tolerate: master 缺=空串落下行判拒
REMOTE_M=$(git rev-parse origin/master 2>/dev/null) # tolerate: 同上
[ -n "$LOCAL_M" ] && [ "$LOCAL_M" = "$REMOTE_M" ] \
	|| { say "部署树 master≠origin/master——让位合流/盖戳流"; exit 0; }

# ── O-69700 在制死亡判官拍（hunger 探针族 models 宿主径）──────────
# 拓扑裁定：探针物理证据域（worktree/git//proc/绿戳）全在本机——
# o-core 容器无 git 无 /opt/o（intakecap #68720 hungertick败 实证
# 同病），hungerTick 内嵌径由宿主能力闸静默让位；真实拍点=本脚本
# 15min 拍内自闸 ~6h 节奏（末 construction_wip 量表行龄>5.5h 才唤
# tools/constarvebeat 同函数）。闸自愈：探针败/未落量表行→下拍重试；
# 壳件未落地前 file 闸静默（合前不刷 say 噪音）；壳败=say 记不阻
# 落地主径。探针写径=ops_event 量表+escpost 升件唯一径。
if [ -f "$REPO/tools/constarvebeat/main.go" ]; then
	LASTCW=$(q "SELECT extract(epoch from now()-max(ts))::int FROM ops_event WHERE event='量表' AND ticket='construction_wip'")
	if [ -z "$LASTCW" ] || [ "$LASTCW" -gt 19800 ]; then
		( cd "$REPO" && FIN_PG_DSN="$DSN" timeout 600 go run ./tools/constarvebeat ) >/dev/null 2>&1 \
			|| say "constarvebeat 跑败——在制死亡判官本拍缺席（下拍自愈重试）" # tolerate: 探针败=非阻断面
	fi
fi
# O-70300 落地配对祖先语义拍（同 constarve 宿主径）：desklife 交付实据
# 销的祖先配对面须 git+/opt/o——o-core 容器内嵌径退字面匹配，本壳=同
# 函数 ProbeDeskLandBeat 真实拍点。每拍唤（扫面=未销票×落地簿记 sha
# 集小查询+仅失明候选才起 git 祖先判，量小无感）；壳件未落地前 file
# 闸静默；壳败=say 记不阻落地主径。
if [ -f "$REPO/tools/desklifebeat/main.go" ]; then
	( cd "$REPO" && FIN_PG_DSN="$DSN" timeout 600 go run ./tools/desklifebeat ) >/dev/null 2>&1 \
		|| say "desklifebeat 跑败——落地配对祖先拍本拍缺席（下拍自愈重试）" # tolerate: 探针败=非阻断面
fi
# O-99940 WIP帽背压探针拍（同 constarve/desklife 宿主径）：
# ProbeIntakeCap 物理证据域=git+/opt/o 在飞支枚举+绿戳龄——
# o-core 容器内嵌径（lifecycle.intakeCapLoop 15min 槽）由宿主
# 能力闸每拍静默让位=死环（#97591 audit_hunger_intakecap_
# deadpath 实证：freeze/resume 末行 12-05 后零产出）；本壳=
# 同函数真实拍点，land_queue 15min 拍距与探针设计拍距同构
# 每拍唤。壳件未落地前 file 闸静默；壳败=say 记不阻落地主径。
if [ -f "$REPO/tools/intakecapbeat/main.go" ]; then
	( cd "$REPO" && FIN_PG_DSN="$DSN" timeout 600 go run ./tools/intakecapbeat ) >/dev/null 2>&1 \
		|| say "intakecapbeat 跑败——WIP帽背压拍本拍缺席（下拍自愈重试）" # tolerate: 探针败=非阻断面
fi

# O-100016 相1 最小快补——绿戳孤儿扫（止血件，相2根治归机器席）：
# check-green 戳落 >O_STAMP_ORPHAN_MIN(缺省20)分 而 支未推∨收口行缺
# →踹醒原施工席。实证锚=2026-12-11 两尸：O-100015 绿后45min/O-100017
# 绿后32min 交接未发生（completed≠handed-off——verify善终但无人接力）。
# 交接判据双要件：sha∈远端支（git branch -r --contains）∧ ops_event
# 收口族行命中 sha；master 祖先戳=部署/验证面跳过（非施工交接语义）。
# 踹次去重=同 sha 2h 窗（ops_event 处置行自载账）。
STAMP_ORPHAN_MIN="${O_STAMP_ORPHAN_MIN:-20}"
GIT_COMMON="$(git -C "$REPO" rev-parse --git-common-dir 2>/dev/null)" # tolerate: git 败=空跳过
if [ -n "$GIT_COMMON" ] && [ -d "$GIT_COMMON" ]; then
	for sf in "$GIT_COMMON"/check-green-????????????????????????????????????????; do
		[ -e "$sf" ] || continue
		sha="${sf##*check-green-}"
		age_min=$(( ( $(date +%s) - $(stat -c %Y "$sf" 2>/dev/null || echo 0) ) / 60 ))
		[ "$age_min" -lt "$STAMP_ORPHAN_MIN" ] && continue
		[ "$age_min" -gt 1440 ] && continue # >24h 归停滞老化升件③面不重复踹
		git -C "$REPO" merge-base --is-ancestor "$sha" origin/master 2>/dev/null && continue # tolerate: 非commit/查败=继续判
		pushed=0; closed=0; br=""; tk=""; seat=""
		_rbr=$(git -C "$REPO" branch -r --contains "$sha" 2>/dev/null) # tolerate: git 败=空保守踹
		[ -n "$_rbr" ] && pushed=1
		closed=$(q "SELECT count(*) FROM ops_event WHERE note ~ '$sha'
			AND event IN ('施工收口','完工回执','候审回执','复审过','落地')")
		[ "${closed:-0}" != "0" ] && closed=1 || closed=0
		if [ "$pushed" = 0 ] || [ "$closed" = 0 ]; then
			br=$(git -C "$REPO" branch --contains "$sha" 2>/dev/null | head -1 | tr -d ' *+') # tolerate: 无支=空
			tk=$(printf '%s' "$br" | grep -oE 'O-[0-9]+' | head -1)
			[ -n "$tk" ] && [ -n "$DSN" ] && seat=$(q "SELECT seat FROM ops_headless WHERE ticket='$tk' LIMIT 1" | head -1)
			kicked=$(q "SELECT count(*) FROM ops_event WHERE seat='自我' AND event='处置'
				AND note ~ 'stamp_orphan' AND note ~ '$sha'
				AND ts>now()-interval '2 hours'")
			if [ "${kicked:-0}" = "0" ]; then
				# O-100016 相2根治——机械续链归机器席（业主令20261211c）：
				# 绿戳孤儿机器自接=推支+ticket_done(closed签+Land自动收
				# 复审通知)，席位止于写码+发起verify。安全闸四层：
				# ①tk/br 双解（ticket_done 须票号支名）
				# ②支尖=戳sha——rev-parse br==sha 才动（支尖已移=席在
				#   返工活件，推支会携未验尖上远端=红线，跳过让位）
				# ③lane=该票上轮收口行解析缺省 direct（train 列车道
				#   不误标会话道）
				# ④推支走 pre-push 形闸同径——钩拒=cc 败回落踹席径
				#   不绕闸；半成态（push成done败）下拍自愈重试。
				cc=0; ccn=""
				if [ -n "$tk" ] && [ -n "$br" ]; then
					_tipt=$(git -C "$REPO" rev-parse "$br" 2>/dev/null) # tolerate: 解败=空≠sha 跳过
					if [ "$_tipt" != "$sha" ]; then
						cc=2; ccn="chain_continue 跳 sha=$sha tip=${_tipt:-?}≠戳——支尖在动=活件让位（陈戳非孤儿，禁踹）"
					else
						_prc=0
						if [ "$pushed" = 0 ]; then
							_pout=$(git -C "$REPO" push origin "$br" 2>&1) || _prc=$?
						fi
						if [ "$_prc" != 0 ]; then
							ccn="chain_continue 败 sha=$sha push rc=$_prc $(printf '%s' "$_pout" | tail -1)——回落踹席径"
						elif [ "$closed" = 0 ]; then
							_cl=$(q "SELECT substring(note from 'lane=(direct|train)') FROM ops_event
								WHERE ticket='$tk' AND event='施工收口' ORDER BY id DESC LIMIT 1" | head -1)
							_lane="${_cl:-direct}"
							if SEAT_NAME=machine bash "$TICKET_DONE" "$tk" "$sha" "$_lane" >/dev/null 2>&1; then
								cc=1; ccn="chain_continue sha=$sha branch=$br lane=$_lane done=1——机器自接续链（O-100016相2）"
							else
								ccn="chain_continue 半成 sha=$sha push=1 done=0 ticket_done败——回落踹席径"
							fi
						else
							cc=1; ccn="chain_continue sha=$sha branch=$br pushed=1 done=已在账——补推支闭环（O-100016相2）"
						fi
					fi
				else
					ccn="chain_continue 跳 sha=$sha tk=${tk:-?} br=${br:-?} 双解不足"
				fi
				if [ "$cc" = 1 ]; then
					[ -n "$DSN" ] && "$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
						VALUES('自我','处置','$tk','$(sqlq "$ccn")')" >/dev/null 2>&1 # tolerate: 账写败=下拍重推幂等
					say "chain_continue $tk cc=$ccn"
				elif [ "$cc" = 2 ]; then
					say "$ccn" # 活件让位——陈戳跳过不踹不账（席在返工非孤儿）
				else
					[ -n "$ccn" ] && say "$ccn"
					note="stamp_orphan sha=$sha age=${age_min}m pushed=$pushed closed=$closed branch=${br:-?} ticket=${tk:-?}——绿戳落而交接未发生，踹醒原施工席续链（O-100016相1）"
					[ -n "$DSN" ] && "$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
						VALUES('自我','处置','${tk:-}','$(sqlq "$note")')" >/dev/null 2>&1 # tolerate: 账写败下拍重踹
					if [ -n "$seat" ] && [ "$seat" != "LANDQ" ]; then
						bash "$SEAT_SEND" "$seat" \
							"[机器踹]绿戳孤儿 sha=${sha:0:9} 支=${br:-?} 票=${tk:-?}——戳落${age_min}m未推/未收口，续链:推支+ticket_done(O-100016相1)" >/dev/null 2>&1 \
							|| say "stamp_orphan 踹 $seat 败（seat_send rc非零——下拍重踹）" # tolerate: 踹败不阻拍
					else
						say "stamp_orphan sha=$sha 孤儿在案（seat=${seat:-未解}）——账行已落候人工/老化升件接力"
					fi
				fi
			fi
		fi
	done
fi

# O-100015 资产处置章法简报拍——type27/28 convert 日扫归册聚合，
# ≥$1 落 ops_event 观测行（scope=disposal_brief:date 幂等自闸，
# 无处置日零行）；壳未落地前 file 闸静默；壳败=say 记不阻主径。
if [ -f "$REPO/tools/disposalbeat/main.go" ]; then
	( cd "$REPO" && FIN_PG_DSN="$DSN" timeout 600 go run ./tools/disposalbeat ) >/dev/null 2>&1 \
		|| say "disposalbeat 跑败——处置简报拍本拍缺席（下拍自愈重试）" # tolerate: 探针败=非阻断面
fi

# O-100016②返工轮开工即签building——票态=真实占有硬纪律机器化：
# tickets.db state='rejected' 即驳回回流未签——机器代签 building
# （assignee=原施工席不动；签后若席真不动工，③老化 probe 接棒升件
# ——②管可见性③管停滞，同机不同面）。幂等天然：签后 state 翻
# building 不再命中；再驳回=新 rejected 转移再签（每轮各签一次）。
# 签名径实录：seat_ticket 矩阵 machine 只签 landed/deployed/closed
# ——building 越权必拒；取径=SEAT_NAME=assignee 走 Dev|Dev2 正席
# +绑定闸（assignee==SEAT 恰过）正规武装，note 明载 machine 代签
# agency 不冒名——席位字段=票主权威，行为字段=机器执行。
if command -v sqlite3 >/dev/null 2>&1 && [ -f "$TDB_LQ" ]; then
	sqlite3 "$TDB_LQ" "SELECT ticket,assignee FROM tickets WHERE state='rejected' AND assignee<>''" 2>/dev/null \
	| while IFS='|' read -r tk asg; do
		[ -n "$tk" ] && [ -n "$asg" ] || continue
		SEAT_NAME="$asg" bash "$SEAT_TICKET" "$tk" building \
			"auto-rework-sign O-100016② machine代签——驳回回流即签building（票态=真实占有）" >/dev/null 2>&1 \
			&& say "rework-sign $tk rejected→building（assignee=$asg 保留）" \
			|| say "rework-sign $tk 败（asg=$asg 矩阵/绑定拒或工具败——下拍重试，③老化兜底）"
	done
fi

# O-100016③停滞老化自动升件——末次转移超阈无继任=老化升件：
# 非终态{dispatched,accepted,reviewing,rejected}阈=O_TICKET_STALL_
# MIN(缺省60m)；building=席活跃施工窗阈=O_TICKET_STALL_BUILDING_
# MIN(缺省240m——编码期 ops_event 本无转移属正常，1h 阈必误伤)。
# esc() 24h 同 scope 去重在库；态词表以 tickets.db transitions 为准
# （ops_ticket_state 视图=ops_event 侧非票态机——勿混）。
STALL_MIN="${O_TICKET_STALL_MIN:-60}"
STALL_BMIN="${O_TICKET_STALL_BUILDING_MIN:-240}"
if command -v sqlite3 >/dev/null 2>&1 && [ -f "$TDB_LQ" ]; then
	sqlite3 "$TDB_LQ" "
		SELECT tr.ticket, tr.state, t.assignee,
		       ROUND((julianday('now')-tr.ts)*24.0,1) AS age_h
		FROM transitions tr JOIN tickets t ON t.ticket=tr.ticket
		WHERE tr.id=(SELECT MAX(id) FROM transitions WHERE ticket=tr.ticket)
		  AND ((tr.state IN ('dispatched','accepted','reviewing','rejected')
		        AND (julianday('now')-tr.ts)*24.0 > $STALL_MIN/60.0)
		    OR (tr.state='building'
		        AND (julianday('now')-tr.ts)*24.0 > $STALL_BMIN/60.0))" 2>/dev/null \
	| while IFS='|' read -r tk st asg ageh; do
		[ -n "$tk" ] || continue
		esc "ticket_stall/${tk}" "票停/${tk}@${st}——末次转移超阈${ageh}h无继任(state=$st assignee=${asg:-?})——老化升件,O-100016③机器巡cold不押人巡"
	done
fi

recent_fail() { # $1=tip全sha → rc0=24h内有「落地败」行（同尖冷却）
	[ -n "$DSN" ] || return 1
	q "SELECT 1 FROM ops_event WHERE seat='落地件' AND event='落地'
		AND note ~ '落地败' AND note ~ '$1'
		AND ts>now()-interval '24 hours' LIMIT 1" | grep -q .
}
stamp_age_s() { # $1=tip全sha → stdout=绿戳秒龄；戳缺席=rc1
	# O-70680 merge-queue：check-fast 戳同认——工树快检证码安全即
	# 入列资格（合并点 check_all 全谱判据不变照旧）；绿戳优先取
	# （同 sha 两戳并存时绿戳=更强证据面）。
	local gd; gd=$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null) || return 1
	local sf=""
	[ -f "$gd/check-green-$1" ] && sf="$gd/check-green-$1"
	[ -z "$sf" ] && [ -f "$gd/check-fast-$1" ] && sf="$gd/check-fast-$1"
	[ -n "$sf" ] || return 1
	echo $(( $(date +%s) - $(stat -c %Y "$sf" 2>/dev/null || echo 0) )) # tolerate: stat 败=0→age 巨大判陈 fail-closed
}
stamp_ok() { # $1=tip全sha → rc0=绿戳有效：戳龄≤48h 或入列快照在候选窗
	# （工单O-54606 戳龄冻结语义+O-60820 落地吞吐根修）：支尖戳=入队
	# 资格非保鲜承诺——sha 不变则码不变；合并点 check_all 是最终闸
	# 照旧全谱，故候选资格不再按 6h 戳龄反复重烧。6h 窗与 35min
	# 全谱×排队深度失配=陈戳 treadmill（每冷却/排队支出冷必重跑），
	# 48h 只作腐败预滤；快径跳合并点验另保 6h 鲜戳硬闸不放宽。
	# 「列车入列」事实行=三件齐入队快照，排队等待不计龄。复审/净合/
	# 依赖/同尖冷却各闸每拍照查不受豁免。戳文件仍须在场——缺席=
	# 戳被撤/清，资格不成立。入列行龄界=7d 候选窗同界。
	# O-69900：拒因出口 STAMP_WHY（stamp_missing|stamp_stale）供
	# 落地拒行/滞留后缀消费——判定语义不动只加暴露。
	local age
	STAMP_WHY=""
	age=$(stamp_age_s "$1") || { STAMP_WHY=stamp_missing; return 1; }
	[ "$age" -le 172800 ] && return 0
	[ -n "$DSN" ] || { STAMP_WHY=stamp_stale; return 1; }
	if q "SELECT 1 FROM ops_event WHERE seat='落地件' AND event='落地'
		AND note ~ '列车入列' AND note ~ '$1'
		AND ts>now()-interval '7 days' LIMIT 1" | grep -q .; then return 0; fi
	STAMP_WHY=stamp_stale
	return 1
}
docs_only_diff() { # $1=tip → rc0=差分全中 docs/**|skills/**|*.md（check_all docs-only 同口径）
	local mb p
	mb=$(git merge-base origin/master "$1" 2>/dev/null) || return 1
	[ -n "$mb" ] || return 1
	while IFS= read -r p; do
		[ -n "$p" ] || continue
		case "$p" in docs/*|skills/*|*.md) ;; *) return 1 ;; esac
	done < <(git diff --name-only "$mb" "$1" 2>/dev/null)
	return 0
}
lane_of() { # $1=br名 $2=tip9 → stdout=lane值(train|direct|空)
	# O-70220 落地通道分区闸（D-70220 裁定）：候审/完工回执行
	# lane= 字段=机读路由契约——train=本件列车道本职、direct∨未声明
	# =会话道专属 fail-closed。取最新回执行（返工重报改判）；
	# DSN/查询败=空=未声明向（机械合 opt-in 非 opt-out）。
	[ -n "$DSN" ] || return 0
	local bre
	bre=$(printf '%s' "$1" | sed 's/[][\\.*^$()+?{}|]/\\&/g') # tolerate: sed 恒 rc0——纯转义器非闸
	q "SELECT substring(note from 'lane=([a-z]+)') FROM ops_event /* lq:lane */
		WHERE (event ~ '完工|候审|施工收口|工单完工|回执'
			OR note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)')
		AND note !~ '^复审过[[:space:]]*sha='
		AND seat NOT IN ('复审席','落地件')
		AND (note ~ ('$bre' || '([^0-9A-Za-z/_-]|\$)') OR note ~ '${2}')
		ORDER BY id DESC LIMIT 1" | head -1
}
# review_ok_shas $br $tip → stdout=可接受复审sha集（ERE 交替式：
# 尖本体+关联支复审行中经 git merge-base --is-ancestor 证成的祖先
# sha——O-70260 祖先语义：直部署律下多票并行 ff 链 rebase/merge 移位
# 常态，复审钉的是内容祖先非字面尖；复审 sha 与候选尖无关仍拒）。
# 关联键=支名词边界（同 aseat 取行口径）；git 证败/sha 不在仓=不入集
# （fail-closed 退字面尖旧径）。
review_ok_shas() {
	local br="$1" tip="$2" bre rshas rs ok="$tip"
	bre=$(printf '%s' "$br" | sed 's/[][\\.*^$()+?{}|]/\\&/g') # tolerate: sed 恒 rc0——纯转义器非闸
	rshas=$(q "SELECT DISTINCT substring(note from 'sha=([0-9a-f]{40})') FROM ops_event /* rok:shas */
		WHERE note ~ '^复审过[[:space:]]*sha=[0-9a-f]{40}'
		AND note ~ '${bre}([^0-9A-Za-z/_-]|\$)'
		ORDER BY 1 DESC LIMIT 40")
	for rs in $rshas; do
		[ "$rs" = "$tip" ] && continue
		git merge-base --is-ancestor "$rs" "$tip" 2>/dev/null && ok="$ok|$rs"
	done
	printf '%s' "$ok"
}
review_ok() { # $1=br名 $2=tip全sha → rc0=复审过行在且写行席≠完工/候审/施工收口回执席
	# rc 分因（O-35491⑤/源票#35488——跳支日志三因合并串致唤知直造支
	# 「回执缺」与「复审缺」不可分诊）：rc2=无DSN rc3=完工回执缺/作者席
	# 不可证（分席不可证 fail-closed）rc4=复审过行缺/同席复审
	local br="$1" tip="$2" bre aseat cseat okre
	[ -n "$DSN" ] || return 2
	bre=$(printf '%s' "$br" | sed 's/[][\\.*^$()+?{}|]/\\&/g') # tolerate: sed 恒 rc0——纯转义器非闸
	# O-38132 根修：回执判词=宣告位非引述位——契词须在行首窗（≤40 字符）
	# 或回执事件族（完工|候审|施工收口|工单完工|回执），行中引述契词的
	# 诊断票/会话叙事不再误充作者回执（#38132/#38135/#38213 实证洞：
	# 票文引契词+支名曾把 aseat 夺去唤知/处置席=分席证明失真）；
	# ORDER BY id ASC=回执语义取首次报工——后续余瑕/补行不改写作者面。
	# O-53394 根修：支名后分隔符集改支名字符集负匹配——CJK 粘连（「支=
	# fix/N-xxx已推」）不再杀死真实回执匹配（旧集 [@space=] 白名单形，
	# 汉字永不在集=永失配；负匹配形凡非支名字符皆边界，语义=支名串
	# 完整性判非分隔符白名单）。
	# O-38751 容错兜：外派径施工席常把交付记作处置事件+行首「O-票 …@sha」
	# 取证形（#38590/#38618 实证——契词发在会话叙事而落账行取取证形，
	# rc3 aseat 不可证致 landq_starved 永滞）；行首锚「O-\d+ …@hex{9,40}」
	# =交付宣告形非引述形，同格认——容错不松宣告位纪律。
	aseat=$(q "SELECT seat FROM ops_event
		WHERE ((event ~ '完工|候审|施工收口|工单完工|回执'
			OR note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)'
			OR (event='处置' AND note ~ '^O-[0-9]+[^@]*@[0-9a-f]{9,40}'))
			AND note !~ '^复审过[[:space:]]*sha=' AND seat NOT IN ('复审席','落地件')
			AND (note ~ ('$bre' || '([^0-9A-Za-z/_-]|\$)') OR note ~ '${tip:0:9}'))
		ORDER BY id ASC LIMIT 1")
	[ -n "$aseat" ] || return 3 # 作者席不可考=分席不可证→fail-closed
	aseat=$(printf '%s' "$aseat" | tr -d "\"'\\")
	[ "$aseat" = "落地件" ] && return 3
	# O-70260 祖先语义：可接受复审 sha 集=尖本体+关联支复审行祖先证成
	# sha（ROK_SHAS 全局——review_diag rc4 同口径复用不另造判据）。
	ROK_SHAS=$(review_ok_shas "$br" "$tip"); okre="$ROK_SHAS"
	q "SELECT 1 FROM ops_event
		WHERE note ~ '^复审过[[:space:]]*sha=[[:space:]]*(${okre})'
		AND seat <> '$aseat' LIMIT 1" | grep -q . || return 4
	# O-68300 件B：复审独立性锚=同票施工收口行席——复审过行 seat 须≠
	# 施工收口行 seat（收口席≠首回执席时旧 aseat 判据留自审自放缝，
	# 2026-12-05 实证应急态同 seat 自审自放）。同席仅「应急授权」
	# 字样显式行放行+记一笔；无授权=rc4 拒+原因行。收口席=aseat 时
	# 上行 seat<>aseat 已覆盖同席判据，本段跳过省两查。
	cseat=$(q "SELECT seat FROM ops_event
		WHERE event='施工收口'
		AND (note ~ ('$bre' || '([^0-9A-Za-z/_-]|\$)') OR note ~ '${tip:0:9}')
		ORDER BY id DESC LIMIT 1")
	cseat=$(printf '%s' "$cseat" | tr -d "\"'\\")
	if [ -n "$cseat" ] && [ "$cseat" != "落地件" ] && [ "$cseat" != "$aseat" ]; then
		# 异席复审在案（≠aseat∧≠cseat）→ 件B 过
		q "SELECT 1 FROM ops_event
			WHERE note ~ '^复审过[[:space:]]*sha=[[:space:]]*(${okre})'
			AND seat NOT IN ('$aseat','$cseat') LIMIT 1" | grep -q . && return 0
		# 同席复审带「应急授权」→ 放行+记一笔（落地族事实行——event=处置
		# 对落地件席 sem_gate 只放「工单#% 销」形，故用落地行载簿记）
		if q "SELECT 1 FROM ops_event
			WHERE note ~ '^复审过[[:space:]]*sha=[[:space:]]*(${okre})'
			AND seat='$cseat' AND note ~ '应急授权' LIMIT 1" | grep -q .; then
			[ -n "$DSN" ] && "$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
				VALUES('落地件','落地','','复审同席应急放行 br=$br 尖=${tip:0:9}——复审过行席=$cseat=施工收口行席，复审 note 载『应急授权』显式行在案（O-68300 件B）" >/dev/null 2>&1 || true # tolerate: 簿记写败不阻放行判定
			return 0
		fi
		[ -n "$DSN" ] && "$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('落地件','落地','','复审独立性拒 br=$br 尖=${tip:0:9}——复审过行席=$cseat=施工收口行席同席且无『应急授权』显式行（O-68300 件B 自审自放闸）" >/dev/null 2>&1 || true # tolerate: 拒因行写败不翻拒判
		return 4
	fi
	return 0
}
mergeable() { # $1=tip → rc0=对 origin/master 净合（merge-tree 预检，不动工树）
	git merge-tree --write-tree origin/master "$1" >/dev/null 2>&1
}

# ── O-70390 结案祖先判：票已落地=配对要件纠察让位祖先实证 ──
# 直部署/landpipe 落地尖≠支尖≠收口sha（rebase/ff 移位常态）——
# --no-merged 按支尖判漏网：票已落地支仍入候选→复审要件对旧支名/
# 旧sha永失明→落地拒+滞留+starve 假阳性连环（实证 70310/60940/
# 53727 等 direct 道票落地后未配对×6+starve×5 最陈40h）。判据=
# 票面最新交付行（落成簿记∪完工/候审/施工收口回执，复审过行自排除）
# 提 sha=|尖=|尖末=|merge= 40hex 集，任一系 origin/master 祖先=已落
# 地结案（同 O-70260/O-70300 祖先语义族——祖先实证高于配对要件）。
# 返修护栏：支尖 committerdate 新于交付行 ts=落地后新推未报件——
# 不结案走常态要件径（防「已落地票同支静默续推」盲区）。
# O-70460 第二判径=票号考古：rebase/手工 ff 落地令交付行 sha 永不
# 入 master（原 sha 换新 sha 上 master——sha 祖先判物理闭不了，
# pipe 尸行 60940/70280 实证）；票号入 commit-msg=落地链钦定形，
# origin/master log 票号词命中=内容实落同效。
# fail-closed 向不变：无DSN/无票号/无交付行/祖先判+票号考古两径
# 皆败/tip不可解=rc1 常态评（保守向——宁可误评不误销）。
landed_closed() { # $1=支名 [$2=tip全sha] → rc0=票已落地结案应跳支
	local br="$1" tip="${2:-}" tid bre row dts note shas s anc cts
	[ -n "$DSN" ] || return 1
	tid=$(printf '%s' "$br" | sed -n 's|^[a-z][a-z]*/[oO]\{0,1\}\([0-9][0-9]*\)-.*|\1|p' | head -1) # tolerate: 无票号前缀=空→不结案（BRE形同review_diag——[a-z]+的+在BRE是字面量；O-99590补o前缀支名族 fix/o70440-x）
	printf '%s' "$tid" | grep -qE '^[0-9]+$' || return 1
	bre=$(printf '%s' "$br" | sed 's/[][\\.*^$()+?{}|]/\\&/g') # tolerate: sed 恒 rc0——纯转义器非闸
	row=$(q "SELECT extract(epoch from ts)::bigint||'|'||left(regexp_replace(note,E'[\\n\\r]',' ','g'),300) FROM ops_event /* lc:landed */
		WHERE ts>now()-interval '14 days' AND (
		  ((event='落地' OR event='落成') AND note LIKE '落成%')
		  OR ((event='施工收口' OR event ~ '完工|候审|工单完工|回执'
		       OR note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)')
		      AND seat NOT IN ('复审席','落地件')
		      AND note !~ '^复审过[[:space:]]*sha='))
		AND (ticket ~ '^(O-|工单#)?${tid}\$'
		     OR (COALESCE(substring(ticket from '^(?:O-|工单#)?([0-9]+)'),'') IN ('','${tid}')
		         AND (note ~ 'O-${tid}([^0-9]|\$)'
		              OR note ~ '工单#${tid}([^0-9]|\$)'
		              OR note ~ '${bre}([^0-9A-Za-z/_-]|\$)'))))
		ORDER BY id DESC LIMIT 1")
	[ -n "$row" ] || return 1
	dts=${row%%|*}; note=${row#*|}
	[ "$note" != "$row" ] || return 1 # tolerate: 行形不符(epoch|note缺)=不结案保守向
	case "$dts" in *[!0-9]*) return 1;; esac # tolerate: 龄位非数字=不结案保守向
	shas=$(printf '%s' "$note" | grep -oE '(尖=|尖末=|sha=|merge=)[0-9a-f]{40}' | grep -oE '[0-9a-f]{40}')
	anc=0
	for s in $shas; do
		git merge-base --is-ancestor "$s" origin/master 2>/dev/null && { anc=1; break; }
	done
	# O-70460 票号考古第二判径（sha 祖先判不证即落——无 sha 指纹
	# 面同走本径，票号词不依 sha 在场）：git log --grep 默认 BRE
	# 不认 (|) 组——须 --extended-regexp；词边界=O-<数字> 后随非
	# 数字/行尾防 O-7035 撞 O-70350。判面=origin/master 真态（本拍
	# fetch 保鲜）；exec 败/零命中=anc 留 0 fail-closed 不误放。
	if [ "$anc" != 1 ] && git log --extended-regexp --format=%H -1 \
		--grep="O-${tid}([^0-9]|\$)" origin/master 2>/dev/null | grep -q .; then
		anc=1
	fi
	[ "$anc" = 1 ] || return 1
	if [ -z "$tip" ]; then
		tip=$(git rev-parse --verify -q "origin/$br" 2>/dev/null \
			|| git rev-parse --verify -q "$br" 2>/dev/null || true) # tolerate: 双缺=空→下行判不结案
	fi
	[ -n "$tip" ] || return 1
	cts=$(git log -1 --format=%ct "$tip" 2>/dev/null) # tolerate: 败=空→判不结案
	[ -n "$cts" ] || return 1
	case "$cts" in *[!0-9]*) return 1;; esac # tolerate: 非数字=不结案保守向
	[ "$cts" -le "$dts" ] || return 1
	# O-70490 结案事实落账：判据在 git 侧不可下沉 SQL——判成即写
	# 「落地/结案」簿记行，fin_ticket_lifecycle 投影同源消费
	# （pipe 视窗与 landq 判据永续同源——语义三副本漂移根修的写侧半边；
	#  14d 窗内同支去重——尸支每拍重估不重复落账）。
	[ -n "$DSN" ] || return 0
	q "SELECT 1 FROM ops_event WHERE event='落地' AND note LIKE '结案%'
		AND note ~ '支=${bre}([^0-9A-Za-z/_-]|\$)' AND ts>now()-interval '14 days' LIMIT 1" \
		| grep -q . || fact "结案 支=$br 尖=$tip——票已落地结案(祖先∥票号考古,O-70390/O-70460)——投影同源消费面"
	return 0
}

# ── 落地拒结构化落账+分诊（工单O-69900 件①②）──
# 五票假待并实证：scan 环逐支拒只进 say/journal——拒因物理存在信息上
# 不存在（负结果不上行族病，同 earn 梯链默死）。修法=拒支逐支落
# 「落地拒」事实行：支/尖sha/rc码/因由枚举/证据位机读载账；滞留集
# 后缀带当拍拒因（沿用（面外）（依赖未合）缀制扩全谱）。
# 节流=同支同尖同因 24h 一行（新尖/因变=新行正当——新信息非复读）。
# 因由枚举闭集：stamp_missing|stamp_stale|receipt_missing|
# receipt_sha_drift|review_absent|review_sha_drift|review_format|
# review_same_seat|mig_dep|merge_conflict。
land_reject() { # $1=br $2=tip全sha $3=rc码 $4=因枚举 $5=证据串
	local br="$1" tip="$2" rc="$3" cause="$4" ev="$5" bre
	[ -n "$DSN" ] || return 0
	bre=$(printf '%s' "$br" | sed 's/[][\\.*^$()+?{}|]/\\&/g') # tolerate: sed 恒 rc0——纯转义器非闸
	q "SELECT 1 FROM ops_event WHERE event='落地拒' /* lr:dedup */
		AND note ~ '支=${bre}([^0-9A-Za-z/_-]|\$)' AND note ~ '尖=${tip}'
		AND note ~ '因=${cause}([^0-9A-Za-z_]|\$)'
		AND ts>now()-interval '24 hours' LIMIT 1" | grep -q . && return 0
	local n; n=$(sqlq "落地拒 支=$br 尖=$tip rc=$rc 因=$cause 证=$ev")
	"$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('落地件','落地拒','','$n')" >/dev/null 2>&1 \
		|| say "落地拒行写败（断流警——拒因将再入 journal-only）支=$br 因=$cause"
}
lq_cause_suffix() { # 因枚举→滞留集中文后缀（（面外）（依赖未合）缀制扩谱）
	case "$1" in
		stamp_missing)        echo 戳缺;;
		stamp_stale)          echo 戳陈;;
		receipt_missing)      echo 回执缺;;
		receipt_sha_drift)    echo 回执漂移;;
		review_absent)        echo 复审缺;;
		review_sha_drift)     echo 复审漂移;;
		review_format)        echo 复审格式;;
		review_same_seat)     echo 复审同席;;
		mig_dep)              echo 依赖未合;;
		*)                    echo 要件未过;;
	esac
}
review_diag() { # $1=br $2=tip全sha $3=rc(3|4) → stdout="cause|evidence"
	# review_ok rc3/rc4 细分拒因——谓词与 review_ok 同族不另造口径：
	# 关联键=票号(O-<tid>/工单#<tid>/ticket列)优先、支名词边界兜底；
	# tid 缺席（无票号前缀支）退化支名单键。rc3=回执侧先判（作者席
	# 不可证挡在复审判之前）；rc4=复审侧四分。
	local br="$1" tip="$2" rrc="$3" tid bre assoc="" out cnt ev
	tid=$(printf '%s' "$br" | sed -n 's|^[a-z][a-z]*/[oO]\{0,1\}\([0-9][0-9]*\)-.*|\1|p' | head -1) # tolerate: 无票号前缀=空（O-99590补o前缀支名族）
	bre=$(printf '%s' "$br" | sed 's/[][\\.*^$()+?{}|]/\\&/g')
	if printf '%s' "$tid" | grep -qE '^[0-9]+$'; then
		# O-70960 票关联分层（同 landpipe lp:bind:assoc 判据）：ticket 列
		# 精确本票恒关联；note 票号词/支名词叙事引用仅当 ticket 列未显式
		# 属他票（O号∈{'',本票}）——他票行叙事不再反向劫持关联集。
		assoc="(ticket ~ '^(O-|工单#)?${tid}\$'
			OR (COALESCE(substring(ticket from '^(?:O-|工单#)?([0-9]+)'),'') IN ('','${tid}')
				AND (note ~ 'O-${tid}([^0-9]|\$)'
				     OR note ~ '工单#${tid}([^0-9]|\$)'
				     OR note ~ '${bre}([^0-9A-Za-z/_-]|\$)'))))"
	else
		assoc="(note ~ '${bre}([^0-9A-Za-z/_-]|\$)')"
	fi
	if [ "$rrc" = "3" ]; then
		# 回执族谓词镜像 review_ok aseat 取行（event 族∨note 行首窗∨
		# 处置取证形），seat 排除复审/落地件+复审过行自排除照旧。
		cnt=$(q "SELECT count(*) FROM ops_event WHERE /* rd:rc3_cnt */
			(event ~ '完工|候审|施工收口|工单完工|回执'
			 OR note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)'
			 OR (event='处置' AND note ~ '^O-[0-9]+[^@]*@[0-9a-f]{9,40}'))
			AND note !~ '^复审过[[:space:]]*sha='
			AND seat NOT IN ('复审席','落地件') AND $assoc")
		cnt=$(printf '%s' "$cnt" | tr -d '[:space:]')
		case "$cnt" in ''|*[!0-9]*) cnt=0;; esac
		if [ "$cnt" -eq 0 ]; then
			out="receipt_missing|回执族行=0（关联=票${tid:-?}/支$br）——完工回执未落或作者席不可证"
		else
			ev=$(q "SELECT left(note,80) FROM ops_event WHERE /* rd:rc3_ev */
				(event ~ '完工|候审|施工收口|工单完工|回执'
				 OR note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)'
				 OR (event='处置' AND note ~ '^O-[0-9]+[^@]*@[0-9a-f]{9,40}'))
				AND note !~ '^复审过[[:space:]]*sha='
				AND seat NOT IN ('复审席','落地件') AND $assoc
				ORDER BY id DESC LIMIT 1" | tr '\n' ' ')
			out="receipt_sha_drift|回执族行=${cnt}在案但未载支名/尖前9（aseat不可证——疑绑旧sha/异支；最新=${ev:-?}）"
		fi
	elif [ "$rrc" = "4" ]; then
		# rc4 复审侧：①闸形行在案→席撞（same_seat）；②闸形行异sha→漂移；
		# ③复审过族行畸形→format；④全无→absent。
		# O-70260：可接受 sha 集=ROK_SHAS（review_ok 祖先语义同口径——
		# 尖本体+祖先证成sha；未算=退字面尖旧径）。
		local okset="${ROK_SHAS:-$tip}"
		cnt=$(q "SELECT count(*) FROM ops_event /* rd:rc4_gate_cnt */
			WHERE note ~ '^复审过[[:space:]]*sha=[[:space:]]*(${okset})'")
		cnt=$(printf '%s' "$cnt" | tr -d '[:space:]')
		case "$cnt" in ''|*[!0-9]*) cnt=0;; esac
		if [ "$cnt" -gt 0 ]; then
			local seats
			seats=$(q "SELECT string_agg(DISTINCT seat,',') FROM ops_event /* rd:rc4_gate_seats */
				WHERE note ~ '^复审过[[:space:]]*sha=[[:space:]]*(${okset})'")
			out="review_same_seat|闸形复审过行=${cnt}席=${seats:-?}——席撞完工/收口席或缺应急授权（O-68300件B）"
		else
			cnt=$(q "SELECT count(*) FROM ops_event WHERE /* rd:rc4_drift_cnt */
				note ~ '^复审过[[:space:]]*sha=[0-9a-f]{40}'
				AND note !~ 'sha=[[:space:]]*(${okset})' AND $assoc")
			cnt=$(printf '%s' "$cnt" | tr -d '[:space:]')
			case "$cnt" in ''|*[!0-9]*) cnt=0;; esac
			if [ "$cnt" -gt 0 ]; then
				local shas
				shas=$(q "SELECT string_agg(DISTINCT substring(note from 'sha=([0-9a-f]{9,40})'),',') /* rd:rc4_drift_shas */
					FROM ops_event WHERE note ~ '^复审过[[:space:]]*sha=[0-9a-f]{40}'
					AND note !~ 'sha=[[:space:]]*(${okset})' AND $assoc")
				out="review_sha_drift|闸形复审过行=${cnt}其sha=${shas:-?}≠尖${tip:0:9}且非其祖先——复审未覆盖候选尖（O-70260祖先语义）"
			else
				cnt=$(q "SELECT count(*) FROM ops_event WHERE /* rd:rc4_fmt_cnt */
					note ~ '^复审过' AND note !~ '^复审过[[:space:]]*sha=[0-9a-f]{40}'
					AND $assoc")
				cnt=$(printf '%s' "$cnt" | tr -d '[:space:]')
				case "$cnt" in ''|*[!0-9]*) cnt=0;; esac
				if [ "$cnt" -gt 0 ]; then
					ev=$(q "SELECT left(note,80) FROM ops_event WHERE /* rd:rc4_fmt_ev */
						note ~ '^复审过' AND note !~ '^复审过[[:space:]]*sha=[0-9a-f]{40}'
						AND $assoc ORDER BY id DESC LIMIT 1" | tr '\n' ' ')
					out="review_format|复审过族畸形行=${cnt}（闸要行首『复审过 sha=<全40sha>』；最新=${ev:-?}）"
				else
					out="review_absent|复审过行=0（关联=票${tid:-?}/支$br）"
				fi
			fi
		fi
	else
		out="" # 未分类 rc 不落地拒（因由枚举闭集——不硬塞枚举外因）
	fi
	printf '%s' "$out"
}
mig_dep_miss() { # $1=tip $2=base-ref [$3=provides文件] → stdout=缺依清单; rc0=齐 rc1=缺
	# 列车感知时序闸核心（工单O-32267）：base=已合基线（origin/master 或
	# 列车实合 HEAD sha），provides=列内先序支自带迁移 basename 文件。
	# 解析件取支尖自带版——deploy 树未含本闸件时亦能判（渐进启用）。
	local tip="$1" base="$2" prov="${3:-}" mb added libtmp miss rc
	mb=$(git merge-base origin/master "$tip" 2>/dev/null) || return 0 # tolerate: base 败=放——mergeable 已预检此支可合域
	added=$(git diff --name-only --diff-filter=A "$mb" "$tip" -- 'migrations/*.sql' 2>/dev/null)
	[ -n "$added" ] || return 0
	libtmp=$(mktemp /tmp/migdep-lib-XXXXXX 2>/dev/null) || return 0 # tolerate: mktemp 败=放闸下拍——支自带 check_all⑨已保底声明合法
	if ! git show "$tip:scripts/mig_dep_lib.sh" > "$libtmp" 2>/dev/null; then
		rm -f "$libtmp"; return 0 # tolerate: 支无解析件=无声明语义——放
	fi
	. "$libtmp"
	if [ -n "$prov" ]; then
		miss=$(printf '%s\n' "$added" | mig_dep_gate_check "$tip" "$base" "$prov" 2>/dev/null)
	else
		miss=$(printf '%s\n' "$added" | mig_dep_gate_check "$tip" "$base" 2>/dev/null)
	fi
	rc=$?
	rm -f "$libtmp"
	[ "$rc" -eq 0 ] && return 0
	printf '%s' "$miss"
	return 1
}
mig_dep_gate() { # $1=br名 $2=tip [$3=provides文件] → rc0=依赖序合法；rc1=所依未合（say 记跳因）
	local br="$1" tip="$2" prov="${3:-}" miss rc
	miss=$(mig_dep_miss "$tip" origin/master "$prov"); rc=$?
	[ "$rc" -eq 0 ] && return 0
	MIGDEP_MISS="$miss" # O-69900：缺依清单出口供落地拒行证据位
	say "跳 $br——迁移依赖未合：$(printf '%s' "$miss" | tr '\n' ' ' | sed 's/ $//')（目标须先在 origin/master/列内先序支或同支自带）"
	return 1
}

# ── 迁移重号自动修（工单#43867②）──
# 合并树 migrations/ 同链同版本号撞=deriveMigrationTable 撞号即炸
# （O-41367 派生化后目录=唯一清单）。git 层净合掩不住语义撞——支尖
# 两支并行各取同号 fin_NNNN_* 是常态。修法=合并提交内 amend 重编
# 撞号支新增件版本号+depends_on 引修：支尖 sha 不动（戳/复审要件
# 不受影响），落地树版本链唯一。依赖序约束保守判：新号必须大于
# 撞号位（已合面先占）且小于一切直接引用件版本（depends_on 序）；
# 引用件/依赖件自身亦在撞号集（版本未定）=rc1 交人工——宁可不修
# 不静默错序。
mig_parse_name() { # $1=basename → "chain ver width slug"；非法 rc1
	[[ $1 =~ ^(fin|md)_([0-9]+)_(.*)\.sql$ ]] || return 1
	printf '%s %d %d %s\n' "${BASH_REMATCH[1]}" \
		"$((10#${BASH_REMATCH[2]}))" "${#BASH_REMATCH[2]}" "${BASH_REMATCH[3]}"
}
_mig_used_vers() { # $1=wt $2=chain → 该链已用版本号逐行（升序）
	local wt="$1" chain="$2" f p
	for f in "$wt"/migrations/"$chain"_*.sql; do
		[ -e "$f" ] || continue
		p=$(mig_parse_name "${f##*/}") || continue
		read -r _c v _w _s <<< "$p"; printf '%s\n' "$v"
	done | sort -n
}
_mig_renum_scan() { # $1=wt → 撞号 "chain ver" 键逐行
	local wt="$1" f p
	for f in "$wt"/migrations/*.sql; do
		[ -e "$f" ] || continue
		p=$(mig_parse_name "${f##*/}") || continue
		read -r c v _w _s <<< "$p"; printf '%s %s\n' "$c" "$v"
	done | sort | uniq -d
}
mig_renumber_fix() { # $1=wt $2=支名 $3=尖 —— rc0=无撞或已修净; rc1=须人工回滚
	local wt="$1" br="$2" tip="$3" iter=0 changed=0 dups c v b p w slug \
		newb olde nv used lo mincv fv dep dp dv fp mincv0
	[ -f "$wt/scripts/mig_dep_lib.sh" ] && . "$wt/scripts/mig_dep_lib.sh" \
		|| return 1 # 解析件缺=依赖序不可判——fail-closed 交人工
	while :; do
		iter=$((iter+1)); [ "$iter" -le 8 ] || return 1
		dups=$(_mig_renum_scan "$wt")
		[ -n "$dups" ] || break
		# 逐撞号键：入件=合并前(HEAD^1)树无此件（支尖带入）；多入件
		# 同撞/零入件（已合面自撞）=不可机械判→rc1。每键处理一入件
		# 即重扫（改名后撞号集即变）。
		while read -r c v; do
			[ -n "$c" ] || continue
			local files=() inp="" keeper="" cnt=0
			for f in "$wt"/migrations/"$c"_*.sql; do
				[ -e "$f" ] || continue
				p=$(mig_parse_name "${f##*/}") || continue
				read -r pc pv _pw _ps <<< "$p"
				[ "$pc" = "$c" ] && [ "$pv" = "$v" ] || continue
				files+=("${f##*/}")
			done
			for b in ${files[@]+"${files[@]}"}; do
				if git -C "$wt" cat-file -e "HEAD^1:migrations/$b" 2>/dev/null; then
					keeper="$b"
				else
					cnt=$((cnt+1)); inp="$b"
				fi
			done
			[ "$cnt" -eq 1 ] && [ -n "$inp" ] && [ -n "$keeper" ] || return 1
			b="$inp"; p=$(mig_parse_name "$b") || return 1
			read -r c v w slug <<< "$p"
			# 下界 lo：新号须>撞号位∧>一切直接依赖件版本；依赖件若
			# 本身亦在撞号集（版本未定）→rc1。
			lo=$v
			while IFS= read -r dep; do
				[ -n "$dep" ] || continue
				[ -f "$wt/migrations/$dep" ] || return 1
				dp=$(mig_parse_name "$dep") || return 1
				read -r dc dv _dw _ds <<< "$dp"
				# 依赖件=支尖侧带入且其键仍撞=版本未定→交人工
				if ! git -C "$wt" cat-file -e "HEAD^1:migrations/$dep" 2>/dev/null; then
					printf '%s %s\n' "$dc" "$dv" | grep -qxF -f <(printf '%s\n' "$dups") \
						&& return 1
				fi
				[ "$dv" -gt "$lo" ] && lo=$dv
			done < <(cd "$wt" && mig_dep_parse < "migrations/$b")
			# 上界 mincv：一切直接引用件（depends_on 点名本件）版本须>新号；
			# 引用件支尖侧带入且其键仍撞=版本未定→rc1。
			mincv=0
			for f in "$wt"/migrations/*.sql; do
				[ -e "$f" ] || continue
				[ "${f##*/}" = "$b" ] && continue
				hit=""
				while IFS= read -r dep; do
					[ "$dep" = "$b" ] && { hit=1; break; }
				done < <(cd "$wt" && mig_dep_parse < "migrations/${f##*/}")
				[ -n "$hit" ] || continue
				fp=$(mig_parse_name "${f##*/}") || return 1
				read -r fc fv _fw _fs <<< "$fp"
				if ! git -C "$wt" cat-file -e "HEAD^1:migrations/${f##*/}" 2>/dev/null; then
					printf '%s %s\n' "$fc" "$fv" | grep -qxF -f <(printf '%s\n' "$dups") \
						&& return 1
				fi
				{ [ "$mincv" -eq 0 ] || [ "$fv" -lt "$mincv" ]; } && mincv=$fv
			done
			# 最小未用号：lo<nv<mincv（mincv=0=无上界）
			used=$(_mig_used_vers "$wt" "$c" | tr '\n' ' ')
			nv=""
			for ((fv=lo+1; fv<lo+10000; fv++)); do
				[ "$mincv" -gt 0 ] && [ "$fv" -ge "$mincv" ] && break
				case " $used " in *" $fv "*) continue;; esac
				nv=$fv; break
			done
			[ -n "$nv" ] || return 1
			newb=$(printf '%s_%0*d_%s.sql' "$c" "$w" "$nv" "$slug")
			[ "$newb" != "$b" ] || return 1
			git -C "$wt" mv "migrations/$b" "migrations/$newb" 2>/dev/null || return 1
			olde=$(printf '%s' "$b" | sed 's/\./\\./g')
			# 内部引修：全仓跟踪面旧 basename→新（depends_on+散文引用）。
			# git grep 无命中 rc1=合法空集显式放行，>1 真错仍回 rc1 上抛；
			# sed 须在 $wt 内跑——while 整段留 cd 子壳内。
			(cd "$wt" && { git grep -l -F "$b" 2>/dev/null || [ $? -eq 1 ]; } \
				| while IFS= read -r gf; do
					sed -i "s/$olde/$newb/g" -- "$gf"
				done) || return 1
			fact "落地重号修 支=$br 尖=$tip——合并树迁移撞号自动重编：$b→$newb（依赖序判过：下界$lo 上界${mincv:-∞}）"
			changed=1; break # 撞号集已变——重扫
		done <<< "$dups"
		_mig_renum_scan "$wt" | grep -q . || break
	done
	[ "$changed" -eq 1 ] || return 0
	git -C "$wt" add -A 2>/dev/null \
		&& git -C "$wt" commit -q --amend --no-edit 2>/dev/null
}

# ── 扫支：七日内未并支按尖龄升序，要件齐支入列车（上界 TRAIN_MAX）──
# 审计断言载支面外集（工单#43861）：audit/* 断言支=RED 证据载支设计内
# 有意滞留非候审——「审计」收口行分支=锚在案即标面外（产出拍即豁免,
# 显式保信号=面外登记行落账非静默前缀豁免）；忘收口的 audit 支不在
# 集=照常滞留升件（裸前缀豁免被否案不收）。读败/无 DSN=空集 fail-
# closed 回落现行滞留语义（保守向——宁可多报不漏报）。
audit_exempt() { case " $AUDIT_EXEMPT " in *" $1 "*) return 0;; esac; return 1; }
audit_park() { # $1=支名——面外登记行 dedup(esc_scope=landq_oos:<br>)
	[ -n "$DSN" ] || return 0
	q "SELECT 1 FROM ops_event WHERE event='面外登记' AND esc_scope='landq_oos:$1' LIMIT 1" \
		| grep -q . && return 0
	local n; n=$(sqlq "面外登记 支=$1——审计断言载支收口在案(event=审计 分支=锚)有意滞留非候审,landq_starved 豁免显式保信号(工单#43861)")
	"$PSQL" "$DSN" -c "INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		VALUES('落地件','面外登记','','$n','部署','landq_oos:$1')" >/dev/null 2>&1 || true # tolerate: 登记写败下拍补,豁免判定不依账
}
AUDIT_EXEMPT=$(q "SELECT note FROM ops_event WHERE event='审计' AND note ~ '分支=audit/'" \
	| grep -oE '分支=audit/[A-Za-z0-9._/-]+' | sed 's/^分支=//' | sort -u | paste -sd' ' -)

CANDS=$(git for-each-ref --no-merged origin/master --sort=committerdate \
	--format='%(committerdate:unix) %(refname:short) %(objectname)' \
	'refs/remotes/origin/fix/*' 'refs/remotes/origin/feat/*' \
	'refs/remotes/origin/t/*' 'refs/remotes/origin/audit/*' \
	'refs/remotes/origin/revfix/*' 'refs/remotes/origin/hotfix/*' \
	'refs/remotes/origin/canon/*' 2>/dev/null \
	| awk -v c=$(( $(date +%s) - 604800 )) '$1>c {print $2,$3}' \
	| sed 's|^origin/||')

# 列车构造（工单O-32267）：要件三件闸语义不动（戳+复审+净合逐支同判），
# 只改「取一支」为「取至多 TRAIN_MAX 支」——列内依赖面=列内先序支
# 自带迁移（provides 文件逐支累积，合并时对实合 HEAD 复核兜底）。
TRAIN=""; STRANDED=""; TN=0; PROV_F=$(mktemp /tmp/lq-prov-XXXXXX 2>/dev/null || echo "") # tolerate: mktemp 败=空串→provides 闸退化为仅 master/同支（保守向）
: > "$PROV_F" 2>/dev/null || PROV_F="" # tolerate: 建文件败=同上退化
while read -r br tip; do
	[ -n "$br" ] && [ -n "$tip" ] || continue
	# O-70390 结案祖先判先于一切要件：票面最新交付 sha 系 origin/master
	# 祖先=已落地——直部署/landpipe 落地尖≠支尖字面失明根修，跳支不
	# 写落地拒不入滞留（假阳性×6+starve×5 实证绝根）。
	if landed_closed "$br" "$tip"; then
		say "跳 $br——票已落地结案(交付sha系master祖先∥票号考古命中,O-70390/O-70460)"
		continue
	fi
	# O-69090 急诊破门判（spec①）：绕∋戳∧复审 双 token+靶命中支尖=戳/
	# 复审要件豁免；合并验 token 不入此判（混列不豁——合并点验跳否
	# 在落成段按全列复核）。依赖/净合两闸不豁（物理前提非验证义务）。
	BGFL=0
	if bg_gate_exempt 戳 "sha:$tip" >/dev/null 2>&1 \
		&& bg_gate_exempt 复审 "sha:$tip" >/dev/null 2>&1; then
		BGFL=1
		say "$br 急诊破门在案——戳/复审要件豁免（追验挂破门截时限）"
	fi
	# O-70220 落地通道分区（D-70220）：lane=direct∨未声明=会话道专属
	# ——机械合面结构性不入（70150抢跑根修：复审过踹醒本件只触发
	# 扫描不触发合入）；仅 lane=train 显式声明支入列车评估。出列支
	# 不入 STRANDED——会话道在途非滞留（否则 landq_starved 对每个
	# 在途 direct 支假报警）。
	_laneq=$(lane_of "$br" "${tip:0:9}")
	if [ "$_laneq" != "train" ]; then
		say "跳 $br——lane=${_laneq:-未声明} 会话道专属（landq 机械合仅 lane=train 在案，D-70220）"
		continue
	fi
	recent_fail "$tip" && { say "跳 $br——同尖24h败冷却"; continue; }
	if [ "$BGFL" = 1 ]; then :; else
	stamp_ok "$tip" || {
		_sc=${STAMP_WHY:-stamp_stale}
		[ "$_sc" = "stamp_missing" ] && _sev="绿戳文件缺席" \
			|| _sev="戳龄>48h且无列车入列快照(戳龄=$(stamp_age_s "$tip" 2>/dev/null || echo '?')s)"
		say "跳 $br——戳缺/戳陈($_sc)"
		land_reject "$br" "$tip" 1 "$_sc" "$_sev"
		if audit_exempt "$br"; then audit_park "$br"; else STRANDED="$STRANDED $br($(lq_cause_suffix "$_sc"))"; fi
		continue
	}
	fi
	if [ "$BGFL" = 1 ]; then
		say "$br docs/复审要件——急诊破门豁免"
	elif docs_only_diff "$tip"; then
		say "$br docs-only 差分——免复审行(b)"
	else
		review_ok "$br" "$tip"; _rrc=$?
		if [ "$_rrc" -ne 0 ]; then
			_cause=""; _ev=""
			case "$_rrc" in
				2) say "跳 $br——无DSN(复审要件不可读)" ;;
				3|4)
					_diag=$(review_diag "$br" "$tip" "$_rrc")
					_cause=${_diag%%|*}; _ev=${_diag#*|}
					[ -n "$_cause" ] && land_reject "$br" "$tip" "$_rrc" "$_cause" "$_ev"
					say "跳 $br——复审要件未过(rc=$_rrc 因=${_cause:-未分类})" ;;
				*) say "跳 $br——复审要件未过(rc=$_rrc)" ;;
			esac
			if audit_exempt "$br"; then audit_park "$br"
			else STRANDED="$STRANDED $br($(lq_cause_suffix "${_cause:-}"))"; fi
			continue
		fi
	fi
	mig_dep_gate "$br" "$tip" "$PROV_F" || {
		land_reject "$br" "$tip" 1 mig_dep "${MIGDEP_MISS:-缺依清单未取}"
		if audit_exempt "$br"; then audit_park "$br"; else STRANDED="$STRANDED $br(依赖未合)"; fi
		continue
	}
	if ! mergeable "$tip"; then
		fact "落地败 支=$br 尖=$tip 因=对origin/master不可净合(merge-tree冲突)——支须重基,同尖冷却24h"
		land_reject "$br" "$tip" 1 merge_conflict "merge-tree预检对origin/master冲突"
		esc "landq_conflict_${br//\//_}" "部署/landq_merge_conflict: 支=$br 尖=$tip 对origin/master不可净合——须重基或人工裁决,支入24h冷却待处置"
		continue
	fi
	# 入列快照落账（工单O-54606）：三件齐即记「列车入列」——戳龄自此
	# 冻结（排队不计龄），stamp_ok 陈戳回落本行判定。龄界=候选 7d 窗。
	_sage=$(stamp_age_s "$tip" 2>/dev/null) || _sage="?" # tolerate: stat 败=如实记 ? 不阻断入列
	fact "列车入列 支=$br 尖=$tip 戳龄=${_sage}s——三件齐入队快照(排队不计龄/O-54606)"
	TRAIN="$TRAIN$br $tip $BGFL
"
	# 入列支新增迁移 basename 并入 provides——供列内后续支依赖判
	_tmb=$(git merge-base origin/master "$tip" 2>/dev/null) # tolerate: 败=空→不产 provides 行
	[ -n "$_tmb" ] && [ -n "$PROV_F" ] \
		&& git diff --name-only --diff-filter=A "$_tmb" "$tip" -- 'migrations/*.sql' 2>/dev/null \
			| sed 's|.*/||' | grep . >> "$PROV_F" # tolerate: 追加败=provides 缺面→后续支依赖闸保守拒(安全向)
	TN=$((TN+1))
	[ "$TN" -ge "$TRAIN_MAX" ] && break # 列车上界——超出支下拍重列（spec N=5 写死）
done <<< "$CANDS"
TRAIN_N=$TN

# ── 补扫:扫描面外未并支一律入滞留集（同日实证:cmcweb无名单前缀且仅
# 本地、canon/*无前缀、macro-events超7d窗——进了扫描才有"跳"录,
# 面外支连跳因都不落,永不可见）。凡本地或远端未并 origin/master
# 且本轮未经候选评估之支,不问要件齐否皆滞留;脱困=改名入名单前缀/
# 推远端并补要件/判废清支。
SEEN=" "
while read -r ebr _etip; do
	[ -n "$ebr" ] && SEEN="$SEEN$ebr "
done <<< "$CANDS"
# 在办支剔集：被任一 worktree checkout 之支=在办非滞留(worktreepath 原子跨
# 版本不稳,porcelain 支行取——detached 工树无 branch 行天然不误剔)
WTACTIVE=$(git worktree list --porcelain 2>/dev/null \
	| awk '/^branch refs\/heads\//{sub("refs/heads/","",$2);print $2}' \
	| paste -sd' ' -) # 扁单行——多行 case " x " 空格定界失配漏剔(桩测实证)
while IFS= read -r ob; do
	case " $SEEN $WTACTIVE " in *" $ob "*) continue;; esac
	if audit_exempt "$ob"; then audit_park "$ob"; continue; fi
	# O-70390 结案祖先判同判据延展补扫面：面外支票已落地=剔滞留
	# （fix/70310-owner-directive-gate 面外假阳性实证——本地陈壳支
	# 票已落地仍挂滞留）。
	if landed_closed "$ob"; then
		say "剔 $ob——票已落地结案(交付sha系master祖先∥票号考古命中,O-70390/O-70460)"
		continue
	fi
	STRANDED="$STRANDED $ob(面外)"
done < <({
	# 远端先列——落地真态以 origin 为准；同名本地壳只在无远端同名支时
	# 才补列（工单#59416：远端已并 master 后，本地陈旧尖不得把支复活成面外）。
	git for-each-ref --no-merged origin/master --format='%(refname:short)' \
		'refs/remotes/origin/' 2>/dev/null | sed 's|^origin/||'
	git for-each-ref --no-merged origin/master --format='%(refname:short)' \
		'refs/heads/' 2>/dev/null | while IFS= read -r lb; do
		[ -n "$lb" ] || continue
		git rev-parse --verify -q "refs/remotes/origin/$lb" >/dev/null 2>&1 && continue
		printf '%s\n' "$lb"
	done
} | grep -vxe master -vxe HEAD | sort -u)

# 返修中支剔滞留（工单#53981——landq_starved探针识别返修免假火,
# 实证#53963: r2打回15:55+认领r3返修15:58时间链支被误升）:支名数字
# 前缀抽票号(fix/<tid>-slug契),票有打回行(处置note中机读词面契
# 「打回复修|复审拒」——fin_0304 wakebus同源口径不另造词)且后随
# 认领行<TTL(6h=21600s同戳鲜度窗,窗对齐=返修死了铃照响不永哑)
# =返修迭代中件剔出滞留集。无票号支/无DSN=不剔(保守向滞留照报)。
# 反例防面:完工回执行纵含「打回」叙事不撞机读词面(完工行无打回
# 复修/复审拒动作词);认领须严格晚于打回——打回前的原认领不算数。
if [ -n "$STRANDED" ] && [ -n "$DSN" ]; then
	RWFIL=""
	for sb in $STRANDED; do
		bn="${sb%%(*}" # 剔(面外)/(依赖未合)标缀取裸支名
		tid=$(printf '%s' "$bn" | sed -n 's|^[a-z][a-z]*/[oO]\{0,1\}\([0-9][0-9]*\)-.*|\1|p' | head -1) # tolerate: 无票号前缀=空→不剔保守向（O-99590补o前缀支名族）
		rw=0
		if printf '%s' "$tid" | grep -qE '^[0-9]+$'; then
			rw=$(q "WITH rj AS (
				SELECT max(ts) ts FROM ops_event WHERE event='处置'
					AND note ~ '打回复修|复审拒' AND note ~ '工单#${tid}([^0-9]|\$)'
					AND COALESCE(substring(ticket from '^(?:O-|工单#)?([0-9]+)'),'') IN ('','${tid}')
			), cl AS (
				SELECT max(ts) ts FROM ops_event WHERE event='认领'
					AND note ~ '工单#${tid}([^0-9]|\$)'
					AND COALESCE(substring(ticket from '^(?:O-|工单#)?([0-9]+)'),'') IN ('','${tid}')
			) SELECT CASE WHEN (SELECT ts FROM rj) IS NOT NULL
				AND (SELECT ts FROM cl) > (SELECT ts FROM rj)
				AND (SELECT ts FROM cl) > now() - interval '6 hours'
				THEN 1 ELSE 0 END" 2>/dev/null) # tolerate: 查询败=空→不剔保守向
		fi
		if [ "$rw" = "1" ]; then
			say "剔 $bn——返修中(工单#$tid 打回后随认领<6h,票#53981)"
		else
			RWFIL="$RWFIL $sb"
		fi
	done
	STRANDED="$RWFIL"
fi

# 在飞三形剔滞留（工单#58214——90min三连火#58061/#58102/#58197实证
# 三形未覆每火耗一唤起拍纯噪声）：①候审新推支——完工回执<6h无复审行
# =复审道在飞非滞（回执匹配=支名∨尖sha9前缀词面，回执证据惯例同载）；
# ②票在施工链支——支名数字前缀票认领<24h∧无完工回执（有回执=施工已毕
# 归形①复审道不管认领史——完工态迁移语义）；③链上续建支——他未并支尖
# 是本支祖先=衍生滞（基支自持信号，链支独立升=同因复噪声）。支名进 SQL
# 前 charset 白名单闸（refname 合法含引号=拒剔保守向滞留照报，复审驳#1
# 注入面先例）。真滞（零认领零回执零复审>6h）照火不赦。
if [ -n "$STRANDED" ]; then
	INFL=""
	UNMERGED_TIPS=$(git for-each-ref --no-merged origin/master 		--format='%(refname:short) %(objectname)' 		'refs/remotes/origin/fix/*' 'refs/remotes/origin/feat/*' 		'refs/remotes/origin/t/*' 'refs/remotes/origin/audit/*' 		'refs/remotes/origin/revfix/*' 'refs/remotes/origin/hotfix/*' 		'refs/remotes/origin/canon/*' 2>/dev/null | sed 's|^origin/||')
	for sb in $STRANDED; do
		bn="${sb%%(*}"
		excl=0; why=""
		btip=$(git rev-parse --verify -q "origin/$bn" 2>/dev/null 			|| git rev-parse --verify -q "$bn" 2>/dev/null)
		tip9="${btip:0:9}"
		charsetok=0
		printf '%s' "$bn" | grep -qE '^[A-Za-z0-9._/-]+$' && charsetok=1
		if [ "$charsetok" = 1 ] && [ -n "$DSN" ] && [ -n "$btip" ]; then
			tid=$(printf '%s' "$bn" | sed -n 's|^[a-z][a-z]*/[oO]\{0,1\}\([0-9][0-9]*\)-.*|\1|p' | head -1)
			tidpred=""
			printf '%s' "$tid" | grep -qE '^[0-9]+$' 				&& tidpred="(SELECT count(*) FROM ops_event WHERE event='认领' AND note ~ '工单#${tid}([^0-9]|\$)' AND COALESCE(substring(ticket from '^(?:O-|工单#)?([0-9]+)'),'') IN ('','${tid}') AND ts > now()-interval '24 hours')"
			[ -n "$tidpred" ] || tidpred="0"
			read -r rcpt6 rcptall claim24 <<EOF_INFL
$(q "SELECT (SELECT count(*) FROM ops_event WHERE event='处置' AND note LIKE '%完工回执%' AND (note LIKE '%${bn}%' OR note LIKE '%${tip9}%') AND ts > now()-interval '6 hours') , (SELECT count(*) FROM ops_event WHERE event='处置' AND note LIKE '%完工回执%' AND (note LIKE '%${bn}%' OR note LIKE '%${tip9}%')) , ${tidpred}" 2>/dev/null | tr '|' ' ')
EOF_INFL
			# 形①候审在飞：回执<6h=复审窗内
			[ "${rcpt6:-0}" -ge 1 ] 2>/dev/null && { excl=1; why="候审回执<6h"; }
			# 形②施工链在飞：认领<24h∧零回执（回执在=已完工归形①）
			if [ "$excl" = 0 ] && [ "${claim24:-0}" -ge 1 ] 2>/dev/null && [ "${rcptall:-0}" = 0 ] 2>/dev/null; then
				excl=1; why="票#${tid}认领在办<24h"
			fi
		fi
		# 形③链上续建：他未并支尖=本支祖先（git 本地判无 SQL）
		if [ "$excl" = 0 ] && [ -n "$btip" ]; then
			while read -r ob otip; do
				[ -n "$ob" ] && [ -n "$otip" ] || continue
				[ "$ob" = "$bn" ] && continue
				if git merge-base --is-ancestor "$otip" "$btip" 2>/dev/null; then
					excl=1; why="链上续建(基=$ob)"; break
				fi
			done <<< "$UNMERGED_TIPS"
		fi
		if [ "$excl" = 1 ]; then
			say "剔 $bn——在飞非滞（$why，票#58214）"
		else
			INFL="$INFL $sb"
		fi
	done
	STRANDED="$INFL"
fi

# 滞留支可见化（业主令2026-11-21断链根修——audit双修复支戳/复审缺在岸
# 静默滞留实证:#27164/#27183 修复已推origin但无戳无复审,三事实闸外
# 只 say 落日志=无人见的滞留）：缺戳或缺复审支集名件升件,归唤知会话
# 补戳+复审或判废清支——land_queue 只喊不办,要件齐自落。节流=滞留集
# 覆盖判（业主令2026-11-21②——旧「20h同scope零行才再发」粗节流把新
# 滞留支并进旧升件影子=候审支零升件零事驱,实证:07:15 audit/1121-life
# 升件后 fix/forensic-sim-finro 候审支当拍静默）:逐名对拍最近一次升件
# note——有支名未被覆盖即升件（事驱=滞留集变化）;全集已覆盖且<6h 不升
# （同集续滞防自喂）,≥6h 同集重升(轮询兜底)。O-69900 考古注记：
# 「绑绿戳6h鲜度窗:滞留过窗戳反正陈」依据已随 O-54606 戳龄冻结失效
# （戳龄≤48h/入列快照在窗=新鲜，支可持鲜戳滞留数日）——6h 窗定位
# 已从「戳陈前再喊」改为「聚合提醒节拍」，逐支持续信号由「落地拒」
# 事实行承担（24h/支同尖同因节流，拒因枚举+证据位机读）。
if [ -n "$STRANDED" ] && [ -n "$DSN" ]; then
	LAST_NOTE=$(q "SELECT note FROM ops_event WHERE event IN ('升件','候票','观测')
		AND esc_scope='landq_starved' ORDER BY id DESC LIMIT 1" 2>/dev/null)
	LAST_AGE_S=$(q "SELECT COALESCE(EXTRACT(EPOCH FROM now()-max(ts))::int,99999)
		FROM ops_event WHERE event IN ('升件','候票','观测') AND esc_scope='landq_starved'" 2>/dev/null)
	NEED=0
	for sb in $STRANDED; do
		case "$LAST_NOTE" in *"${sb%%(*}"*) ;; *) NEED=1;; esac # 剔(面外)/(依赖未合)标缀取裸支名对拍
	done
	[ "$NEED" = 0 ] && [ "${LAST_AGE_S:-99999}" -lt 21600 ] || NEED=1
	if [ "$NEED" = 1 ]; then
		SLIST=$(printf '%s\n' $STRANDED | paste -sd, -)
		# note 整体过 sqlq——支名=会话可控输入,refname 合法含引号/分号
		# (复审驳#1实证:裸拼注入面可伪造复审过行绕闸),与 esc/fact 同径
		# O-69900 件②：逐支后缀=当拍拒因枚举（戳缺/戳陈/回执缺/回执漂移/
		# 复审缺/复审漂移/复审格式/复审同席/依赖未合/面外/要件未过）——
		# 唤知一行知逐支何病；逐支证据位=ops_event event='落地拒' 行。
		SNOTE=$(sqlq "部署/landq_starved: 未并支滞留——逐支后缀=当拍拒因(戳缺/戳陈/回执缺/回执漂移/复审缺/复审漂移/复审格式/复审同席/依赖未合/面外/要件未过),证据=ops_event落地拒行:$SLIST——归会话按因处置(补戳/补回执/走scripts/review_pass.sh补契形复审/判废清支);要件齐land_queue自落勿手工合")
		"$PSQL" "$DSN" -c "INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
			VALUES('探测席','升件','','$SNOTE','部署','landq_starved')" >/dev/null 2>&1 \
			|| say "landq_starved 升件写败（不阻断）"
	fi
fi

[ "$TRAIN_N" -gt 0 ] || { say "无三件齐候选——本拍空"; exit 0; }
say "列车 $TRAIN_N 支——起合（committerdate升序,上界$TRAIN_MAX）"

# ── 落法：独立工树 merge --no-ff 逐支串列→单树 check_all→一次推 ──
WT=$(mktemp -d "${WTBASE}/o-land-XXXXXX")
if ! git worktree add --detach "$WT/wt" origin/master >/dev/null 2>&1; then
	fact "落地暂缓 列车$TRAIN_N支 因=独立工树建立败"
	exit 0
fi

# 逐支串列：列内任支合不净=剔出该支（落地败行+landq_merge_conflict
# 升件径复用）其余支重列续走——一炸不全列死（工单O-32267 spec②）。
# 迁移依赖合并时复核：base=实合 HEAD 演进（origin/master→逐支 merge
# sha），前序支被剔则依赖落空支同剔不合缺依迁移。
LANDED=""; CUR_BASE="origin/master"
while read -r br tip bgfl; do
	[ -n "$br" ] && [ -n "$tip" ] || continue
	# 列车内迁移依赖复核（对实合面——provides 仅构造期乐观面，此处为准）
	_tmb=$(git merge-base origin/master "$tip" 2>/dev/null) # tolerate: 败=空→跳过复核放行(支自带 check_all⑨保底)
	_tadded=""
	[ -n "$_tmb" ] && _tadded=$(git diff --name-only --diff-filter=A "$_tmb" "$tip" -- 'migrations/*.sql' 2>/dev/null)
	if [ -n "$_tadded" ]; then
		_tlib=$(mktemp /tmp/migdep-lib-XXXXXX 2>/dev/null) || _tlib="" # tolerate: mktemp 败=_tlib空→复核跳过放行
		if [ -n "$_tlib" ] && git show "$tip:scripts/mig_dep_lib.sh" > "$_tlib" 2>/dev/null; then
			_tmiss=$(cd "$WT/wt" && . "$_tlib" && printf '%s\n' "$_tadded" | mig_dep_gate_check "$tip" "$CUR_BASE" 2>/dev/null); _trc=$?
			rm -f "$_tlib"
			[ "$_trc" -ne 0 ] && [ -n "$_tmiss" ] && {
				fact "落地暂缓 支=$br 尖=$tip 因=列车内迁移依赖落空(前序支被剔/未合):$_tmiss——下拍重扫"
				say "跳 $br——列车内依赖落空"
				continue
			}
		else
			[ -n "$_tlib" ] && rm -f "$_tlib"
		fi
	fi
	git merge-base --is-ancestor "$tip" origin/master 2>/dev/null \
		&& { fact "落地暂缓 支=$br 尖=$tip 因=尖已被他径并入master——候选态竞动,下拍重扫"; continue; }
	SUBJ=$(git log -1 --format=%s "$tip" 2>/dev/null | cut -c1-80) # tolerate: log 败=空串——subject 缺省不阻断合流
	TRAILERS=$(git log --format=%B "$CUR_BASE..$tip" 2>/dev/null \
		| grep -E '^(坑处置:|免疫件:)' | sort -u) # tolerate: grep 空集=支尖无trailer合法径
	MSG="merge: land-queue $br——${SUBJ}
落地件机械合（工单#22577/D-0048③+O-32267列车）：三件齐——鲜戳+复审过 sha=$tip+净合；列车第$(( $(printf '%s' "$LANDED" | grep -c .) + 1 ))支；
deploy_watch 照旧 ff+部署。"
	if [ -n "$TRAILERS" ]; then
		MSG="$MSG

承袭支尖：
$TRAILERS"
	fi
	MSG="$MSG

坑处置:合流机械步——判词承支尖commit体，无新坑"
	if ! (cd "$WT/wt" && git merge --no-ff -m "$MSG" "$tip" >/dev/null 2>&1); then
		(cd "$WT/wt" && git merge --abort >/dev/null 2>&1) || true # tolerate: abort 败=本不在merge态——rc1兜底
		fact "落地败 支=$br 尖=$tip 因=工树merge冲突(预检后竞动/列内互冲)——同尖冷却24h"
		esc "landq_conflict_${br//\//_}" "部署/landq_merge_conflict: 支=$br 尖=$tip 工树merge冲突(列车内)——须人工裁决,支入24h冷却"
		continue
	fi
	# 迁移重号自动修（工单#43867②）：合并树同链同版本号撞=净合掩不住
	# 的语义炸（deriveMigrationTable 撞号 panic）——amend 重编支尖带入
	# 件版本号+depends_on 引修，支尖 sha/戳/复审要件不受影响；修败=回滚
	# 合并按冲突径剔支交人工（fail-closed 不静默错序）。
	if ! mig_renumber_fix "$WT/wt" "$br" "$tip"; then
		(cd "$WT/wt" && git reset --hard "$CUR_BASE" >/dev/null 2>&1) || true # tolerate: 败=残 merge 态——下支 merge 自清
		fact "落地败 支=$br 尖=$tip 因=合并树迁移重号自动修败——须人工rebase重号,同尖冷却24h"
		esc "landq_conflict_${br//\//_}" "部署/landq_merge_conflict: 支=$br 尖=$tip 合并树迁移版本撞号且自动重号修败——须人工rebase重号,支入24h冷却"
		continue
	fi
	MSHA=$(git -C "$WT/wt" rev-parse HEAD 2>/dev/null) # tolerate: rev-parse 败=空串落下行戳验拒
	[ -n "$MSHA" ] || { fact "落地败 支=$br 尖=$tip 因=merge后HEAD不可解"; continue; }
	[ "$(git -C "$WT/wt" rev-parse 'HEAD^2' 2>/dev/null)" = "$tip" ] \
		|| { fact "落地暂缓 支=$br 尖=$tip 因=merge未成真合(Already-up-to-date竞动)——下拍重扫"; continue; }
	LANDED="$LANDED$br $tip $MSHA $bgfl
"
	CUR_BASE="$MSHA"
	say "列车合 $br → $MSHA"
done <<< "$TRAIN"

LN=$(printf '%s' "$LANDED" | grep -c . || true) # tolerate: grep空集rc1——零落=0合法
[ "$LN" -gt 0 ] || { say "列车全剔——本拍无落"; exit 0; }
# 列车成员全 tip sha 串（O-51979——recent_fail 冷却按 40 位全 sha 匹配，
# 落地败行须自载全 sha 才能咬合；成员摘要仍可 9 位缩尖，tips= 为机读面）。
TTIPS=$(printf '%s' "$LANDED" | awk '{printf "%s%s", (NR>1?",":""), $2}')
FINAL=$(git -C "$WT/wt" rev-parse HEAD 2>/dev/null) # tolerate: 败=空串落下行戳验拒
[ -n "$FINAL" ] || { fact "落地败 列车$LN支 tips=$TTIPS 因=串列后HEAD不可解"; exit 0; }

# ── 单树一次验：快径=合并树≡末支尖树（末支已含全列内容=已戳件戳随树
#    迁，工单#deploy-pipe-tax①同判逐支适用——树同判据不变）；否则合并
#    点 check_all 一次（列车全列共享一次 CI——spec①省 N-1 次串行验）。
#    O-54606 补闸：快径跳验=支尖戳是唯一实证，须鲜戳≤6h——入列快照
#    豁免只放行「合并点谱照跑」径，陈戳支合并树≡尖树时退全验不裸迁。
# O-69090 急诊破门合并验豁免（spec②）：全列成员皆急诊（入列判
# bgfl=1 且绕∋合并验 靶命中支尖）才跳合并点 check_all——混列照跑
# （豁免不外溢常态支；急诊支被连带验=超额验证非欠账）。
ALLBG=1
while read -r _b _t _m _f; do
	[ -n "$_b" ] || continue
	[ "$_f" = "1" ] || { ALLBG=0; break; }
	bg_gate_exempt 合并验 "sha:$_t" >/dev/null 2>&1 || { ALLBG=0; break; }
done <<< "$LANDED"
GD=$(git -C "$WT/wt" rev-parse --path-format=absolute --git-common-dir 2>/dev/null) # tolerate: 败=空串落下行戳验拒
MTREE=$(git -C "$WT/wt" rev-parse 'HEAD^{tree}' 2>/dev/null)               # tolerate: 败=空串→不走快径退全验
LAST_TIP=$(printf '%s' "$LANDED" | tail -1 | awk '{print $2}')
TTREE=$(git rev-parse "$LAST_TIP^{tree}" 2>/dev/null)                      # tolerate: 同上
_FAST=0
if [ -n "$MTREE" ] && [ -n "$TTREE" ] && [ "$MTREE" = "$TTREE" ] \
	&& [ -n "$GD" ] && [ -f "$GD/check-green-$LAST_TIP" ]; then
	_fage=$(stamp_age_s "$LAST_TIP" 2>/dev/null || echo 999999) # tolerate: stat 败=巨大龄判陈退全验
	[ "$_fage" -le 21600 ] && _FAST=1
fi
if [ "$ALLBG" = 1 ]; then
	fact "落成急诊 列车$LN支 tips=$TTIPS——全列急诊破门合并验豁免跳合并点check_all（绕=合并验在案,追验义务挂破门截时限）"
elif [ "$_FAST" = 1 ]; then
	if cp "$GD/check-green-$LAST_TIP" "$GD/check-green-$FINAL" 2>/dev/null; then
		fact "落成快径 列车$LN支 尖末=$LAST_TIP merge=$FINAL——合并树≡末支尖树跳合并点重验(内容=已戳件,戳随树迁)"
	else
		fact "落地暂缓 列车$LN支 因=快径戳迁写败——下拍全验径"
		exit 0
	fi
else
	if ! (cd "$WT/wt" && bash -c "$BOOTSTRAP" 9>&- >/dev/null 2>&1); then # 9>&-：O-70180 队列锁 fd 不传长命子件（孤儿持锁根）
		fact "落地败 列车$LN支 tips=$TTIPS 因=工树bootstrap败(gen面缺)"
		exit 0
	fi
	COUT=$(cd "$WT/wt" && bash -c "$CHECK_ALL" 9>&- 2>&1) # tolerate: check_all 败=rc非零落下行判据——digest 入账；9>&- 同上锁 fd 不传
	CRC=$?
	if [ "$CRC" -ne 0 ]; then
		TMEM=$(printf '%s' "$LANDED" | awk '{printf "%s@%s ",$1,substr($2,1,9)}')
		TSCOPE="landq_merge_red_train_$(printf '%s' "$LANDED" | md5sum | cut -c1-8)" # tolerate: md5sum 败=空→scope 退化 landq_merge_red_train_（仍分桶）
		DIGEST=$(lq_fail_digest "$COUT")
		# O-60820 合并点异常亡判据：digest 首败=<无关键行>=check_all 未走
		# fail()径（fail 恒印 ❌ 关键行——无关键行=进程被杀/环境死非支
		# 病灶；实证 12-02#58905 尾=fd6等锁行、12-04#62213 mktstruct 列
		# 车持 fd6 互斥锁窗内 dream-build 假红烧 24h 同尖冷却）。首击=
		# 落地暂缓不落败行（recent_fail 冷却不咬）下拍重试；同尖 24h 内
		# 二连异常亡=疑支自带闸件病→落地败升件照旧人工定性（fail-closed）。
		if printf '%s' "$DIGEST" | grep -qF '首败=[<无关键行>]'; then
			_TIPRE=$(printf '%s' "$LANDED" | awk '{printf "%s|", $2}' | sed 's/|$//')
			_ABN=$(q "SELECT count(*) FROM ops_event WHERE seat='落地件'
				AND event='落地' AND note LIKE '%check_all异常亡%'
				AND ts>now()-interval '24 hours' AND note ~ '$_TIPRE'" 2>/dev/null)
			case "${_ABN:-0}" in ''|*[!0-9]*) _ABN=0;; esac
			if [ "$_ABN" -lt 1 ]; then
				fact "落地暂缓 列车$LN支 tips=$TTIPS 因=合并点check_all异常亡(无闸判红行=进程亡/环境死非支病灶) digest=$DIGEST——下拍重试"
				exit 0
			fi
		fi
		fact "落地败 列车$LN支 tips=$TTIPS 成员=$TMEM 因=合并点check_all红 digest=$DIGEST"
		esc "$TSCOPE" "部署/landq_merge_red: 列车$LN支($TMEM)合并点check_all红 digest=$DIGEST——列组合红须人工定性(拆列/修支/撤票)"
		exit 0
	fi
	[ -n "$GD" ] && [ -f "$GD/check-green-$FINAL" ] \
		|| { fact "落地败 列车$LN支 tips=$TTIPS 因=check_all绿而合并点戳缺(自相矛盾)"; exit 0; }
fi

# 推前对拍：check_all 窗内 origin/master 若已移，sha:master 非ff必拒——
# 先验祖先关系，移了落暂缓行下拍重列（不烧推送重试）。
git fetch origin master -q 2>/dev/null || true # tolerate: fetch 败=沿用旧ref推——pre-push远端自拒兜底
if ! git merge-base --is-ancestor origin/master "$FINAL" 2>/dev/null; then
	fact "落地暂缓 列车$LN支 因=check_all窗内master已移——下拍重列"
	exit 0
fi
ORIG_M=$(git rev-parse origin/master 2>/dev/null) # tolerate: 败=空→自动销区间退化跳过(销行写径另有巡检兜)
if (cd "$REPO" && bash -c "$PUSH_CMD origin $FINAL:master" 9>&- >/dev/null 2>&1); then # 9>&-：O-70180 队列锁 fd 不传推送子件
	say "列车落成 $LN 支 → master $FINAL"
	# 每支落成行照旧（支名+尖+merge sha 审计粒度不丢，spec③）
	while read -r br tip msha _bgfl; do
		[ -n "$br" ] && fact "落成 支=$br 尖=$tip merge=$msha——deploy_watch接力ff+部署(列车$LN支)"
	done <<< "$LANDED"
	# 落成自动销票细胞（工单O-33182）：支名+commit面+合并commit面三源
	# 并集提 O-<id>/工单#<id>/o<id> 号集→desk闸(未销∧未挂起∧非裁定)∧完工回执
	# 闸→seat=落地件 处置销行——「落成≠销案」簿记断尾根修（#32269/#32295
	# 码齐票挂实证）。取代旧「工单#机械合支随合即销」无闸径（工单#24624
	# 件——无回执强销/susp·rulable误销洞同修：多段epic干一半不冤杀）。
	# ORIG_M 空=区间退化整段跳（巡检旧径兜）。
	# O-99590 三修：①号集补 o<id> 无横杠形——fix/o70440-x 现行支名族
	#   旧提取只认 O-<id>/工单#<id> 结构性失明（#79307 O-70440 落成+
	#   部署毕仍挂开实证）；②JOIN 双键 d.id=n.tid OR d.ticket_no=n.tid
	#   ——O 代票 desk.id≠O 号，ticket_no 臂补回执/支名只载 O 号的票；
	#   SELECT 改取 d.id——销行 工单#<desk.id> 落 rid 域正确票行
	#   （写提取号=O 号会锚错行/落空）；③EXISTS 谓词与 desklife
	#   deskDeliveredSweep 逐字同源——note 引证头锚 ^.{0,80}（回执行尾
	#   「参照 O-N 先例」散文引证不再充当交付实据）+ticket_no 臂
	#   （O- 前缀形，工单#<ticket_no> 不配——工单# 词位=行 id 域）。
	SEEN_TID=" "
	while [ -n "$ORIG_M" ] && read -r br tip msha _bgfl; do
		[ -n "$br" ] || continue
		TSET=$( { printf '%s\n' "$br"
			git -C "$REPO" log --format=%B "$ORIG_M..$tip" 2>/dev/null
			git -C "$REPO" log -1 --format=%B "$msha" 2>/dev/null; } \
			| grep -oE '(^|[^[:alnum:]])O-[0-9]+|工单#[0-9]+|(^|[^[:alnum:]])[oO][0-9]+' \
			| grep -oE '[0-9]+' | sort -un ) # tolerate: 提取面败/空集=跳支不销
		[ -n "$TSET" ] || continue
		CLOSESET=$(q "WITH nums AS (SELECT unnest(ARRAY[$(printf '%s' "$TSET" | paste -sd, -)]) AS tid)
			SELECT DISTINCT d.id FROM nums n JOIN ops_ticket_desk d
			  ON (d.id=n.tid OR d.ticket_no::bigint=n.tid)
			WHERE d.closed IS NOT TRUE AND d.susp_until IS NULL AND d.rulable IS NOT TRUE
			  AND EXISTS (SELECT 1 FROM ops_event r
			    WHERE ((r.event ~ '完工|候审|施工收口|工单完工|回执'
			      OR r.note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)'
			      OR (r.event='处置' AND r.note ~ '^O-[0-9]+[^@]*@[0-9a-f]{9,40}'))
			      AND r.note !~ '^复审过[[:space:]]*sha=' AND r.seat NOT IN ('复审席','落地件')
			      AND ((r.note ~ ('^.{0,80}O-'||d.id||'([^0-9]|$)') OR r.note ~ ('^.{0,80}工单#'||d.id||'([^0-9]|$)')
			        OR r.ticket ~ ('^(O-|工单#)?'||d.id||'$'))
			        OR (COALESCE(d.ticket_no,'') <> '' AND (
			          r.note ~ ('^.{0,80}O-'||d.ticket_no||'([^0-9]|$)')
			          OR r.ticket ~ ('^O-'||d.ticket_no||'$')))))))")
		DID=""
		for tid in $CLOSESET; do
			case "$SEEN_TID" in *" $tid "*) continue;; esac # tolerate: case 空集不匹配=放行首见
			SEEN_TID="$SEEN_TID$tid "
			cn="工单#$tid 销——落成自动销 支=$br merge=$msha"
			# O-33705：DID 只在 INSERT 成功后追加——写败=票仍挂开，
			# ops_esc 升件载明（24h 前缀去重 per-tid）不再静默吞；
			# 汇总 csv 只含真销成 tid（称销未销假汇总行病灶根修）。
			if "$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
				VALUES('落地件','处置','工单','$(sqlq "$cn")')" >/dev/null 2>&1; then
				DID="$DID $tid"
			else
				q "SELECT ops_esc('落地件','工单#$tid','部署','landq_autoclose',
					'落成自动销写败 tid=$tid','支=$br merge=$msha——销行INSERT败票未销仍挂开,支已落不重试,值守/巡检人工处置')" >/dev/null
				say "自动销行写败 tid=$tid（升件已落/去重窗内）" # tolerate: 升件写败=值守面兜——支已落不重试
			fi
		done
		[ -n "$(printf '%s' "$DID" | tr -d '[:space:]')" ] \
			&& fact "落成自动销 支=$br 票=$(printf '%s' "$DID" | tr ' ' '\n' | sort -un | paste -sd, -)"
	done <<< "$LANDED"
else
	fact "落地暂缓 列车$LN支 因=sha:master推败(远端先行/闸拒)——下拍重列"
fi
exit 0
