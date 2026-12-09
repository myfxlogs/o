#!/bin/bash
# ticket_machine_sign.sh —— 事实性签字机器自动签(宪章件)
# 原理: landed/deployed是机器事件非人决断——merge行进git log,部署态在生产镜像,
#   人抄机器答案必漏(70630E实证)。每5min cron巡:
#   ①git log origin/master扫「merge: landpipe O-XXXXX」→未签landed的补签
#   ②生产镜像sha∋票sha→未签deployed的补签(证据入note)
set -uo pipefail
DB=/opt/o-research/share/tickets.db
export SEAT_NAME=machine



# -1.reviewing推签:landpipe已受理(step行在案)但票态停closed——Land在审账没追(70700实证)
ssh sg "docker exec -i o-postgres psql -U o -d o -qAt" 2>/dev/null <<'SQL' | while IFS='|' read -r tk; do
  SELECT DISTINCT ticket FROM ops_event
  WHERE event='落地' AND note LIKE 'landpipe%' AND ts>now()-interval '24 hours' AND ticket LIKE 'O-%'
SQL
  cur=$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='$tk'" 2>/dev/null)
  [ "$cur" = closed ] && bash /opt/o-research/bin/seat_ticket.sh "$tk" reviewing "推签:landpipe受理行在ops_event在案——机在审账未追(机转录)" >/dev/null 2>&1     && echo "$(date +%H:%M:%S) 推签reviewing $tk"
done

# ⓪closed推签:ops_event收口行在案但票态未到closed——现实已交卷,台账补追
ssh sg "docker exec -i o-postgres psql -U o -d o -qAt" 2>/dev/null <<'SQL' | while IFS='|' read -r tk; do
  SELECT DISTINCT ticket FROM ops_event
  WHERE event='施工收口' AND ts>now()-interval '48 hours' AND ticket LIKE 'O-%'
SQL
  cur=$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='$tk'" 2>/dev/null)
  case "$cur" in
    dispatched|accepted|building)
      bash /opt/o-research/bin/seat_ticket.sh "$tk" closed "推签:收口行在ops_event在案——现实先于台账(机转录)" >/dev/null 2>&1 \
        && echo "$(date +%H:%M:%S) 推签closed $tk";;
  esac
done

# ①landed补签:master近300行merge行里的票号
git -C /opt/o log origin/master -300 --format='%H|%s' 2>/dev/null | while IFS='|' read -r msha msub; do
  case "$msub" in
    "merge: landpipe O-"*|*"landpipe O-"*)
      tk=$(printf '%s' "$msub" | grep -oE 'O-[0-9A-Z]+' | head -1)
      [ -n "$tk" ] || continue
      cur=$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='$tk'" 2>/dev/null)
      case "$cur" in
        landed|deployed|dropped) continue;;  # 已到位/终态不重复签
        "") continue;;                        # 台账无此票(预台账时代)不补
      esac
      bash /opt/o-research/bin/seat_ticket.sh "$tk" landed "机签:merge $msha在master(landpipe行实证)" "$msha" >/dev/null 2>&1 \
        && echo "$(date +%H:%M:%S) 机签landed $tk"
      ;;
  esac
done

# ②deployed补签:landed态票若sha已入生产镜像祖先链
PROD=$(ssh sg "docker ps --format '{{.Image}}' --filter name=o-core 2>/dev/null | head -1" 2>/dev/null | grep -oE 'o-core:[0-9a-f]+' | cut -d: -f2)
[ -n "$PROD" ] || exit 0
PRODSHA=$(git -C /opt/o rev-parse "$PROD" 2>/dev/null) || exit 0
[ -n "$PRODSHA" ] || exit 0
sqlite3 "$DB" "SELECT ticket FROM tickets WHERE state='landed'" 2>/dev/null | while read -r tk; do
  sha=$(sqlite3 "$DB" "SELECT sha FROM transitions WHERE ticket='$tk' AND sha!='' ORDER BY id DESC LIMIT 1" 2>/dev/null)
  [ -n "$sha" ] || continue
  full=$(git -C /opt/o rev-parse "$sha" 2>/dev/null) || continue
  if git -C /opt/o merge-base --is-ancestor "$full" "$PRODSHA" 2>/dev/null; then
    bash /opt/o-research/bin/seat_ticket.sh "$tk" deployed "机签:sha∈生产镜像o-core:${PROD}(祖先链实证)" "$sha" >/dev/null 2>&1 \
      && echo "$(date +%H:%M:%S) 机签deployed $tk"
  fi
done
