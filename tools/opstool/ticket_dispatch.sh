#!/bin/bash
# ticket_dispatch.sh —— CTO派票正径:立案+签字+派达一个动作(§13)
# 用法: SEAT_NAME=CTO ticket_dispatch.sh <票号> <席> <标题> [prio] [spec路径]
# 治派票缝隙:派票不签=票无人领还无账——签字焊进派票动作
# 编制令2026-12-09：派票/废票签字归CTO（工程运营），COS只留资金/方向裁决
set -euo pipefail
T="${1:-}"; ASN="${2:-}"; TITLE="${3:-}"; PRIO="${4:-P2}"; SPEC="${5:-}"
SEAT="${SEAT_NAME:-}"
DB="${O_TD_DB:-/opt/o-research/share/tickets.db}"
ST="${O_TD_ST:-/opt/o-research/bin/seat_ticket.sh}"
[ "$SEAT" = CTO ] || { echo "派票=CTO专权(矩阵闸);SEAT_NAME=$SEAT"; exit 2; }
[ -n "$T" ] && [ -n "$ASN" ] || { echo "用法: ticket_dispatch.sh <票号> <席> <标题> [prio] [spec]"; exit 2; }
# ①立案入册(标题/优先级/spec落tickets表)
sqlite3 "$DB" "
INSERT INTO tickets(ticket,state,title,prio,assignee) VALUES('$T','open','$(printf '%s' "$TITLE" | sed "s/'/''/g")','$PRIO','$ASN')
ON CONFLICT(ticket) DO UPDATE SET title=excluded.title,prio=excluded.prio,assignee=excluded.assignee" 2>&1 | head -1
# ②签字dispatched(矩阵闸验+assignee入档+自动踢被派席)
ASSIGNEE="$ASN" bash "$ST" "$T" dispatched "派$ASN——$TITLE${SPEC:+ spec=$SPEC}[CTO]" >/dev/null
echo "✓ $T 派讫——立案+签字+${ASN}已自动收派达通知"
