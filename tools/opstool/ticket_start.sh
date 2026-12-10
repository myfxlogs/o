#!/bin/bash
# ticket_start.sh —— 施工席开工正径:签字+开工一个动作(§13)
# 用法: SEAT_NAME=Dev ticket_start.sh <票号>
# O-99760 WIP硬帽:同席 active building(accepted∪building 态)默认≤1——
#   原子领取 UPDATE 的 WHERE 内嵌帽检（BEGIN IMMEDIATE 写锁内同事务
#   判定，禁先读再写 TOCTOU）；CTO 书面并行授权=wip_auth 表未过期行
#   （max_parallel 上限，expires_at=julianday 过期自动失效零清理）。
#   accepted 非豁免口——两签合一受帽约束；Land/reviewing 不占建位。
set -euo pipefail
T="$1"; SEAT="${SEAT_NAME:-}"
[ -n "$SEAT" ] || { echo "SEAT_NAME未设"; exit 2; }
DB="${O_TS_DB:-/opt/o-research/share/tickets.db}"
ST="${O_TS_ST:-/opt/o-research/bin/seat_ticket.sh}"
# ══ 原子领取闸(2026-12-09双席撞车实证):UPDATE...WHERE原子性=唯一排他锚
# 先读态速拒(友好提示),再原子绑定(并发安全),绑定败=他席已领
_cur=$(sqlite3 -separator '|' "$DB" "SELECT state,COALESCE(assignee,'') FROM tickets WHERE ticket='$T'" 2>/dev/null)
_st="${_cur%%|*}"; _asn="${_cur##*|}"
case "$_st" in
  accepted|building|closed|reviewing|landed|deployed)
    [ "$_asn" = "$SEAT" ] || { echo "✗拒领:$T已有主($_asn,$_st)——撞车防闸"; exit 3; };;
esac
[ -n "$_asn" ] && [ "$_asn" != "$SEAT" ] && { echo "✗拒领:$T指派$_asn非你——认领越权"; exit 3; }
# ══ O-99760 原子领取+WIP帽同事务:BEGIN IMMEDIATE 写锁内 UPDATE...WHERE
#   帽检=在建数(accepted∪building,异票)<有效授权上限(无授权=1)；
#   已持票重签豁免(state∈accepted∪building∧assignee=本席=幂等重入不占新位)。
#   changes()=0 分流:他席占位→撞车拒;本席帽满→WIP拒(输出在建票+授权面)。
_out=$(sqlite3 "$DB" <<SQL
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
UPDATE tickets SET assignee='$SEAT' WHERE ticket='$T'
  AND (assignee='' OR assignee IS NULL OR assignee='$SEAT')
  AND (((SELECT COUNT(*) FROM tickets WHERE assignee='$SEAT'
        AND state IN ('accepted','building') AND ticket != '$T')
       < COALESCE((SELECT MAX(max_parallel) FROM wip_auth
        WHERE seat='$SEAT' AND expires_at > julianday('now')), 1))
       OR ((state IN ('accepted','building')) AND (assignee='$SEAT')));
SELECT changes();
COMMIT;
SQL
) || { echo "✗原子领取事务败:$T(库锁/SQL错——重试或查库)"; exit 3; }
_n=$(printf '%s' "$_out" | tail -n1 | tr -d '[:space:]')
if [ "$_n" != "1" ]; then
  _asn2=$(sqlite3 "$DB" "SELECT COALESCE(assignee,'') FROM tickets WHERE ticket='$T'" 2>/dev/null)
  if [ -n "$_asn2" ] && [ "$_asn2" != "$SEAT" ]; then
    echo "✗原子领取败:$T被他席先领(并发撞车防闸生效)"; exit 3
  fi
  _held=$(sqlite3 "$DB" "SELECT group_concat(ticket||'('||state||')',' ') FROM (SELECT ticket,state FROM tickets WHERE assignee='$SEAT' AND state IN ('accepted','building') ORDER BY ticket)" 2>/dev/null)
  _cap=$(sqlite3 "$DB" "SELECT COALESCE(MAX(max_parallel),0) FROM wip_auth WHERE seat='$SEAT' AND expires_at > julianday('now')" 2>/dev/null)
  if [ "${_cap:-0}" = "0" ]; then
    _why="无有效CTO并行授权（wip_auth 未过期行缺席——须 CTO ticket_wip_auth 落账）"
  else
    _why="授权上限 max_parallel=$_cap 在建已满"
  fi
  echo "✗WIP帽拒领:$T——同席在建[${_held:-无}]；$_why"
  exit 4
fi
# 矩阵闸内部会验;accepted+building两签合一——开工即施工中,无中间态
bash "$ST" "$T" accepted "接票开工[$SEAT]" >/dev/null
bash "$ST" "$T" building "施工中[$SEAT]" >/dev/null
echo "✓ $T 签字落(accepted+building)——开工正径讫,spec在/opt/o-research/prompts/ 或派单消息"
