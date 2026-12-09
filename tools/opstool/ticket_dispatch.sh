#!/bin/bash
# ticket_dispatch.sh —— COS派票正径:立案+签字+派达一个动作(§13)
# 用法: SEAT_NAME=COS ticket_dispatch.sh <票号> <席> <标题> [prio] [spec路径]
# 治COS缝隙:派票不签=票无人领还无账——签字焊进派票动作
set -euo pipefail
T="$1"; ASN="$2"; TITLE="${3:-}"; PRIO="${4:-P2}"; SPEC="${5:-}"
SEAT="${SEAT_NAME:-}"
[ "$SEAT" = COS ] || { echo "派票=COS专权(矩阵闸);SEAT_NAME=$SEAT"; exit 2; }
[ -n "$T" ] && [ -n "$ASN" ] || { echo "用法: ticket_dispatch.sh <票> <席> <标题> [prio] [spec]"; exit 2; }
# ①立案入册(标题/优先级/spec落tickets表)
sqlite3 /opt/o-research/share/tickets.db "
INSERT INTO tickets(ticket,state,title,prio,assignee) VALUES('$T','open','$(printf '%s' "$TITLE" | sed "s/'/''/g")','$PRIO','$ASN')
ON CONFLICT(ticket) DO UPDATE SET title=excluded.title,prio=excluded.prio,assignee=excluded.assignee" 2>&1 | head -1
# ②签字dispatched(矩阵闸验+assignee入档+自动踢被派席)
ASSIGNEE="$ASN" bash /opt/o-research/bin/seat_ticket.sh "$T" dispatched "派$ASN——$TITLE${SPEC:+ spec=$SPEC}[COS]" >/dev/null
echo "✓ $T 派讫——立案+签字+${ASN}已自动收派达通知"
