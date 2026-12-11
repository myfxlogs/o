#!/bin/bash
# cos_scan_test.sh —— O-71180 桩测：真 sqlite 夹具+psql/send 桩
# 案例：dispatched超时/closed未复审/rejected未返工/landpipe-fail/
#       dedup同态静默/state升级再报/resolved恢复摘要/dry-run零写/
#       冷却挂起补发/trigger强制重报/P0即时vsP1聚合
set -uo pipefail
T=$(mktemp -d /tmp/cos_scan_test.XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAIL=0
ok(){ PASS=$((PASS+1)); echo "  ok $1"; }
bad(){ FAIL=$((FAIL+1)); echo "  FAIL $1"; }

NOW=1766000000
jul(){ awk -v e="$1" 'BEGIN{printf "%.5f", 2440587.5+e/86400}'; }

# ── 夹具 ──────────────────────────────────────────────────────
make_db(){ # $1=dbpath $2=mode(full|noT001)
  rm -f "$1"
  sqlite3 "$1" <<SQL
CREATE TABLE tickets(ticket TEXT PRIMARY KEY,title TEXT,spec TEXT,prio INTEGER DEFAULT 2,state TEXT NOT NULL DEFAULT 'dispatched',created_ts REAL DEFAULT (julianday('now')),assignee TEXT);
CREATE TABLE transitions(id INTEGER PRIMARY KEY AUTOINCREMENT,ticket TEXT NOT NULL,state TEXT NOT NULL,seat TEXT NOT NULL,sha TEXT DEFAULT '',note TEXT DEFAULT '',ts REAL DEFAULT (julianday('now')));
SQL
  local mode=${2:-full}
  ins(){ sqlite3 "$1" "INSERT INTO tickets(ticket,state,prio,assignee) VALUES('$2','$3',1,'$4');
INSERT INTO transitions(ticket,state,seat,ts) VALUES('$2','$3','tester',$(jul $5));"; }
  ins "$1" O-T001 dispatched ''    $((NOW-3700))  # 61m>60m 阈 → fired
  ins "$1" O-T002 building   Dev2 $((NOW-7300))  # 121m>120m → fired
  ins "$1" O-T003 closed     ''    $((NOW-1900))  # 31m>30m → fired
  ins "$1" O-T004 rejected   Dev2 $((NOW-3700))  # 61m>60m → fired
  ins "$1" O-T005 deployed   ''    $((NOW-3600))  # <24h → 聚合件
  ins "$1" O-T006 dispatched ''    $((NOW-600))   # 10m<60m → 静默
  ins "$1" O-T007 dropped    ''    $((NOW-90000)) # 终态 → 静默
  ins "$1" O-T008 reviewing  Land  $((NOW-3700))  # 61m>60m → fired
  ins "$1" O-T009 landed     ''    $((NOW-1900))  # 31m>30m → fired
  [ "$mode" = noT001 ] && sqlite3 "$1" "DELETE FROM tickets WHERE ticket='O-T001'; DELETE FROM transitions WHERE ticket='O-T001';"
}

# ── 桩 ────────────────────────────────────────────────────────
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat >/dev/null   # 吃 SQL 不在乎
printf '%s\n' "${PSQL_FIXTURE:-ESC|1|live_drought|live_drought|90|43200
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|3|99132}"
EOF
cat > "$T/send_stub.sh" <<'EOF'
#!/bin/bash
# 败注不落账——与真 seat_send「拒发不记投递」同语义，防假阳性
[ "${COS_SCAN_SEND_FAIL:-0}" = "1" ] && exit 1
echo "SENDENV|SEAT=${SEAT_NAME:-unset}|TMUX=${TMUX:-unset}" >> "$COS_SCAN_SEND_LOG"
echo "SEND|$*" >> "$COS_SCAN_SEND_LOG"
exit 0
EOF
chmod +x "$T/psql_stub.sh" "$T/send_stub.sh"
cat > "$T/cto_kick_stub.sh" <<'EOF'
#!/bin/bash
echo "CTOKICK|$*" >> "$COS_SCAN_CTO_KICK_LOG"
EOF
chmod +x "$T/cto_kick_stub.sh"

# O-99610：COS_SCAN_TRIAGE 缺省指空——deployed 全未列→CTO面（真 CSV 不入桩）
# O-99770：COS_SCAN_CTO_KICK=CTO supervisor 踹桩——断言扫描拍尾踹判定件
export COS_SCAN_DB="$T/t.db" COS_SCAN_STATE_DIR="$T/state" \
  COS_SCAN_SEND="$T/send_stub.sh" COS_SCAN_PSQL="$T/psql_stub.sh" \
  COS_SCAN_SEND_LOG="$T/send.log" COS_SCAN_NOW=$NOW COS_SCAN_COOLDOWN=0 \
  COS_SCAN_TRIAGE="$T/no_triage.csv" \
  COS_SCAN_CTO_KICK="$T/cto_kick_stub.sh" COS_SCAN_CTO_KICK_LOG="$T/ctokick.log"
HERE=$(cd "$(dirname "$0")" && pwd)
SCAN="$HERE/cos_scan.sh"   # 仓内正本径——reconcile 覆 bin 后同件

make_db "$COS_SCAN_DB" full

# ── 案1：首跑——超时件全 fired+landpipe-fail+聚合件+P0 分流 ─────
bash "$SCAN" >/dev/null 2>&1
sends=$(grep -c "^SEND|" "$COS_SCAN_SEND_LOG" 2>/dev/null || echo 0)
[ "$sends" = 2 ] && ok "首跑 P0+P1 两条投递" || bad "首跑投递数=$sends 期望2"
grep -q '^SEND|COS .*P0 即时裁决' "$COS_SCAN_SEND_LOG" && ok "P0→COS 独立即时件" || bad "P0 未分流/未达COS"
grep -q '^SEND|CTO .*P1 聚合' "$COS_SCAN_SEND_LOG" && ok "P1→CTO 聚合件" || bad "P1 未达CTO"
grep -q 'live_drought' "$COS_SCAN_SEND_LOG" && ok "esc valence90→P0" || bad "esc P0 缺"
for tk in O-T001 O-T003 O-T004 O-T008 O-T009; do
  grep -q "$tk" "$COS_SCAN_SEND_LOG" && ok "超时件 $tk 在 P1 聚合" || bad "$tk 缺席"
done
grep -q 'deployed 待 CTO 分类终检' "$COS_SCAN_SEND_LOG" && ok "deployed 聚合件(CTO口径)" || bad "deployed 聚合缺/口径旧"
! grep -q 'deployed 待 COS 终检' "$COS_SCAN_SEND_LOG" && ok "旧COS压迫标题绝迹" || bad "旧口径残留"
# O-99610补scope：自动件信封归因——TMUX 上下文（本测即 tmux 内跑）下
# 亦须 SEAT=machine+TMUX 剥离，不得把宿主席名（Dev2 实证）冒充真源
envlines=$(grep -c '^SENDENV|' "$COS_SCAN_SEND_LOG" 2>/dev/null || echo 0)
badenv=$(grep '^SENDENV|' "$COS_SCAN_SEND_LOG" | grep -vc 'SEAT=machine|TMUX=unset' || true) # tolerate: 计数回退非失败面
[ "$envlines" = "$sends" ] && [ "$badenv" = 0 ] && ok "投递恒标 machine 真源(TMUX免疫)" || bad "信封归因面污染 envlines=$envlines badenv=$badenv"
grep -q 'landpipe deploy=fail' "$COS_SCAN_SEND_LOG" && ok "landpipe-fail fired" || bad "landpipe-fail 缺"
grep -q 'O-T006\|O-T007' "$COS_SCAN_SEND_LOG" && bad "静默件误报" || ok "未超时/终态静默"
[ -f "$COS_SCAN_STATE_DIR/state.tsv" ] && ok "state.tsv 落账" || bad "state 未落"
# O-99770：state 有已报键→拍尾踹 CTO supervisor 判定件
grep -q '^CTOKICK|' "$T/ctokick.log" 2>/dev/null && ok "已报键在→踹 o-cto-dispatch" || bad "踹件缺席"

# ── 案2：dedup——同态重跑零新投递 ──────────────────────────────
bash "$SCAN" >/dev/null 2>&1
sends2=$(grep -c "^SEND|" "$COS_SCAN_SEND_LOG")
[ "$sends2" = "$sends" ] && ok "dedup 同态静默" || bad "dedup 破:$sends→$sends2"

# ── 案3：state 升级——landpipe fail 计数变→fp 变→再报 ──────────
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat >/dev/null
printf '%s\n' "ESC|1|live_drought|live_drought|90|43200
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|5|99140"
EOF
chmod +x "$T/psql_stub.sh"
bash "$SCAN" >/dev/null 2>&1
sends3=$(grep -c "^SEND|" "$COS_SCAN_SEND_LOG")
[ "$sends3" -gt "$sends2" ] && ok "升级再报($sends2→$sends3)" || bad "升级未报"
grep -q '共 5 笔' "$COS_SCAN_SEND_LOG" && ok "升级内容新值" || bad "升级内容陈旧"

# ── 案4：resolved——O-T001 消亡→恢复摘要 ────────────────────────
make_db "$COS_SCAN_DB" noT001
# landfail 回 3 保持 fp 稳定隔离变量
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat >/dev/null
printf '%s\n' "ESC|1|live_drought|live_drought|90|43200
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|3|99132}"
EOF
chmod +x "$T/psql_stub.sh"
bash "$SCAN" >/dev/null 2>&1
sends4=$(grep -c "^SEND|" "$COS_SCAN_SEND_LOG")
[ "$sends4" -gt "$sends3" ] && ok "resolved 摘要投递" || bad "resolved 未投递"
tail -5 "$COS_SCAN_SEND_LOG" | grep -q '已恢复' && ok "resolved 标题" || bad "resolved 标题缺"
tail -5 "$COS_SCAN_SEND_LOG" | grep -q '^SEND|CTO' && ok "resolved(P1)→CTO" || bad "resolved 未达CTO"
tail -5 "$COS_SCAN_SEND_LOG" | grep -q 'tk:O-T001:dispatched' && ok "resolved 载消亡 key" || bad "resolved 缺 key"

# ── 案5：dry-run 零通知零状态写 ────────────────────────────────
rm -rf "$T/state2"; export COS_SCAN_STATE_DIR="$T/state2"
bash "$SCAN" --dry-run > "$T/dry.out" 2>&1
[ ! -f "$T/state2/state.tsv" ] && ok "dry-run 零状态写" || bad "dry-run 污染 state"
[ ! -f "$T/send.log" ] || [ "$(grep -c "^SEND|" "$COS_SCAN_SEND_LOG")" = "$sends4" ] && ok "dry-run 零通知" || bad "dry-run 误投递"
grep -q 'cos_scan dry-run' "$T/dry.out" && grep -q 'O-T002' "$T/dry.out" && ok "dry-run 打 top actions" || bad "dry-run 输出缺"
export COS_SCAN_STATE_DIR="$T/state"

# ── 案6：冷却挂起补发——fp 变但 last_notify<30min ──────────────
# 手工造 state：O-T008 reviewing fp 旧值+nts=now
fpold=$(printf 'tk:O-T008:reviewstuck|reviewing' | sha256sum | cut -c1-16)
printf '%s\ttk:O-T008:reviewstuck\tP1\t%d\t%d\t0\n' "$fpold" "$NOW" "$(date +%s)" \
  > "$COS_SCAN_STATE_DIR/state.tsv"
COS_SCAN_COOLDOWN=1800 bash "$SCAN" >/dev/null 2>&1   # ntf=0 挂起（fp 其实同——改测冷却分支需 fp 变）
# 真冷却案：改 psql 让 LANDFAIL 变（fp 变）且手工压其 nts=now
landrow=$(awk -F'\t' '$2=="landpipe:deployfail24h"{print;exit}' "$COS_SCAN_STATE_DIR/state.tsv")
[ -n "$landrow" ] && printf '%s\n' "$landrow" | awk -F'\t' -v n="$(date +%s)" 'BEGIN{OFS="\t"}{$5=n;$6=0;print}' > "$T/lr"
# 重建 state：其余行原样+landpipe 行压冷却
awk -F'\t' -v n="$(date +%s)" 'BEGIN{OFS="\t"} $2=="landpipe:deployfail24h"{$5=n;$6=0} {print}' \
  "$COS_SCAN_STATE_DIR/state.tsv" > "$T/st.new" && mv "$T/st.new" "$COS_SCAN_STATE_DIR/state.tsv"
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat >/dev/null
printf '%s\n' "ESC|1|live_drought|live_drought|90|43200
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|9|99150"
EOF
chmod +x "$T/psql_stub.sh"
COS_SCAN_COOLDOWN=1800 bash "$SCAN" >/dev/null 2>&1
land_sends=$(grep -c '共 9 笔' "$COS_SCAN_SEND_LOG" || true) # tolerate: 零命中计数非失败面
[ "$land_sends" = 0 ] && ok "冷却期 fp 变不通知(挂起)" || bad "冷却失效"
# 拨快钟：last_notify 拨回 31min 前→下拍补发
awk -F'\t' -v n="$(( $(date +%s) - 1900 ))" 'BEGIN{OFS="\t"} $2=="landpipe:deployfail24h"{$5=n} {print}' \
  "$COS_SCAN_STATE_DIR/state.tsv" > "$T/st.new" && mv "$T/st.new" "$COS_SCAN_STATE_DIR/state.tsv"
COS_SCAN_COOLDOWN=1800 bash "$SCAN" >/dev/null 2>&1
land_sends2=$(grep -c '共 9 笔' "$COS_SCAN_SEND_LOG" || true) # tolerate: 零命中计数非失败面
[ "$land_sends2" = 1 ] && ok "冷却过补发" || bad "冷却补发缺($land_sends2)"

# ── 案7：--trigger 强制重报同 fp ────────────────────────────────
before=$(grep -c "^SEND|" "$COS_SCAN_SEND_LOG")
bash "$SCAN" --trigger 'tk:O-T002:building' >/dev/null 2>&1
after=$(grep -c "^SEND|" "$COS_SCAN_SEND_LOG")
[ "$after" -gt "$before" ] && ok "trigger 强制重报" || bad "trigger 未报"

# ── 案8：发送败→本拍键复位待重试（升级不被吞）+老已报键不误伤 ──
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat >/dev/null
printf '%s\n' "ESC|1|live_drought|live_drought|90|43200
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|7|99160"
EOF
chmod +x "$T/psql_stub.sh"
export COS_SCAN_SEND_FAIL=1
sleep 1.1 # nts 秒粒度——与上拍通知拉开，防同秒误判「本拍通知」
bash "$SCAN" >/dev/null 2>&1
lrow=$(awk -F'\t' '$2=="landpipe:deployfail24h"{print;exit}' "$COS_SCAN_STATE_DIR/state.tsv")
echo "$lrow" | awk -F'\t' '{exit !($5==0 && $6==0)}' \
  && ok "发送败键复位(ntf=0 nts=0)" || bad "发送败被吞:$lrow"
awk -F'\t' '$2=="tk:O-T003:unreviewed" && $6==1{f=1} END{exit !f}' \
  "$COS_SCAN_STATE_DIR/state.tsv" \
  && ok "老已报键不误伤" || bad "老键被连带复位"
export COS_SCAN_SEND_FAIL=0
bash "$SCAN" >/dev/null 2>&1
grep -q '共 7 笔' "$COS_SCAN_SEND_LOG" && ok "败后下拍补发" || bad "补发缺"

# ── 案9：intake 门铃——有可动作面响 P1→CTO；纯在途不响 ──────
# O-99560 票B+O-99670 五段：INTAKE|untriaged|triaged|waiting_cos|
# waiting_owner|blocked|promoted|closed|prio1|timeout|maxage_h 聚合 finding。
rm -rf "$T/stateI"; export COS_SCAN_STATE_DIR="$T/stateI"
: > "$COS_SCAN_SEND_LOG"
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat >/dev/null
printf '%s\n' "ESC|0|-|-|-|-|0
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|0|0
INTAKE|80|5|3|1|4|20|50|3|2|113"
EOF
chmod +x "$T/psql_stub.sh"
# 票面夹具清空——隔离 intake 单变量（无票超时件干扰 send 计数）
make_db "$COS_SCAN_DB" noT001 >/dev/null 2>&1
sqlite3 "$COS_SCAN_DB" "DELETE FROM tickets; DELETE FROM transitions;" 2>/dev/null
bash "$SCAN" >/dev/null 2>&1
grep -q 'SEND|CTO .*P1 聚合' "$COS_SCAN_SEND_LOG" && ok "intake 门铃→CTO(P1)" || bad "intake 未达CTO"
grep -q 'CTO intake 积压 untriaged=80 triaged=5 waiting_cos=3 prio1=3' "$COS_SCAN_SEND_LOG" && ok "门铃载五段压缩计数" || bad "门铃计数缺"
grep -q 'ctointake.sh top' "$COS_SCAN_SEND_LOG" && ok "门铃指路 top（非清单本体）" || bad "门铃缺指路"
# dedup：同态重跑零新投递
bash "$SCAN" >/dev/null 2>&1
[ "$(grep -c '^SEND|' "$COS_SCAN_SEND_LOG")" = 1 ] && ok "intake dedup 同态静默" || bad "intake dedup 破"
# O-99720 门铃语义根修：untriaged>20 无告警旗标也必须响
# （修前=可动作面∧告警面双满，untriaged=57+三闸全0 永静默假阴性）
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat >/dev/null
printf '%s\n' "ESC|0|-|-|-|-|0
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|0|0
INTAKE|57|5|3|1|0|20|50|0|0|113"
EOF
chmod +x "$T/psql_stub.sh"
# 换新 state——isolated 验响铃语义
rm -rf "$T/stateI2"; export COS_SCAN_STATE_DIR="$T/stateI2"
: > "$COS_SCAN_SEND_LOG"
bash "$SCAN" >/dev/null 2>&1
grep -q 'SEND|CTO .*P1 聚合' "$COS_SCAN_SEND_LOG" && ok "untr=57无告警旗标必响(O-99720)" || bad "untr=57假阴性复现"
grep -q 'untriaged=57' "$COS_SCAN_SEND_LOG" && ok "门铃载 untriaged=57 实值" || bad "门铃计数缺"
# 响铃中同态重跑+新态不报已恢复（key 在场→resolved 不出账）
bash "$SCAN" >/dev/null 2>&1
grep -q '已恢复' "$COS_SCAN_SEND_LOG" && bad "响铃中误报已恢复" || ok "响铃中零已恢复"
# resolved 仅在 untriaged<=20 且三闸全 0 时出账——untr=20 边界=不响→恢复
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat >/dev/null
printf '%s\n' "ESC|0|-|-|-|-|0
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|0|0
INTAKE|20|5|3|1|0|20|50|0|0|113"
EOF
chmod +x "$T/psql_stub.sh"
bash "$SCAN" >/dev/null 2>&1
grep -q '已恢复' "$COS_SCAN_SEND_LOG" && ok "untr=20三闸零→已恢复合法出账" || bad "resolved 未出账"
# 边界对照双件：untr=20 全新态零 finding 不响 / untr=21 必响（>20 界钉死）
rm -rf "$T/stateI20"; export COS_SCAN_STATE_DIR="$T/stateI20"
: > "$COS_SCAN_SEND_LOG"
bash "$SCAN" >/dev/null 2>&1
sends=$(grep -c '^SEND|' "$COS_SCAN_SEND_LOG" 2>/dev/null); sends=${sends:-0}
[ "$sends" = 0 ] && ok "untr=20边界全新态不响" || bad "untr=20边界误响 sends=$sends"
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat >/dev/null
printf '%s\n' "ESC|0|-|-|-|-|0
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|0|0
INTAKE|21|5|3|1|0|20|50|0|0|113"
EOF
chmod +x "$T/psql_stub.sh"
rm -rf "$T/stateI4"; export COS_SCAN_STATE_DIR="$T/stateI4"
: > "$COS_SCAN_SEND_LOG"
bash "$SCAN" >/dev/null 2>&1
grep -q 'SEND|CTO .*P1 聚合' "$COS_SCAN_SEND_LOG" && ok "untr=21边界必响" || bad "untr=21边界漏响"
# 告警三闸独立验收（spec③④）：untr=0 时 prio1/timeout/blocked 任一=1 必响
for alert in "1|0|0" "0|1|0" "0|0|1"; do
  IFS='|' read -r ap at ab <<EOF2
$alert
EOF2
  cat > "$T/psql_stub.sh" <<EOF
#!/bin/bash
cat >/dev/null
printf '%s\n' "ESC|0|-|-|-|-|0
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|0|0
INTAKE|0|5|3|1|$ab|20|50|$ap|$at|113"
EOF
  chmod +x "$T/psql_stub.sh"
  rm -rf "$T/stateIA$ap$at$ab"; export COS_SCAN_STATE_DIR="$T/stateIA$ap$at$ab"
  : > "$COS_SCAN_SEND_LOG"
  bash "$SCAN" >/dev/null 2>&1
  grep -q 'SEND|CTO .*P1 聚合' "$COS_SCAN_SEND_LOG" \
    && ok "untr=0告警闸p1=$ap/tmo=$at/blk=$ab必响" || bad "告警闸漏响 p1=$ap/tmo=$at/blk=$ab"
done
# open=0 全空也不响
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat >/dev/null
printf '%s\n' "ESC|0|-|-|-|-|0
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|0|0
INTAKE|0|0|0|0|0|0|0|0|0|0"
EOF
chmod +x "$T/psql_stub.sh"
rm -rf "$T/stateI3"; export COS_SCAN_STATE_DIR="$T/stateI3"
: > "$COS_SCAN_SEND_LOG"
bash "$SCAN" >/dev/null 2>&1
sends=$(grep -c '^SEND|' "$COS_SCAN_SEND_LOG" 2>/dev/null); sends=${sends:-0}
[ "$sends" = 0 ] && ok "空intake不响" || bad "空intake误报 sends=$sends"
export COS_SCAN_STATE_DIR="$T/state"

# ── 案10：O-99600 INTAKE SQL 形闸——concat_ws 拼接（text||bigint
# 类型错静默吞 finding 实证根修）；捕获真发 PG 的 SQL 断言形状 ──
rm -rf "$T/stateJ"; export COS_SCAN_STATE_DIR="$T/stateJ"
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat > "$COS_SCAN_SQL_CAPTURE"
printf '%s\n' "ESC|0|-|-|-|-|0
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|0|0
INTAKE|0|0|0|0|0|0|0|0|0|0"
EOF
chmod +x "$T/psql_stub.sh"
export COS_SCAN_SQL_CAPTURE="$T/sql.txt"
bash "$SCAN" >/dev/null 2>&1
grep -q "concat_ws('|','INTAKE',untr,tri,wcos,wown,blk,prom,closed,p1,tmo,maxage_h)" "$T/sql.txt" \
  && ok "INTAKE SQL 五段 concat_ws 形（O-99670 口径锚）" || bad "INTAKE SQL 形漂移"
# 反向锚：旧病灶形（open_n 总数混淆未处理/在途）不得复活
grep -q "open_n" "$T/sql.txt" && bad "INTAKE open_n 混淆口径复活" || ok "INTAKE 无 open_n 混淆形"
unset COS_SCAN_SQL_CAPTURE
export COS_SCAN_STATE_DIR="$T/state"

# ── 案11：O-99610 deployed 分类——cos_required升COS/cto_final归CTO/
#          noise_closed·track_only出队/未列归CTO；计数入标题+快照 ──
rm -rf "$T/stateD"; export COS_SCAN_STATE_DIR="$T/stateD"
: > "$COS_SCAN_SEND_LOG"
cat > "$T/triage.csv" <<'EOF'
ticket,class,reason,evidence_ref,next_action
O-T005,cos_required,涉钱径/风险闸,tickets.db,CTO整理事实包升COS终检
O-T010,cto_final,工程控制面,tickets.db,CTO工程终检闭环
O-T011,noise_closed,验收测试件,tickets.db,关闭噪声
O-T013,track_only,转COS记事本持续跟踪,tickets.db,不阻塞工程票终检
EOF
export COS_SCAN_TRIAGE="$T/triage.csv"
# 票面重建：deployed 族五票——O-T005 cos_required/O-T010 cto_final/
# O-T011 noise_closed/O-T012 未列/O-T013 track_only；全零 PG 桩隔离他族
make_db "$COS_SCAN_DB" full >/dev/null 2>&1
sqlite3 "$COS_SCAN_DB" "DELETE FROM tickets; DELETE FROM transitions;" 2>/dev/null
insd(){ sqlite3 "$COS_SCAN_DB" "INSERT INTO tickets(ticket,state,prio,assignee) VALUES('$1','deployed',1,'');
INSERT INTO transitions(ticket,state,seat,ts) VALUES('$1','deployed','tester',$(jul $2));"; }
insd O-T005 $((NOW-3600)); insd O-T010 $((NOW-3600))
insd O-T011 $((NOW-3600)); insd O-T012 $((NOW-3600)); insd O-T013 $((NOW-3600))
cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat >/dev/null
printf '%s\n' "ESC|0|-|-|-|-|0
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|0|0
INTAKE|0|0|0|0|0|0|0|0|0|0"
EOF
chmod +x "$T/psql_stub.sh"
bash "$SCAN" >/dev/null 2>&1
# P0→COS 只载 cos_required 子集
grep -q '^SEND|COS .*P0 即时裁决' "$COS_SCAN_SEND_LOG" && ok "cos_required→COS(P0)" || bad "cosreq 未达COS"
grep -q 'cos_required 终检 1 票' "$COS_SCAN_SEND_LOG" && ok "P0 标题载子集计数" || bad "P0 计数缺"
grep -q 'O-T005' "$COS_SCAN_SEND_LOG" && ok "P0 清单载 cos_required 票" || bad "P0 清单缺 O-T005"
# P0 清单不混他类——cosreq bullet 行（title—detail 全长）不得载
# O-T010(cto)/O-T011(noise)/O-T012(未列)/O-T013(track)（注字跨行，按 bullet 行取证）
cosbody=$(grep 'cos_required 终检' "$COS_SCAN_SEND_LOG" | head -1)
printf '%s' "$cosbody" | grep -q 'O-T010\|O-T011\|O-T012\|O-T013' && bad "COS 件混入非 cos_required" || ok "COS 件零混类"
# P1→CTO 聚合=待分类终检口径+三类计数
grep -q 'SEND|CTO .*P1 聚合' "$COS_SCAN_SEND_LOG" && ok "终检聚合→CTO(P1)" || bad "终检聚合未达CTO"
grep -q '待 CTO 分类终检 3 票' "$COS_SCAN_SEND_LOG" && ok "ntot=3(noise/track出队)" || bad "ntot 计数错"
grep -q 'cos_required=1 cto_final=1 noise_closed=1 track_only=1 未列=1' "$COS_SCAN_SEND_LOG" && ok "四类+未列计数入投递" || bad "计数缺"
# 快照面计数在案（验收锚：cos_required/cto_final/noise_closed 入快照）
grep -q 'cos_required=1' "$COS_SCAN_STATE_DIR/latest.md" && grep -q 'noise_closed=1' "$COS_SCAN_STATE_DIR/latest.md" \
  && ok "快照载三类计数" || bad "快照计数缺"
# dedup：同态重跑——cosreq P0 与 finalcheck P1 双键皆静默
bash "$SCAN" >/dev/null 2>&1
[ "$(grep -c '^SEND|' "$COS_SCAN_SEND_LOG")" = 2 ] && ok "分类双键 dedup 静默" || bad "分类 dedup 破"
# CSV 缺席退化：全未列→ntot=全 deployed、cn=0 零 P0 cosreq
export COS_SCAN_TRIAGE="$T/absent.csv"; rm -rf "$T/stateD2"; export COS_SCAN_STATE_DIR="$T/stateD2"
: > "$COS_SCAN_SEND_LOG"
bash "$SCAN" >/dev/null 2>&1
grep -q '待 CTO 分类终检 5 票' "$COS_SCAN_SEND_LOG" && ok "CSV缺席退化全未列" || bad "缺席退化错"
grep -q 'cos_required=0' "$COS_SCAN_SEND_LOG" && ok "缺席 cn=0" || bad "缺席 cn 非零"
[ "$(grep -c '^SEND|COS' "$COS_SCAN_SEND_LOG")" = 0 ] && ok "cn=0 零COS件" || bad "cn=0 仍发COS"
export COS_SCAN_TRIAGE="$T/no_triage.csv"
export COS_SCAN_STATE_DIR="$T/state"

# ── 案12-14：O-99990 dispatched WIP 语义（对齐 ticket_nudge_watch）──
# 判据单源 tools/opstool/ticket_wip.sh：accepted|building=在建占用，
# 席册 O_POOL_SEATS(缺省 Dev Dev2)，帽 O_POOL_WIP_MAX(缺省1)。
insw(){ sqlite3 "$COS_SCAN_DB" "INSERT INTO tickets(ticket,state,prio,assignee) VALUES('$1','$2',1,'$3');
INSERT INTO transitions(ticket,state,seat,ts) VALUES('$1','$2','tester',$(jul $4));"; }
zero_pg(){ cat > "$T/psql_stub.sh" <<'EOF'
#!/bin/bash
cat >/dev/null
printf '%s\n' "ESC|0|-|-|-|-|0
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|0|0
INTAKE|0|0|0|0|0|0|0|0|0|0"
EOF
chmod +x "$T/psql_stub.sh"; }

# 案12：双席满WIP+公池dispatched超60m→不emit只进快照计数
rm -rf "$T/stateW"; export COS_SCAN_STATE_DIR="$T/stateW"
: > "$COS_SCAN_SEND_LOG"; zero_pg
sqlite3 "$COS_SCAN_DB" "DELETE FROM tickets; DELETE FROM transitions;" 2>/dev/null
insw O-W001 building  Dev  $((NOW-7000))   # Dev在建占用(116m<120m不emit)
insw O-W002 building  Dev2 $((NOW-7000))   # Dev2在建占用
insw O-W003 dispatched ''   $((NOW-3700))   # 公池61m——双席满WIP=WIP-blocked
bash "$SCAN" >/dev/null 2>&1
! grep -q 'O-W003' "$COS_SCAN_SEND_LOG" && ok "双席满WIP公池dispatched不emit(O-99990)" || bad "WIP-blocked误报"
grep -q 'wipblk_pool=1' "$COS_SCAN_STATE_DIR/latest.md" && ok "WIP-blocked计数入快照头" || bad "快照缺wipblk_pool"
grep -q 'pool O-W003' "$COS_SCAN_STATE_DIR/latest.md" && ok "WIP-blocked清单入快照" || bad "快照缺WIP清单"
# dedup 面：WIP-blocked 不产生 findings key——state.tsv 无 dispatched 键
! grep -q 'tk:O-W003:dispatched' "$COS_SCAN_STATE_DIR/state.tsv" 2>/dev/null \
  && ok "WIP-blocked零state键(非finding)" || bad "WIP-blocked污染state"

# 案13：一席空闲(Dev2在建/Dev空)+公池dispatched超60m→仍emit；
#      拨龄7h→空席不领≥6h 升 CTO pool_unclaimed 件（spec③）
rm -rf "$T/stateW2"; export COS_SCAN_STATE_DIR="$T/stateW2"
: > "$COS_SCAN_SEND_LOG"
sqlite3 "$COS_SCAN_DB" "DELETE FROM tickets WHERE ticket='O-W002'; DELETE FROM transitions WHERE ticket='O-W002';" 2>/dev/null
bash "$SCAN" >/dev/null 2>&1
grep -q 'O-W003' "$COS_SCAN_SEND_LOG" && ok "一席空闲公池dispatched仍emit" || bad "空席在册漏报"
sqlite3 "$COS_SCAN_DB" "UPDATE transitions SET ts=$(jul $((NOW-25200))) WHERE ticket='O-W003';" 2>/dev/null
bash "$SCAN" >/dev/null 2>&1
grep -q '公池空席不领超6h' "$COS_SCAN_SEND_LOG" && ok "空席不领6h升CTO件(pool_unclaimed)" || bad "6h升级件缺"

# 案14：指定席满编=排队不emit；席空后超阈emit（spec②）
rm -rf "$T/stateW3"; export COS_SCAN_STATE_DIR="$T/stateW3"
: > "$COS_SCAN_SEND_LOG"
sqlite3 "$COS_SCAN_DB" "DELETE FROM tickets; DELETE FROM transitions;" 2>/dev/null
insw O-W010 building   Dev  $((NOW-7000))    # Dev在建占用
insw O-W011 dispatched Dev  $((NOW-3700))    # 指定Dev——席满编→排队不emit
insw O-W012 dispatched Dev2 $((NOW-3700))    # Dev2无占用→照常emit
bash "$SCAN" >/dev/null 2>&1
! grep -q 'O-W011' "$COS_SCAN_SEND_LOG" && ok "指定席满编排队不emit" || bad "排队票误报"
grep -q 'O-W012' "$COS_SCAN_SEND_LOG" && ok "指定席空闲dispatched仍emit" || bad "席闲票漏报"
grep -q 'wipblk_seat=1' "$COS_SCAN_STATE_DIR/latest.md" && ok "排队计数入快照(seat)" || bad "seat wipblk缺"
# 席空后（Dev在建票消失）→O-W011超阈emit
sqlite3 "$COS_SCAN_DB" "DELETE FROM tickets WHERE ticket='O-W010'; DELETE FROM transitions WHERE ticket='O-W010';" 2>/dev/null
rm -rf "$T/stateW4"; export COS_SCAN_STATE_DIR="$T/stateW4"
: > "$COS_SCAN_SEND_LOG"
bash "$SCAN" >/dev/null 2>&1
grep -q 'O-W011' "$COS_SCAN_SEND_LOG" && ok "席空后排队票超阈emit" || bad "席空后仍不报"
export COS_SCAN_STATE_DIR="$T/state"

# ── 案15：O-100013 裁④——CTO延期转移在案的building票消费裁决不产超时件 ──
rm -rf "$T/stateD"; export COS_SCAN_STATE_DIR="$T/stateD"; : > "$COS_SCAN_SEND_LOG"
sqlite3 "$COS_SCAN_DB" "DELETE FROM tickets; DELETE FROM transitions;" 2>/dev/null
mkdef(){ # $1=ticket $2=defseat $3=defnote $4=defage_s
  sqlite3 "$COS_SCAN_DB" "INSERT INTO tickets(ticket,state,prio,assignee) VALUES('$1','building',1,'Dev2');
INSERT INTO transitions(ticket,state,seat,note,ts) VALUES('$1','building','Dev2','施工中',$(jul $((NOW-11600))));
INSERT INTO transitions(ticket,state,seat,note,ts) VALUES('$1','building','$2','$3',$(jul $((NOW-$4))));"; }
mkdef O-D001 CTO '负载守恒裁③显式延期——公池空无件可分流;解禁条件=票闭或挂账卡死实证' 10800
mkdef O-D002 CTO '负载守恒裁③延期——解禁时点=2020-01-01T00:00:00Z 已过' 10800
mkdef O-D003 CTO '负载守恒裁③延期——解禁时点=2099-01-01T00:00:00Z 未至' 10800
mkdef O-D004 CTO '负载守恒裁③延期——公池无件' 90000
mkdef O-D005 Dev2 '施工中——非裁决席不误抑' 10800
bash "$SCAN" >/dev/null 2>&1
! grep -q 'O-D001' "$COS_SCAN_SEND_LOG" && ok "延期裁在案(prose条件<24h)不重报" || bad "O-D001误报"
! grep -q 'O-D003' "$COS_SCAN_SEND_LOG" && ok "解禁时点未来ISO压至时点" || bad "O-D003误报"
grep -q 'O-D002' "$COS_SCAN_SEND_LOG" && ok "解禁时点已过照报(真阳性不削)" || bad "O-D002漏报"
grep -q 'O-D004' "$COS_SCAN_SEND_LOG" && ok "延期裁龄>24h陈旧复报" || bad "O-D004漏报"
grep -q 'O-D005' "$COS_SCAN_SEND_LOG" && ok "非裁决席note不误抑" || bad "O-D005误抑"

# ── 案16：O-100013 裁①——deployed票裁决在案出签名(cosreq消费) ──
rm -rf "$T/stateE"; export COS_SCAN_STATE_DIR="$T/stateE"; : > "$COS_SCAN_SEND_LOG"
sqlite3 "$COS_SCAN_DB" "DELETE FROM tickets; DELETE FROM transitions;" 2>/dev/null
insw O-E001 deployed '' $((NOW-3600))
insw O-E002 deployed '' $((NOW-3600))
insw O-E003 deployed '' $((NOW-3600))
printf 'ticket,cls,reason\nO-E001,cos_required,x\nO-E002,cos_required,x\nO-E003,cos_required,x\n' > "$T/triage_e.csv"
export COS_SCAN_TRIAGE="$T/triage_e.csv"
cat > "$T/psql_stub.sh" <<EOF
#!/bin/bash
cat >/dev/null
printf '%s\n' "ADJUD|O-E001|$((NOW-1800))
ADJUD|O-E003|$((NOW-7200))
ESC|0|-|-|-|-|0
TRANSIT|0|0
DEPLOYFAIL|0|0
LANDFAIL|0|0
INTAKE|0|0|0|0|0|0|0|0|0|0"
EOF
chmod +x "$T/psql_stub.sh"
bash "$SCAN" >/dev/null 2>&1
grep -q 'cos_required 终检 2 票' "$COS_SCAN_SEND_LOG" && ok "裁决在案票出cosreq签名(E001抑/E003裁早于部署不抑→cn=2)" || bad "cosreq裁决消费失效"
grep -q 'track_only=1' "$COS_SCAN_SEND_LOG" && ok "被抑票归track_only计数面" || bad "track_only计数缺"
export COS_SCAN_TRIAGE="$T/no_triage.csv"
export COS_SCAN_STATE_DIR="$T/state"

echo "== cos_scan_test: $PASS ok / $FAIL fail =="
[ "$FAIL" = 0 ]
