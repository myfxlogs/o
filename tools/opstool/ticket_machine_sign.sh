#!/bin/bash
# ticket_machine_sign.sh —— 事实性签字机器自动签(宪章件)
# 原理: landed/deployed是机器事件非人决断——merge行进git log,部署态在生产镜像,
#   人抄机器答案必漏(70630E实证)。每5min cron巡:
#   ①git log origin/master扫「merge: landpipe O-XXXXX」→未签landed的补签
#   ②生产镜像sha∋票sha→未签deployed的补签(证据入note)
# O-71030 轮次界:一切推签的事实行(收口/落地/merge)必须晚于本票最近
#   dispatched|accepted|building|rejected 转移——陈行属上一施工轮次,
#   fail-closed 不推签(O-70940实证:rejected→building后旧收口行把返工票误推closed)。
set -uo pipefail
DB=${O_MS_DB:-/opt/o-research/share/tickets.db}
GITDIR=${O_MS_GITDIR:-/opt/o}
SEAT_TICKET=${O_MS_SEAT_TICKET:-/opt/o-research/bin/seat_ticket.sh}
SG=${O_MS_SG:-ssh sg}
export SEAT_NAME=machine

sgq(){ $SG "docker exec -i o-postgres psql -U o -d o -qAt" 2>/dev/null; }

# round_fresh <ticket> <event_epoch> —— 事实行新鲜度判：event_epoch 必须
# 严格晚于本票最近轮次起点转移。bound 空=无从证本轮=fail-closed 判陈。
# O-100014①：词表纳入 reviewing——O-100007 实证死锁：返工票回
# reviewing 后旧轮 merge/镜像证据仍过 bound（bound 只到上轮
# building）把 reviewing 翻回 landed→deployed；凡轮起点转移行
# （含 reviewing 入场）在册，其前事实一律判陈。
round_fresh(){
  local tk=$1 ev=$2 bound
  case "$ev" in ''|*[!0-9]*) return 1;; esac
  bound=$(sqlite3 "$DB" "SELECT MAX((ts-2440587.5)*86400) FROM transitions
    WHERE ticket='$tk' AND state IN ('dispatched','accepted','building','rejected','reviewing')" 2>/dev/null)
  [ -n "$bound" ] || return 1
  awk -v b="$bound" -v e="$ev" 'BEGIN{exit !(e>b)}'
}



# -1.reviewing推签:landpipe已受理(step行在案)但票态停closed——Land在审账没追(70700实证)
sgq <<'SQL' | while IFS='|' read -r tk le; do
  SELECT ticket, MAX(EXTRACT(EPOCH FROM ts))::bigint FROM ops_event
  WHERE event='落地' AND note LIKE 'landpipe%' AND ts>now()-interval '24 hours' AND ticket LIKE 'O-%'
  GROUP BY ticket
SQL
  cur=$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='$tk'" 2>/dev/null)
  [ "$cur" = closed ] || continue
  round_fresh "$tk" "$le" || continue
  bash "$SEAT_TICKET" "$tk" reviewing "推签:landpipe受理行在ops_event在案——机在审账未追(机转录)" >/dev/null 2>&1 \
    && echo "$(date +%H:%M:%S) 推签reviewing $tk"
done

# ⓪closed推签:ops_event收口行在案但票态未到closed——现实已交卷,台账补追
sgq <<'SQL' | while IFS='|' read -r tk ct; do
  SELECT ticket, MAX(EXTRACT(EPOCH FROM ts))::bigint FROM ops_event
  WHERE event='施工收口' AND ts>now()-interval '48 hours' AND ticket LIKE 'O-%'
  GROUP BY ticket
SQL
  cur=$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='$tk'" 2>/dev/null)
  case "$cur" in
    dispatched|accepted|building)
      round_fresh "$tk" "$ct" || continue
      bash "$SEAT_TICKET" "$tk" closed "推签:收口行在ops_event在案——现实先于台账(机转录)" >/dev/null 2>&1 \
        && echo "$(date +%H:%M:%S) 推签closed $tk";;
  esac
done

# ①landed补签(权威径):landpipe verdict=landed 行→ticket列精确+merge sha
#   对拍 origin/master 祖先链。ff合无merge commit——git log串判结构性
#   永盲(O-99840实证#101376停reviewing13min);verdict行=landpipe落成终态
#   权威账(只在ls-remote实证后写——物理不可能假账),sha祖先链=拓扑实证
#   覆盖ff/non-ff同律,不吃commit题串。train列车道不产verdict行=本段
#   本不收(列车merge题无landpipe O-串)零回归。verdict写败而merge已落
#   的边角由下方git-log兜底径接住——双源并集非双写分叉(同签同守卫)。
git -C "$GITDIR" fetch origin master -q 2>/dev/null || true # tolerate: fetch败=沿用旧ref,祖先链判fail-closed下拍自愈
sgq <<'SQL' | while IFS='|' read -r tk mts mnote; do
  SELECT DISTINCT ON (ticket) ticket, EXTRACT(EPOCH FROM ts)::bigint, note
  FROM ops_event
  WHERE event='落地' AND ticket LIKE 'O-%'
    AND note LIKE '%verdict=landed%' AND ts>now()-interval '30 days'
  ORDER BY ticket, ts DESC
SQL
  msha=$(printf '%s' "$mnote" | grep -oE 'merge=[0-9a-f]{40}' | head -1 | cut -d= -f2)
  [ -n "$msha" ] || continue
  git -C "$GITDIR" merge-base --is-ancestor "$msha" origin/master 2>/dev/null || continue
  cur=$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='$tk'" 2>/dev/null)
  case "$cur" in
    landed|deployed|dropped) continue;;  # 已到位/终态不重复签
    "") continue;;                        # 台账无此票(预台账时代)不补
  esac
  round_fresh "$tk" "$mts" || continue
  bash "$SEAT_TICKET" "$tk" landed "机签:verdict=landed merge=${msha:0:12}∈origin/master(ops_event权威+祖先链实证)" "$msha" >/dev/null 2>&1 \
    && echo "$(date +%H:%M:%S) 机签landed $tk(verdict)"
done

# ①'landed补签(兜底径):master近300行merge行里的票号——verdict行缺失
#   而merge commit在案的边角(verdict写败/异径落地)由此接住;ff合仍盲
#   于此径但已被上方权威径覆盖,两源并集不双写。
# O-71030 同类小修:merge commit ts 同受轮次界——陈merge属上一轮不推签。
git -C "$GITDIR" log origin/master -300 --format='%H|%ct|%s' 2>/dev/null | while IFS='|' read -r msha mcts msub; do
  case "$msub" in
    "merge: landpipe O-"*|*"landpipe O-"*)
      tk=$(printf '%s' "$msub" | grep -oE 'O-[0-9A-Z]+' | head -1)
      [ -n "$tk" ] || continue
      cur=$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='$tk'" 2>/dev/null)
      case "$cur" in
        landed|deployed|dropped) continue;;  # 已到位/终态不重复签
        "") continue;;                        # 台账无此票(预台账时代)不补
      esac
      round_fresh "$tk" "$mcts" || continue
      bash "$SEAT_TICKET" "$tk" landed "机签:merge $msha在master(landpipe行实证)" "$msha" >/dev/null 2>&1 \
        && echo "$(date +%H:%M:%S) 机签landed $tk"
      ;;
  esac
done

# ②deployed补签:landed态票若sha已入生产镜像祖先链
# 轮次界不适用:候选集已限state='landed',sha取最新transition+祖先链实证,
# 无陈行向量(O-71030审查结论——范围外不修,此处注明)。
PROD=$($SG "docker ps --format '{{.Image}}' --filter name=o-core" 2>/dev/null | head -1 | grep -oE 'o-core:[0-9a-f]+' | cut -d: -f2)
[ -n "$PROD" ] || exit 0
PRODSHA=$(git -C "$GITDIR" rev-parse "$PROD" 2>/dev/null) || exit 0
[ -n "$PRODSHA" ] || exit 0
sqlite3 "$DB" "SELECT ticket FROM tickets WHERE state='landed'" 2>/dev/null | while read -r tk; do
  sha=$(sqlite3 "$DB" "SELECT sha FROM transitions WHERE ticket='$tk' AND sha!='' ORDER BY id DESC LIMIT 1" 2>/dev/null)
  [ -n "$sha" ] || continue
  full=$(git -C "$GITDIR" rev-parse "$sha" 2>/dev/null) || continue
  if git -C "$GITDIR" merge-base --is-ancestor "$full" "$PRODSHA" 2>/dev/null; then
    bash "$SEAT_TICKET" "$tk" deployed "机签:sha∈生产镜像o-core:${PROD}(祖先链实证)" "$sha" >/dev/null 2>&1 \
      && echo "$(date +%H:%M:%S) 机签deployed $tk"
  fi
done
