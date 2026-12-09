#!/bin/bash
# ticket_next.sh —— 事件驱动自动递单(业主令2026-12-08② 方案2)
# 原理:完工签名=席位自我声明的可用事实——此刻递单零猜测零轮询
# 用法: ticket_next.sh <席> ——查该席assignee队列+返工优先,呈上下一单
set -uo pipefail
DB=/opt/o-research/share/tickets.db
SEAT="$1"
# ①返工优先:rejected票永远插到该席队首(返工>新单——债主先还)
RW=$(sqlite3 -separator '|' "$DB" "SELECT ticket,COALESCE(title,'') FROM tickets WHERE assignee='$SEAT' AND state='rejected' ORDER BY prio LIMIT 1" 2>/dev/null)
if [ -n "$RW" ]; then
  tk=$(echo "$RW" | cut -d'|' -f1)
  bash /opt/o-research/bin/seat_send.sh "$SEAT" "[返工优先]$tk 被驳回待返工——优先于一切新单:ticket_start续作" >/dev/null 2>&1
  echo "递返工 $tk→$SEAT"; exit 0
fi
# ②指派queue:该席assignee+dispatched态,按prio
NX=$(sqlite3 -separator '|' "$DB" "SELECT ticket,COALESCE(title,''),prio FROM tickets WHERE assignee='$SEAT' AND state='dispatched' ORDER BY prio,rowid LIMIT 1" 2>/dev/null)
if [ -n "$NX" ]; then
  tk=$(echo "$NX" | cut -d'|' -f1); ti=$(echo "$NX" | cut -d'|' -f2)
  bash /opt/o-research/bin/seat_send.sh "$SEAT" "[下一单送达]$tk——$ti;你刚完工=此刻可用:SEAT_NAME=$SEAT bash /opt/o-research/bin/ticket_start.sh $tk 即开工" >/dev/null 2>&1
  echo "递新单 $tk→$SEAT"
else
  # ③fallback:无assignee的公池票——谁闲谁领,先领先得(公池不指定=域通用件)
  PB=$(sqlite3 -separator '|' "$DB" "SELECT ticket,COALESCE(title,'') FROM tickets WHERE (assignee IS NULL OR assignee='') AND state='dispatched' ORDER BY prio,rowid LIMIT 1" 2>/dev/null)
  if [ -n "$PB" ]; then
    tk=$(echo "$PB" | cut -d'|' -f1); ti=$(echo "$PB" | cut -d'|' -f2)
    # 公池领票=原子绑定:先写assignee再通知,防双席同领
    sqlite3 "$DB" "UPDATE tickets SET assignee='$SEAT' WHERE ticket='$tk' AND (assignee IS NULL OR assignee='')" 2>/dev/null
    ch=$(sqlite3 "$DB" "SELECT assignee FROM tickets WHERE ticket='$tk'" 2>/dev/null)
    if [ "$ch" = "$SEAT" ]; then
      bash /opt/o-research/bin/seat_send.sh "$SEAT" "[公池领单]$tk——$ti;已绑定你席:ticket_start即开工" >/dev/null 2>&1
      echo "公池递 $tk→$SEAT"
    else echo "公池 $tk 被抢先"; fi
  else
    echo "$SEAT queue空——无单可递"
  fi
fi
