#!/usr/bin/env bash
# seat_ticket_reject_test.sh —— O-71120 rejected 自动通知加固桩测
#   （真 sqlite 临时库+seat_send/ticket_next 桩，零真账零 tmux）：
#   ①assignee 在册→通知 assignee（内容载 note+勿重复踢标注）
#   ②assignee 空→原施工席（最近 accepted/building/closed 签席）兜底
#   ③同席同注重签=去重不重复踢 ④异注重签=新一轮照踢
#   ⑤closed 语义不回归（复审队列通知+ticket_next 触发）
#   ⑥deployed 终态回退闸前置拒（零写零通知）⑦landed→accepted 回退拒
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/st-reject-XXXXXX)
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

st() { # st <SEAT_NAME> <args...> → rc 入 RC
	RC=0
	SEAT_NAME="$1" O_ST_DB="$DB" O_ST_DOC="$DOC" O_ST_SEND="$T/seat_send" \
		O_ST_NEXT="$T/ticket_next" \
		bash "$HERE/seat_ticket.sh" "${@:2}" >/dev/null 2>&1 || RC=$?
}
mkt() { # mkt <ticket> <state> <assignee> —— 直插票行
	sqlite3 "$DB" "INSERT INTO tickets(ticket,state,assignee) VALUES('$1','$2',NULLIF('$3',''))"
}
mtr() { # mtr <ticket> <state> <seat> <note> —— 直插签字行（历史件）
	sqlite3 "$DB" "INSERT INTO transitions(ticket,state,seat,note) VALUES('$1','$2','$3','$4')"
}
sent_n() { grep -c "$1" "$T/sent.log" 2>/dev/null || true; } # tolerate: grep -c 零命中 rc=1——计数面非闸

echo "== ①assignee 在册→驳回通知 assignee =="
mkt O-T1 building Dev
mtr O-T1 dispatched COS "派Dev"
mtr O-T1 accepted Dev "接票"
mtr O-T1 building Dev "施工"
st Land O-T1 rejected "拒因X+证据Y+期望Z[Land]"
[ "$RC" = 0 ] && ok "签字 rc=0" || bad "签字 rc=$RC"
grep -q '^Dev|\[驳回返工\]O-T1——拒因X+证据Y+期望Z' "$T/sent.log" \
	&& ok "通知达 assignee=Dev 载三件套 note" || bad "通知缺/误投: $(cat "$T/sent.log")"
grep -q '勿手工重复踢' "$T/sent.log" && ok "载自动通知勿重复踢标注" || bad "缺防重标注"
[ "$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='O-T1'")" = "rejected" ] \
	&& ok "票态落 rejected" || bad "票态未翻"

echo "== ②assignee 空→原施工席兜底 =="
# Devin 行=迁移期历史签字事实（O-99387 正名后在册旧签仍须可兜底——
#   兜底机制按 transitions.seat 原样回读，与席位册正名无关）
mkt O-T2 building ""
mtr O-T2 accepted Devin "接票"
mtr O-T2 building Devin "施工"
st Land O-T2 rejected "驳回note-B[Land]"
grep -q '^Devin|\[驳回返工\]O-T2' "$T/sent.log" \
	&& ok "assignee 空兜底通知原施工席 Devin(历史签)" || bad "兜底失败: $(cat "$T/sent.log")"

echo "== ③同席同注重签=去重 =="
B=$(sent_n 'O-T1')
st Land O-T1 rejected "拒因X+证据Y+期望Z[Land]"
[ "$(sent_n 'O-T1')" = "$B" ] && ok "同签重签零新通知" || bad "重签重复踢"

echo "== ④异注重签=新一轮照踢 =="
st Land O-T1 rejected "新一轮驳回note-C[Land]"
[ "$(sent_n 'O-T1')" = "$((B+1))" ] && ok "异注重签照踢" || bad "异注重签被误去重"

echo "== ⑤closed 语义不回归 =="
mkt O-T3 building Dev
st Dev O-T3 closed "收口sha=abc lane=direct[Dev]" deadbeef
sleep 0.5 # ticket_next 为 & 后台件——验 NEXT 落账前让位
[ "$RC" = 0 ] && ok "closed 签字 rc=0" || bad "closed rc=$RC"
grep -q '^Land|\[复审队列\]O-T3' "$T/sent.log" && ok "复审队列通知照发" || bad "closed 通知回归"
grep -q '^NEXT|Dev' "$T/sent.log" && ok "ticket_next 触发照走" || bad "ticket_next 未触发"

echo "== ⑥deployed 终态回退闸前置 =="
mkt O-T4 deployed Dev
mtr O-T4 landed Land "验收"
B=$(sent_n 'O-T4')
st Land O-T4 rejected "回退尝试[Land]"
[ "$RC" = 2 ] && ok "deployed→rejected 拒 rc=2" || bad "终态回退未拒 rc=$RC"
[ "$(sent_n 'O-T4')" = "$B" ] && ok "拒签零通知" || bad "拒签竟通知"
[ "$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='O-T4'")" = "deployed" ] \
	&& ok "终态未被翻" || bad "终态被回退翻写"
[ "$(sqlite3 "$DB" "SELECT COUNT(*) FROM transitions WHERE ticket='O-T4' AND state='rejected'")" = "0" ] \
	&& ok "拒签零 transitions 写" || bad "拒签留了 transitions 行"

echo "== ⑦landed→accepted 回退拒 =="
mkt O-T5 landed Dev
B=$(sent_n 'O-T5')
st Dev O-T5 accepted "回退尝试[Dev]"
[ "$RC" = 2 ] && ok "landed→accepted 拒 rc=2" || bad "近终态回退未拒 rc=$RC"

echo "== ⑧CTO dispatched/dropped 正径放行（编制令 O-99329）=="
mkt O-T6 open CTO
st CTO O-T6 dispatched "派Dev2——测试票[CTO]"
[ "$RC" = 0 ] && [ "$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='O-T6'")" = "dispatched" ] \
	&& ok "CTO dispatched 签字落" || bad "CTO dispatched rc=$RC"
st CTO O-T6 dropped "废票——测试[CTO]"
[ "$RC" = 0 ] && [ "$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='O-T6'")" = "dropped" ] \
	&& ok "CTO dropped 签字落" || bad "CTO dropped rc=$RC"

echo "== ⑨CTO 越权签拒（accepted/building/closed/reviewing）=="
mkt O-T7 building CTO
for s in accepted building closed reviewing rejected landed deployed; do
	st CTO O-T7 "$s" "越权尝试[CTO]"
	[ "$RC" = 2 ] && ok "CTO $s 拒 rc=2" || bad "CTO $s 未拒 rc=$RC"
done
[ "$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='O-T7'")" = "building" ] \
	&& ok "越权签零写——票态仍 building" || bad "越权签竟翻写"

echo "== ⑩Dev2 施工席全链+Devin 正名后拒签（O-99387）=="
mkt O-T8 dispatched Dev2
st Dev2 O-T8 accepted "接票[Dev2]"
[ "$RC" = 0 ] && ok "Dev2 accepted 签字落(assignee绑定过)" || bad "Dev2 accepted rc=$RC"
st Dev2 O-T8 building "施工[Dev2]"
[ "$RC" = 0 ] && ok "Dev2 building 签字落" || bad "Dev2 building rc=$RC"
st Dev2 O-T8 closed "收口[Dev2]" deadbeef
[ "$RC" = 0 ] && grep -q '^Land|\[复审队列\]O-T8' "$T/sent.log" \
	&& ok "Dev2 closed 签字落+复审通知照发" || bad "Dev2 closed rc=$RC"
st Devin O-T8 accepted "旧名尝试[Devin]"
[ "$RC" = 2 ] && ok "Devin 矩阵拒签 rc=2(正名后非有效席)" || bad "Devin 未拒 rc=$RC"
mkt O-T9 building Devin
st Devin O-T9 building "旧名持票尝试[Devin]"
[ "$RC" = 2 ] && [ "$(sqlite3 "$DB" "SELECT state FROM tickets WHERE ticket='O-T9'")" = "building" ] \
	&& ok "Devin 持票席签字仍拒+零写" || bad "Devin 持票签竟过 rc=$RC"

echo "──────────────────────────"
echo "seat_ticket_reject_test: PASS=$PASS FAIL=$FAILN"
[ $FAILN -eq 0 ]
