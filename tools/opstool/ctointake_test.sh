#!/bin/bash
# ctointake_test.sh —— ctointake.sh 桩测（O-99560 票B）
# CTO_INTAKE_PSQL 桩：stdin=SQL 留痕 $CTO_INTAKE_SQL_LOG，stdout=夹具行。
# 覆盖：top 序/list 过滤/show/metrics 展示+--write 落量表/snapshot
# derived 标/triage SQL 形+闭集拒+safe_key 注入面。
set -uo pipefail
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
CLI="$(cd "$(dirname "$0")" && pwd)/ctointake.sh"
PASS=0; FAIL=0
ok(){ PASS=$((PASS+1)); echo "  ok $1"; }
bad(){ FAIL=$((FAIL+1)); echo "  FAIL $1"; }

export CTO_INTAKE_SQL_LOG="$T/sql.log" CTO_INTAKE_SNAP="$T/snap.md" \
  CTO_INTAKE_NOW=1766000000 CTO_INTAKE_PSQL="$T/psql_stub.sh"

cat > "$CTO_INTAKE_PSQL" <<'EOF'
#!/bin/bash
cat > "$CTO_INTAKE_SQL_LOG"
# 按 SQL 形分派夹具（写径 SELECT ops_cto_triage / INSERT 量表 回显）
if grep -q 'ops_cto_triage' "$CTO_INTAKE_SQL_LOG"; then echo "424242"; exit 0; fi
if grep -q 'INSERT INTO ops_event' "$CTO_INTAKE_SQL_LOG"; then exit 0; fi
cat <<'ROWS'
open_untriaged|37
actionable|85
seg|open_untriaged|60
seg|triaged|10
seg|waiting_cos|7
seg|waiting_owner|1
seg|blocked|15
seg|promoted|2
seg|closed|22
state|open|60
state|blocked|15
state|closed|22
src|esc|50
src|hou|35
cls|live_drought|12
prio|1|3
prio|2|52
age|<1h|10
age|1-24h|40
age|1-7d|30
age|>7d|5
timeout|4
blocked|15
maxage_s|407000
oldest|esc:9|407000|live 终局断流——live在册=0
oldest|hou:77|200000|对账/ledger_diff
oldest|desk:81410|90000|工单/earn-digest
ROWS
EOF
chmod +x "$CTO_INTAKE_PSQL"

echo "== ctointake_test =="

# ── 案1：top——未终态序输出+dk 行 ──────────────────────────────
: > "$CTO_INTAKE_SQL_LOG"
out=$(bash "$CLI" top 5 2>&1)
echo "$out" | grep -q 'cto_intake top' && ok "top 头" || bad "top 头缺"
grep -q "state NOT IN ('closed','promoted')" "$CTO_INTAKE_SQL_LOG" && ok "top 未终态闸" || bad "top 闸缺"
grep -q 'LIMIT 5' "$CTO_INTAKE_SQL_LOG" && ok "top LIMIT 透传" || bad "top LIMIT 缺"
echo "$out" | grep -q 'dk=' && ok "top 带 dedupe_key" || bad "top dk 缺"
# O-99670 五段分桶——top 头下 seg 汇总行（open→open_untriaged 规格名）
echo "$out" | grep -q '分桶 open_untriaged=60' && echo "$out" | grep -q 'waiting_cos=7' \
  && echo "$out" | grep -q 'closed=22' \
  && ok "top 五段分桶行" || bad "top 分桶缺/错: $(echo "$out" | grep 分桶)"

# ── 案2：list 过滤——WHERE 拼接+safe_key ──────────────────────
: > "$CTO_INTAKE_SQL_LOG"
bash "$CLI" list --state open --class live_drought --source esc --limit 7 >/dev/null 2>&1
grep -q "state='open'" "$CTO_INTAKE_SQL_LOG" && grep -q "class='live_drought'" "$CTO_INTAKE_SQL_LOG" \
  && grep -q "source='esc'" "$CTO_INTAKE_SQL_LOG" && grep -q 'LIMIT 7' "$CTO_INTAKE_SQL_LOG" \
  && ok "list 三过滤+limit" || bad "list 过滤拼接错"
bash "$CLI" list --state "x';DROP" >/dev/null 2>&1 && bad "list 注入未拒" || ok "list 非法字符集拒"
bash "$CLI" show "dk';DROP" >/dev/null 2>&1 && bad "show 注入未拒" || ok "show 非法字符集拒"

# ── 案3：show——dedupe_key 进 SQL+未中行提示 ───────────────────
: > "$CTO_INTAKE_SQL_LOG"
out=$(bash "$CLI" show 'esc:9' 2>&1)
grep -q "dedupe_key='esc:9'" "$CTO_INTAKE_SQL_LOG" && ok "show dk 参数化位" || bad "show SQL 错"
echo "$out" | grep -q '不在册' && bad "show 夹具行被误判缺" || ok "show 命中行放行"

# ── 案4：metrics 展示——位置字段解析（oldest| 三段不炸算）─────
out=$(bash "$CLI" metrics 2>&1)
echo "$out" | grep -q 'open_untriaged.*37' && ok "metrics open_untriaged=37" || bad "metrics open_untriaged 缺"
echo "$out" | grep -q 'maxage_s' && ok "metrics maxage 行" || bad "metrics maxage 缺"
echo "$out" | grep -q 'live 终局断流' && ok "metrics oldest 标题带出" || bad "oldest 解析破"
# O-99670 五段 seg 行展示——规格名 open_untriaged/triaged/waiting_cos/promoted/closed
echo "$out" | grep -q 'seg.*open_untriaged.*60' && echo "$out" | grep -q 'seg.*waiting_cos.*7' \
  && echo "$out" | grep -q 'seg.*promoted.*2' && echo "$out" | grep -q 'seg.*closed.*22' \
  && ok "metrics 五段 seg 行" || bad "metrics seg 段缺: $(echo "$out" | grep seg)"
grep -q "WHEN 'open' THEN 'open_untriaged'" "$CTO_INTAKE_SQL_LOG" \
  && ok "metrics SQL 五段映射形" || bad "metrics seg SQL 缺"
echo "$out" | grep -q '量表已落' && bad "未 --write 不该落账" || ok "metrics 默认不写库"

# ── 案5：metrics --write——量表行形+ticket 钉死 ────────────────
: > "$CTO_INTAKE_SQL_LOG"
out=$(bash "$CLI" metrics --write 2>&1)
grep -q "INSERT INTO ops_event" "$CTO_INTAKE_SQL_LOG" && ok "--write 走 INSERT" || bad "--write 未写"
grep -q "seat.*CTO\|'CTO'" "$CTO_INTAKE_SQL_LOG" && grep -q "cto_intake_backlog" "$CTO_INTAKE_SQL_LOG" \
  && ok "量表 seat/ticket 钉死" || bad "量表行形错"
grep -q "open_untriaged=37" "$CTO_INTAKE_SQL_LOG" && ok "量表 note 载 open_untriaged=37" || bad "量表 note 缺 open_untriaged"
grep -q "seg: open_untriaged:60" "$CTO_INTAKE_SQL_LOG" && grep -q "waiting_cos:7" "$CTO_INTAKE_SQL_LOG" \
  && ok "量表 note 载五段 seg" || bad "量表 note 缺 seg 段"
echo "$out" | grep -q '量表已落' && ok "--write 回显落账" || bad "--write 回显缺"

# ── 案6：snapshot——derived 标+落盘 ───────────────────────────
out=$(bash "$CLI" snapshot 2>&1)
[ -f "$CTO_INTAKE_SNAP" ] && ok "snapshot 落盘" || bad "snapshot 未落盘"
grep -q 'derived/rebuildable' "$CTO_INTAKE_SNAP" && ok "snapshot 标 derived" || bad "derived 标缺"
grep -q 'ops_cto_intake' "$CTO_INTAKE_SNAP" && ok "snapshot 指真源 view" || bad "真源指路缺"

# ── 案7：triage——SQL 形/闭集拒/幂等回显 ──────────────────────
: > "$CTO_INTAKE_SQL_LOG"
out=$(bash "$CLI" triage hou 42 cto_auto '{"evidence":"ops_event#1 实证","next":"派单"}' 2>&1)
grep -q "ops_cto_triage('hou',42,'cto_auto'" "$CTO_INTAKE_SQL_LOG" \
  && grep -q "::jsonb" "$CTO_INTAKE_SQL_LOG" && ok "triage SQL 形" || { bad "triage SQL 形错"; cat "$CTO_INTAKE_SQL_LOG"; }
echo "$out" | grep -q 'id=424242' && ok "triage 返 id 回显" || bad "triage id 回显缺"
# 闭集拒——零 SQL 落痕
: > "$CTO_INTAKE_SQL_LOG"
bash "$CLI" triage bad 1 cto_auto '{}' >/dev/null 2>&1 && bad "tt 闭集未拒" || ok "tt 闭集拒"
bash "$CLI" triage hou 1 bogus '{}' >/dev/null 2>&1 && bad "tri 闭集未拒" || ok "tri 闭集拒"
bash "$CLI" triage hou abc cto_auto '{}' >/dev/null 2>&1 && bad "tid 非整数未拒" || ok "tid 整数闸"
bash "$CLI" triage hou 1 cto_auto "{bad" >/dev/null 2>&1 && bad "payload 非 json 未拒" || ok "payload json 粗闸"
bash "$CLI" triage hou 1 cto_auto "{'e':1}" >/dev/null 2>&1 && bad "payload 单引号未拒" || ok "payload 单引号拒"
[ ! -s "$CTO_INTAKE_SQL_LOG" ] && ok "拒径零 SQL 落痕" || bad "拒径仍发 SQL"
# payload 透传进 ::jsonb 位
: > "$CTO_INTAKE_SQL_LOG"
bash "$CLI" triage esc 9 cos_decision '{"evidence":"e","escalate_to":"COS"}' >/dev/null 2>&1
grep -q 'escalate_to' "$CTO_INTAKE_SQL_LOG" && ok "payload 透传服务端" || bad "payload 未透传"

# 服务端拒径——ON_ERROR_STOP rc=3+拒因合流可读（O-99560 实证病灶：
# 旧径 psql 无 ON_ERROR_STOP+stderr吞=RAISE拒写装成功 id=空）
cat > "$CTO_INTAKE_PSQL" <<'EOF'
#!/bin/bash
cat > "$CTO_INTAKE_SQL_LOG"
if grep -q 'ops_cto_triage' "$CTO_INTAKE_SQL_LOG"; then
  echo "ERROR:  ops_cto_triage: evidence 必填——无证据分诊拒写" >&2
  exit 3
fi
echo "open|1"
EOF
chmod +x "$CTO_INTAKE_PSQL"
: > "$CTO_INTAKE_SQL_LOG"
out=$(bash "$CLI" triage esc 97359 noise_duplicate '{"next":"x"}' 2>&1); rc=$?
[ "$rc" = 1 ] && echo "$out" | grep -q '拒/败' && echo "$out" | grep -q 'evidence 必填' \
  && ok "服务端拒因透传+rc=1" || bad "服务端拒径失真 rc=$rc out=$out"
# rc=0 但返值非 id（异常形）同样 loud 拒
cat > "$CTO_INTAKE_PSQL" <<'EOF'
#!/bin/bash
cat > "$CTO_INTAKE_SQL_LOG"
if grep -q 'ops_cto_triage' "$CTO_INTAKE_SQL_LOG"; then echo "notanid"; exit 0; fi
echo "open|1"
EOF
chmod +x "$CTO_INTAKE_PSQL"
out=$(bash "$CLI" triage hou 1 cto_auto '{"evidence":"e"}' 2>&1); rc=$?
[ "$rc" = 1 ] && echo "$out" | grep -q '返值异常' && ok "非id返值 loud 拒" || bad "非id返值放行 rc=$rc"

# ── 案8：用法/缺参 ────────────────────────────────────────────
bash "$CLI" >/dev/null 2>&1 && bad "无参未拒" || ok "无参 rc=2"
bash "$CLI" triage hou 1 >/dev/null 2>&1 && bad "triage 缺 tri 未拒" || ok "triage 缺参拒"

echo "== ctointake_test: $PASS ok / $FAIL fail =="
[ "$FAIL" = 0 ]
