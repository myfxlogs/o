#!/bin/bash
# ticket_start.sh —— 施工席开工正径:签字+开工一个动作(§13)
# 用法: SEAT_NAME=Dev ticket_start.sh <票号>
set -euo pipefail
T="$1"; SEAT="${SEAT_NAME:-}"
[ -n "$SEAT" ] || { echo "SEAT_NAME未设"; exit 2; }
DB=/opt/o-research/share/tickets.db
# ══ 原子领取闸(2026-12-09双席撞车实证):UPDATE...WHERE原子性=唯一排他锚
# 先读态速拒(友好提示),再原子绑定(并发安全),绑定败=他席已领
_cur=$(sqlite3 -separator '|' "$DB" "SELECT state,COALESCE(assignee,'') FROM tickets WHERE ticket='$T'" 2>/dev/null)
_st="${_cur%%|*}"; _asn="${_cur##*|}"
case "$_st" in
  accepted|building|closed|reviewing|landed|deployed)
    [ "$_asn" = "$SEAT" ] || { echo "✗拒领:$T已有主($_asn,$_st)——撞车防闸"; exit 3; };;
esac
[ -n "$_asn" ] && [ "$_asn" != "$SEAT" ] && { echo "✗拒领:$T指派$_asn非你——认领越权"; exit 3; }
_n=$(sqlite3 "$DB" "UPDATE tickets SET assignee='$SEAT' WHERE ticket='$T' AND (assignee='' OR assignee IS NULL OR assignee='$SEAT'); SELECT changes()")
[ "$_n" = 1 ] || { echo "✗原子领取败:$T被他席先领(并发撞车防闸生效)"; exit 3; }
# 矩阵闸内部会验;accepted+building两签合一——开工即施工中,无中间态
bash /opt/o-research/bin/seat_ticket.sh "$T" accepted "接票开工[$SEAT]" >/dev/null
bash /opt/o-research/bin/seat_ticket.sh "$T" building "施工中[$SEAT]" >/dev/null
echo "✓ $T 签字落(accepted+building)——开工正径讫,spec在/opt/o-research/prompts/ 或派单消息"
