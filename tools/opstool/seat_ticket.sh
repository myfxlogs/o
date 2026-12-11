#!/bin/bash
# seat_ticket.sh —— 总工办票据台账一步双写器（宪章件）
# 用法: seat_ticket.sh <票号> <状态> [备注] [sha]
#   状态词表: dispatched|accepted|building|closed|reviewing|rejected|landed|deployed|dropped
# 每调用=transitions插行(签字)+tickets态更新+文档重渲染——席位的完结签字手续。
DB="${O_ST_DB:-/opt/o-research/share/tickets.db}"
DOC="${O_ST_DOC:-/opt/o-research/share/tickets.md}"
SEND="${O_ST_SEND:-/opt/o-research/bin/seat_send.sh}"
NEXT="${O_ST_NEXT:-/opt/o-research/bin/ticket_next.sh}"
T="$1"; S="$2"; N="${3:-}"; SHA="${4:-}"; SEAT="${SEAT_NAME:-}"
[ -n "$SEAT" ] || { echo "拒签:SEAT_NAME未设(例: SEAT_NAME=Dev bash seat_ticket.sh ...)"; exit 2; }
[ -n "$T" ] && [ -n "$S" ] || { echo "用法: seat_ticket.sh <票号> <状态> [备注] [sha]"; exit 2; }
case "$S" in dispatched|accepted|building|closed|reviewing|rejected|landed|deployed|dropped) ;; *) echo "状态词表外: $S"; exit 2;; esac
# ══ 席位-状态矩阵硬闸(业主令2026-12-08——错签物理拒绝;
#   编制令2026-12-09：dispatched/dropped 正径归CTO，COS留过渡兼容
#   ——资金/方向票废票裁决仍归COS/业主,工程票派废归CTO):
#   决断性签字归人:CTO=dispatched/dropped(正径) COS=dispatched/dropped(过渡兼容)
#   施工席=accepted/building/closed Land=reviewing/rejected/landed/deployed
#   事实性签字归机:machine=landed/deployed(merge/deploy机器事件自动签,人签必漏——70630E实证)
#   O-99387 Devin→Dev2正名：施工席册=Dev/Dev2；Devin非有效席(迁移期例外=
#   运行位旧版在册签字,本正本已迁——代码落地后签字切Dev2)
case "$SEAT" in
  CTO)      case "$S" in dispatched|dropped) ;; *) echo "矩阵拒签: CTO只签dispatched/dropped——$S归$(case $S in accepted|building|closed) echo 施工席;; reviewing|rejected) echo Land;; landed|deployed) echo Land或machine;; esac)"; exit 2;; esac;;
  COS)      case "$S" in dispatched|dropped) ;; *) echo "矩阵拒签: COS只签dispatched/dropped(过渡兼容——派票正径已归CTO)——$S归$(case $S in accepted|building|closed) echo 施工席;; reviewing|rejected) echo Land;; landed|deployed) echo Land或machine;; esac)"; exit 2;; esac;;
  Dev|Dev2) case "$S" in accepted|building|closed) ;; *) echo "矩阵拒签: 施工席只签accepted/building/closed——$S越权"; exit 2;; esac;;
  Land)     case "$S" in reviewing|rejected|landed|deployed) ;; *) echo "矩阵拒签: Land只签reviewing/rejected/landed/deployed——$S越权"; exit 2;; esac;;
  machine)  case "$S" in landed|deployed|closed) ;; *) echo "矩阵拒签: machine只签landed/deployed/closed(事实性转录签)"; exit 2;; esac;;
  立案环)   case "$S" in dispatched) ;; *) echo "矩阵拒签: 立案环只签dispatched(机器立案公池入口,工单O-70870)——$S越权"; exit 2;; esac;;
  *) echo "矩阵拒签: 未知席'$SEAT'——册内=COS/CTO/Dev/Dev2/Land/machine/立案环(Devin已正名Dev2)"; exit 2;;
esac
# ══ 持票人绑定闸(2026-12-09双席撞车实证):施工态签字人必须=assignee
case "$SEAT" in
  Dev|Dev2) case "$S" in
    accepted|building|closed)
      _own=$(sqlite3 "$DB" "SELECT COALESCE(assignee,'') FROM tickets WHERE ticket='$T'" 2>/dev/null)
      [ "$_own" = "$SEAT" ] || { echo "绑定拒签:$T持票人='${_own:-空}'非你——正径ticket_start原子领取"; exit 2; };;
  esac;;
esac
# ══ 状态只进不退闸(70700/70630E回退实证):终态及近终态禁回退
#   O-71120：闸前置到写前——原闸读 upsert 后态恒=$S 形同虚设
#   (deployed→rejected 回退可实落且假拒签后态已翻)；拒签零写与
#   词表/矩阵/绑定拒同律，通知块只见真落账签。
_cur=$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='$T'" 2>/dev/null)
case "$_cur" in
  deployed|dropped) echo "拒签:票已终态($_cur)——状态只进不退"; exit 2;;
  landed) case "$S" in accepted|building|closed|reviewing) echo "拒签:票已landed——$S系回退"; exit 2;; esac;;
esac
ASN="${ASSIGNEE:-}"
# ══ O-99760 WIP帽签字闸:施工席(Dev|Dev2)签 accepted|building=占建位——
#   公池预绑 assignee 的 dispatched 票可 seat_ticket 直签绕
#   ticket_start 原子领取，帽必在签字点同设防。判据 SQL 与
#   ticket_start 领取帽同片（在建=accepted∪building 异票<授权上限，
#   已持票重签豁免）——两处禁漂移。BEGIN IMMEDIATE 写锁内条件写：
#   帽拒=双 INSERT 零行+CAPOK|0——零写零通知（拒签不改票态）。
_capwhere="1=1"
case "$SEAT" in
  Dev|Dev2) case "$S" in
    accepted|building)
      _capwhere="((SELECT COUNT(*) FROM tickets WHERE assignee='$SEAT' AND state IN ('accepted','building') AND ticket != '$T') < COALESCE((SELECT MAX(max_parallel) FROM wip_auth WHERE seat='$SEAT' AND expires_at > julianday('now')),1)) OR (((SELECT state FROM tickets WHERE ticket='$T') IN ('accepted','building')) AND ((SELECT assignee FROM tickets WHERE ticket='$T')='$SEAT'))";;
  esac;;
esac
_wout=$(sqlite3 "$DB" <<SQL
.timeout 10000
.bail on
BEGIN IMMEDIATE;
CREATE TABLE IF NOT EXISTS wip_auth(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  seat TEXT NOT NULL,
  ticket TEXT,
  max_parallel INTEGER NOT NULL,
  expires_at REAL NOT NULL,
  reason TEXT NOT NULL,
  granted_by TEXT NOT NULL,
  created_ts REAL DEFAULT (julianday('now')));
INSERT INTO transitions(ticket,state,seat,sha,note)
SELECT '$T','$S','$SEAT','$SHA','$(printf '%s' "$N" | sed "s/'/''/g")'
WHERE $_capwhere;
INSERT INTO tickets(ticket,state,assignee)
SELECT '$T','$S',NULLIF('$ASN','')
WHERE $_capwhere
ON CONFLICT(ticket) DO UPDATE SET state='$S',assignee=COALESCE(NULLIF('$ASN',''),assignee);
SELECT 'CAPOK|' || CASE WHEN $_capwhere THEN 1 ELSE 0 END;
COMMIT;
SQL
) || { echo "拒签:写事务败(库锁/SQL错——重试或查库)"; exit 1; }
if printf '%s' "$_wout" | grep -qF 'CAPOK|0'; then
  _held=$(sqlite3 "$DB" "SELECT group_concat(ticket||'('||state||')',' ') FROM (SELECT ticket,state FROM tickets WHERE assignee='$SEAT' AND state IN ('accepted','building') AND ticket != '$T' ORDER BY ticket)" 2>/dev/null)
  _cap=$(sqlite3 "$DB" "SELECT COALESCE(MAX(max_parallel),0) FROM wip_auth WHERE seat='$SEAT' AND expires_at > julianday('now')" 2>/dev/null)
  if [ "${_cap:-0}" = "0" ]; then _why="无有效CTO并行授权（wip_auth 未过期行缺席）"; else _why="授权上限 max_parallel=$_cap 在建已满"; fi
  echo "拒签:WIP帽——$T $S 同席在建[${_held:-无}]；$_why（CTO ticket_wip_auth 落账方可并行）"; exit 2
fi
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
    closed)     bash "$SEND" Land "[复审队列]$T施工完待审——$N" >/dev/null 2>&1 ;;
    rejected)
      # O-71120：assignee 空→原施工席(最近 accepted/building/closed 签席)
      #   兜底；同席同注重签=去重不重复踢；自动通知标注防人误判静默
      #   手工补踢（O-70940 实证：自动通知已达 rc=0，Land 误判静默
      #   手工再踢=双投）。
      _tgt="$ASN2"
      [ -n "$_tgt" ] || _tgt=$(sqlite3 "$DB" "SELECT seat FROM transitions WHERE ticket='$T' AND state IN ('accepted','building','closed') ORDER BY id DESC LIMIT 1" 2>/dev/null)
      _nn=$(printf '%s' "$N" | sed "s/'/''/g")
      _dup=$(sqlite3 "$DB" "SELECT COUNT(*) FROM transitions WHERE ticket='$T' AND state='rejected' AND seat='$SEAT' AND note='$_nn' AND id<(SELECT MAX(id) FROM transitions WHERE ticket='$T')" 2>/dev/null)
      if [ "${_dup:-0}" = "0" ] && [ -n "$_tgt" ]; then
        bash "$SEND" "$_tgt" "[驳回返工]$T——$N（自动通知·勿手工重复踢；驳回三件套=本note拒因/证据/期望修向）" >/dev/null 2>&1
      fi;;
    dispatched) if [ -n "$ASN2" ]; then bash "$SEND" "$ASN2" "[新票派达]$T——spec查收,接票签字开工" >/dev/null 2>&1; else for _s in Dev Dev2; do bash "$SEND" "$_s" "[公池新票]$T——先取先得(ticket_start原子领,领到即 yours)" >/dev/null 2>&1; done; fi ;;
  esac
fi
# ══ 写入实证闸(第零条——未验证不得宣称成功;库锁静默败实证2026-12-08)
_v=$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='$T'" 2>/dev/null)
if [ "$_v" != "$S" ]; then echo "✗签字未落账(tickets态=$_v≠$S——库锁/写败)——拒报成功"; exit 1; fi
# ══ 完工即递单(方案2——签名事件驱动):closed落→施工席队列自动呈下一单
#   O-100004 编制§16律二:ticket_done 正径以 O_ST_SKIP_NEXT=1 让位——
#   递单钩由 ticket_done 显式调用(败留可观测错误);本内建钩保留给
#   machine 推签/手工 seat_ticket closed 等旁路,输出落 NLOG 可观测
#   (旧径 >/dev/null 2>&1 全静默——败无迹可查)。
if [ "$S" = closed ] && [ -z "${O_ST_SKIP_NEXT:-}" ]; then
  _cs=$(sqlite3 "$DB" "SELECT COALESCE(assignee,'') FROM tickets WHERE ticket='$T'" 2>/dev/null)
  [ -n "$_cs" ] && bash "$NEXT" "$_cs" >>"${O_ST_NEXTLOG:-/tmp/ticket_next.log}" 2>&1 &
fi
echo "seat_ticket $T→$S 签字落"
