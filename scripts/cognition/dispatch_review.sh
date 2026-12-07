#!/usr/bin/env bash
# dispatch_review.sh —— 复审机触发拍（工单O-70370：复审器官失声根修——
# 「复审职能不自动吃候审票」立案实证#78132：landq review_absent 滞留支
# （fix/68901/fix/56150 等）复审全靠外席兜底，兜底断档=器官失声）。
# 阈面=候审集本身即信号：landq 候选域（fix/feat/t/audit/revfix/
#   hotfix/canon，尖 7d 内有动未并 master）中「有完工回执族行∧无
#   独立复审过行」的支=复审需求——逐支 needs_review() 判（判据
#   镜像 land_queue review_ok rc4 面：交付回执可证作者席∧复审过
#   sha 集经 merge-base 证成尖祖先∧写行席∉{aseat,cseat}；同席仅
#   『应急授权』显式行算数——landq 放行判据同源不另造口径）；
#   已落地支（交付 sha 系 master 祖先，O-70390 结案语义同族镜像
#   landed_closed）剔出——复审已落地支=空烧预算；
#   去重=唤起行 trigger=br=<支名> 键——同支 6h（REVIEW_REWAKE_H
#     可调）内已唤不重唤，会话半途亡/漏审下一窗自复；
#   空扫簇退避=2h唤起≥3拍而复审席产出零行（复审过/处置/驳回族）
#     ——连唤皆空扫=烧钱，真需求下一拍再验（同施工/研究道同构）；
#   单飞闸=o-review-* 有 active/activating 即退（复审道串行——
#     双会话抢同一候审面=双审双账，串行=天然去重）；
#   跨机单飞=PG advisory lock(7974——7969唤知/7970审计/7971自我/
#     7972施工/7973研究 之后下一空位)+唤起在案行判据（seat='复审机'
#     分账，REV- 心跳键同不入他道在飞面）。
# 用法: systemd timer 周期驱(o-review.timer 15min)或手跑;
#   REV_DRY=1=干跑（判定照跑唤起前退出打需求集，不落行不 spawn）。
set -u
SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
REPO=$(cd -- "$SCRIPT_DIR/../.." && pwd)
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
[ -n "$DSN" ] || { echo "[dispatch-review] FIN_PG_DSN 读不出($ENVF)——fail-closed不猜" >&2; exit 1; }
PSQL=psql
q() { [ -n "$DSN" ] || return 0; "$PSQL" "$DSN" -qAt -c "$1" 2>/dev/null; }
bre_esc() { printf '%s' "$1" | sed 's/[][\\.*^$()+?{}|]/\\&/g'; }

# 每拍 headless beat——timer 起跑=单元活证（autonomy 冻结期
# budget_gate 拦的是活非命，beat 照产不误死；有界覆写零增长）。
psql "$DSN" -qAt -c "INSERT INTO ops_headless(ticket,seat,state,last_activity)
	VALUES('REVDSP','复审机','alive',now())
	ON CONFLICT (ticket) DO UPDATE SET seat=EXCLUDED.seat,state=EXCLUDED.state,last_activity=now(),updated_at=now()" \
	>/dev/null 2>&1 || true # tolerate: beat=尽力径——写败不阻主径，下拍覆写自愈

# 主机钉位（deploy/seat-hosts.tsv——同唤知/施工/研究径；表缺/行缺=放行）。
PIN_ALLOW=$(awk -v u=o-review 'BEGIN{FS="[ \t]+"} $1==u{print $2; exit}' \
	"$REPO/deploy/seat-hosts.tsv" 2>/dev/null || true) # tolerate: 钉位表读败=放行向后兼容
if [ -n "$PIN_ALLOW" ]; then
	PIN_HOST=$(hostname 2>/dev/null || echo unknown)
	case ",$PIN_ALLOW," in
		*",$PIN_HOST,"*) ;;
		*) psql "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('复审机','唤起拒','','host=$PIN_HOST 主机钉位拒唤——pin=$PIN_ALLOW(deploy/seat-hosts.tsv)')" \
			>/dev/null 2>&1 || true # tolerate: 拒唤报账尽力
		   echo "[dispatch-review] 主机钉位拒唤 host=$PIN_HOST pin=$PIN_ALLOW" >&2
		   exit 1 ;;
	esac
fi

OREPO="${O_REPO:-/opt/o}"
git -C "$OREPO" rev-parse --git-dir >/dev/null 2>&1 || OREPO="/root/o"
git -C "$OREPO" rev-parse --git-dir >/dev/null 2>&1 || OREPO=""
G() { git -C "$OREPO" "$@" 2>/dev/null; }

# ── 需求判定（land_queue review_ok rc4 面镜像——三面同源不另造口径）──
# needs_review $br $tip → rc0=需复审（有回执∧无独立复审过）
needs_review() {
	local br="$1" tip="$2" bre aseat cseat rok _rl rseat rsha rnote
	[ -n "$OREPO" ] || return 1 # 仓不可达=判不出→fail-closed 不唤（陈引照判=假唤）
	bre=$(bre_esc "$br")
	# ①交付回执可证（rc3 面=回执缺/作者席不可证——施工道病不归复审席）
	aseat=$(q "SELECT seat FROM ops_event
		WHERE ((event ~ '完工|候审|施工收口|工单完工|回执'
			OR note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)'
			OR (event='处置' AND note ~ '^O-[0-9]+[^@]*@[0-9a-f]{9,40}'))
			AND note !~ '^复审过[[:space:]]*sha=' AND seat NOT IN ('复审席','落地件')
			AND (note ~ ('$bre' || '([^0-9A-Za-z/_-]|\$)') OR note ~ '${tip:0:9}'))
		ORDER BY id ASC LIMIT 1")
	[ -n "$aseat" ] || return 1
	aseat=$(printf '%s' "$aseat" | tr -d "\"'\\")
	[ "$aseat" = "落地件" ] && return 1
	# ②施工收口席（件B 同席判据原料——空/落地件=cseat 面跳过同 landq）
	cseat=$(q "SELECT seat FROM ops_event
		WHERE event='施工收口'
		AND (note ~ ('$bre' || '([^0-9A-Za-z/_-]|\$)') OR note ~ '${tip:0:9}')
		ORDER BY id DESC LIMIT 1")
	cseat=$(printf '%s' "$cseat" | tr -d "\"'\\")
	# ③复审过行集：支名关联行→sha 经 merge-base 证成尖祖先→席独立判
	rok=$(q "SELECT seat||'|'||substring(note from 'sha=([0-9a-f]{40})')||'|'||note FROM ops_event
		WHERE note ~ '^复审过[[:space:]]*sha=[0-9a-f]{40}'
		AND note ~ '${bre}([^0-9A-Za-z/_-]|\$)'")
	while IFS= read -r _rl; do
		[ -n "$_rl" ] || continue
		rseat=${_rl%%|*}; _rl=${_rl#*|}
		rsha=${_rl%%|*}; rnote=${_rl#*|}
		{ [ "$rsha" = "$tip" ] || G merge-base --is-ancestor "$rsha" "$tip"; } || continue
		# landq review_ok 独立判逐字镜像：seat<>aseat 硬闸（aseat 行永不算数，
		# 无应急径——review_pass.sh 同判）；cseat 异席即独立，cseat 同席仅
		# 『应急授权』显式行算数。
		[ "$rseat" = "$aseat" ] && continue
		if [ -z "$cseat" ] || [ "$cseat" = "落地件" ] || [ "$cseat" = "$aseat" ] || [ "$rseat" != "$cseat" ]; then
			return 1
		fi
		case "$rnote" in *应急授权*) return 1;; esac
	done <<< "$rok"
	return 0
}

# delivery_landed $br $tip → rc0=票已落地结案（land_queue landed_closed
# 镜像——O-70390 结案语义同族：票面最新交付行 40hex 集任一系 master
# 祖先∧支尖不新于交付行；票号前缀提不出/无交付行/全败=fail-closed
# 退未落地=照常评）。
delivery_landed() {
	local br="$1" tip="$2" tid bre row note shas s dts cts
	[ -n "$OREPO" ] && [ -n "$DSN" ] || return 1
	tid=$(printf '%s' "$br" | sed -n 's|^[a-z][a-z]*/\([0-9][0-9]*\)-.*|\1|p' | head -1) # tolerate: 无票号前缀=空→不结案（BRE形同landq——[a-z]+的+在BRE是字面量）
	printf '%s' "$tid" | grep -qE '^[0-9]+$' || return 1
	bre=$(bre_esc "$br")
	row=$(q "SELECT extract(epoch from ts)::bigint||'|'||left(regexp_replace(note,E'[\\n\\r]',' ','g'),300) FROM ops_event /* rv:landed */
		WHERE ts>now()-interval '14 days' AND (
		  ((event='落地' OR event='落成') AND note LIKE '落成%')
		  OR ((event='施工收口' OR event ~ '完工|候审|工单完工|回执'
		       OR note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)')
		      AND seat NOT IN ('复审席','落地件')
		      AND note !~ '^复审过[[:space:]]*sha='))
		AND (ticket ~ '^(O-|工单#)?${tid}\$'
		     OR note ~ 'O-${tid}([^0-9]|\$)'
		     OR note ~ '工单#${tid}([^0-9]|\$)'
		     OR note ~ '${bre}([^0-9A-Za-z/_-]|\$)')
		ORDER BY id DESC LIMIT 1")
	[ -n "$row" ] || return 1
	dts=${row%%|*}; note=${row#*|}
	[ "$note" != "$row" ] || return 1
	case "$dts" in *[!0-9]*) return 1;; esac
	shas=$(printf '%s' "$note" | grep -oE '(尖=|尖末=|sha=|merge=)[0-9a-f]{40}' | grep -oE '[0-9a-f]{40}')
	[ -n "$shas" ] || return 1
	local anc=0 s
	for s in $shas; do G merge-base --is-ancestor "$s" origin/master && { anc=1; break; }; done
	[ "$anc" = 1 ] || return 1
	# 返修在飞护栏（landq 同序——祖先证成后支尖龄判）：支尖
	# committerdate 新于交付行=新工在飞不结案
	cts=$(G log -1 --format=%ct "$tip" 2>/dev/null || true) # tolerate: 败=空→判不结案
	[ -n "$cts" ] || return 1
	case "$cts" in *[!0-9]*) return 1;; esac
	[ "$cts" -le "$dts" ] || return 1
	return 0
}

# ── 候选集+需求集 ──
REWAKE_H=${REVIEW_REWAKE_H:-6}
DEMAND=""; DN=0
# fetch 败=远端真态不可知——候选面全停（陈引照判=假唤+漏唤双害）。
[ -n "$OREPO" ] && { G fetch origin -q --prune || OREPO=""; }
if [ -n "$OREPO" ]; then
	while read -r _br _tip; do
		[ -n "$_br" ] && [ -n "$_tip" ] || continue
		delivery_landed "$_br" "$_tip" && continue
		needs_review "$_br" "$_tip" || continue
		# 去重冷却：同支 REWAKE_H 内已唤不重唤（trigger=br=<支名>@<尖12>
		# 键——边界=@/空格/EOL：br=fix/1 不撞 br=fix/1-x；支名级去重——
		# 同支新尖在冷却窗内随下拍会话按当前尖审，不另唤）
		_bre=$(bre_esc "$_br")
		q "SELECT 1 FROM ops_event
			WHERE seat='复审机' AND event='唤起'
			AND ts>now()-interval '$REWAKE_H hours'
			AND note ~ ('trigger=.*br=' || '$_bre' || '(@| |$)') LIMIT 1" | grep -q . && continue
		DEMAND="$DEMAND br=$_br@${_tip:0:12}"
		DN=$((DN+1))
	done < <(G for-each-ref --no-merged origin/master --sort=committerdate \
		--format='%(committerdate:unix) %(refname:short) %(objectname)' \
		'refs/remotes/origin/fix/*' 'refs/remotes/origin/feat/*' \
		'refs/remotes/origin/t/*' 'refs/remotes/origin/audit/*' \
		'refs/remotes/origin/revfix/*' 'refs/remotes/origin/hotfix/*' \
		'refs/remotes/origin/canon/*' 2>/dev/null \
		| awk -v c=$(( $(date +%s) - 604800 )) '$1>c {print $2,$3}' \
		| sed 's|^origin/||')
fi
DEMAND=$(printf '%s' "$DEMAND" | sed 's/^ *//;s/ *$//')
[ "${REV_DRY:-}" = 1 ] && { echo "[dispatch-review] dry: demand_n=$DN demand=${DEMAND:-none}"; exit 0; }
[ "$DN" -ge 1 ] || exit 0 # 零复审需求=静默退（常态）

# 空扫簇退避（同施工#23931②/研究同构——2h唤起≥3拍而复审席产出零行
# =连唤皆空扫;产出面=复审过/处置/驳回/判废族事件）。
SPAWN_2H=$(q "SELECT count(*) FROM ops_event
	WHERE seat='复审机' AND event='唤起' AND ts>now()-interval '2 hours'")
PROD_2H=$(q "SELECT count(*) FROM ops_event
	WHERE seat='复审席' AND ts>now()-interval '2 hours'
	AND (event='复审过' OR event='处置' OR note ~ '复审|驳回|判废')")
if [ "${SPAWN_2H:-0}" -ge 3 ] && [ "${PROD_2H:-0}" -eq 0 ]; then
	echo "[dispatch-review] 空扫簇退避: 2h唤起${SPAWN_2H}拍零产出——本拍退" >&2
	exit 0
fi

# 单飞闸: o-review-*.service 有 active/activating 即退（复审道串行）。
if systemctl --user list-units 'o-review-*.service' --state=active,activating --no-legend --plain 2>/dev/null \
	| grep -vE 'o-review-dispatch\.service' | grep -q .; then
	exit 0
fi

UNIT="o-review-$(date +%s)"
TRIGGERS="demand_n=$DN $DEMAND"

# O-59240 统一预算闸（判径单点 scripts/cognition/budget_gate.sh）。
"$SCRIPT_DIR/budget_gate.sh" review "$TRIGGERS" || exit 0

# 跨机单飞闸: advisory lock(7974) 序列化临界区,「30min 唤起在案且无同
# unit 唤起败/果∧无后随收口」=跨机在飞判据——seat='复审机' 分账面。
WON=$(psql "$DSN" -qAt <<SQL
SELECT pg_advisory_lock(7974);
INSERT INTO ops_event(seat,event,ticket,note)
SELECT '复审机','唤起','','unit=$UNIT host=$(hostname) trigger=$TRIGGERS'
WHERE NOT EXISTS (
	SELECT 1 FROM ops_event e
	WHERE e.seat='复审机' AND e.event='唤起' AND e.ts>now()-interval '30 minutes'
	  AND NOT EXISTS (SELECT 1 FROM ops_event x
	    WHERE x.ts>e.ts AND (
	      (x.seat='复审机' AND x.event IN ('唤起败','唤起果')
	        AND x.note ~ (substring(e.note from 'unit=[^ ]+')||'([^0-9A-Za-z_-]|\$)'))
	      OR (x.event='会话收口'
	        AND x.note ~ (substring(e.note from 'unit=[^ ]+')||'([^0-9A-Za-z_-]|\$)')))))
AND NOT EXISTS (
	SELECT 1 FROM ops_headless h
	WHERE h.ticket ~ '^REV-' AND h.state='alive'
	  AND h.last_activity > now() - interval '100 seconds')
RETURNING id;
SELECT pg_advisory_unlock(7974);
SQL
)
WON=$(printf '%s\n' "$WON" | grep -oE '^[0-9]+$' | head -1)
[ -n "$WON" ] || exit 0 # 30min 内跨机复审唤起在案=在飞会话非本机辖——退

systemd-run --user --unit="$UNIT" --collect \
	--property=Description="复审席会话(demand_n=$DN)" \
	--property=RuntimeMaxSec=7200 \
	--setenv=COG_UNIT="$UNIT" \
	--setenv=COG_ROLE=review \
	--setenv=COG_RUN_MODEL=swe-2-1-high \
	--setenv=COG_REVIEW_DEMAND="$DEMAND" \
	--setenv=COG_RUNBOOK="$SCRIPT_DIR/review_runbook.md" \
	"$SCRIPT_DIR/run.sh" || {
		psql "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('复审机','唤起败','','unit=$UNIT host=$(hostname) trigger=$TRIGGERS spawn落败')" >/dev/null 2>&1
		echo "[dispatch-review] systemd-run 唤起落败(败迹已清锁)" >&2; exit 1; }
echo "[dispatch-review] 唤起 $UNIT demand_n=$DN"
