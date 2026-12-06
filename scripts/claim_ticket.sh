#!/usr/bin/env bash
# claim_ticket.sh —— O-69800 接票互斥机械闸（工单规约D0互斥三序
# 唯一机械径——软协议弱执行，机械径才具强制力；接票唯一径，规约
# 文本改引本脚本不引裸SQL）：
#
#   用法: scripts/claim_ticket.sh <票号O-xxx|纯数字> <seat> <wt名> [who]
#   出参: verdict=won|retreated|already_claimed（stdout 末行
#         VERDICT=<v> OPP=<对手seat> WTS=<对手wt集>；进程日志走 stderr）
#
#   互斥三序封一令（单 psql 会话内 pg_advisory_lock(hashtext(票号))
#   会话级串行——查-写-验同窗原子；ops_event append-only 唯一写径，
#   advisory lock 会话级不落账，禁UPDATE禁新表）：
#     序1 查：票号认领死线窗内有效接票行（接票行∧无其后同wt接票退行）
#       →already_claimed 即退——票已在手他席在制；
#     序2 写+验：自写接票行（契形 [接票:O-票] seat=.. wt=..——
#       claim_ticket机械闸）→re-query 死线窗内有效接票行存在 id 小
#       于己行者=撞票败方（advisory lock 旁路裸写手专属径——脚本
#       用户被序1拦截不会双写）→retreated；先写者胜=单判决据；
#     序3 胜方 verdict=won 续行 D0 原流程（本脚本只管接票判定）。
#   死线窗=app_config ticket_desk.claim_ttl_hours（缺省8h——O-70270
#   件3 视图 claimed 死线同源：窗>死线=票已回桌仍互斥=派而不可领
#   悬空死循环实证形，窗与死线必须同值）；表缺/键缺=8h fail-soft。
#   两退径皆落 event='接票退' note=[接票退:O-票] seat=<己> 对手=<对手>
#   wt=<树>（fin_0339 sem_matrix 入册三席面）。
#
#   败退拆己树（禁线：只拆己树禁碰对手任何物件）：非 won 判后本脚本
#   按 wt名 在 git worktree list 册内 basename 命中解析路径——
#   对手 wt 集与己 wt 同名=路径共享不拆（树或为对手件，WT_KEPT=
#   collision 留人工判）；异名=己树径无歧义拆除（worktree remove
#   --force）。调用方约定：本脚本在己 worktree add 成功后唤——add
#   败（路径被占）者无己树可拆，wt 名照旧传入由同名闸兜底。
#
# 桩测缝：O_CLAIM_PSQL/O_CLAIM_DSN/O_CLAIM_REPO/O_CLAIM_MIDHOOK
#   （序1查后/自写接票行前注入裸SQL——retreated 径确定性桩，模拟
#   advisory lock 旁路写手；生产缺省空=零注入）。
set -uo pipefail

REPO="${O_CLAIM_REPO:-/opt/o}"
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN="${O_CLAIM_DSN:-${FIN_PG_DSN:-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')}}"
PSQL="${O_CLAIM_PSQL:-psql}"

say() { echo "[claim_ticket] $*" >&2; }

[ $# -ge 3 ] || { say "用法: claim_ticket.sh <票号> <seat> <wt名> [who]"; exit 2; }
TICKET_RAW="$1"; SEAT="$2"; WT="$3"; WHO="${4:-$SEAT}"

TID=$(printf '%s' "$TICKET_RAW" | grep -oE '[0-9]+' | head -1) # tolerate: grep 空=拒径
[ -n "$TID" ] || { say "票号无数字段: $TICKET_RAW"; exit 2; }
TICKET="O-$TID"
case "$SEAT" in 施工席|施工|外席) ;; *) say "seat 非法（sem_matrix 三席面）: $SEAT"; exit 2;; esac
printf '%s' "$WT" | grep -qE '^[A-Za-z0-9_-]+$' \
	|| { say "wt名非法（[A-Za-z0-9_-]）: $WT"; exit 2; }
printf '%s' "$WHO" | grep -qE '^[A-Za-z0-9_.-]+$' || WHO="$SEAT"
[ -n "$DSN" ] || { say "DSN 缺（O_CLAIM_DSN/FIN_PG_DSN/$ENVF）——fail-closed"; exit 1; }

# 有效接票行谓词（两查同式——接票行∧死线窗∧无其后同wt接票退行；
# 退↔票按 note 内 wt= 记号配对——同票异树退不误销、同树重领不误
# 拦；wt 记号提取带前后界防 swt=/wt=x.y 误中）。advisory lock 会话
# 级串行使脚本用户间零双写；序2验专捕 lock 旁路裸写手。
TTL_H=$("$PSQL" "$DSN" -X -qAt -c \
	"SELECT COALESCE((SELECT (value)::int FROM app_config WHERE key='ticket_desk.claim_ttl_hours'),8)" \
	2>/dev/null) || TTL_H=""
[[ "$TTL_H" =~ ^[0-9]+$ ]] && [ "$TTL_H" -gt 0 ] || TTL_H=8
CLAIM_PRED="e.event='接票' AND e.ticket=:'ticket'
	AND e.ts>now()-make_interval(hours=>:'ttl_h')
	AND NOT EXISTS (SELECT 1 FROM ops_event r
		WHERE r.event='接票退' AND r.ticket=e.ticket AND r.id>e.id
		  AND (regexp_match(r.note,'(^|[^a-zA-Z0-9_])wt=([A-Za-z0-9_-]+)'))[2]
		    = (regexp_match(e.note,'(^|[^a-zA-Z0-9_])wt=([A-Za-z0-9_-]+)'))[2])"

MIDLINE="${O_CLAIM_MIDHOOK:-SELECT 1;}"
case "$MIDLINE" in *\;) ;; *) MIDLINE="$MIDLINE;" ;; esac

OUT=$("$PSQL" "$DSN" -X -qAt -v ON_ERROR_STOP=1 \
	-v ticket="$TICKET" -v seat="$SEAT" -v wt="$WT" -v who="$WHO" -v ttl_h="$TTL_H" <<SQL
SELECT pg_advisory_lock(hashtext(:'ticket'));
SELECT (count(*)>0)::text AS blocked,
	COALESCE((array_agg(e.seat ORDER BY e.id))[1],'') AS opp,
	COALESCE(string_agg(DISTINCT (regexp_match(e.note,'(^|[^a-zA-Z0-9_])wt=([A-Za-z0-9_-]+)'))[2],','),'') AS wts
FROM ops_event e
WHERE $CLAIM_PRED
\gset p_
\if :p_blocked
	INSERT INTO ops_event(seat,event,ticket,note)
	VALUES(:'seat','接票退',:'ticket',
		format('[接票退:%s] seat=%s 对手=%s wt=%s', :'ticket', :'who', :'p_opp', :'wt'));
	SELECT 'already_claimed' AS verdict, :'p_opp' AS opp, :'p_wts' AS wts \gset v_
\else
	$MIDLINE
	INSERT INTO ops_event(seat,event,ticket,note)
	VALUES(:'seat','接票',:'ticket',
		format('[接票:%s] seat=%s wt=%s——claim_ticket机械闸(O-69800)', :'ticket', :'who', :'wt'))
	RETURNING id \gset c_
	SELECT (count(*)>0)::text AS blocked,
		COALESCE((array_agg(e.seat ORDER BY e.id))[1],'') AS opp2,
		COALESCE(string_agg(DISTINCT (regexp_match(e.note,'(^|[^a-zA-Z0-9_])wt=([A-Za-z0-9_-]+)'))[2],','),'') AS wts2
	FROM ops_event e
	WHERE e.event='接票' AND e.ticket=:'ticket' AND e.id < :c_id
	  AND e.ts>now()-make_interval(hours=>:'ttl_h')
	  AND NOT EXISTS (SELECT 1 FROM ops_event r
		WHERE r.event='接票退' AND r.ticket=e.ticket AND r.id>e.id
		  AND (regexp_match(r.note,'(^|[^a-zA-Z0-9_])wt=([A-Za-z0-9_-]+)'))[2]
		    = (regexp_match(e.note,'(^|[^a-zA-Z0-9_])wt=([A-Za-z0-9_-]+)'))[2]);
\gset q_
\if :q_blocked
	INSERT INTO ops_event(seat,event,ticket,note)
	VALUES(:'seat','接票退',:'ticket',
		format('[接票退:%s] seat=%s 对手=%s wt=%s', :'ticket', :'who', :'q_opp2', :'wt'));
	SELECT 'retreated' AS verdict, :'q_opp2' AS opp, :'q_wts2' AS wts \gset v_
\else
	SELECT 'won' AS verdict, '' AS opp, '' AS wts \gset v_
\endif
\endif
SELECT pg_advisory_unlock(hashtext(:'ticket'));
SELECT format('VERDICT=%s OPP=%s WTS=%s', :'v_verdict', :'v_opp', :'v_wts');
SQL
) || { say "psql 败——判定未落地 fail-closed"; exit 1; }

VERDICT=$(printf '%s\n' "$OUT" | grep -oE 'VERDICT=[a-z_]+' | head -1 | cut -d= -f2)
OPP=$(printf '%s\n' "$OUT" | grep -oE 'VERDICT=[^ ]+ OPP=[^ ]*' | head -1 | sed 's/.*OPP=//')
WTS=$(printf '%s\n' "$OUT" | grep -oE 'VERDICT=[^ ]+ OPP=[^ ]* WTS=[^ ]*' | head -1 | sed 's/.*WTS=//')
[ -n "$VERDICT" ] || { say "verdict 面不可解——psql 输出异常 fail-closed"; exit 1; }

# 败退拆己树（两退径同律）：对手 wt 集含己名=路径共享不拆（WT_KEPT=
# collision——树或为对手件人工判）；异名=己树径无歧义拆除。
if [ "$VERDICT" != "won" ]; then
	case ",$WTS," in
		*,"$WT",*) say "同名碰撞——不拆路径（或为对手树，人工判）WT_KEPT=collision" ;;
		*)
			WTP=$(git -C "$REPO" worktree list --porcelain 2>/dev/null | awk -v wt="$WT" '
				/^worktree /{p=substr($0,10)}
				/^$/{if(p!=""){n=split(p,a,"/"); if(a[n]==wt&&!f){print p; f=1}} p=""}
				END{if(!f&&p!=""){n=split(p,a,"/"); if(a[n]==wt) print p}}')
			if [ -n "$WTP" ]; then
				if git -C "$REPO" worktree remove --force "$WTP" >/dev/null 2>&1; then
					say "败退拆己树 $WTP"
				else
					say "败退树拆除败 $WTP（人工处置）"
				fi
			fi
			;;
	esac
fi

echo "VERDICT=$VERDICT OPP=$OPP WTS=$WTS"
exit 0
