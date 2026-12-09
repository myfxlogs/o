#!/bin/bash
# ticket_nudge_watch.sh —— 责任链催办哨(cron15min)
# 原理:票任何时刻有且仅有一个责任人;停留超阈=欠债,哨兵直催责任人本人
#   (不经过COS——催办是结构力非人情)。冷却1h/票防轰炸。
set -uo pipefail
DB=/opt/o-research/share/tickets.db
export SEAT_NAME=machine   # O-70940：cron 无 tmux——seat_send 来源 fail-closed 须显式机器身份
CD=/tmp/ticket_nudge_cooldown; mkdir -p "$CD"
now=$(date +%s)

sqlite3 -separator '|' "$DB" "
SELECT t.ticket,t.state,COALESCE(t.assignee,''),
  (SELECT (tr.ts-2440587.5)*86400 FROM transitions tr WHERE tr.ticket=t.ticket ORDER BY tr.id DESC LIMIT 1)
FROM tickets t WHERE t.state NOT IN ('deployed','dropped')" 2>/dev/null | \
while IFS='|' read -r tk st asn ts; do
  [ -n "$ts" ] || continue
  mins=$(( (now - ${ts%.*}) / 60 ))
  # 状态→责任人+阈值(分)
  case "$st" in
    accepted)            who="$asn"; thr=30;;
    building)            who="$asn"; thr=120;;
    closed)              who=Land;   thr=30;;
    reviewing)           who=Land;   thr=60;;
    landed)              who=Land;   thr=30;;
    rejected)            who="$asn"; thr=60;;
    dispatched)          who=CTO;    thr=90;;  # 编制令2026-12-09：派票责任归CTO
    *) continue;;
  esac
  [ -n "$who" ] || continue
  [ "$mins" -ge "$thr" ] || continue
  cdkey="$CD/${tk}_${st}"
  [ -f "$cdkey" ] && [ $((now - $(stat -c %Y "$cdkey"))) -lt 3600 ] && continue
  bash /opt/o-research/bin/seat_send.sh "$who" "[催办]$tk 状态=$st 已停留${mins}分(阈${thr})——责任在你:推进或签字移交,卡住即报阻塞" >/dev/null 2>&1
  touch "$cdkey"
  echo "$(date +%H:%M:%S) 催办 $tk→$who ($st ${mins}m)"
done
