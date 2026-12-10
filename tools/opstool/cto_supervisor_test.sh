#!/usr/bin/env bash
# cto_supervisor_test.sh —— O-99770 CTO supervisor/goal re-arm 桩测
#   （psql/sqlite3/tmux/seat_send 全桩+临时 tickets.db/state.tsv，零真账）：
#   ①三触发面各自命中(intake>20/票链超阈/scan未决) ②CTO忙态只更新快照不发
#   ③CTO空闲+触发→有界goal seat_send落+唤起行 ④同root冷却内不重发
#   ⑤预算尽fail-closed+唤起跳落账(1h节流) ⑥无触发空拍 ⑦幂等/快照恒写
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/ctosup-XXXXXX)
trap 'rm -rf "$T"' EXIT
DB="$T/tickets.db"; SCAN="$T/cos_scan"; SNAPD="$T/snap"
mkdir -p "$SCAN" "$SNAPD"
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

sqlite3 "$DB" <<'SQL'
CREATE TABLE tickets(ticket TEXT PRIMARY KEY,state TEXT,assignee TEXT);
SQL
cat > "$SCAN/state.tsv" <<'EOF'
fp1	esc:97359	P0	0	1000	1
fp2	transit:stuck	P1	0	1000	1
fp3	esc:99999	P1	0	999999	0
EOF

# ── 桩件 ──
cat > "$T/psql" <<'EOF'
#!/usr/bin/env bash
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
  *ops_headless*) exit 0;;
  *"count(*) FROM ops_cto_intake"*) echo "${T_INTAKE_OPEN:-0}"; exit 0;;
  *dedupe_key*ops_cto_intake*) echo "${T_INTAKE_TOP:-hou:x:y}"; exit 0;;
  *"seat='CTO' AND event='处置'"*) cat "${T_CTO_ROWS:-/dev/null}" 2>/dev/null; exit 0;;
  *"seat='CTO机' AND event='唤起'"*to_timestamp*) cat "${T_RECENT:-/dev/null}" 2>/dev/null; exit 0;;
  *"SELECT note FROM ops_event"*"event='唤起'"*"24 hours"*) cat "${T_FPS24:-/dev/null}" 2>/dev/null; exit 0;;
  *"event='唤起' AND ts > now()-interval '24 hours'"*) echo "${T_SENT24:-0}"; exit 0;;
  *"event='唤起跳'"*) echo "${T_SKIP24:-0}"; exit 0;;
  INSERT*) echo "INSERT 0 1"; exit 0;;
esac
exit 0
EOF
cat > "$T/tmux" <<'EOF'
#!/usr/bin/env bash
case "$1 $2" in
  "has-session -t") [ "${T_TMUX_SESSION:-1}" = "1" ] && exit 0 || exit 1;;
  "capture-pane -t") cat "${T_PANE:-/dev/null}" 2>/dev/null; exit 0;;
esac
exit 0
EOF
cat > "$T/send" <<'EOF'
#!/usr/bin/env bash
printf '%s|%s\n' "$1" "$2" >> "${SEND_LOG:?}"
EOF
chmod +x "$T/psql" "$T/tmux" "$T/send"
: > "$T/send.log"

run() { # run <tag> —— 全 env 缝注入跑一拍
	RC=0
	OUT=$(env O_CS_DSN="pg://stub" O_CS_PSQL="$T/psql" O_CS_DB="$DB" \
		O_CS_SCAN_DIR="$SCAN" O_CS_SNAP_DIR="$SNAPD" O_CS_TMUX="$T/tmux" \
		O_CS_SEND="$T/send" O_CS_NOW="${T_NOW:-2000000000}" \
		O_CS_FIND_STALE_SEC=3600 O_CS_COOLDOWN_SEC=7200 O_CS_BUDGET_24H="${T_BUDGET:-8}" \
		T_INTAKE_OPEN="${T_INTAKE_OPEN:-0}" T_INTAKE_TOP="${T_INTAKE_TOP:-x}" \
		T_CTO_ROWS="$T/cto_rows" T_RECENT="$T/recent" T_SENT24="${T_SENT24:-0}" T_SKIP24="${T_SKIP24:-0}" \
		T_FPS24="$T/fps24" \
		T_TMUX_SESSION="${T_TMUX_SESSION:-1}" T_PANE="$T/pane" SEND_LOG="$T/send.log" PSQL_LOG="$T/psql.log" \
		bash "$HERE/cto_supervisor.sh" 2>&1) || RC=$?
}

pane_idle() { printf 'noise\n❭ Ask Devin to build features\nSWE-2\n' > "$T/pane"; }
pane_busy() { printf 'noise\n⠀⠙ Running tools · 5m (esc twice to interrupt)\n❭ Guide Devin while it works\n' > "$T/pane"; }

echo "== ①无触发空拍 =="
: > "$T/cto_rows"; : > "$T/recent"; pane_idle
# tickets 空、intake=0、scan state.tsv 三行全 stale? NOW=2000000000,last_notify=1000→stale巨大→候选;
# 但 _cto 空→id键 esc:97359 无匹配→unanswered; transit:stuck 聚合键无处置→unanswered
# → 有触发! 改：state.tsv 清空模拟无 finding
: > "$SCAN/state.tsv"
run a
[ "$RC" = 0 ] && [ ! -s "$T/send.log" ] && grep -q 'no-trigger' "$SNAPD/latest.md" \
	&& ok "无触发空拍零发+快照载因" || bad "空拍异常 rc=$RC send=$(cat $T/send.log) snap=$(cat $SNAPD/latest.md 2>/dev/null|tail -2)"

echo "== ②intake>20 触发+空闲→goal落 =="
sqlite3 "$DB" "INSERT INTO tickets VALUES('O-X1','building','Dev')"
printf 'fp1\tesc:97359\tP0\t0\t1000\t1\n' > "$SCAN/state.tsv"   # notified 陈旧 id 键
printf '2000\t分诊 esc:97359 cto_auto\n' > "$T/cto_rows"          # 通知后有处置→已决不触发
T_INTAKE_OPEN=25 run b
# intake 触发但 esc 已决→只余 intake_open
[ -s "$T/send.log" ] && grep -q 'CTO supervisor goal' "$T/send.log" \
	&& grep -q 'intake_open' "$T/send.log" && ok "intake>20→goal投递载root" || bad "intake未发: $(cat $T/send.log)"
grep -q "event='唤起'" "$T/psql.log" && ok "唤起行落账尝试" || bad "唤起行未写"
grep -q 'trigger intake_open' "$SNAPD/latest.md" && ok "快照载判定" || bad "快照缺"

echo "== ③scan未决 id 键精确配/聚合键兜底 =="
# esc:97359 有处置→销; transit:stuck 聚合键通知后无处置→unanswered
printf 'fp1\tesc:97359\tP0\t0\t1000\t1\nfp2\ttransit:stuck\tP1\t0\t3000\t1\n' > "$SCAN/state.tsv"
: > "$T/cto_rows"   # 零处置→两键皆未决
T_INTAKE_OPEN=0 run c
# roots 应含 scan_esc:97359+scan_transit:stuck（intake=0 无 intake 触发；票链空）
grep -q 'scan_esc:97359' "$T/send.log" && grep -q 'scan_transit:stuck' "$T/send.log" \
	&& ok "两未决键皆入goal" || bad "未决键缺: $(cat $T/send.log)"
# id 键精确配案：给 esc:97359 补处置→下拍只剩 transit
printf '2000\t分诊 esc:97359 cto_auto\n' > "$T/cto_rows"
: > "$T/send.log"   # 截断——只验本拍
T_INTAKE_OPEN=0 run c2
[ ! -s "$T/send.log" ] || ! grep -q 'scan_esc:97359' "$T/send.log" \
	&& grep -q 'scan_transit:stuck' "$T/send.log" && ok "id键处置后精确销" || bad "id键销败"

echo "== ④CTO忙态只更新快照 =="
pane_busy; : > "$T/send.log"; : > "$T/recent"
T_INTAKE_OPEN=0 run d
[ ! -s "$T/send.log" ] && grep -q 'suppressed' "$SNAPD/latest.md" \
	&& ok "忙态零发+快照suppressed" || bad "忙态竟发: $(cat $T/send.log)"

echo "== ⑤同root冷却内不重发 =="
pane_idle; : > "$T/send.log"
# recent 唤起行含 roots=scan_transit:stuck,ts=NOW-100(<7200冷却)
printf '1999999900\tunit=cto-supervisor roots=scan_transit:stuck fp=old\n' > "$T/recent"
T_INTAKE_OPEN=0 run e
[ ! -s "$T/send.log" ] && grep -q 'cooldown' "$SNAPD/latest.md" \
	&& ok "同root冷却抑发" || bad "冷却失效: $(cat $T/send.log) snap=$(tail -2 $SNAPD/latest.md)"
# 冷却过根仍发：把 recent ts 拨旧
printf '1999990000\tunit=cto-supervisor roots=scan_transit:stuck fp=old\n' > "$T/recent"
T_INTAKE_OPEN=0 run e2
[ -s "$T/send.log" ] && ok "冷却过照发" || bad "冷却过未发"

echo "== ⑥预算尽 fail-closed+唤起跳 =="
pane_idle; : > "$T/send.log"; : > "$T/recent"
T_SENT24=8 T_BUDGET=8 T_INTAKE_OPEN=0 run f
[ ! -s "$T/send.log" ] && grep -q '唤起跳' "$T/psql.log" && grep -q '预算尽' "$SNAPD/latest.md" \
	&& ok "预算尽拒发+跳账落" || bad "预算闸失效 send=$(cat $T/send.log)"
# 节流：T_SKIP24=1→不再写跳账
: > "$T/psql.log"; T_SENT24=8 T_SKIP24=1 T_BUDGET=8 T_INTAKE_OPEN=0 run f2
grep -q "INSERT INTO ops_event.*唤起跳" "$T/psql.log" && bad "跳账未节流" || ok "跳账1h节流"

echo "== ⑦票链超阈触发 =="
sqlite3 "$DB" "INSERT INTO tickets VALUES('O-Y1','reviewing',''),('O-Y2','reviewing',''),('O-Y3','reviewing',''),('O-Y4','reviewing',''),('O-Y5','reviewing',''),('O-Y6','reviewing',''),('O-Y7','reviewing',''),('O-Y8','reviewing',''),('O-Y9','reviewing',''),('O-Y10','reviewing',''),('O-Y11','reviewing','')"
: > "$SCAN/state.tsv"; : > "$T/send.log"; : > "$T/recent"
T_INTAKE_OPEN=0 run g
[ -s "$T/send.log" ] && grep -q 'ticket_reviewing' "$T/send.log" \
	&& ok "reviewing=11>10触发" || bad "票链未触发: $(cat $T/send.log)"

echo "== ⑧tmux会话缺席 fail-closed =="
: > "$T/send.log"; : > "$T/recent"
T_TMUX_SESSION=0 T_INTAKE_OPEN=0 run h
[ ! -s "$T/send.log" ] && grep -q '缺席' "$SNAPD/latest.md" \
	&& ok "会话缺席不发" || bad "缺席竟发"

echo "== ⑨同指纹24h不重发/异指纹放行 =="
# 现存唯一触发根=ticket_reviewing（case⑦ 11张 reviewing>阈10，state.tsv 已空）
# eligible={ticket_reviewing} → fp=sha256('ticket_reviewing')[:12]
FPX=$(printf 'ticket_reviewing\n' | sha256sum | cut -c1-12)
printf 'unit=cto-supervisor host=x roots=ticket_reviewing fp=%s evid=y\n' "$FPX" > "$T/fps24"
pane_idle; : > "$T/send.log"; : > "$T/recent"
T_INTAKE_OPEN=0 run i
[ ! -s "$T/send.log" ] && grep -q '同指纹' "$SNAPD/latest.md" \
	&& ok "同fp 24h内抑发" || bad "同fp竟发: $(cat $T/send.log) snap=$(tail -2 $SNAPD/latest.md)"
# 异指纹（别的 root 集合历史唤起）→放行
printf 'unit=cto-supervisor host=x roots=intake_open fp=deadbeef0000 evid=y\n' > "$T/fps24"
T_INTAKE_OPEN=0 run i2
[ -s "$T/send.log" ] && grep -q 'ticket_reviewing' "$T/send.log" \
	&& ok "异fp放行" || bad "异fp误抑: $(cat $T/send.log)"

echo
echo "PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
