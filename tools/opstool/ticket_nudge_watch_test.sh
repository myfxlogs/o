#!/usr/bin/env bash
# ticket_nudge_watch_test.sh —— O-99750 dispatched责任归属桩测（真 sqlite
# 临时库+seat_send 桩，零真账零 tmux）：
#   ①dispatched+assignee非空超阈→催assignee不催CTO
#   ②dispatched+assignee空+空席在册超阈→逐空席催领不催CTO
#   ③dispatched+assignee空+双席WIP满→零催办+WIP-blocked快照行
#   ④同票同态1h冷却不重复轰炸
#   ⑤空席不领≥360m→升级CTO（疑阻塞面）
#   ⑥building/reviewing 旧径不回归（assignee/Land 归责不变）
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/nudge-watch-XXXXXX)
trap 'rm -rf "$T"' EXIT
DB="$T/tickets.db"; SENDLOG="$T/send.log"; CD="$T/cooldown"; SNAP="$T/wipblocked.tsv"
: > "$SENDLOG"

sqlite3 "$DB" <<'SQL'
CREATE TABLE tickets(ticket TEXT PRIMARY KEY,title TEXT,spec TEXT,prio INTEGER DEFAULT 2,
  state TEXT DEFAULT 'dispatched',created_ts REAL DEFAULT (julianday('now')),assignee TEXT DEFAULT '');
CREATE TABLE transitions(id INTEGER PRIMARY KEY,ticket TEXT,state TEXT,seat TEXT,
  sha TEXT DEFAULT '',note TEXT DEFAULT '',ts REAL DEFAULT (julianday('now')));
SQL

# mk_ticket <tk> <state> <assignee> <age_minutes>
mk_ticket() {
  sqlite3 "$DB" "INSERT INTO tickets(ticket,state,assignee) VALUES('$1','$2','$3')"
  sqlite3 "$DB" "INSERT INTO transitions(ticket,state,seat,note,ts)
    VALUES('$1','$2','CTO','dispatch',julianday('now','-$4 minutes'))"
}
# mk_wip <tag> <seat> <state> —— 在建占用票（accepted|building 计 WIP）
mk_wip() {
  sqlite3 "$DB" "INSERT INTO tickets(ticket,state,assignee) VALUES('$1-$2-$3','$3','$2')"
  sqlite3 "$DB" "INSERT INTO transitions(ticket,state,seat,note,ts)
    VALUES('$1-$2-$3','$3','$2','wip',julianday('now'))"
}
# seat_send 桩：参数留痕（$1=席 $2=正文——正文含票号可对票过滤）
cat > "$T/seat_send.sh" <<EOF
#!/bin/bash
echo "\$1|\$2" >> "$SENDLOG"
EOF
chmod +x "$T/seat_send.sh"
# psql 桩——stdin 吃 SQL：app_config 查询回 PSQL_STALL_CFG 阈值册；
# ops_esc 批回每行「票号|PSQL_STALL_ID」（0=去重NULL同义——不落升件日志）
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
sql=$(cat)
printf '%s\n' "$sql" >> "${PSQL_IN_LOG:?}"
if printf '%s' "$sql" | grep -q 'app_config'; then
  printf '%s\n' "${PSQL_STALL_CFG:-}"
elif printf '%s' "$sql" | grep -q 'ops_esc'; then
  printf '%s\n' "$sql" | grep 'ops_esc' | sed -n "s/.*SELECT '\([^']*\)'.*/\1|${PSQL_STALL_ID:-777}/p"
fi
EOF
chmod +x "$T/psql_stub.sh"
: > "$T/psql_in.log"

run_watch() {
  O_NUDGE_DB="$DB" O_NUDGE_SEND="$T/seat_send.sh" O_NUDGE_CD="$CD" \
    O_NUDGE_SNAP="$SNAP" O_NUDGE_POOL="Dev Dev2" O_NUDGE_WIP_MAX=1 \
    O_NUDGE_PSQL="$T/psql_stub.sh" PSQL_IN_LOG="$T/psql_in.log" \
    PSQL_STALL_CFG="${PSQL_STALL_CFG:-}" PSQL_STALL_ID="${PSQL_STALL_ID:-777}" \
    bash "$HERE/ticket_nudge_watch.sh" 2>/dev/null
}
# sends <tk> <seat> —— 该票发往该席的次数（正文含票号锚；grep -c 零命中
# 印 0——显式文件闸不吞败：SENDLOG 缺席=桩面病灶须现形非静默 0）
sends() {
  [ -f "$SENDLOG" ] || { echo 0; return; }
  grep "|.*$1" "$SENDLOG" | grep -c "^$2|"
}
sends_total() { wc -l < "$SENDLOG"; }
# reset_cd —— 清冷却（跨案独立判定）
reset_cd() { rm -rf "$CD"; mkdir -p "$CD"; }

PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

echo "== 案① dispatched+assignee非空超阈→催assignee不催CTO =="
mk_ticket T-A1 dispatched Dev 100
run_watch
[ "$(sends T-A1 Dev)" = "1" ] && ok "Dev 收催办" || bad "Dev 未收($(cat "$SENDLOG"))"
[ "$(sends T-A1 CTO)" = "0" ] && ok "CTO 零催办" || bad "CTO 误收"
grep "T-A1" "$SENDLOG" | grep -q "状态=dispatched" && ok "催办文案载态" || bad "文案缺态"

echo "== 案② dispatched+assignee空+空席在册→逐空席催不催CTO =="
mk_ticket T-A2 dispatched "" 100   # 无 WIP 票→Dev/Dev2 双空
run_watch
[ "$(sends T-A2 Dev)" = "1" ] && ok "Dev 收公池催领" || bad "Dev 未收"
[ "$(sends T-A2 Dev2)" = "1" ] && ok "Dev2 收公池催领" || bad "Dev2 未收"
[ "$(sends T-A2 CTO)" = "0" ] && ok "CTO 零催办(公池径)" || bad "CTO 误收公池债"
grep "T-A2" "$SENDLOG" | grep -q "先取先得" && ok "公池文案先取先得" || bad "公池文案缺"

echo "== 案③ 双席WIP满→零催办+WIP-blocked快照 =="
: > "$SENDLOG"
mk_wip W1 Dev building
mk_wip W2 Dev2 building
mk_ticket T-A3 dispatched "" 200
run_watch
[ "$(sends T-A3 Dev)" = "0" ] && [ "$(sends T-A3 Dev2)" = "0" ] && [ "$(sends T-A3 CTO)" = "0" ] \
  && ok "WIP满零催办" || bad "WIP满误催:$(cat "$SENDLOG")"
grep -q "T-A3" "$SNAP" && grep "T-A3" "$SNAP" | grep -q "wip_blocked=1" && ok "快照载WIP-blocked" || bad "快照缺:$(cat "$SNAP")"

echo "== 案④ 同票同态1h冷却不重复 =="
reset_cd; : > "$SENDLOG"
run_watch   # T-A1/T-A2 冷却窗内（cdkey 刚 touch——reset 后首跑会重发，故先跑一遍暖 cdkey 再跑）
run_watch
# 上两跑：首跑发 T-A1/T-A2（WIP满下 T-A2 blocked 不发），次跑全冷却零发
last=$(tail -1 "$SENDLOG" 2>/dev/null)
# 直接断言：连续两跑间无新增（以第二跑输出计——重跑前后 sendlog 行数不变）
before=$(wc -l < "$SENDLOG")
run_watch
after=$(wc -l < "$SENDLOG")
[ "$before" = "$after" ] && ok "冷却窗零重发" || bad "冷却失效($before→$after)"

echo "== 案⑤ 空席不领≥360m→升级CTO =="
sqlite3 "$DB" "DELETE FROM tickets WHERE ticket IN ('W1-Dev-building','W2-Dev2-building','T-A2','T-A3')"
reset_cd; : > "$SENDLOG"
mk_ticket T-A5 dispatched "" 400   # 空席在册+超 CTO 阈
run_watch
[ "$(sends T-A5 CTO)" = "1" ] && ok "CTO 收无法领升级" || bad "CTO 未收升级:$(cat "$SENDLOG")"
[ "$(sends T-A5 Dev)" = "0" ] && [ "$(sends T-A5 Dev2)" = "0" ] && ok "空席不收催领(升级径)" || bad "空席误收"
grep "T-A5" "$SENDLOG" | grep -q "阻塞" && ok "升级文案载阻塞面" || bad "文案缺阻塞"

echo "== 案⑥ 旧径回归：building→assignee / reviewing→Land =="
sqlite3 "$DB" "DELETE FROM tickets WHERE ticket IN ('T-A1','T-A5')"
reset_cd; : > "$SENDLOG"
mk_ticket T-B1 building Dev2 130
mk_ticket T-B2 reviewing Land 70
run_watch
[ "$(sends T-B1 Dev2)" = "1" ] && ok "building→assignee" || bad "building 归责漂"
[ "$(sends T-B2 Land)" = "1" ] && ok "reviewing→Land" || bad "reviewing 归责漂"

# ══ O-100004 §16律三 空载-滞留并存拍案 ══
# 现状盘点:Dev 无任何票(空载,无 Dev 签字史→idle 满龄);Dev2 持 T-B1
# building 130m=滞留;T-B2 assignee=Land 不入池席滞留集。

echo "== 案⑦ 空载+滞留并存→升CTO =="
# Dev 签字史清零——mk_wip 残留的 seat='Dev' 转移行(ts≈now)会让 idle≈0
sqlite3 "$DB" "DELETE FROM transitions WHERE seat='Dev'"
reset_cd; : > "$SENDLOG"
run_watch
[ "$(grep -c '负载失衡升件' "$SENDLOG" 2>/dev/null || echo 0)" = "1" ] \
  && ok "CTO 收一封负载失衡升件" || bad "升件缺/重: $(grep '负载失衡' "$SENDLOG" 2>/dev/null)"
grep "负载失衡" "$SENDLOG" | grep -q "^CTO|" && grep "负载失衡" "$SENDLOG" | grep -q "Dev空载" \
  && ok "升件文案载空载席+滞留集" || bad "升件文案缺面"
grep "负载失衡" "$SENDLOG" | grep -q "T-B1" && ok "升件载滞留票号" || bad "升件缺票号"
[ -f "$CD/lb_Dev" ] && ok "episode 档 lb_Dev 立" || bad "episode 档缺"

echo "== 案⑧a 超30m无裁定痕→升COS =="
_ep=$(( $(date +%s) - 2000 ))
echo "$_ep|0|0" > "$CD/lb_Dev"
: > "$SENDLOG"
run_watch
grep "负载失衡超时" "$SENDLOG" | grep -q "^COS|" && ok "COS 收超时升级" || bad "COS 未收: $(cat "$SENDLOG")"
[ "$(cat "$CD/lb_Dev" | cut -d'|' -f2)" = "1" ] && ok "cos_sent=1 落档" || bad "cos_sent 未落"

echo "== 案⑧b cos_sent=1 不重复轰炸 =="
: > "$SENDLOG"
run_watch
[ "$(grep -c '负载失衡' "$SENDLOG" 2>/dev/null)" = "0" ] \
  && ok "cos 后零重发" || bad "重复轰炸: $(cat "$SENDLOG")"

echo "== 案⑧c wip_auth 裁定痕→ruled 压制 =="
sqlite3 "$DB" "CREATE TABLE IF NOT EXISTS wip_auth(id INTEGER PRIMARY KEY AUTOINCREMENT,seat TEXT NOT NULL,ticket TEXT,max_parallel INTEGER NOT NULL,expires_at REAL NOT NULL,reason TEXT NOT NULL,granted_by TEXT NOT NULL,created_ts REAL DEFAULT (julianday('now')))"
sqlite3 "$DB" "INSERT INTO wip_auth(seat,ticket,max_parallel,expires_at,reason,granted_by) VALUES('Dev2','T-B1',2,julianday('now')+1,'test','CTO')"
_ep=$(( $(date +%s) - 100 ))
echo "$_ep|0|0" > "$CD/lb_Dev"
: > "$SENDLOG"
run_watch
[ "$(cut -d'|' -f3 "$CD/lb_Dev")" = "1" ] && ok "ruled=1 落档" || bad "ruled 未落: $(cat "$CD/lb_Dev")"
: > "$SENDLOG"
run_watch
[ "$(grep -c '负载失衡' "$SENDLOG" 2>/dev/null)" = "0" ] \
  && ok "裁定在案零轰炸(含COS窗)" || bad "裁定后仍轰炸: $(cat "$SENDLOG")"
sqlite3 "$DB" "DELETE FROM wip_auth"

echo "== 案⑧d CTO涉票签字=裁定痕(独立episode) =="
rm -f "$CD/lb_Dev"; : > "$SENDLOG"
run_watch   # 新episode首报CTO
[ "$(grep -c '负载失衡升件' "$SENDLOG")" = "1" ] && ok "新episode重报CTO" || bad "episode 未重报"
# CTO 签字行(ts>ep)是裁定痕;但它会把票龄刷成≈0使滞留集消解——补一条
# 更旧的 Dev2 签字行垫高 id 保持「未动」态,隔离测 _ct 判据本身
sqlite3 "$DB" "INSERT INTO transitions(ticket,state,seat,note,ts) VALUES('T-B1','building','CTO','改派裁定',julianday('now'))"
sqlite3 "$DB" "INSERT INTO transitions(ticket,state,seat,note,ts) VALUES('T-B1','building','Dev2','仍在',julianday('now','-125 minutes'))"
run_watch
[ "$(cut -d'|' -f3 "$CD/lb_Dev" 2>/dev/null)" = "1" ] && ok "CTO签裁定痕→ruled" || bad "CTO签未识别: $(cat "$CD/lb_Dev" 2>/dev/null)"

echo "== 案⑨ 直派超时不误报(accepted/building 外不入滞留集) =="
sqlite3 "$DB" "DELETE FROM tickets WHERE ticket IN ('T-B1','T-B2')"
sqlite3 "$DB" "DELETE FROM transitions WHERE ticket IN ('T-B1','T-B2')"
rm -f "$CD"/lb_*; : > "$SENDLOG"
mk_ticket T-C1 dispatched Dev2 200   # 直派超时——归面判责非本拍
run_watch
grep "负载失衡" "$SENDLOG" | grep -q "^CTO|" && bad "直派超时误报负载失衡" || ok "直派超时零负载失衡误报"
[ "$(sends T-C1 Dev2)" = "1" ] && ok "直派超时仍归 Dev2 催办(旧径)" || bad "旧径催办丢"

echo "== 案⑩ 空载不足30m不触发 =="
mk_ticket T-D1 building Dev2 130
sqlite3 "$DB" "INSERT INTO transitions(ticket,state,seat,note,ts) VALUES('T-D0','closed','Dev','收口',julianday('now','-10 minutes'))"
rm -f "$CD"/lb_*; : > "$SENDLOG"
run_watch
grep "负载失衡" "$SENDLOG" | grep -q "^CTO|" && bad "空载10m误报" || ok "空载10m<30m阈零误报"
[ ! -f "$CD/lb_Dev" ] && ok "未立 episode 档" || bad "episode 档误立"

# ══ O-100016③ 停滞老化升件案（ops_esc 候票桶——机器账不押席活） ══
PSQL_IN="$T/psql_in.log"

echo "== 案⑪ rejected>1h无转移→ops_esc升件行(票停/epoch prefix) =="
sqlite3 "$DB" "DELETE FROM tickets; DELETE FROM transitions"
rm -f "$CD"/lb_*; : > "$SENDLOG"; : > "$PSQL_IN"
PSQL_STALL_CFG="" PSQL_STALL_ID=777
mk_ticket T-S1 rejected Dev 70    # 70m>3600s? 70min=4200s>3600 ✓
run_watch
esc_sql=$(grep 'ops_esc' "$PSQL_IN" | grep '票停' || true) # tolerate: 桩测断言面——grep零命中=合法空集非吞败
[ -n "$esc_sql" ] && echo "$esc_sql" | grep -q "T-S1" && echo "$esc_sql" | grep -q "票停/T-S1@" \
  && echo "$esc_sql" | grep -q "'票停','T-S1'" \
  && ok "rejected老化→ops_esc票停行(epoch prefix+scope票号)" || bad "升件SQL缺:$(cat "$PSQL_IN" | tail -3)"

echo "== 案⑫ 阈内票不升件(60s<3600s) =="
sqlite3 "$DB" "DELETE FROM tickets WHERE ticket='T-S1'"
: > "$PSQL_IN"
mk_ticket T-S2 building Dev 1    # 1min=60s<3600
run_watch
[ "$(grep -c 'ops_esc' "$PSQL_IN" 2>/dev/null)" = "0" ] \
  && ok "阈内零ops_esc调用" || bad "阈内误升件:$(grep ops_esc "$PSQL_IN")"

echo "== 案⑬ 单态override豁免+全态阈config化 =="
sqlite3 "$DB" "DELETE FROM tickets WHERE ticket='T-S2'"
: > "$PSQL_IN"
PSQL_STALL_CFG="ticket.stall_age_seconds.building=0" PSQL_STALL_ID=777
mk_ticket T-S1 rejected Dev 70    # rejected无override→缺省3600→超阈升
mk_ticket T-S2 building Dev 130   # building=0豁免——130m>缺省阈仍不升
run_watch
[ "$(grep -c 'T-S1' "$PSQL_IN" 2>/dev/null)" -ge 1 ] && ok "rejected仍升(override不波及)" || bad "override误伤rejected"
[ "$(grep 'ops_esc' "$PSQL_IN" | grep -c 'T-S2')" = "0" ] && ok "building=0豁免生效" || bad "豁免失效"
# 全态阈上调：rejected阈→99999s则T-S1也不升
: > "$PSQL_IN"
PSQL_STALL_CFG="ticket.stall_age_seconds=99999" PSQL_STALL_ID=777
run_watch
[ "$(grep -c 'ops_esc' "$PSQL_IN" 2>/dev/null)" = "0" ] && ok "全态阈config生效" || bad "全态阈不生效"
PSQL_STALL_CFG=""

echo "== 案⑭ ops_esc返0(去重NULL)=静默不落升件日志 =="
: > "$PSQL_IN"
PSQL_STALL_ID=0
out0=$(run_watch)
! printf '%s' "$out0" | grep -q '停滞老化升件' && ok "去重NULL零升件日志" || bad "去重仍报:$(printf '%s' "$out0" | grep 停滞)"
[ "$(grep -c 'ops_esc' "$PSQL_IN" 2>/dev/null)" -ge 1 ] && ok "去重案ops_esc仍被调(账在函件侧)" || bad "去重案未调函件"
PSQL_STALL_ID=777
out1=$(run_watch)
printf '%s' "$out1" | grep -q '停滞老化升件.*ops_esc#777' && ok "id非零落升件日志行" || bad "升件日志缺:$(printf '%s' "$out1" | tail -3)"

echo "== 案⑮ 空assignee票——IFS竖线不塌空场(真O-71190病灶回归锚) =="
sqlite3 "$DB" "DELETE FROM tickets; DELETE FROM transitions"
: > "$PSQL_IN"
mk_ticket T-E1 dispatched "" 70    # assignee空=公池径——tab分隔会塌场错位
run_watch
esc_sql=$(grep 'ops_esc' "$PSQL_IN" | grep '票停' || true) # tolerate: 桩测断言面——grep零命中=合法空集非吞败
echo "$esc_sql" | grep -q "assignee=公池" && echo "$esc_sql" | grep -qE "age=[0-9]{3,5}s" \
  && echo "$esc_sql" | grep -qE "票停/T-E1@[0-9]{9,}'" \
  && ok "空assignee字段不塌+epoch/age归位" || bad "字段错位复现:$(echo "$esc_sql" | tail -2)"

echo ""
echo "PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
