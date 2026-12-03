#!/usr/bin/env bash
# run_econ_test.sh —— O-59241 续会话有界+outcome账+状态卡注入桩测
# （run_usage_test 同型桩架——桩 devin+桩 psql 零真库零真LLM）。验:
# ①续会话阈内→--continue ②steps达阈→禁续 ③prompt达阈→禁续
# ④阈键读败→禁续(fail-closed) ⑤usage读败/零行→禁续 ⑥outcome
#   action/noop/blocked/unknown 四态落账 ⑦机械状态卡注入 prompt。
# STUB_LIM=阈键行组 STUB_RU=最近usage STUB_OC=同unit收口 outcome=词应答。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
RUN="$HERE/run.sh"
T=$(mktemp -d /tmp/runecon-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin" "$T/rt"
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
	*session_max*) printf '%s\n' "${STUB_LIM:-}" ;;
	*fin_llm_usage*role*) printf '%s' "${STUB_RU:-}" ;;
	*outcome=*action*noop*) printf '%s\n' "${STUB_OC:-}" ;;
	*fin_llm_usage*session_id*|*FROM\ fin_llm_usage*) printf '%s' "${STUB_LAST:-}" ;;
	*self_state*) printf '%s\n' "SS:部署x/未决2/工单3/NAV12000/闸净" ;;
	*'部署'*) printf '%s\n' "DEP:deploy abc123 rc=0" ;;
	*ops_esc_pending*) printf '%s\n' "#9 断流/x(v85)" ;;
	*NOT\ closed*) printf '%s\n' "#11 O-59241 唤起经济" ;;
	*fin_cmc_write_intent*) printf '%s\n' "armed-1 Sell/open@0.30" ;;
	*会话收口*) printf '%s\n' "CO:上轮收口 note" ;;
	INSERT*|UPDATE*|SELECT\ ops_esc*) echo "1" ;;
esac
exit 0
STUB
cat > "$T/bin/devin" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${DEVIN_ARGS_LOG:-/dev/null}"
[ "${1:-}" = "list" ] && { echo "${STUB_LIST:-[]}"; exit 0; }
export_path=""; prev=""
for a in "$@"; do [ "$prev" = "--export" ] && export_path="$a"; prev="$a"; done
echo "[stub-devin] ran"
[ "${STUB_EXPORT:-good}" = good ] && printf '{"session_id":"sess-a","final_metrics":{"total_steps":10,"total_prompt_tokens":100,"total_cached_tokens":90,"total_completion_tokens":5}}\n' > "$export_path"
exit "${STUB_RC:-0}"
STUB
cat > "$T/bin/git" <<'STUB'
#!/usr/bin/env bash
exit 1
STUB
chmod +x "$T/bin/"*
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"
printf '# stub\n' > "$T/runbook.md"

LIM_OK=$'cognition.budget.session_max_steps|80\ncognition.budget.session_max_prompt_tokens|8000000'

run_case() { # $1=tag
	rm -f "$T/psql.log" "$T/devin-args.log"
	env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" \
		O_WORKER_RUNTIME_DIR="$T/rt" O_WORKER_DEVIN_BIN="$T/bin/devin" \
		REPORT_ENV_FILE="$T/env" COG_RUNBOOK="$T/runbook.md" \
		COG_UNIT="u-$1" COG_ROLE=cognition COG_EXPORT_WAIT_S=2 \
		PSQL_LOG="$T/psql.log" DEVIN_ARGS_LOG="$T/devin-args.log" \
		STUB_LIST="${STUB_LIST:-[]}" STUB_EXPORT="${STUB_EXPORT:-good}" \
		STUB_LAST="${STUB_LAST:-}" STUB_LIM="${STUB_LIM:-$LIM_OK}" \
		STUB_RU="${STUB_RU:-}" STUB_OC="${STUB_OC-}" \
		STUB_RC="${STUB_RC:-0}" \
		bash "$RUN" >/dev/null 2>&1
}
has_continue() { grep -q -- "--continue" "$T/devin-args.log"; }
outcome_note() { grep "^varg:" "$T/psql.log" | grep "outcome=" | tail -1; }

# ①阈内 resume→--continue 在位
STUB_LIST='[{"session_id":"sess-a"}]' STUB_RU='50|9000' run_case cont_ok
has_continue && ok "steps50/8M 阈内→--continue" || bad "阈内竟禁续"
# ②steps 达阈(≥80)→禁续降级 new
STUB_RU='80|9000' run_case steps_over
! has_continue && ok "steps=80 达阈→禁 --continue" || bad "steps 达阈仍续"
# ③prompt 达阈(≥8M)→禁续
STUB_RU='10|8000000' run_case prompt_over
! has_continue && ok "prompt=8M 达阈→禁 --continue" || bad "prompt 达阈仍续"
# ④阈键读败→fail-closed 禁续
STUB_RU='10|100' STUB_LIM='' run_case lim_bad
! has_continue && ok "阈键读败→fail-closed 禁续" || bad "阈键读败仍续"
# ⑤usage 读败/零行→fail-closed 禁续
STUB_RU='' run_case ru_bad
! has_continue && ok "usage 零行→fail-closed 禁续" || bad "usage 读败仍续"

# ⑥outcome 五态——只认同unit outcome=词面(复审#59572①:禁全局跨席计数,
# runbook 收口契 outcome=<词>为唯一真源;缺证/亡场=unknown 不虚构)
STUB_LIST='[]' STUB_OC=action run_case oc_action
outcome_note | grep -q "outcome=action" && ok "同unit收口 outcome=action→action" \
	|| bad "action 判错: $(outcome_note)"
STUB_OC=noop run_case oc_noop
outcome_note | grep -q "outcome=noop" && ok "同unit收口 outcome=noop→noop" \
	|| bad "noop 判错: $(outcome_note)"
STUB_OC=blocked run_case oc_blocked
outcome_note | grep -q "outcome=blocked" && ok "同unit收口 outcome=blocked→blocked" \
	|| bad "blocked 判错: $(outcome_note)"
STUB_OC='' run_case oc_noew
outcome_note | grep -q "outcome=unknown" && ok "同unit证据缺→unknown不虚构noop" \
	|| bad "缺证判错: $(outcome_note)"
STUB_EXPORT=none STUB_RC=1 run_case oc_unknown
outcome_note | grep -q "outcome=unknown" && ok "亡场→outcome=unknown" \
	|| bad "unknown 判错: $(outcome_note)"
# 结构回归:全局跨席计数径已除(seat NOT IN 面不再存在于 run.sh)
! grep -q "seat NOT IN" "$RUN" && ok "全局跨席计数径已除(run.sh 无 seat NOT IN)" \
	|| bad "run.sh 仍含全局计数径"

# ⑦机械状态卡注入 prompt（devin args 日志见卡文本——零 LLM 生成）
STUB_EXPORT=good STUB_RC=0 STUB_LIST='[]' STUB_OC=noop run_case card
grep -q "机械状态卡" "$T/devin-args.log" && grep -q "self_state=" "$T/devin-args.log" \
	&& grep -q "armed_intents=" "$T/devin-args.log" && grep -q "inflight_branches=" "$T/devin-args.log" \
	&& ok "状态卡注入(self_state/armed/在飞支字段齐)" || bad "状态卡注入缺"

echo "run_econ_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
