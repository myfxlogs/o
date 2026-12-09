#!/bin/bash
# seat_ticket.sh —— 总工办票据台账一步双写器（宪章件）
# 用法: seat_ticket.sh <票号> <状态> [备注] [sha]
#   状态词表: dispatched|accepted|building|closed|reviewing|rejected|landed|deployed|dropped
# 每调用=transitions插行(签字)+tickets态更新+文档重渲染——席位的完结签字手续。
DB=/opt/o-research/share/tickets.db
DOC=/opt/o-research/share/tickets.md
T="$1"; S="$2"; N="${3:-}"; SHA="${4:-}"; SEAT="${SEAT_NAME:-}"
[ -n "$SEAT" ] || { echo "拒签:SEAT_NAME未设(例: SEAT_NAME=Dev bash seat_ticket.sh ...)"; exit 2; }
[ -n "$T" ] && [ -n "$S" ] || { echo "用法: seat_ticket.sh <票号> <状态> [备注] [sha]"; exit 2; }
case "$S" in dispatched|accepted|building|closed|reviewing|rejected|landed|deployed|dropped) ;; *) echo "状态词表外: $S"; exit 2;; esac
# ══ 席位-状态矩阵硬闸(业主令2026-12-08——错签物理拒绝):
#   决断性签字归人:COS=dispatched/dropped 施工席=accepted/building/closed Land=reviewing/rejected/landed/deployed
#   事实性签字归机:machine=landed/deployed(merge/deploy机器事件自动签,人签必漏——70630E实证)
case "$SEAT" in
  COS)      case "$S" in dispatched|dropped) ;; *) echo "矩阵拒签: COS只签dispatched/dropped——$S归$(case $S in accepted|building|closed) echo 施工席;; reviewing|rejected) echo Land;; landed|deployed) echo Land或machine;; esac)"; exit 2;; esac;;
  Dev|Devin) case "$S" in accepted|building|closed) ;; *) echo "矩阵拒签: 施工席只签accepted/building/closed——$S越权"; exit 2;; esac;;
  Land)     case "$S" in reviewing|rejected|landed|deployed) ;; *) echo "矩阵拒签: Land只签reviewing/rejected/landed/deployed——$S越权"; exit 2;; esac;;
  machine)  case "$S" in landed|deployed|closed) ;; *) echo "矩阵拒签: machine只签landed/deployed/closed(事实性转录签)"; exit 2;; esac;;
  立案环)   case "$S" in dispatched) ;; *) echo "矩阵拒签: 立案环只签dispatched(机器立案公池入口,工单O-70870)——$S越权"; exit 2;; esac;;
  *) echo "矩阵拒签: 未知席'$SEAT'——册内=COS/Dev/Devin/Land/machine/立案环"; exit 2;;
esac
# ══ 持票人绑定闸(2026-12-09双席撞车实证):施工态签字人必须=assignee
case "$SEAT" in
  Dev|Devin) case "$S" in
    accepted|building|closed)
      _own=$(sqlite3 "$DB" "SELECT COALESCE(assignee,'') FROM tickets WHERE ticket='$T'" 2>/dev/null)
      [ "$_own" = "$SEAT" ] || { echo "绑定拒签:$T持票人='${_own:-空}'非你——正径ticket_start原子领取"; exit 2; };;
  esac;;
esac
ASN="${ASSIGNEE:-}"
sqlite3 "$DB" <<SQL
INSERT INTO transitions(ticket,state,seat,sha,note) VALUES('$T','$S','$SEAT','$SHA','$(printf '%s' "$N" | sed "s/'/''/g")');
INSERT INTO tickets(ticket,state,assignee) VALUES('$T','$S',NULLIF('$ASN',''))
  ON CONFLICT(ticket) DO UPDATE SET state='$S',assignee=COALESCE(NULLIF('$ASN',''),assignee);
SQL
# 文档重渲染——人查案面（机器生成禁手编）
{
echo "# 总工办票据台账（机器渲染 $(date '+%F %T')——手编无效，写入走 seat_ticket.sh）"
echo
echo "## 现役票（非终态）"
echo '| 票号 | 状态 | 标题 | 最近签字 |'
echo '|---|---|---|---|'
sqlite3 -separator "|" "$DB" "SELECT '|'||t.ticket,t.state,COALESCE(t.title,''),(SELECT seat||'@'||datetime((tr.ts-2440587.5)*86400,'unixepoch','+8 hours') FROM transitions tr WHERE tr.ticket=t.ticket ORDER BY tr.id DESC LIMIT 1) FROM tickets t WHERE t.state NOT IN ('deployed','dropped') ORDER BY t.ticket" | sed 's/$/|/' | sed 's/$/|/'
echo
echo "## 签字流水（近30）"
echo '| 票号 | 状态 | 席 | 时刻 | 备注 |'
echo '|---|---|---|---|---|'
sqlite3 -separator '|' "$DB" "SELECT ticket,state,seat,datetime((ts-2440587.5)*86400,'unixepoch','+8 hours'),substr(note,1,60) FROM transitions ORDER BY id DESC LIMIT 30" | sed 's/$/|/'
} > "$DOC"
# ══ 签字即踢(§12责任链——签字=责任移交,移交必达下一个责任人)
if [ "$SEAT" != machine ]; then
  ASN2=$(sqlite3 "$DB" "SELECT COALESCE(assignee,'') FROM tickets WHERE ticket='$T'" 2>/dev/null)
  case "$S" in
    closed)     bash /opt/o-research/bin/seat_send.sh Land "[复审队列]$T施工完待审——$N" >/dev/null 2>&1 ;;
    rejected)   [ -n "$ASN2" ] && bash /opt/o-research/bin/seat_send.sh "$ASN2" "[驳回返工]$T——$N" >/dev/null 2>&1 ;;
    dispatched) if [ -n "$ASN2" ]; then bash /opt/o-research/bin/seat_send.sh "$ASN2" "[新票派达]$T——spec查收,接票签字开工" >/dev/null 2>&1; else for _s in Dev Devin; do bash /opt/o-research/bin/seat_send.sh "$_s" "[公池新票]$T——先取先得(ticket_start原子领,领到即 yours)" >/dev/null 2>&1; done; fi ;;
  esac
fi
# ══ 状态只进不退闸(70700/70630E回退实证):终态及近终态禁回退
_cur=$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='$T'" 2>/dev/null)
case "$_cur" in
  deployed|dropped) echo "拒签:票已终态($_cur)——状态只进不退"; exit 2;;
  landed) case "$S" in accepted|building|closed|reviewing) echo "拒签:票已landed——$S系回退"; exit 2;; esac;;
esac
# ══ 写入实证闸(第零条——未验证不得宣称成功;库锁静默败实证2026-12-08)
_v=$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='$T'" 2>/dev/null)
if [ "$_v" != "$S" ]; then echo "✗签字未落账(tickets态=$_v≠$S——库锁/写败)——拒报成功"; exit 1; fi
# ══ 完工即递单(方案2——签名事件驱动):closed落→施工席队列自动呈下一单
if [ "$S" = closed ]; then
  _cs=$(sqlite3 "$DB" "SELECT COALESCE(assignee,'') FROM tickets WHERE ticket='$T'" 2>/dev/null)
  [ -n "$_cs" ] && bash /opt/o-research/bin/ticket_next.sh "$_cs" >/dev/null 2>&1 &
fi
echo "seat_ticket $T→$S 签字落"
