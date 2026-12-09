#!/bin/bash
# tickets_view.sh —— pipe票流转直播窗:15s直渲sqlite库(不依赖文档生成时机)
while true; do
  clear
  echo "═══ 总工办票流转 $(date '+%H:%M:%S') ═══"
  echo
  echo "【现役】(非终态)"
  sqlite3 -column -header /opt/o-research/share/tickets.db "SELECT ticket 票,state 态,COALESCE(substr(title,1,24),'') 题,(SELECT seat FROM transitions tr WHERE tr.ticket=t.ticket ORDER BY tr.id DESC LIMIT 1) 最近席,round((julianday('now')-(SELECT tr2.ts FROM transitions tr2 WHERE tr2.ticket=t.ticket ORDER BY tr2.id DESC LIMIT 1))*24,1)||'h' 签龄 FROM tickets t WHERE state NOT IN ('deployed','dropped') ORDER BY prio,ticket"
  echo
  echo "【签字流水·近12】"
  sqlite3 -column -header /opt/o-research/share/tickets.db "SELECT datetime((ts-2440587.5)*86400,'unixepoch','+8 hours') 时刻,ticket 票,state 态,seat 席,substr(note,1,42) 签语 FROM transitions ORDER BY id DESC LIMIT 12"
  echo
  echo "【已讫·近5】"
  sqlite3 -column -header /opt/o-research/share/tickets.db "SELECT ticket 票,state 终态,(SELECT datetime((tr.ts-2440587.5)*86400,'unixepoch','+8 hours') FROM transitions tr WHERE tr.ticket=t.ticket ORDER BY tr.id DESC LIMIT 1) 讫时 FROM tickets t WHERE state IN ('deployed','dropped') ORDER BY ticket DESC LIMIT 5"
  sleep 15
done
