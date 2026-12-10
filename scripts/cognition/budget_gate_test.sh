#!/usr/bin/env bash
# budget_gate_test.sh —— O-59240 统一预算闸桩测（全程桩 psql 零真库零真LLM）：
# 矩阵=总开关关/trip/超 sessions/超 tokens/读败/admit/block节流形/破超限
# 机械置 tripped+参数调整行/五类 dispatcher 旁路普查。
# STUB_* 环境变量=桩应答注入面（CFG=键值行组 SESS/PROMPT=日计数应答）。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
GATE="$HERE/budget_gate.sh"
T=$(mktemp -d /tmp/bgate-XXXXXX)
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
	*bg:episode*) printf '%s' "${STUB_EPISODE:-}";; # O-70230 episode探测桩——1=自上次admit以来已有autonomy_off块在案→静默
	*FROM\ app_config*) printf '%s\n' "$STUB_CFG" ;;
	*seat=\'自我机\'*) echo "${STUB_SELF_SESS:-0}" ;; # O-73678 self底用量——引号须转义(裸'在pattern被当引号吞);须在泛 ops_event*唤起 前
	*role=\'self\'*) echo "${STUB_SELF_PROMPT:-0}" ;; # O-73678 self底prompt——同上须在泛 fin_llm_usage 前
	*ops_event*唤起*) echo "${STUB_SESS:-0}" ;;
	*fin_llm_usage*) echo "${STUB_PROMPT:-0}" ;;
	INSERT*|UPDATE*) echo "OK" ;;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"

CFG_OK='cognition.autonomy.enabled|true
cognition.budget.tripped|false
cognition.budget.daily_sessions|12
cognition.budget.daily_prompt_tokens|8000000'

run_gate() { # $1=role; env: STUB_CFG/STUB_SESS/STUB_PROMPT/STUB_SELF_*
	rm -f "$T/psql.log"
	env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" REPORT_ENV_FILE="$T/env" \
		PSQL_LOG="$T/psql.log" STUB_CFG="${STUB_CFG:-$CFG_OK}" \
		STUB_SESS="${STUB_SESS:-0}" STUB_PROMPT="${STUB_PROMPT:-0}" \
		STUB_SELF_SESS="${STUB_SELF_SESS:-0}" STUB_SELF_PROMPT="${STUB_SELF_PROMPT:-0}" \
		STUB_EPISODE="${STUB_EPISODE:-}" \
		bash "$GATE" "$1" "trig:test" >/dev/null 2>&1
}
run_gate_out() { # 同 run_gate 但 stdout 留捕（FLOOR_ADMIT 机读标验收面）
	rm -f "$T/psql.log"
	env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" REPORT_ENV_FILE="$T/env" \
		PSQL_LOG="$T/psql.log" STUB_CFG="${STUB_CFG:-$CFG_OK}" \
		STUB_SESS="${STUB_SESS:-0}" STUB_PROMPT="${STUB_PROMPT:-0}" \
		STUB_SELF_SESS="${STUB_SELF_SESS:-0}" STUB_SELF_PROMPT="${STUB_SELF_PROMPT:-0}" \
		STUB_EPISODE="${STUB_EPISODE:-}" \
		bash "$GATE" "$1" "trig:test" 2>/dev/null
}

# ① autonomy=false → block,零 admit 零 spawn 语义
STUB_CFG="${CFG_OK/enabled|true/enabled|false}" run_gate cognition
[ $? -eq 1 ] && ok "autonomy=false→block" || bad "autonomy=false 未拦"
grep -q "budget_block" "$T/psql.log" && ok "block 落 budget_block 量表行" || bad "budget_block 行缺"
! grep -q "量表','budget_admit" "$T/psql.log" && ok "block 零 admit" || bad "block 下 admit 行出现"
# （episode 探测 SQL 内嵌 ticket='budget_admit' 子查询——admit 判词锚 INSERT 形 '量表','budget_admit' 非裸词）
grep -q "bg:episode" "$T/psql.log" && ok "autonomy_off 走 episode 探测(O-70230)" || bad "episode 探测缺"
grep -q "episode=first_since_admit" "$T/psql.log" && ok "episode 首块载标" || bad "episode 标缺"
! grep -qi "升件" "$T/psql.log" && ok "block 走量表非升件(不自喂唤)" || bad "block 升件自喂"

# ② tripped=true → block（他因维持 10min 节流不动）
STUB_CFG="${CFG_OK/tripped|false/tripped|true}" run_gate worker
[ $? -eq 1 ] && ok "tripped→block" || bad "tripped 未拦"
grep -q "10 minutes" "$T/psql.log" && ok "他因 block 行携 10min 节流谓词" || bad "他因节流谓词缺"

# ②b O-70230 episode 降噪：autonomy_off 在案→静默零 INSERT；空→首块落行
STUB_CFG="${CFG_OK/enabled|true/enabled|false}" STUB_EPISODE=1 run_gate cognition
[ $? -eq 1 ] && ok "episode 在案→仍 block rc1" || bad "episode 在案放行"
! grep -q "INSERT INTO ops_event" "$T/psql.log" && ok "episode 在案→零量表行静默" || bad "episode 在案仍落行=刷屏未除"
grep -q "bg:episode" "$T/psql.log" && ok "episode 在案→探测确发" || bad "episode 探测未发"

# ③ 超 sessions → block+机械置 tripped+参数调整行
STUB_SESS=12 run_gate self
[ $? -eq 1 ] && ok "sessions 达上限→block" || bad "sessions 超限未拦"
grep -q "UPDATE app_config SET value='true'::jsonb WHERE key='cognition.budget.tripped'" "$T/psql.log" \
	&& ok "超限机械置 tripped=true" || bad "tripped 置位缺"
grep -q "参数调整" "$T/psql.log" && ok "置位携参数调整行" || bad "参数调整行缺"
# O-70020② 跳闸即升件——同写径同步 ops_esc 升件(scope=budget_tripped,
# class=资金闸 valence90档, prefix 日界去重键),note 载破因/计数/复机路径。
grep -q "varg:scp=budget_tripped" "$T/psql.log" && ok "跳闸同步升件 scope=budget_tripped" || bad "跳闸升件缺"
grep -q "varg:cls=资金闸" "$T/psql.log" && ok "升件 class=资金闸(valence≥85档)" || bad "升件 class 错"
grep -q "varg:prefix=budget_tripped_" "$T/psql.log" && ok "升件 prefix 日界去重键" || bad "升件 prefix 缺"
grep -q "varg:detail=.*破因=daily_sessions" "$T/psql.log" && ok "升件 detail 载破因" || bad "升件 detail 缺破因"
grep -q "varg:detail=.*复机" "$T/psql.log" && ok "升件 detail 载复机路径" || bad "升件 detail 缺复机径"

# ④ 超 prompt → block+trip
STUB_PROMPT=8000001 run_gate research
[ $? -eq 1 ] && ok "prompt 超限→block" || bad "prompt 超限未拦"
grep -q "cognition.budget.tripped" "$T/psql.log" && ok "prompt 超限同置 tripped" || bad "trip 缺"

# ⑤ 读败/缺键 → block fail-closed
STUB_CFG='garbage-line-no-key' run_gate audit
[ $? -eq 1 ] && ok "键全缺→block" || bad "键缺放行"
STUB_CFG='cognition.autonomy.enabled|true' run_gate cognition
[ $? -eq 1 ] && ok "键部缺→block" || bad "键部缺放行"
STUB_CFG='cognition.autonomy.enabled|maybe
cognition.budget.tripped|false
cognition.budget.daily_sessions|12
cognition.budget.daily_prompt_tokens|8000000' run_gate cognition
[ $? -eq 1 ] && ok "型坏→block" || bad "型坏放行"
unset STUB_SESS STUB_PROMPT

# ⑥ admit → budget_admit 机读行
run_gate cognition
[ $? -eq 0 ] && ok "全绿→admit" || bad "应放行被拦:$(cat "$T/psql.log" 2>/dev/null | tail -3)"
grep -q "budget_admit" "$T/psql.log" && grep -q "sessions=1/12" "$T/psql.log" \
	&& ok "admit 行载 sessions=1/12 机读" || bad "admit 行缺/计数错"

# ⑦ dispatcher 旁路普查——唯一入口+零第二套判径（O-100009：唤知/施工/
# 复审 dispatch 已除编或缺席——册内只载活件，死名不留假绿）
for d in cognition/dispatch_self.sh cognition/dispatch_research.sh \
         cognition/dispatch_verdict.sh cognition/dream.sh audit/dispatch.sh; do
	n=$(grep -c "budget_gate.sh" "$HERE/../$d")
	[ "$n" -ge 1 ] && ok "$d 挂统一闸" || bad "$d 缺 budget_gate 调用"
done
# systemd-run 只许在 dispatcher+land_queue(部署机械件,非LLM唤起径)——
# 唤起径全数过闸后无旁路 spawn 点。
SPAWN=$(grep -rlnE --include='*.sh' '^[[:space:]]*systemd-run[[:space:]]' "$HERE" "$HERE/../audit" | sort)
EXTRA=$(printf '%s\n' "$SPAWN" | grep -v "dispatch_self.sh\|dispatch_research.sh\|dispatch_verdict.sh\|cognition/dream.sh\|audit/dispatch.sh" || true) # tolerate: 白名单全盖时 grep -v 退1 属合法（零逃逸=目标态）——非失败面;dream.sh=O-60770 过闸后 spawn;dispatch_verdict.sh=O-100009 裁定机第八类;audit/dispatch.sh=审计机在册
[ -z "$EXTRA" ] && ok "唤起径 systemd-run 面=五 dispatcher 全数过闸" || bad "旁路 spawn 件: $EXTRA"

# ⑧ dispatcher 级桩跑:autonomy=false→零 systemd-run 零唤起行
mkdir -p "$T/bin2"
cat > "$T/bin2/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
	*fin_econ_lesson*) echo "6 1 100 -1" ;;
	*maxid=*) echo "0" ;;
	*max\(e.ts*) echo "-1" ;;
	*FROM\ app_config*) echo "cognition.autonomy.enabled|false
cognition.budget.tripped|false
cognition.budget.daily_sessions|12
cognition.budget.daily_prompt_tokens|8000000" ;;
	*ops_ticket_desk*dispatchable*) echo "1" ;;
	*workable*dispatchable*) echo "0" ;;
	*seat='施工机'*唤起*|*event='唤起'*) echo "0" ;;
	*ops_event_act*) echo "0" ;;
	*fin_llm_usage*) echo "0" ;;
	INSERT*|UPDATE*|*advisory*) echo "1" ;;
esac
exit 0
STUB
chmod +x "$T/bin2/psql"
cat > "$T/bin2/systemctl" <<'STUB'
#!/usr/bin/env bash
exit 0 # list-units 空输出=无在飞
STUB
cat > "$T/bin2/systemd-run" <<'STUB'
#!/usr/bin/env bash
echo "$*" >> "${SRUN_LOG:-/dev/null}"; exit 0
STUB
cat > "$T/bin2/batchdesk.sh" <<'STUB'
#!/usr/bin/env bash
echo 0
STUB
chmod +x "$T/bin2/systemctl" "$T/bin2/systemd-run" "$T/bin2/batchdesk.sh"
rm -f "$T/psql.log" "$T/srun.log"
env -i PATH="$T/bin2:/usr/bin:/bin" HOME="$T" REPORT_ENV_FILE="$T/env" \
	PSQL_LOG="$T/psql.log" SRUN_LOG="$T/srun.log" \
	bash "$HERE/dispatch_verdict.sh" >/dev/null 2>&1
[ ! -s "$T/srun.log" ] && ok "autonomy=false→dispatcher 零 systemd-run" || bad "block 下 systemd-run 被调"
! grep -q "pg_advisory_lock" "$T/psql.log" \
	&& ok "block 下零唤起行（跨机锁未达）" || bad "block 下唤起行落账"

# ⑨ O-73678 自我连续性预算底（role=self floor——共享帽破/跳闸仍保底薄拍）
CFG_FLOOR='cognition.autonomy.enabled|true
cognition.budget.tripped|false
cognition.budget.daily_sessions|12
cognition.budget.daily_prompt_tokens|8000000
cognition.budget.self_floor_sessions|6
cognition.budget.self_floor_prompt_tokens|30000000'

# ⑨a 共享 sessions 破+self 底内→floor 放行（rc0+FLOOR_ADMIT+mode=floor+
#    破项机破副作用照走——他因席位仍被 tripped 堵,底=保底层非逃帽）
GATE_OUT=$(STUB_CFG="$CFG_FLOOR" STUB_SESS=12 STUB_SELF_SESS=2 STUB_SELF_PROMPT=1000000 \
	run_gate_out self); rc=$?
[ $rc -eq 0 ] && ok "floor:共享帽破+self底内→放行" || bad "floor 放行被拦 rc=$rc"
printf '%s' "$GATE_OUT" | grep -q 'FLOOR_ADMIT' \
	&& ok "floor:stdout FLOOR_ADMIT 机读标" || bad "FLOOR_ADMIT 标缺"
printf '%s' "$GATE_OUT" | grep -q 'self_sess=2/6' \
	&& ok "floor:标载 self_sess=2/6" || bad "self_sess 计数缺"
grep -q 'mode=floor' "$T/psql.log" && ok "floor:admit 行 mode=floor" || bad "admit mode 缺"
grep -q 'self_prompt=1000000/30000000' "$T/psql.log" \
	&& ok "floor:admit 行载 self_prompt 底内计数" || bad "self_prompt 计数缺"
grep -q "UPDATE app_config SET value='true'::jsonb WHERE key='cognition.budget.tripped'" "$T/psql.log" \
	&& ok "floor:破项仍机械置 tripped(他因照堵)" || bad "floor 逃帽未置闸"
grep -q 'budget_tripped_' "$T/psql.log" && ok "floor:跳闸升件照走" || bad "floor 升件缺"

# ⑨b tripped=true+floor 底内→放行 mode=floor（已跳不重复落参数调整行）
CFG_FLOOR_T="${CFG_FLOOR/tripped|false/tripped|true}"
GATE_OUT=$(STUB_CFG="$CFG_FLOOR_T" STUB_SESS=0 STUB_SELF_SESS=1 STUB_SELF_PROMPT=500 \
	run_gate_out self); rc=$?
[ $rc -eq 0 ] && ok "floor:跳闸态底内→放行" || bad "tripped+floor 被拦 rc=$rc"
printf '%s' "$GATE_OUT" | grep -q 'FLOOR_ADMIT' && ok "floor:跳闸态 FLOOR_ADMIT" || bad "跳闸态标缺"
! grep -q "UPDATE app_config SET value='true'" "$T/psql.log" \
	&& ok "floor:已跳闸不重复置位" || bad "已跳闸重复落参数调整"
grep -q 'mode=floor' "$T/psql.log" && ok "floor:跳闸态 admit mode=floor" || bad "跳闸态 mode 缺"

# ⑨c floor 底外（self 会话达底）+共享破→block fail-closed 回落
STUB_CFG="$CFG_FLOOR" STUB_SESS=12 STUB_SELF_SESS=6 STUB_SELF_PROMPT=100 run_gate self
[ $? -eq 1 ] && ok "floor:底外+共享破→block" || bad "floor 底外放行"
grep -q 'reason=breach:daily_sessions' "$T/psql.log" && ok "floor:底外 block 载破因" || bad "底外破因缺"

# ⑨d prompt 破+floor 底内→放行（prompt 维同径）
GATE_OUT=$(STUB_CFG="$CFG_FLOOR" STUB_SESS=0 STUB_PROMPT=8000001 \
	STUB_SELF_SESS=3 STUB_SELF_PROMPT=2000000 run_gate_out self); rc=$?
[ $rc -eq 0 ] && ok "floor:prompt破+self底内→放行" || bad "prompt破 floor 被拦 rc=$rc"
printf '%s' "$GATE_OUT" | grep -q 'FLOOR_ADMIT' && ok "floor:prompt破 FLOOR_ADMIT" || bad "prompt破标缺"

# ⑨e floor self 专属——他因 role 同配置同破量→仍 block（底不外溢）
STUB_CFG="$CFG_FLOOR" STUB_SESS=12 STUB_SELF_SESS=0 STUB_SELF_PROMPT=0 run_gate cognition
[ $? -eq 1 ] && ok "floor:他因 role 底不适用→block" || bad "floor 外溢放行"

# ⑨f autonomy_off+floor 键在→仍 block（业主冻结绝对面不绕）
CFG_FLOOR_OFF="${CFG_FLOOR/enabled|true/enabled|false}"
STUB_CFG="$CFG_FLOOR_OFF" STUB_SESS=12 STUB_SELF_SESS=0 STUB_SELF_PROMPT=0 run_gate self
[ $? -eq 1 ] && ok "floor:autonomy_off 绝对面不绕→block" || bad "floor 绕冻结位"
grep -q 'reason=autonomy_off' "$T/psql.log" && ok "floor:冻结 block 载 autonomy_off" || bad "冻结因缺"

# ⑨g floor 键缺/型坏→self 回落共享判据（fail-closed 不静默放宽）
STUB_CFG='cognition.autonomy.enabled|true
cognition.budget.tripped|false
cognition.budget.daily_sessions|12
cognition.budget.daily_prompt_tokens|8000000
cognition.budget.self_floor_sessions|abc
cognition.budget.self_floor_prompt_tokens|30000000' \
	STUB_SESS=12 STUB_SELF_SESS=0 STUB_SELF_PROMPT=0 run_gate self
[ $? -eq 1 ] && ok "floor:键型坏→回落共享判据 block" || bad "floor 型坏放行"

echo "budget_gate_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
