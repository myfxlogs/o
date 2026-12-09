#!/usr/bin/env bash
# statecard.sh —— O-59241 机械状态卡（cognition-economics §4.2 钦定）：
# 新会话注入状态卡不继承全量历史——SQL/脚本确定性生成,零 LLM 摘要零另烧。
# 字段面: self_state 末帧(部署/未决/工单/NAV/闸面七段在帧内)/部署末行/
#   未决升件 TOP6(惧值序)/OPEN 工单 TOP6/在飞支(未并远端支@tip)/
#   armed intents/最近会话收口(未决事项段随帧)。
# 读败段如实显 '不可知(读败)'/'?' 不虚构——卡=事实快照非判词。
# O-59753 硬修：读败(权限拒/连接死/SQL错)≠合法零行——读败段显
# '不可知(读败)',仅查询成功零行才显 '无'(生产实证:roster_rw 对
# fin_cmc_write_intent 权限拒被吞成空→armed 在场假显'无')。
# 用法: statecard.sh——stdout 发卡文本;FIN_PG_DSN 读败退 1。
set -u
SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
[ -n "$DSN" ] || { echo "[statecard] FIN_PG_DSN 读不出($ENVF)" >&2; exit 1; }

# q: 成功→stdout=结果(可为空);读败→stdout='__RF__' 哨兵(rc 判非空串猜)
q() {
	local out rc
	out=$(psql "$DSN" -qAt -c "$1" 2>/dev/null); rc=$?
	[ "$rc" -eq 0 ] || { printf '__RF__'; return; }
	printf '%s' "$out"
}

# sec: $1=q输出 $2=合法零行词('无'/'?')——读败哨兵=不可知(读败)禁显零行词
sec() {
	case "$1" in
		__RF__*) printf '不可知(读败)' ;;
		'') printf '%s' "$2" ;;
		*) printf '%s' "$1" ;;
	esac
}

SELF_STATE=$(q "SELECT left(note,240) FROM ops_event WHERE event='量表' AND ticket='self_state' ORDER BY id DESC LIMIT 1")
DEPLOY=$(q "SELECT left(note,110)||' @'||to_char(ts,'MM-DD HH24:MI') FROM ops_event WHERE event='部署' ORDER BY id DESC LIMIT 1")
PEND_ESC=$(q "SELECT '#'||id||' '||COALESCE(esc_class,'?')||'/'||COALESCE(esc_scope,'?')||'(v'||COALESCE(valence,0)||')' FROM ops_esc_pending ORDER BY valence DESC, id LIMIT 6")
OPEN_T=$(q "SELECT '#'||id||' '||left(replace(note,E'\n',' '),70) FROM ops_ticket_desk WHERE closed IS NOT TRUE AND tier<>'pool' ORDER BY filed_ts LIMIT 6")
ARMED=$(q "SELECT CASE WHEN to_regclass('fin_cmc_write_intent') IS NULL THEN '(表缺席)'
	ELSE COALESCE((SELECT string_agg(intent_id||' '||direction||'/'||mode||'@'||COALESCE(trigger_price::text,'市价'),'; ')
		FROM fin_cmc_write_intent WHERE state='armed'),'无') END")
LAST_CO=$(q "SELECT left(replace(note,E'\n',' '),180)||' @'||to_char(ts,'MM-DD HH24:MI') FROM ops_event WHERE event='会话收口' ORDER BY id DESC LIMIT 1")
# O-60770 Tier-0 恒注小窗（dream-organ canonical §3 钦定——「巩固成什么」
# ≤8 scope/≤4KB）：各 scope 最新 dream_card，stale=asof+hz<now 降权标非删。
DREAM=$(q "SELECT 'card:'||substring(note from 'scope=([^ ]+)')||' rev'
	||COALESCE(substring(note from 'rev=([0-9]+)'),'?')
	||' '||left(substring(note from 'st=([^ ]+)'),60)
	||CASE WHEN substring(note from 'hz=([0-9]+)h') IS NOT NULL
		AND to_timestamp(substring(note from 'asof=([0-9-]+ [0-9:]+)'),'YYYY-MM-DD HH24:MI')
		  + (substring(note from 'hz=([0-9]+)h')||'h')::interval < now()
		THEN '(stale)' ELSE '' END
	FROM (SELECT DISTINCT ON (substring(note from 'scope=([^ ]+)')) id, note
		FROM ops_event WHERE ticket='dream_card'
		ORDER BY substring(note from 'scope=([^ ]+)'), id DESC) c
	ORDER BY id DESC LIMIT 8")

# 在飞支=未并 master 远端支@tip（落地在飞面——lane 分区双径：
# direct 会话当场合∥train landq 机械合；会话见名即知「队已认，
# 不靠 LLM 反复确认」;fetch 败=不可知如实显）。
OREPO=/opt/o
git -C "$OREPO" rev-parse --git-dir >/dev/null 2>&1 || OREPO=/root/o
git -C "$OREPO" rev-parse --git-dir >/dev/null 2>&1 || OREPO=""
BRS=""
if [ -n "$OREPO" ] && timeout 15 git -C "$OREPO" fetch origin -q --prune 2>/dev/null; then
	BRS=$(git -C "$OREPO" for-each-ref --no-merged origin/master \
		--format='%(refname:short)@%(objectname:short)' \
		'refs/remotes/origin/fix/*' 'refs/remotes/origin/feat/*' \
		'refs/remotes/origin/audit/*' 'refs/remotes/origin/t/*' 2>/dev/null \
		| head -8 | paste -sd' ' -)
fi
[ -z "$BRS" ] && BRS="无/不可知(fetch败)"

cat <<EOF
now=$(date '+%Y-%m-%d %H:%M %Z') host=$(hostname 2>/dev/null || echo '?')
self_state=$(sec "$SELF_STATE" '?')
deploy=$(sec "$DEPLOY" '?')
pending_esc=$(sec "$PEND_ESC" '无')
open_tickets=$(sec "$OPEN_T" '无')
armed_intents=$(sec "$ARMED" '无')
inflight_branches=$BRS
last_closeout=$(sec "$LAST_CO" '?')
dream_cards=$(sec "$DREAM" '无')
EOF
