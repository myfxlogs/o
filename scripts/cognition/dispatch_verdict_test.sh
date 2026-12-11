#!/usr/bin/env bash
# dispatch_verdict_test.sh —— O-100009 裁定机触发拍桩测（全程桩
# psql/systemctl/systemd-run 零真库零真 spawn）。验:
# ①阈下零唤（pend<5∧oldest<24h） ②pend≥5唤 ③oldest>24h唤
# ④链哑升件哨（阈内∧24h无唤起→ops_esc） ⑤冷却覆盖抑制
# ⑥新maxid破覆盖放行 ⑦60min硬地板 ⑧全链spawn环境面
# ⑨spawn落败→唤起败行。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
DV="$HERE/dispatch_verdict.sh"
T=$(mktemp -d /tmp/dispverd-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin"
cat > "$T/env" <<'EOF'
FIN_PG_DSN=postgres://stub/fin
EOF
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
[ -z "$sql" ] && [ ! -t 0 ] && sql=$(cat)
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
  *pg_advisory_lock*) echo "${T_WIN_ID:-424242}"; exit 0;;
  *fin_econ_lesson*) printf '%s %s %s %s\n' "${T_PEND_N:-0}" "${T_OLDEST_H:-0}" "${T_MAX_ID:-0}" "${T_LAST_WAKE_H:--1}"; exit 0;;
  *maxid=*) echo "${T_LAST_MAXID:-0}"; exit 0;;
  *max\(e.ts*|*max\(e.ts\)*) echo "${T_LAST_WAKE_MIN:--1}"; exit 0;;
  *app_config*) printf '%s\n' \
    'cognition.autonomy.enabled|true' \
    'cognition.budget.tripped|false' \
    'cognition.budget.daily_sessions|100' \
    'cognition.budget.daily_prompt_tokens|999999999'; exit 0;;
  *count\(\*\)\ FROM\ ops_event*) echo 0; exit 0;;
  *sum\(prompt_delta\)*|*sum\(prompt_delta\)*) echo 0; exit 0;;
  *ops_esc*) echo 1; exit 0;;
  INSERT*) echo "INSERT 0 1";;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
cat > "$T/bin/systemctl" <<'EOF'
#!/usr/bin/env bash
exit 0 # list-units 空集=无在飞会话
EOF
chmod +x "$T/bin/systemctl"
cat > "$T/bin/systemd-run" <<'EOF'
#!/usr/bin/env bash
echo "$@" >> "${RUN_LOG:-/dev/null}"
[ "${T_SPAWN_FAIL:-0}" = 1 ] && exit 1
exit 0
EOF
chmod +x "$T/bin/systemd-run"

run_dv() { # 余参=桩应答覆写 env 操作数式
  env PATH="$T/bin:$PATH" REPORT_ENV_FILE="$T/env" PSQL_LOG="$T/psql.log" \
    RUN_LOG="$T/run.log" T_PEND_N="${T_PEND_N:-0}" T_OLDEST_H="${T_OLDEST_H:-0}" \
    T_MAX_ID="${T_MAX_ID:-0}" T_LAST_WAKE_H="${T_LAST_WAKE_H:--1}" \
    T_LAST_MAXID="${T_LAST_MAXID:-0}" T_LAST_WAKE_MIN="${T_LAST_WAKE_MIN:--1}" \
    T_SPAWN_FAIL="${T_SPAWN_FAIL:-0}" "$@" bash "$DV" 2>&1
}
reset_logs() { : > "$T/psql.log"; : > "$T/run.log"; }

# ── 案① 阈下零唤 ──
reset_logs
O1=$(run_dv T_PEND_N=3 T_OLDEST_H=5 VRT_DRY=1)
printf '%s' "$O1" | grep -q 'trigger=none' && ok "① 阈下零唤" || bad "① 阈下应零唤（实得:$O1）"
[ ! -s "$T/run.log" ] && ok "①b 阈下零spawn" || bad "①b 阈下误spawn"

# ── 案② pend≥5 唤 ──
reset_logs
O2=$(run_dv T_PEND_N=6 T_OLDEST_H=1 T_MAX_ID=100 VRT_DRY=1)
printf '%s' "$O2" | grep -q 'trigger=econlesson maxid=100' && ok "② pend≥5触发" || bad "② pend≥5应触发（实得:$O2）"

# ── 案③ oldest>24h 唤（n<5）──
reset_logs
O3=$(run_dv T_PEND_N=2 T_OLDEST_H=30 T_MAX_ID=50 VRT_DRY=1)
printf '%s' "$O3" | grep -q 'trigger=econlesson' && ok "③ 陈年案触发" || bad "③ oldest>24h应触发（实得:$O3）"

# ── 案④ 链哑升件哨：阈内∧最近唤起>24h→ops_esc ──
reset_logs
run_dv T_PEND_N=6 T_OLDEST_H=30 T_MAX_ID=100 T_LAST_WAKE_H=30 T_LAST_WAKE_MIN=2000 T_LAST_MAXID=90 VRT_DRY=1 >/dev/null
if grep -q 'ops_esc' "$T/psql.log"; then ok "④ 链哑24h→升件哨"; else bad "④ 链哑应升件（psql.log无ops_esc）"; fi
# 对照：最近唤起<24h=链活不升件
reset_logs
run_dv T_PEND_N=6 T_OLDEST_H=30 T_MAX_ID=100 T_LAST_WAKE_H=2 VRT_DRY=1 >/dev/null
if grep -q 'ops_esc' "$T/psql.log"; then bad "④b 链活误升件"; else ok "④b 链活不升件"; fi

# ── 案⑤ 冷却覆盖抑制：120min<3h 且 maxid 已覆盖 ──
reset_logs
O5=$(run_dv T_PEND_N=6 T_OLDEST_H=2 T_MAX_ID=100 T_LAST_WAKE_MIN=120 T_LAST_MAXID=100 VRT_DRY=1)
printf '%s' "$O5" | grep -q 'suppress=cooldown' && ok "⑤ 冷却覆盖抑制" || bad "⑤ 应冷却抑制（实得:$O5）"

# ── 案⑥ 新 maxid 破覆盖放行（120min>60min地板）──
reset_logs
O6=$(run_dv T_PEND_N=6 T_OLDEST_H=2 T_MAX_ID=101 T_LAST_WAKE_MIN=120 T_LAST_MAXID=100 VRT_DRY=1)
printf '%s' "$O6" | grep -q 'trigger=econlesson' && ok "⑥ 新maxid破覆盖" || bad "⑥ 新案应放行（实得:$O6）"

# ── 案⑦ 60min 硬地板：新 maxid 也退 ──
reset_logs
O7=$(run_dv T_PEND_N=6 T_OLDEST_H=2 T_MAX_ID=101 T_LAST_WAKE_MIN=30 T_LAST_MAXID=100 VRT_DRY=1)
printf '%s' "$O7" | grep -q 'suppress=floor60' && ok "⑦ 60min硬地板" || bad "⑦ 应地板抑制（实得:$O7）"

# ── 案⑧ 全链 spawn：唤起行+systemd-run 环境面 ──
reset_logs
O8=$(run_dv T_PEND_N=6 T_OLDEST_H=1 T_MAX_ID=100 T_LAST_WAKE_MIN=200 T_LAST_MAXID=90)
printf '%s' "$O8" | grep -q '唤起 o-verdict-' && ok "⑧ spawn唤起" || bad "⑧ 应spawn（实得:$O8）"
grep -q 'COG_ROLE=verdict' "$T/run.log" && ok "⑧b COG_ROLE=verdict" || bad "⑧b role错（$(cat "$T/run.log" 2>/dev/null)）"
grep -q 'verdict_runbook.md' "$T/run.log" && ok "⑧c COG_RUNBOOK注入" || bad "⑧c runbook错"
grep -q "seat='裁定机'.*唤起\|'裁定机','唤起'" "$T/psql.log" && ok "⑧d 唤起行seat=裁定机" || bad "⑧d 唤起行seat错"

# ── 案⑨ spawn落败→唤起败行 ──
reset_logs
run_dv T_PEND_N=6 T_OLDEST_H=1 T_MAX_ID=100 T_LAST_WAKE_MIN=200 T_LAST_MAXID=90 T_SPAWN_FAIL=1 >/dev/null
if grep -q "唤起败" "$T/psql.log"; then ok "⑨ spawn败→唤起败行"; else bad "⑨ spawn败应落唤起败"; fi

echo "dispatch_verdict_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
