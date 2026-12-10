#!/usr/bin/env bash
# ticket_start_wip_test.sh —— O-99760 WIP硬帽桩测
#   （真 sqlite 临时库+seat_send/ticket_next 桩，真并发抢票，零真账零 tmux）：
#   ⓪两席并发抢同一公池票→恰一席赢(原子领取闸不回归)
#   ①同席第2张 building 原子拒(rc=4,输出在建票+授权面,零写零通知)
#   ②异席不受帽 ③已持票重入豁免(帽满下仍过=幂等不占新位)
#   ④CTO wip_auth 授权放宽至 max_parallel ⑤授权满额再拒
#   ⑥过期授权自动失效 ⑦撤销后回帽 ⑧seat_ticket 直签绕
#   ticket_start 同帽设防(公池预绑 assignee 派发态直签拒)
#   ⑨closed 签不受帽(收口永不被帽锁死) ⑩帽拒后票态零改写
#   ⑪ticket_wip_auth grant/list/revoke 正径+非CTO拒权
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/wipcap-XXXXXX)
trap 'rm -rf "$T"' EXIT
DB="$T/tickets.db"; DOC="$T/tickets.md"
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

sqlite3 "$DB" <<'SQL'
CREATE TABLE tickets(ticket TEXT PRIMARY KEY,title TEXT,spec TEXT,prio INTEGER DEFAULT 2,
  state TEXT NOT NULL DEFAULT 'dispatched',created_ts REAL DEFAULT (julianday('now')),assignee TEXT);
CREATE TABLE transitions(id INTEGER PRIMARY KEY AUTOINCREMENT,ticket TEXT NOT NULL,state TEXT NOT NULL,
  seat TEXT NOT NULL,sha TEXT DEFAULT '',note TEXT DEFAULT '',ts REAL DEFAULT (julianday('now')));
CREATE INDEX tr_ticket ON transitions(ticket,id DESC);
SQL
cat > "$T/seat_send" <<EOF
#!/usr/bin/env bash
printf '%s|%s\n' "\$1" "\$2" >> "$T/sent.log"
EOF
cat > "$T/ticket_next" <<EOF
#!/usr/bin/env bash
printf 'NEXT|%s\n' "\$1" >> "$T/sent.log"
EOF
chmod +x "$T/seat_send" "$T/ticket_next"
: > "$T/sent.log"

export O_TS_DB="$DB" O_TS_ST="$HERE/seat_ticket.sh"
export O_ST_DB="$DB" O_ST_DOC="$DOC" O_ST_SEND="$T/seat_send" O_ST_NEXT="$T/ticket_next"
export O_TA_DB="$DB"

ts() { # ts <SEAT> <ticket> → rc 入 RC + 输出入 OUT
	RC=0
	OUT=$(SEAT_NAME="$1" bash "$HERE/ticket_start.sh" "$2" 2>&1) || RC=$?
}
st() { # st <SEAT> <ticket> <state> → seat_ticket 直签（帽闸直攻面）
	RC=0
	OUT=$(SEAT_NAME="$1" bash "$HERE/seat_ticket.sh" "$2" "$3" "直签测试[$1]" 2>&1) || RC=$?
}
mkt() { sqlite3 "$DB" "INSERT INTO tickets(ticket,state,assignee) VALUES('$1','$2',NULLIF('$3',''))"; }
sqlq() { sqlite3 "$DB" "$1"; }

echo "== ⓪两席并发抢同一公池票=恰一席赢 =="
mkt O-R1 dispatched ""
( SEAT_NAME=Dev  bash "$HERE/ticket_start.sh" O-R1 >"$T/r-dev.out" 2>&1; echo $? >"$T/r-dev.rc" ) &
( SEAT_NAME=Dev2 bash "$HERE/ticket_start.sh" O-R1 >"$T/r-dev2.out" 2>&1; echo $? >"$T/r-dev2.rc" ) &
wait
RDEV=$(cat "$T/r-dev.rc"); RDEV2=$(cat "$T/r-dev2.rc")
WIN=$(sqlq "SELECT assignee FROM tickets WHERE ticket='O-R1'")
LOSE=$([ "$WIN" = "Dev" ] && echo Dev2 || echo Dev)
LRC=$([ "$WIN" = "Dev" ] && echo "$RDEV2" || echo "$RDEV")
[ "$WIN" = "Dev" ] || [ "$WIN" = "Dev2" ] && ok "公池票归一席($WIN)" || bad "公池票无主或双主: assignee=$WIN"
[ "$LRC" = "3" ] && ok "败席 rc=3 拒领" || bad "败席未拒 rc=$LRC"
[ "$(sqlq "SELECT state FROM tickets WHERE ticket='O-R1'")" = "building" ] \
	&& ok "赢家票落 building" || bad "赢家票未落 building"
# 胜者=帽内1张在建;负者=空闲——后续用 $WIN/$LOSE 参数化

echo "== ①同席第2张原子拒(赢家席) =="
mkt O-W2 dispatched ""
B=$(wc -l < "$T/sent.log")
ts "$WIN" O-W2
[ "$RC" = 4 ] && ok "第2张 rc=4" || bad "第2张未拒 rc=$RC out=$OUT"
echo "$OUT" | grep -q 'WIP帽拒领' && echo "$OUT" | grep -q 'O-R1' \
	&& echo "$OUT" | grep -q '无有效CTO并行授权' \
	&& ok "拒输出=在建票+缺授权因" || bad "拒输出缺要素: $OUT"
[ "$(sqlq "SELECT state||'|'||COALESCE(assignee,'-') FROM tickets WHERE ticket='O-W2'")" = "dispatched|-" ] \
	&& [ "$(sqlq "SELECT COUNT(*) FROM transitions WHERE ticket='O-W2'")" = "0" ] \
	&& ok "拒签票态+transitions 零写" || bad "拒签竟留写"
[ "$(wc -l < "$T/sent.log")" = "$B" ] && ok "帽拒零通知" || bad "帽拒发了通知"

echo "== ②异席(负者)不受帽 =="
mkt O-W3 dispatched ""
ts "$LOSE" O-W3
[ "$RC" = 0 ] && [ "$(sqlq "SELECT state FROM tickets WHERE ticket='O-W3'")" = "building" ] \
	&& ok "负者席独立帽内开工" || bad "异席被误帽 rc=$RC out=$OUT"

echo "== ③已持票重入豁免 =="
ts "$WIN" O-R1
[ "$RC" = 0 ] && ok "在建票重入 ticket_start 幂等过" || bad "重入被误帽 rc=$RC out=$OUT"

echo "== ④CTO 授权放宽 max_parallel=2(赢家席) =="
SEAT_NAME=CTO O_TA_DB="$DB" bash "$HERE/ticket_wip_auth.sh" grant "$WIN" 2 1 "联调并行测试" >/dev/null
mkt O-W4 dispatched ""
ts "$WIN" O-W4
[ "$RC" = 0 ] && [ "$(sqlq "SELECT state FROM tickets WHERE ticket='O-W4'")" = "building" ] \
	&& ok "授权内第2张 building 落" || bad "授权内仍拒 rc=$RC out=$OUT"
mkt O-W5 dispatched ""
ts "$WIN" O-W5
[ "$RC" = 4 ] && echo "$OUT" | grep -q 'max_parallel=2' \
	&& ok "授权满额第3张拒(上限2在建已满)" || bad "满额未拒 rc=$RC out=$OUT"

echo "== ⑤过期授权自动失效(负者席) =="
sqlq "INSERT INTO wip_auth(seat,ticket,max_parallel,expires_at,reason,granted_by)
      VALUES('$LOSE',NULL,9,julianday('now')-0.001,'过期测试','CTO')"
mkt O-W6 dispatched ""
ts "$LOSE" O-W6
[ "$RC" = 4 ] && ok "过期授权不命中(负者席仍帽1)" || bad "过期授权竟放行 rc=$RC out=$OUT"

echo "== ⑥撤销授权回帽(赢家席) =="
AUTHID=$(sqlq "SELECT id FROM wip_auth WHERE seat='$WIN' AND max_parallel=2")
SEAT_NAME=CTO O_TA_DB="$DB" bash "$HERE/ticket_wip_auth.sh" revoke "$AUTHID" >/dev/null
mkt O-W7 dispatched ""
ts "$WIN" O-W7
[ "$RC" = 4 ] && ok "撤销后回帽拒" || bad "撤销后仍放行 rc=$RC out=$OUT"

echo "== ⑦帽满下在建票重入仍过(幂等不占新位) =="
ts "$WIN" O-R1
[ "$RC" = 0 ] && ok "帽满重入豁免生效" || bad "帽满重入被误帽 rc=$RC out=$OUT"

echo "== ⑧seat_ticket 直签绕闸同帽设防 =="
mkt O-W8 dispatched "$WIN"   # 公池预绑 assignee 派发态——ticket_start 可绕径
st "$WIN" O-W8 accepted
[ "$RC" = 2 ] && echo "$OUT" | grep -q 'WIP帽' \
	&& ok "预绑票直签 accepted 帽拒" || bad "直签 accepted 竟过 rc=$RC out=$OUT"
st "$WIN" O-W8 building
[ "$RC" = 2 ] && echo "$OUT" | grep -q 'WIP帽' \
	&& ok "直签 building 帽拒" || bad "直签 building 竟过 rc=$RC out=$OUT"
[ "$(sqlq "SELECT state FROM tickets WHERE ticket='O-W8'")" = "dispatched" ] \
	&& ok "直签拒后票态仍 dispatched" || bad "直签拒翻了态"

echo "== ⑨closed 签不受帽 =="
sqlq "UPDATE tickets SET state='closed' WHERE ticket='O-W4'"
st "$WIN" O-W4 closed
[ "$RC" = 0 ] && [ "$(sqlq "SELECT state FROM tickets WHERE ticket='O-W4'")" = "closed" ] \
	&& ok "帽满下 closed 签照落" || bad "closed 被帽误锁 rc=$RC out=$OUT"

echo "== ⑩帽拒后票据面零改写 =="
[ "$(sqlq "SELECT COUNT(*) FROM transitions WHERE ticket='O-W5'")" = "0" ] \
	&& [ "$(sqlq "SELECT state FROM tickets WHERE ticket='O-W5'")" = "dispatched" ] \
	&& ok "帽拒票 transitions+tickets 双零写" || bad "帽拒留了写"

echo "== ⑪ticket_wip_auth 正径 =="
RC=0; SEAT_NAME=Dev O_TA_DB="$DB" bash "$HERE/ticket_wip_auth.sh" grant Dev 2 1 "x" >/dev/null 2>&1 || RC=$?
[ "$RC" = 2 ] && ok "非CTO grant 拒权" || bad "非CTO竟授权 rc=$RC"
SEAT_NAME=CTO O_TA_DB="$DB" bash "$HERE/ticket_wip_auth.sh" grant "$WIN" 2 1 "复授权" >"$T/g.log" 2>&1
GID=$(sqlq "SELECT MAX(id) FROM wip_auth")
SEAT_NAME=CTO O_TA_DB="$DB" bash "$HERE/ticket_wip_auth.sh" list "$WIN" | grep -q "max_parallel" \
	&& ok "list 载授权行" || bad "list 空"
SEAT_NAME=CTO O_TA_DB="$DB" bash "$HERE/ticket_wip_auth.sh" revoke "$GID" >/dev/null
[ "$(sqlq "SELECT COUNT(*) FROM wip_auth WHERE id=$GID")" = "0" ] && ok "revoke 落删" || bad "revoke 未删"

echo
echo "PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
