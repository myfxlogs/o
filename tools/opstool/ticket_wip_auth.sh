#!/bin/bash
# ticket_wip_auth.sh —— CTO并行授权落账正径(O-99760 WIP硬帽例外件)
# 用法:
#   SEAT_NAME=CTO ticket_wip_auth.sh grant <seat> <max_parallel> <ttl_hours> <reason> [ticket]
#   SEAT_NAME=CTO ticket_wip_auth.sh list [seat]
#   SEAT_NAME=CTO ticket_wip_auth.sh revoke <id>
# 授权=书面例外:seat 在建帽放宽至 max_parallel,expires_at=julianday
# 过期自动失效(零清理件——过期行自然不命中帽检 MAX 聚合)。
# 判定消费面=ticket_start.sh 领取帽 + seat_ticket.sh 签字帽(同 SQL 片)。
set -euo pipefail
DB="${O_TA_DB:-/opt/o-research/share/tickets.db}"
SEAT="${SEAT_NAME:-}"
[ "$SEAT" = "CTO" ] || { echo "并行授权=CTO专权(书面例外)"; exit 2; }
_ddl="CREATE TABLE IF NOT EXISTS wip_auth(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  seat TEXT NOT NULL,
  ticket TEXT,
  max_parallel INTEGER NOT NULL,
  expires_at REAL NOT NULL,
  reason TEXT NOT NULL,
  granted_by TEXT NOT NULL,
  created_ts REAL DEFAULT (julianday('now')))"
_cmd="${1:-}"
case "$_cmd" in
  grant)
    _seat="${2:-}"; _mp="${3:-}"; _ttl="${4:-}"; _reason="${5:-}"; _tk="${6:-}"
    [ -n "$_seat" ] && [ -n "$_mp" ] && [ -n "$_ttl" ] && [ -n "$_reason" ] \
      || { echo "用法: grant <seat> <max_parallel> <ttl_hours> <reason> [ticket]"; exit 2; }
    case "$_mp" in ''|*[!0-9]*) echo "max_parallel 须正整数"; exit 2;; esac
    [ "$_mp" -ge 1 ] && [ "$_mp" -le 8 ] || { echo "max_parallel 越界(1..8)"; exit 2; }
    case "$_ttl" in ''|*[!0-9.]*) echo "ttl_hours 须正数(小时)"; exit 2;; esac
    sqlite3 "$DB" "$_ddl"
    sqlite3 "$DB" "INSERT INTO wip_auth(seat,ticket,max_parallel,expires_at,reason,granted_by)
      VALUES('$_seat',NULLIF('$_tk',''),$_mp,julianday('now')+'$_ttl'/24.0,
      '$(printf '%s' "$_reason" | sed "s/'/''/g")','$SEAT')"
    _id=$(sqlite3 "$DB" "SELECT last_insert_rowid()")
    echo "✓ 并行授权落账 #$_id: seat=$_seat max_parallel=$_mp ttl=${_ttl}h ticket=${_tk:-*} reason=$_reason"
    ;;
  list)
    _seat="${2:-}"
    sqlite3 "$DB" "$_ddl"
    sqlite3 -header -column "$DB" "SELECT id,seat,ticket,max_parallel,
      datetime((expires_at-2440587.5)*86400,'unixepoch','+8 hours') AS expires_cst,granted_by,substr(reason,1,50) AS reason
      FROM wip_auth WHERE expires_at > julianday('now') ${_seat:+AND seat='$_seat'} ORDER BY id DESC" \
      || echo "(wip_auth 空/未建——首张授权经 grant 自建表)"
    ;;
  revoke)
    _id="${2:-}"
    [ -n "$_id" ] || { echo "用法: revoke <id>"; exit 2; }
    sqlite3 "$DB" "$_ddl"
    _n=$(sqlite3 "$DB" "DELETE FROM wip_auth WHERE id=$_id; SELECT changes()")
    [ "$_n" = "1" ] || { echo "✗授权 #$_id 不存在"; exit 3; }
    echo "✓ 授权 #$_id 已撤"
    ;;
  *)
    echo "用法: grant|list|revoke —— 见头部注释"; exit 2;;
esac
