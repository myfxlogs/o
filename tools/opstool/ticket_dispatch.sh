#!/bin/bash
# ticket_dispatch.sh —— CTO派票正径:立案+签字+派达一个动作(§13)
# 用法: SEAT_NAME=CTO ticket_dispatch.sh <票号> <席|pool|公池> <标题> [prio] [spec路径]
# 治派票缝隙:派票不签=票无人领还无账——签字焊进派票动作
# 编制令2026-12-09：派票/废票签字归CTO（工程运营），COS只留资金/方向裁决
# O-100004 编制§16律一:默认公池——pool形 assignee=NULL 入册,seat_ticket
#   dispatched 签字时 ASN 空→广播 Dev/Dev2「先取先得」,ticket_start 原子
#   领取闸排他(闸语义不动);绑席=例外须 note 写明连续性理由。
# O-68300 件A闸/intake_freeze消费面:派票=新工进水口,冻结期停派；
#   闸态读径败=fail-closed(防背压静默失效),唯一放行=业主放行行新于freeze。
set -euo pipefail
T="${1:-}"; ASN="${2:-}"; TITLE="${3:-}"; PRIO="${4:-P2}"; SPEC="${5:-}"
SEAT="${SEAT_NAME:-}"
DB="${O_TD_DB:-/opt/o-research/share/tickets.db}"
ST="${O_TD_ST:-/opt/o-research/bin/seat_ticket.sh}"
IFG="${O_TD_INTAKE_GATE:-$(cd "$(dirname "$0")" && pwd)/intake_freeze_gate.sh}"
[ "$SEAT" = CTO ] || { echo "派票=CTO专权(矩阵闸);SEAT_NAME=$SEAT"; exit 2; }
[ -n "$T" ] && [ -n "$ASN" ] || { echo "用法: ticket_dispatch.sh <票号> <席|pool> <标题> [prio] [spec]"; exit 2; }
[ -f "$IFG" ] || { echo "✗intake_freeze闸件缺席($IFG)——fail-closed停派"; exit 1; }
_ifg_rc=0
_ifg_out=$(bash "$IFG" 2>&1) || _ifg_rc=$?
case "$_ifg_rc" in
  0) ;;
  4) echo "✗intake_freeze背压冻结——停派新件（O-68300 件A闸）" >&2
     [ -n "$_ifg_out" ] && echo "$_ifg_out" >&2
     exit 4;;
  *) echo "✗intake_freeze态读败——fail-closed停派（防背压闸静默失效）" >&2
     [ -n "$_ifg_out" ] && echo "$_ifg_out" >&2
     exit 1;;
esac
# pool 形:assignee=NULL(广播径)——重派 pool=显式释放回公池(ON CONFLICT 清绑)
case "$ASN" in
  pool|公池) _asn_sql="NULL"; _asn_env=""; _note_tgt="公池";;
  *)         _asn_sql="'$(printf '%s' "$ASN" | sed "s/'/''/g")'"; _asn_env="$ASN"; _note_tgt="$ASN";;
esac
# ①立案入册(标题/优先级/spec落tickets表)
sqlite3 "$DB" "
INSERT INTO tickets(ticket,state,title,prio,assignee) VALUES('$T','open','$(printf '%s' "$TITLE" | sed "s/'/''/g")','$PRIO',$_asn_sql)
ON CONFLICT(ticket) DO UPDATE SET title=excluded.title,prio=excluded.prio,assignee=excluded.assignee" 2>&1 | head -1
# ②签字dispatched(矩阵闸验+assignee入档+自动踢被派席/公池广播)
ASSIGNEE="$_asn_env" bash "$ST" "$T" dispatched "派$_note_tgt——$TITLE${SPEC:+ spec=$SPEC}[CTO]" >/dev/null
echo "✓ $T 派讫——立案+签字+$( [ -n "$_asn_env" ] && echo "${ASN}已自动收派达通知" || echo "公池已广播Dev/Dev2先取先得" )"
