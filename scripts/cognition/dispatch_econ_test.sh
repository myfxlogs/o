#!/usr/bin/env bash
# dispatch_econ_test.sh —— O-59241 唤起经济桩测（全程桩 psql/git/systemctl/
# systemd-run 零真库零真LLM零真 spawn）。验:
# ①await 120min 批量窗——窗内不唤/到窗批量唤 ②重复抑制——同面已完结唤=抑
#   /上唤败不抑/新面放行 ③模型路由——钱径类crit→deep/常规→triage/键缺 block
# ④干跑面 sig/suppress/awaitage 机读可见 ⑤唤起行载 sig/model 键。
# STUB_* 环境变量=桩应答注入面。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
DISP="$HERE/dispatch.sh"
T=$(mktemp -d /tmp/dispecon-XXXXXX)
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
	*断流*) echo "${STUB_CRIT:-0}" ;;
	*对账*账链断*资金闸*死刑*) echo "${STUB_MONEY:-0}" ;;
	*key*IN*autonomy*) printf '%s\n' "${STUB_CFG:-}" ;;
	*model.triage*) printf '%s\n' "${STUB_TRIAGE:-}" ;;
	*model.deep*) printf '%s\n' "${STUB_DEEP:-}" ;;
	*act*receipt*) printf '%s|%s|%s\n' "${STUB_AWAIT_N:-0}" "${STUB_AWAIT_F:-0}" "${STUB_AWAIT_IDS:-}" ;;
	*regime_due*) echo "${STUB_REGIME:-0}" ;;
	*string_agg*esc_scope*) printf '%s\n' "${STUB_ESC_IDS:-}" ;;
	*ops_esc_pending*) printf '%s|%s|%s\n' "${STUB_N:-0}" "${STUB_OLDEST:-0}" "${STUB_MAXV:-0}" ;;
	*string_agg*rulable*) printf '%s\n' "${STUB_RULE_IDS:-}" ;;
	*rulable*) echo "${STUB_RULE:-0}" ;;
	*workable*) echo "${STUB_TICKET:-0}" ;;
	*substring*sig=*) [ -n "${STUB_LASTSIG:-}" ] && printf '%s|%s\n' "$STUB_LASTSIG" "${STUB_LASTDONE:-f}" ;;
	*await:*) echo "${STUB_LASTAWAIT:-0}" ;;
	*max*唤知机*唤起*) echo "${STUB_LASTWOKE:-0}" ;;
	*current_date*fin_llm_usage*|*fin_llm_usage*current_date*) echo "${STUB_PROMPT:-0}" ;;
	*current_date*) echo "${STUB_SESS:-0}" ;;
	*pg_advisory_lock*) echo "${STUB_WON:-42}" ;;
	INSERT*|UPDATE*|SELECT\ ops_esc*) echo "1" ;;
esac
exit 0
STUB
cat > "$T/bin/systemctl" <<'STUB'
#!/usr/bin/env bash
exit 0
STUB
cat > "$T/bin/git" <<'STUB'
#!/usr/bin/env bash
exit 1
STUB
cat > "$T/bin/systemd-run" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${SPAWN_LOG:-/dev/null}"
exit 0
STUB
cat > "$T/bin/hostname" <<'STUB'
#!/usr/bin/env bash
echo models
STUB
chmod +x "$T/bin/"*
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"

NOW_S=$(date +%s)
CFG_OK=$'cognition.autonomy.enabled|true\ncognition.budget.tripped|false\ncognition.budget.daily_sessions|12\ncognition.budget.daily_prompt_tokens|8000000'

run_disp() { # $1=tag——全桩环境跑 dispatch;STUB_* 由调用侧注入
	rm -f "$T/psql.log" "$T/spawn.log"
	env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" \
		REPORT_ENV_FILE="$T/env" PSQL_LOG="$T/psql.log" SPAWN_LOG="$T/spawn.log" \
		STUB_CFG="${STUB_CFG:-$CFG_OK}" STUB_N="${STUB_N:-0}" STUB_OLDEST="${STUB_OLDEST:-0}" \
		STUB_MAXV="${STUB_MAXV:-0}" STUB_CRIT="${STUB_CRIT:-0}" STUB_MONEY="${STUB_MONEY:-0}" \
		STUB_RULE="${STUB_RULE:-0}" STUB_TICKET="${STUB_TICKET:-0}" STUB_REGIME="${STUB_REGIME:-0}" \
		STUB_AWAIT_N="${STUB_AWAIT_N:-0}" STUB_AWAIT_F="${STUB_AWAIT_F:-0}" STUB_AWAIT_IDS="${STUB_AWAIT_IDS:-}" \
		STUB_LASTWOKE="${STUB_LASTWOKE:-$NOW_S}" STUB_LASTAWAIT="${STUB_LASTAWAIT:-0}" \
		STUB_ESC_IDS="${STUB_ESC_IDS:-}" STUB_RULE_IDS="${STUB_RULE_IDS:-}" \
		STUB_LASTSIG="${STUB_LASTSIG:-}" STUB_LASTDONE="${STUB_LASTDONE:-f}" \
		STUB_SESS="${STUB_SESS:-0}" STUB_PROMPT="${STUB_PROMPT:-0}" STUB_WON="${STUB_WON:-42}" \
		STUB_TRIAGE="${STUB_TRIAGE-swe-2-1-high}" STUB_DEEP="${STUB_DEEP-swe-2-1-max}" \
		COG_DRY="${COG_DRY:-}" \
		bash "$DISP" > "$T/out.log" 2>&1
}

# ①await 窗内不唤（AWAIT_N=3 但距上 await 消费 600s<7200s）
STUB_AWAIT_N=3 STUB_AWAIT_IDS='5@501,6@502,7@503' STUB_LASTAWAIT=$((NOW_S-600)) run_disp await_in_win
[ ! -s "$T/spawn.log" ] && ! grep -q "INSERT INTO ops_event.*唤起.*await" "$T/psql.log" \
	&& ok "await 窗内不唤（600s<7200s 零spawn零唤起行）" || bad "await 窗内唤了"
grep -q "sig=" "$T/psql.log" && bad "零触发拍不应落 sig 唤起行" || true # tolerate: 零命中=断言过的合法面(无 sig 行可落)

# ②await 到窗批量唤（距上消费 7300s≥7200s——批量一次 trigger=await:3）
STUB_AWAIT_N=3 STUB_AWAIT_IDS='5@501,6@502,7@503' STUB_LASTAWAIT=$((NOW_S-7300)) run_disp await_due
grep -q "systemd-run" "$T/spawn.log" || { grep -q "COG_UNIT" "$T/spawn.log" || bad "await 到窗未 spawn"; }
grep -q 'await:3' "$T/psql.log" \
	&& ok "await 到窗批量唤 trigger=await:3" || bad "await 到窗 trigger 缺 await 因子"
grep -q 'sig=[0-9a-f]' "$T/psql.log" && grep -q 'model=swe-2-1-high' "$T/psql.log" \
	&& ok "唤起行载 sig/model 机读键" || bad "唤起行 sig/model 键缺"
# await 指纹携 act 行 id（复审#59572④——rel@id 可证等价回执锚,新回执落=
# 新行 id 签名变即放行）——桩查 AWAIT 查询形含 rel||'@'||id 聚合
grep -q "rel||'@'||id" "$T/psql.log" \
	&& ok "await 签名携 rel@回执行id 指纹" || bad "await 指纹面缺: $(grep receipt "$T/psql.log" | tail -1)"

# ③重复抑制——同面签名∧上唤已完结(LAST_DONE=t)→suppress 零spawn+量表证据行
STUB_MAXV=85 STUB_ESC_IDS='9:断流/x,11:对账/y' STUB_REGIME=0
SIG_EXP=$(printf '%s' "e=9:断流/x,11:对账/y|a=|r=|b=|g=0|f=0" | md5sum | cut -c1-32)
STUB_LASTSIG=$SIG_EXP STUB_LASTDONE=t run_disp dedupe_sup
[ ! -s "$T/spawn.log" ] && ok "同面已完结唤→抑制零spawn" || bad "同面重唤未抑"
grep -q "wake_suppress" "$T/psql.log" \
	&& ok "抑制证据行 wake_suppress 落账" || bad "抑制证据行缺"
# ③b完结判据限同unit（复审#59572②回归）:EXISTS 内会话收口必须
# seat='唤知'∧同unit——任意 worker/self/人工收口不得结唤知唤起的账
grep -q "x.event='会话收口' AND x.seat='唤知'" "$T/psql.log" \
	&& grep -q "x.event='唤起果'" "$T/psql.log" \
	&& ok "完结判据=同unit唤起果∨唤知同unit收口(无关收口不结)" \
	|| bad "完结判据未限同unit: $(grep "会话收口" "$T/psql.log" | tail -1)"

# ③c跨机锁释锁同unit化（O-59664③/件④回归）：释锁形=
# OR (x.event='会话收口' AND note~同unit契——裸 OR x.event='会话收口'
# (无关收口即释锁=重唤险)源面零存;audit 无收口释锁径天然合规。
BARE=$(grep -l "OR x.event='会话收口'" "$HERE"/dispatch.sh "$HERE"/dispatch_worker.sh \
	"$HERE"/dispatch_self.sh "$HERE"/dispatch_research.sh "$HERE"/../audit/dispatch.sh 2>/dev/null || true) # tolerate: grep 空集=断言过的合法面(零裸释锁)
[ -z "$BARE" ] && ok "五 dispatcher 无裸 OR x.event='会话收口' 释锁" \
	|| bad "裸释锁残存: $BARE"
UN_N=$(grep -l "OR (x.event='会话收口'" "$HERE"/dispatch.sh "$HERE"/dispatch_worker.sh \
	"$HERE"/dispatch_self.sh "$HERE"/dispatch_research.sh 2>/dev/null | wc -l)
UN_SUB=$(grep -l "OR (x.event='会话收口'" "$HERE"/dispatch.sh "$HERE"/dispatch_worker.sh \
	"$HERE"/dispatch_self.sh "$HERE"/dispatch_research.sh 2>/dev/null \
	| xargs grep -l "substring(e.note from 'unit=" 2>/dev/null | wc -l)
[ "$UN_N" -ge 4 ] && [ "$UN_SUB" -ge 4 ] \
	&& ok "同unit收口释锁形四 dispatcher 全在($UN_SUB/4,无关收口不释锁∧同unit可释)" \
	|| bad "同unit释锁形缺($UN_N括弧/$UN_SUB unit契)"

# ④上唤败(LAST_DONE=f)→同面不抑（面未真消费）
STUB_LASTSIG=$SIG_EXP STUB_LASTDONE=f STUB_MAXV=85 STUB_ESC_IDS='9:断流/x,11:对账/y' run_disp dedupe_fail
grep -q "COG_UNIT" "$T/spawn.log" \
	&& ok "上唤败同面不抑（面未消费放行）" || bad "上唤败误抑"

# ⑤新面放行——esc 集变（新升件入面=签名变）
STUB_LASTSIG=$SIG_EXP STUB_LASTDONE=t STUB_MAXV=85 STUB_ESC_IDS='9:断流/x,11:对账/y,13:读败/z' run_disp dedupe_new
grep -q "COG_UNIT" "$T/spawn.log" \
	&& ok "新信号改面→签名变放行" || bad "新面被误抑"

# ⑥模型路由——钱径类 crit 在案→deep 键档
STUB_LASTSIG='' STUB_MONEY=2 STUB_MAXV=85 STUB_ESC_IDS='11:对账/y' run_disp money_deep
grep -q "COG_RUN_MODEL=swe-2-1-max" "$T/spawn.log" \
	&& ok "钱径类 crit→deep 键 swe-2-1-max" || bad "钱径类未走 deep"

# ⑦常规面→triage 键档
STUB_MONEY=0 STUB_MAXV=85 STUB_ESC_IDS='9:断流/x' run_disp norm_triage
grep -q "COG_RUN_MODEL=swe-2-1-high" "$T/spawn.log" \
	&& ok "常规面→triage 键 swe-2-1-high" || bad "常规面模型错"

# ⑧triage 键缺→fail-closed block 零spawn+wake_block 账
STUB_MONEY=0 STUB_MAXV=85 STUB_ESC_IDS='9:断流/x' STUB_TRIAGE='' run_disp nomodel
[ ! -s "$T/spawn.log" ] && ok "模型键缺→block 零spawn" || bad "键缺仍 spawn"
grep -q "wake_block" "$T/psql.log" \
	&& ok "模型键缺→wake_block 账落" || bad "block 账缺"

# ⑨干跑面——sig/suppress/awaitage 机读可见+过预算闸报
STUB_MAXV=85 STUB_ESC_IDS='9:断流/x' COG_DRY=1 run_disp dry
grep -q "sig=[0-9a-f]" "$T/out.log" && grep -q "suppress=" "$T/out.log" \
	&& grep -q "awaitage=" "$T/out.log" \
	&& ok "干跑面 sig/suppress/awaitage 机读可见" || bad "干跑面字段缺: $(cat "$T/out.log" | tail -1)"
[ ! -s "$T/spawn.log" ] && ok "干跑零 spawn" || bad "干跑竟 spawn"

# ⑩budget block(autonomy=false)→零spawn（59240 语义回归——本票不另写闸）
STUB_MAXV=85 STUB_ESC_IDS='9:断流/x' STUB_CFG=$'cognition.autonomy.enabled|false\ncognition.budget.tripped|false\ncognition.budget.daily_sessions|12\ncognition.budget.daily_prompt_tokens|8000000' run_disp frozen
[ ! -s "$T/spawn.log" ] && ok "autonomy=false→block 零spawn(预算闸语义不破)" || bad "冻结竟 spawn"

echo "dispatch_econ_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
