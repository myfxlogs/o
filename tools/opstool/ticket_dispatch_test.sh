#!/usr/bin/env bash
# ticket_dispatch_test.sh —— O-99329 CTO派票正径桩测（真 sqlite 临时库+
# seat_ticket 桩，零真账零 tmux）：
#   ①非CTO(COS/Dev)调用拒签rc=2零写零delegated ②CTO放行=立案INSERT+
#   seat_ticket delegated dispatched签(note载[CTO])+assignee入档
#   ③缺参用法rc=2
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/td-dispatch-XXXXXX)
trap 'rm -rf "$T"' EXIT
DB="$T/tickets.db"
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

sqlite3 "$DB" <<'SQL'
CREATE TABLE tickets(ticket TEXT PRIMARY KEY,title TEXT,spec TEXT,prio INTEGER DEFAULT 2,
  state TEXT NOT NULL DEFAULT 'dispatched',created_ts REAL DEFAULT (julianday('now')),assignee TEXT);
CREATE TABLE transitions(id INTEGER PRIMARY KEY AUTOINCREMENT,ticket TEXT NOT NULL,state TEXT NOT NULL,
  seat TEXT NOT NULL,sha TEXT DEFAULT '',note TEXT DEFAULT '',ts REAL DEFAULT (julianday('now')));
SQL
cat > "$T/stub_st.sh" <<EOF
#!/usr/bin/env bash
printf 'STUB|SEAT=%s|ARGS=%s\n' "\${SEAT_NAME:-}" "\$*" >> "$T/st_calls.log"
EOF
chmod +x "$T/stub_st.sh"

echo "== ①非CTO拒签 =="
for badseat in COS Dev Dev2 Devin Land machine; do
  RC=0
  SEAT_NAME="$badseat" O_TD_DB="$DB" O_TD_ST="$T/stub_st.sh" \
    bash "$HERE/ticket_dispatch.sh" O-TD9 Dev "越权派票" >/dev/null 2>&1 || RC=$?
  [ "$RC" = 2 ] && ok "$badseat 拒签 rc=2" || bad "$badseat rc=$RC 期望2"
done
[ "$(sqlite3 "$DB" "SELECT COUNT(*) FROM tickets")" = "0" ] \
  && ok "拒签零立案写" || bad "拒签竟写 tickets"
[ ! -f "$T/st_calls.log" ] && ok "拒签零 delegated 签字" || bad "拒签竟调 seat_ticket"

echo "== ②CTO 放行正径 =="
RC=0
SEAT_NAME=CTO O_TD_DB="$DB" O_TD_ST="$T/stub_st.sh" \
  bash "$HERE/ticket_dispatch.sh" O-TD1 Dev2 "CTO测试票" P1 "/tmp/spec.md" >/dev/null 2>&1 || RC=$?
[ "$RC" = 0 ] && ok "CTO dispatch→Dev2 rc=0" || bad "CTO dispatch rc=$RC"
[ "$(sqlite3 "$DB" "SELECT assignee||'|'||state||'|'||prio FROM tickets WHERE ticket='O-TD1'")" = "Dev2|open|P1" ] \
  && ok "立案行 assignee=Dev2/state/prio 落账" || bad "立案行缺/错"
grep -q 'STUB|SEAT=CTO|ARGS=O-TD1 dispatched 派Dev2——CTO测试票 spec=/tmp/spec.md\[CTO\]' "$T/st_calls.log" \
  && ok "delegated dispatched 签+note载[CTO]" || bad "delegated 签缺/错: $(cat "$T/st_calls.log" 2>/dev/null)"

echo "== ③缺参用法 =="
RC=0
SEAT_NAME=CTO O_TD_DB="$DB" O_TD_ST="$T/stub_st.sh" \
  bash "$HERE/ticket_dispatch.sh" >/dev/null 2>&1 || RC=$?
[ "$RC" = 2 ] && ok "零参用法 rc=2" || bad "零参 rc=$RC"

echo "──────────────────────────"
echo "ticket_dispatch_test: PASS=$PASS FAIL=$FAILN"
[ $FAILN -eq 0 ]
