#!/usr/bin/env bash
# run_inflight_test.sh —— O-60720 在飞硬帽桩测（cognition-economics §2.4
# 钦定三层帽第三层）。零真 LLM 零真库——桩 devin 逐 turn 重写 export
# （含 SIGINT 终结写/SIGKILL 不可陷阱两面）+桩 psql 分径。验:
# ①未达帽→正常完场+usage落账 ②token帽→真实在飞形（无final_metrics
#   +per-step增量）求和径触发→SIGINT停+inflight_cap_prompt 落账+usage
#   闭环 ②b fm在场→完场优先径同触 ③steps帽→inflight_cap_steps
#   ④wallclock帽+export 恒缺→inflight_cap_wallclock+usage_unreadable
#   径 ⑤SIGINT 不应答→SIGKILL 兜底+残档无 fm→usage_unreadable 如实径
#   ⑥帽停标→下场禁 --continue ⑦未触帽场 CAP_MARKER 不残留。
# STUB_CAPCFG=帽键行组 STUB_TURNS/TURN_S/TOK_INC=桩节拍 STUB_MUTE=永不
# 写export STUB_IGNORE_INT=不应答SIGINT(逼SIGKILL径) STUB_FM_ALWAYS=
# 每帧含final_metrics(完场优先径回归)。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
RUN="$HERE/run.sh"
T=$(mktemp -d /tmp/runinfl-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin" "$T/rt"
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""; oes=0
for a in "$@"; do
	[ "$prev" = "-c" ] && sql="$a"
	[ "$prev" = "-v" ] && { printf 'varg:%s\n' "$a" >> "${PSQL_LOG:-/dev/null}"; [ "$a" = "ON_ERROR_STOP=1" ] && oes=1; }
	prev="$a"
done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
sqlerr() { echo "$1" >&2; [ "$oes" = 1 ] && exit 3 || exit 0; }
case "$sql" in
	*session_max*) printf '%s\n' "${STUB_LIM:-}" ;;
	*inflight_max*) printf '%s\n' "${STUB_CAPCFG:-}" ;;
	*INSERT*fin_llm_usage*) echo "1" ;;
	*fin_llm_usage*role*) printf '%s' "${STUB_RU:-}" ;;
	*outcome=*action*noop*) printf '%s\n' "${STUB_OC:-}" ;;
	*FROM\ fin_llm_usage*) printf '%s' "${STUB_LAST:-}" ;;
	*self_state*) printf '%s\n' "SS:部署x/未决2/工单3/NAV12000/闸净" ;;
	*'部署'*) printf '%s\n' "DEP:deploy abc123 rc=0" ;;
	*ops_esc_pending*) printf '%s\n' "#9 断流/x(v85)" ;;
	*NOT\ closed*) printf '%s\n' "#11 O-60720 唤起经济" ;;
	*fin_cmc_write_intent*) printf '%s\n' "armed-1 Sell/open@0.30" ;;
	*会话收口*) printf '%s\n' "CO:上轮收口 note" ;;
	INSERT*|UPDATE*|SELECT*) echo "1" ;;
esac
exit 0
STUB
cat > "$T/bin/devin" <<'STUB'
#!/usr/bin/env bash
# 桩 devin——逐 turn 重写 export（真件 --export 语义=每 turn 整档重写）。
# 真实在飞形（复审#60979 实证口径）：在飞档=steps[] 每步携 metrics
# 逐turn增量（prompt_tokens/completion_tokens）+无 final_metrics;
# final_metrics 完场才写（976 实档中 3 份夭亡档在飞全程缺席）。
# STUB_TURNS=turn 数 STUB_TURN_S=每 turn 秒 STUB_TOK_INC=每 turn prompt 增。
# STUB_MUTE=1 永不写 export;STUB_IGNORE_INT=1 不应答 SIGINT(逼 KILL);
# STUB_FM_ALWAYS=1 旧形回归档（每帧含 final_metrics——完场优先径仍罩）。
printf '%s\n' "$*" >> "${DEVIN_ARGS_LOG:-/dev/null}"
[ "${1:-}" = "list" ] && { echo "${STUB_LIST:-[]}"; exit 0; }
export_path=""; prev=""
for a in "$@"; do [ "$prev" = "--export" ] && export_path="$a"; prev="$a"; done
i=0; cur_tok=0
write_export() { # $1=steps $2=cum_tok $3=final(1=完场档含 final_metrics)
	[ "${STUB_MUTE:-0}" = 1 ] && return 0
	[ -n "$export_path" ] || return 0
	local sjson="" fm=""
	[ "$1" -ge 1 ] && sjson=$(yes \
		'{"metrics":{"prompt_tokens":'"${STUB_TOK_INC:-0}"',"completion_tokens":1}}' \
		2>/dev/null | head -n "$1" | paste -sd,)
	if [ "${3:-0}" = 1 ] || [ "${STUB_FM_ALWAYS:-0}" = 1 ]; then
		fm=',"final_metrics":{"total_steps":'"$1"',"total_prompt_tokens":'"$2"',"total_cached_tokens":0,"total_completion_tokens":1}'
	fi
	printf '{"session_id":"sess-a","steps":[%s]%s}\n' "$sjson" "$fm" > "$export_path"
}
onint() { write_export "$i" "$cur_tok" 1; echo "[stub-devin] SIGINT→final export"; exit 130; }
[ "${STUB_IGNORE_INT:-0}" = 1 ] && trap '' INT || trap onint INT
turns=${STUB_TURNS:-0}; tok_inc=${STUB_TOK_INC:-0}
while [ "$i" -lt "$turns" ]; do
	sleep "${STUB_TURN_S:-1}"; i=$((i+1)); cur_tok=$((i*tok_inc))
	write_export "$i" "$cur_tok" 0
done
write_export "$i" "$cur_tok" 1
echo "[stub-devin] done turns=$i"
exit "${STUB_RC:-0}"
STUB
cat > "$T/bin/git" <<'STUB'
#!/usr/bin/env bash
exit 1
STUB
chmod +x "$T/bin/"*
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"
printf '# stub\n' > "$T/runbook.md"

CAPS_FAST=$'cognition.budget.inflight_max_prompt_tokens|999999999\ncognition.budget.inflight_max_steps|999999\ncognition.budget.inflight_max_wallclock_s|9999'
CAPDIR="$T/rt/sessions/cognition"

run_case() { # $1=tag
	rm -f "$T/psql.log" "$T/devin-args.log"
	env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" \
		O_WORKER_RUNTIME_DIR="$T/rt" O_WORKER_DEVIN_BIN="$T/bin/devin" \
		REPORT_ENV_FILE="$T/env" COG_RUNBOOK="$T/runbook.md" \
		COG_UNIT="u-$1" COG_ROLE=cognition COG_EXPORT_WAIT_S=2 \
		COG_TICK_S=1 COG_CAP_GRACE_S="${STUB_GRACE:-2}" COG_CAP_EXPORT_WAIT_S=2 \
		PSQL_LOG="$T/psql.log" DEVIN_ARGS_LOG="$T/devin-args.log" \
		STUB_LIST="${STUB_LIST:-[]}" STUB_LIM="${STUB_LIM:-}" \
		STUB_CAPCFG="${STUB_CAPCFG:-$CAPS_FAST}" \
		STUB_TURNS="${STUB_TURNS:-0}" STUB_TURN_S="${STUB_TURN_S:-1}" \
		STUB_TOK_INC="${STUB_TOK_INC:-0}" STUB_MUTE="${STUB_MUTE:-0}" \
		STUB_IGNORE_INT="${STUB_IGNORE_INT:-0}" STUB_RC="${STUB_RC:-0}" \
		STUB_FM_ALWAYS="${STUB_FM_ALWAYS:-0}" \
		STUB_RU="${STUB_RU:-}" STUB_OC="${STUB_OC-}" \
		bash "$RUN" >/dev/null 2>&1
}
has_continue() { grep -q -- "--continue" "$T/devin-args.log"; }
cap_reason() { grep -o "reason=inflight_cap_[a-z]*" "$T/psql.log" | head -1; }

# ①未达帽——正常完场+usage 落账,零帽停痕
STUB_TURNS=0 run_case below
grep -q "INSERT INTO fin_llm_usage" "$T/psql.log" \
	&& ok "未达帽→usage 水印落账" || bad "未达帽场 usage 缺行"
! grep -q "inflight_cap" "$T/psql.log" \
	&& ok "未达帽→零帽停账" || bad "未达帽竟落帽停账"
[ ! -f "$CAPDIR/.inflight-capped" ] \
	&& ok "未达帽→CAP_MARKER 不残留" || bad "未达帽 CAP_MARKER 残留"

# ②token 帽——turn2 prompt=160k≥150k 阈→SIGINT 停+落账+usage 闭环
STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|150000\ncognition.budget.inflight_max_steps|999\ncognition.budget.inflight_max_wallclock_s|999' \
	STUB_TURNS=99 STUB_TOK_INC=80000 run_case cap_tok
[ "$(cap_reason)" = "reason=inflight_cap_prompt" ] \
	&& ok "token 帽→inflight_cap_prompt 落账" || bad "token 帽停因错: $(cap_reason)"
grep -q "ops_esc.*inflight_cap_prompt\|prefix=inflight_cap_prompt" "$T/psql.log" \
	&& ok "token 帽→升件径调用（非静默杀）" || bad "token 帽无升件账"
grep -q "INSERT INTO fin_llm_usage" "$T/psql.log" \
	&& ok "SIGINT 停→残档 export 吃账 usage 落行（SIGINT 后 usage 可读）" \
	|| bad "帽停场 usage 缺行"
grep -q "outcome=blocked" "$T/psql.log" \
	&& ok "帽停场 outcome=blocked 机读词在账" || bad "帽停场 outcome 非 blocked"
[ -f "$CAPDIR/.inflight-capped" ] \
	&& ok "帽停→CAP_MARKER 落" || bad "帽停场 CAP_MARKER 缺"

# ②b fm 在场优先径回归——每帧含 final_metrics 旧形下 token 帽同触
# （完场优先径不被在飞求和径遮蔽——fm 在场=直读不绕道）。
rm -f "$CAPDIR/.inflight-capped"
STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|150000\ncognition.budget.inflight_max_steps|999\ncognition.budget.inflight_max_wallclock_s|999' \
	STUB_TURNS=99 STUB_TOK_INC=80000 STUB_FM_ALWAYS=1 run_case cap_tok_fm
[ "$(cap_reason)" = "reason=inflight_cap_prompt" ] \
	&& ok "fm 在场→token 帽完场优先径仍触" || bad "fm 优先径停因错: $(cap_reason)"

# ③steps 帽——阈=3,每 turn steps+1→turn3 触
rm -f "$CAPDIR/.inflight-capped"
STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|999999999\ncognition.budget.inflight_max_steps|3\ncognition.budget.inflight_max_wallclock_s|999' \
	STUB_TURNS=99 STUB_TOK_INC=10 run_case cap_steps
[ "$(cap_reason)" = "reason=inflight_cap_steps" ] \
	&& ok "steps 帽→inflight_cap_steps" || bad "steps 帽停因错: $(cap_reason)"

# ④wallclock 帽+export 恒缺——量化闸让位,墙钟恒守;停后 usage_unreadable 径
rm -f "$CAPDIR/.inflight-capped"
STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|999999999\ncognition.budget.inflight_max_steps|999999\ncognition.budget.inflight_max_wallclock_s|2' \
	STUB_TURNS=99 STUB_MUTE=1 run_case cap_wall
[ "$(cap_reason)" = "reason=inflight_cap_wallclock" ] \
	&& ok "export 恒缺→wallclock 帽仍停" || bad "wallclock 帽未停: $(cap_reason)"
grep -q "usage_unreadable" "$T/psql.log" \
	&& ok "帽停+export 缺→usage_unreadable 升件径" || bad "usage_unreadable 缺升件"
[ -f "$CAPDIR/.usage-unreadable" ] \
	&& ok "export 缺→USAGE_MARKER 落" || bad "USAGE_MARKER 缺"

# ⑤SIGINT 不应答→SIGKILL 兜底——残档=在飞形（steps 增量在档无 fm）
# →usage 解析四字段缺一不虚构,usage_unreadable 如实径接管（实证口径
# canon §2.4.3②——用量不可知是事实账；cached 无 per-step 对应位）。
rm -f "$CAPDIR/.inflight-capped" "$CAPDIR/.usage-unreadable"
STUB_GRACE=1 \
STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|100\ncognition.budget.inflight_max_steps|999999\ncognition.budget.inflight_max_wallclock_s|999' \
	STUB_TURNS=99 STUB_TOK_INC=80000 STUB_IGNORE_INT=1 run_case cap_kill
[ "$(cap_reason)" = "reason=inflight_cap_prompt" ] \
	&& ok "SIGINT 不应答→KILL 径帽停仍落账" || bad "KILL 径帽停账缺: $(cap_reason)"
grep -q "usage_unreadable" "$T/psql.log" \
	&& ok "SIGKILL 残档无 fm→usage_unreadable 如实径（不虚构）" \
	|| bad "SIGKILL 场 usage_unreadable 缺行"
[ -f "$CAPDIR/.usage-unreadable" ] \
	&& ok "SIGKILL 残档→USAGE_MARKER 落" || bad "SIGKILL 场 USAGE_MARKER 缺"

# ⑥帽停禁续——CAP_MARKER 在案+resume 态→判词必 deny
STUB_LIST='[{"session_id":"sess-a"}]' \
STUB_CAPCFG="$CAPS_FAST" STUB_TURNS=0 run_case no_resume
! has_continue && ok "帽停标在→下场禁 --continue（禁盲续烧穿场）" \
	|| bad "帽停后竟 --continue 盲续"

# ⑦新场 OK=1→CAP_MARKER 自清（前拍无帽停）
[ ! -f "$CAPDIR/.inflight-capped" ] \
	&& ok "完整场→CAP_MARKER 自清" || bad "完整场 CAP_MARKER 未清"

echo "== run_inflight_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
