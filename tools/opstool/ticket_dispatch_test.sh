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
printf 'STUB|SEAT=%s|ASN=%s|ARGS=%s\n' "\${SEAT_NAME:-}" "\${ASSIGNEE:-<unset>}" "\$*" >> "$T/st_calls.log"
EOF
chmod +x "$T/stub_st.sh"
cat > "$T/gate_clear.sh" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
cat > "$T/gate_frozen.sh" <<'EOF'
#!/usr/bin/env bash
echo 'intake_freeze_gate: 冻结中桩' >&2
exit 4
EOF
cat > "$T/gate_fail.sh" <<'EOF'
#!/usr/bin/env bash
echo 'intake_freeze_gate: 读败桩' >&2
exit 1
EOF
chmod +x "$T/gate_clear.sh" "$T/gate_frozen.sh" "$T/gate_fail.sh"
export O_TD_INTAKE_GATE="$T/gate_clear.sh"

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
grep -q 'STUB|SEAT=CTO|ASN=Dev2|ARGS=O-TD1 dispatched 派Dev2——CTO测试票 spec=/tmp/spec.md\[CTO\]' "$T/st_calls.log" \
  && ok "delegated dispatched 签+note载[CTO]" || bad "delegated 签缺/错: $(cat "$T/st_calls.log" 2>/dev/null)"

echo "== ③缺参用法 =="
RC=0
SEAT_NAME=CTO O_TD_DB="$DB" O_TD_ST="$T/stub_st.sh" \
  bash "$HERE/ticket_dispatch.sh" >/dev/null 2>&1 || RC=$?
[ "$RC" = 2 ] && ok "零参用法 rc=2" || bad "零参 rc=$RC"

echo "== ④pool 派单=assignee NULL+广播签(O-100004 §16律一) =="
RC=0
SEAT_NAME=CTO O_TD_DB="$DB" O_TD_ST="$T/stub_st.sh" \
  bash "$HERE/ticket_dispatch.sh" O-TD2 pool "公池测试票" P1 "/tmp/spec2.md" >/dev/null 2>&1 || RC=$?
[ "$RC" = 0 ] && ok "pool dispatch rc=0" || bad "pool dispatch rc=$RC"
_A=$(sqlite3 "$DB" "SELECT COALESCE(assignee,'<NULL>')||'|'||state||'|'||prio FROM tickets WHERE ticket='O-TD2'")
[ "$_A" = "<NULL>|open|P1" ] && ok "pool 立案行 assignee=NULL" || bad "pool assignee 非空: $_A"
grep -q 'STUB|SEAT=CTO|ASN=<unset>|ARGS=O-TD2 dispatched 派公池——公池测试票 spec=/tmp/spec2.md\[CTO\]' "$T/st_calls.log" \
  && ok "pool 签 ASSIGNEE 空+note载公池(广播径)" || bad "pool 签缺/错: $(cat "$T/st_calls.log")"

echo "== ⑤pool 重派=显式释放回公池清绑 =="
sqlite3 "$DB" "INSERT INTO tickets(ticket,state,title,prio,assignee) VALUES('O-TD3','building','占用票',1,'Dev2')"
: > "$T/st_calls.log"
RC=0
SEAT_NAME=CTO O_TD_DB="$DB" O_TD_ST="$T/stub_st.sh" \
  bash "$HERE/ticket_dispatch.sh" O-TD3 pool "释放回池" >/dev/null 2>&1 || RC=$?
[ "$RC" = 0 ] && ok "pool 重派 rc=0" || bad "pool 重派 rc=$RC"
_A=$(sqlite3 "$DB" "SELECT COALESCE(assignee,'<NULL>') FROM tickets WHERE ticket='O-TD3'")
[ "$_A" = "<NULL>" ] && ok "重派 pool 清绑 assignee=NULL" || bad "重派未清绑: $_A"

echo "== ⑥绑席重派不误清(回归) =="
sqlite3 "$DB" "UPDATE tickets SET assignee='Dev2' WHERE ticket='O-TD2'"
: > "$T/st_calls.log"
RC=0
SEAT_NAME=CTO O_TD_DB="$DB" O_TD_ST="$T/stub_st.sh" \
  bash "$HERE/ticket_dispatch.sh" O-TD2 Dev "改派Dev" >/dev/null 2>&1 || RC=$?
[ "$(sqlite3 "$DB" "SELECT assignee FROM tickets WHERE ticket='O-TD2'")" = "Dev" ] \
  && ok "绑席重派 assignee=Dev" || bad "绑席重派 assignee 漂"
grep -q 'ASN=Dev|ARGS=O-TD2 dispatched 派Dev——改派Dev\[CTO\]' "$T/st_calls.log" \
  && ok "绑席签 ASSIGNEE=Dev" || bad "绑席签缺"

echo "== ⑦intake_freeze冻结=派票拒且零写(O-68300件A闸) =="
: > "$T/st_calls.log"
RC=0
SEAT_NAME=CTO O_TD_DB="$DB" O_TD_ST="$T/stub_st.sh" O_TD_INTAKE_GATE="$T/gate_frozen.sh"   bash "$HERE/ticket_dispatch.sh" O-TD4 pool "冻结期新票" >/dev/null 2>"$T/frozen.err" || RC=$?
[ "$RC" = 4 ] && ok "冻结 rc=4" || bad "冻结 rc=$RC 期望4"
[ "$(sqlite3 "$DB" "SELECT COUNT(*) FROM tickets WHERE ticket='O-TD4'")" = "0" ]   && ok "冻结零立案写" || bad "冻结竟写 tickets"
[ ! -s "$T/st_calls.log" ] && ok "冻结零签字" || bad "冻结竟调 seat_ticket"
grep -q 'intake_freeze背压冻结' "$T/frozen.err" && ok "冻结拒因可读" || bad "冻结拒因缺: $(cat "$T/frozen.err")"

echo "== ⑧闸态读败=fail-closed拒派 =="
: > "$T/st_calls.log"
RC=0
SEAT_NAME=CTO O_TD_DB="$DB" O_TD_ST="$T/stub_st.sh" O_TD_INTAKE_GATE="$T/gate_fail.sh"   bash "$HERE/ticket_dispatch.sh" O-TD5 pool "闸败新票" >/dev/null 2>"$T/gatefail.err" || RC=$?
[ "$RC" = 1 ] && ok "闸读败 rc=1" || bad "闸读败 rc=$RC 期望1"
[ "$(sqlite3 "$DB" "SELECT COUNT(*) FROM tickets WHERE ticket='O-TD5'")" = "0" ]   && ok "闸读败零立案写" || bad "闸读败竟写 tickets"
[ ! -s "$T/st_calls.log" ] && ok "闸读败零签字" || bad "闸读败竟调 seat_ticket"
grep -q 'fail-closed' "$T/gatefail.err" && ok "闸读败拒因载fail-closed" || bad "闸读败拒因缺"

echo "──────────────────────────"
echo "ticket_dispatch_test: PASS=$PASS FAIL=$FAILN"
[ $FAILN -eq 0 ]
