#!/usr/bin/env bash
# breaker_heal_test.sh —— O-70020 预算闸日界自愈+事故型升件+帽制量表桩测
# （全程桩 psql 零真库零真LLM——STUB_* 注入面同 budget_gate_test 先例）：
# 矩阵=未跳闸静默/计数超额不愈/日界清零自愈复位+参数调整载证据/
# 常规型不升件/事故型(单日token>80%额|单场巨烧|破因未载)自愈仍升件/
# 量表行当日幂等/读败不复位 fail-closed。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
HEAL="$HERE/breaker_heal.sh"
T=$(mktemp -d /tmp/bheal-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin"
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""
for a in "$@"; do
	[ "$prev" = "-c" ] && sql="$a"
	[ "$prev" = "-v" ] && printf 'varg:%s\n' "$a" >> "${PSQL_LOG:-/dev/null}"
	prev="$a"
done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
	*cognition_daily*) echo "OK" ;;
	*FROM\ app_config*) printf '%s\n' "$STUB_CFG" ;;
	*参数调整*key=cognition.budget.tripped*) printf '%s\n' "$STUB_TRIP" ;;
	*session_id*) echo "${STUB_BURN:-0}" ;;
	*ops_event*唤起*) echo "${STUB_SESS:-0}" ;;
	*fin_llm_usage*) echo "${STUB_PROMPT:-0}" ;;
	*tripped*RETURNING*) echo "cognition.budget.tripped" ;;
	INSERT*|UPDATE*|SELECT\ ops_esc*) echo "OK" ;;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"

CFG_OK='cognition.budget.tripped|true
cognition.budget.daily_sessions|36
cognition.budget.daily_prompt_tokens|200000000
cognition.inflight.cache_discount|0.1'
TRIP_ROUTINE='2026-12-05|key=cognition.budget.tripped 旧=false 新=true 证据=budget_gate 破因=daily_sessions sessions=24/36 prompt_delta=106239254/200000000——复机归业主显式复位(闸不自清)'
TRIP_HEAVY='2026-12-05|key=cognition.budget.tripped 旧=false 新=true 证据=budget_gate 破因=daily_prompt_tokens sessions=4/36 prompt_delta=170000000/200000000——复机归业主显式复位(闸不自清)'
TRIP_MANUAL='2026-12-06|key=cognition.budget.tripped 旧=true 新=false 证据=业主令复位——日界自愈细胞上线前最后人工复位'

run_heal() {
	rm -f "$T/psql.log"
	env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" REPORT_ENV_FILE="$T/env" \
		PSQL_LOG="$T/psql.log" STUB_CFG="${STUB_CFG:-$CFG_OK}" \
		STUB_TRIP="${STUB_TRIP-$TRIP_ROUTINE}" STUB_SESS="${STUB_SESS:-0}" \
		STUB_PROMPT="${STUB_PROMPT:-0}" STUB_BURN="${STUB_BURN:-0}" \
		bash "$HEAL" >/dev/null 2>&1
}

# ① tripped=false → 零复位零升件,量表行仍写
STUB_CFG="${CFG_OK/tripped|true/tripped|false}" run_heal
[ $? -eq 0 ] && ok "tripped=false 静默退出" || bad "tripped=false 非零退"
! grep -q "value='false'::jsonb" "$T/psql.log" && ok "false 态零复位写" || bad "false 态误复位"
! grep -q "varg:note=.*breaker_heal" "$T/psql.log" && ok "false 态零自愈审计行" || bad "false 态审计行出现"
grep -q "cognition_daily" "$T/psql.log" && ok "量表行照写(独立于闸态)" || bad "量表行缺"

# ② tripped=true 但当日计数仍超额 → 不愈(闸仍合法死刑)
STUB_SESS=36 run_heal   # 36+1>36 sessions 满额
! grep -q "value='false'::jsonb" "$T/psql.log" && ok "sessions 满额不愈" || bad "满额误愈"
STUB_SESS=0 STUB_PROMPT=200000001 run_heal
! grep -q "value='false'::jsonb" "$T/psql.log" && ok "prompt 超额不愈" || bad "prompt 超额误愈"
unset STUB_SESS STUB_PROMPT

# ③ 日界清零+常规型破因(sessions撞顶/prompt53%) → 自愈复位+参数调整载证据,不升件
run_heal
[ $? -eq 0 ] && ok "清零态自愈退出" || bad "自愈径非零退"
grep -q "UPDATE app_config SET value='false'::jsonb WHERE key='cognition.budget.tripped' AND value='true'::jsonb" "$T/psql.log" \
	&& ok "复位带 value='true' 守护谓词(防覆写竞态)" || bad "复位守护谓词缺"
grep -q "breaker_heal" "$T/psql.log" && grep -q "参数调整" "$T/psql.log" \
	&& ok "自愈落参数调整审计行" || bad "自愈审计行缺"
grep -q "破因=daily_sessions" "$T/psql.log" && ok "审计行载破因回查" || bad "破因未载"
grep -q "varg:note=.*sessions=0/36" "$T/psql.log" && ok "审计行载当日计数" || bad "当日计数缺"
grep -q "做梦机.,.复审机" "$T/psql.log" && ok "自愈sessions口径含复审机(与budget_gate七席同)" || bad "自愈sessions口径漏复审机"
! grep -q "varg:scp=budget_tripped" "$T/psql.log" && ok "常规型不升件(不骚扰业主)" || bad "常规型误升件"

# ④ 事故型=单日token破80%额 → 仍自愈但升件请业主审
STUB_TRIP="$TRIP_HEAVY" run_heal
grep -q "value='false'::jsonb" "$T/psql.log" && ok "事故型仍自愈(活着候审)" || bad "事故型未愈"
grep -q "varg:scp=budget_tripped" "$T/psql.log" && grep -q "varg:cls=资金闸" "$T/psql.log" \
	&& ok "事故型升件 scope=budget_tripped class=资金闸" || bad "事故型升件缺/错键"
grep -q "varg:prefix=budget_tripped_selfheal" "$T/psql.log" && ok "事故升件 prefix 日界去重键" || bad "事故 prefix 缺"
grep -q "请业主审\|业主审" "$T/psql.log" && ok "升件载请业主审语" || bad "审语缺"

# ⑤ 事故型=单场巨烧(weighted>5M) → 升件
STUB_TRIP="$TRIP_ROUTINE" STUB_BURN=6000000 run_heal
grep -q "varg:scp=budget_tripped" "$T/psql.log" && ok "单场巨烧>5M 升件" || bad "巨烧漏升件"
STUB_BURN=100 run_heal
! grep -q "varg:scp=budget_tripped" "$T/psql.log" && ok "巨烧≤5M 不升件" || bad "小烧误升件"
unset STUB_BURN

# ⑥ 破因未载(置位无闸证据行——保守按事故型) → 升件
STUB_TRIP='' run_heal
grep -q "value='false'::jsonb" "$T/psql.log" && ok "未载型仍自愈" || bad "未载型未愈"
grep -q "varg:scp=budget_tripped" "$T/psql.log" && ok "破因未载保守升件" || bad "未载型漏升件"
STUB_TRIP="$TRIP_MANUAL" run_heal   # 最新行为新=false→当前 true 系人工再置,无闸证据
grep -q "varg:scp=budget_tripped" "$T/psql.log" && ok "复位后再置=未载保守升件" || bad "再置型漏升件"

# ⑦ 读败面 fail-closed——计数读不出不复位(不猜默认不放行同闸判例)
STUB_SESS=abc run_heal
! grep -q "value='false'::jsonb" "$T/psql.log" && ok "sessions 读败不愈" || bad "读败误愈"
STUB_SESS=0 STUB_PROMPT=xyz run_heal
! grep -q "value='false'::jsonb" "$T/psql.log" && ok "prompt 读败不愈" || bad "prompt 读败误愈"
unset STUB_SESS STUB_PROMPT

echo "breaker_heal_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
