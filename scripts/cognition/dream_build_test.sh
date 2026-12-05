#!/usr/bin/env bash
# dream_build_test.sh —— O-60770 做梦器官施工一期桩测（零真 LLM 零真库）。
# 钦定五案+rollup 幂等案：
# ①触发阈：dream.sh 未达阈静默零 spawn；≥500 增量行达阈→唤起行+systemd-run
#   携 COG_ROLE=dream/COG_DREAM_WM 在案
# ②截断：原料组装超 DREAM_INPUT_BYTES 帽→截断注如实载+帽内体积
# ③指针强制：dream_cards.sh 无 ev 行/幻影 id 行/形坏行全废，合格行落账
#   +dream_run 水印账行
# ④腐烂降权：recall.sh 双料面 stale 卡降权标注【stale】不删不隐
# ⑤预算帽阻断：budget_gate role=dream 在 dream_daily_tokens 破后 block
#   账行在案；未破=放行 admit
# ⑥rollup 幂等：零新行不产卡；新行进卡携 wm/ev/rev 链；同 fp 已存在跳
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/dreambuild-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin" "$T/rt"
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"

# ── 桩 psql：按 SQL 词面分径回夹具；全量 SQL 落 PSQL_LOG ──────────
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""; for a in "$@"; do
	[ "$prev" = "-c" ] && sql="$a"
	[ "$prev" = "-v" ] && printf 'varg:%s\n' "$a" >> "${PSQL_LOG:-/dev/null}"
	prev="$a"
done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
	# dream.sh 触发判（lr CTE）
	*ticket=*dream_run*newn*|*dream_run*LEFT\ JOIN\ ops_event*)
		printf '%s\n' "${STUB_TRIG:-0 0 0 999999}" ;;
	# 触发型回退路径（UNION ALL 兜底行同词）
	*dream_run*) printf '%s\n' "${STUB_TRIG:-0 0 0 999999}" ;;
	# 模型档
	*cognition.model.triage*) printf '%s\n' "${STUB_MODEL:-swe-2-1-high}" ;;
	*cognition.prompt.mode*) printf '%s\n' "${STUB_PMODE:-full}" ;;
	# dream.sh 唤起行（锁+在飞判据）→RETURNING id
	*advisory_lock*7971*|*做梦机*RETURNING*) printf '%s\n' "${STUB_WON:-4242}" ;;
	# 原料组装三查询
	*现卡快照*|*'dream_card'*'scope='*'id DESC'*|*DISTINCT\ ON*'scope='*)
		printf '%s\n' "${STUB_SNAP:-card#9 v=xx scope=o-core rev=2 sup=- asof=x hz=72h src=mech wm=8 | st=n=2 ev=#7,#8 | conf=hi}" ;;
	*fin_eng_lesson*pending*) printf '%s\n' "${STUB_LESSONS:-lesson#5 sig=s1 cluster=3 verify=open}" ;;
	*fin_llm_usage*'3 days'*) printf '%s\n' "${STUB_SESS:-sess u1 role=cognition steps=9 prompt=1200 outcome=noop}" ;;
	# budget_gate 键读面
	*autonomy.enabled*tripped*daily_sessions*daily_prompt_tokens*|*'cognition.autonomy.enabled'*)
		printf '%s\n' "${STUB_KV:-cognition.autonomy.enabled|true
cognition.budget.tripped|false
cognition.budget.daily_sessions|12
cognition.budget.daily_prompt_tokens|8000000}" ;;
	*dream_daily_tokens*) printf '%s\n' "${STUB_DMAX:-400000}" ;;
	# budget_gate 计数面
	*seat\ IN*做梦机*) printf '%s\n' "${STUB_SESS_USED:-3}" ;;
	*role=*dream*) printf '%s\n' "${STUB_DUSED:-1000}" ;;
	*'sum(prompt_delta)'*) printf '%s\n' "${STUB_PROMPT_USED:-2000}" ;;
	# dream_cards 指针存在闸
	*'count(*)'*ops_event*WHERE\ id\ IN*) printf '%s\n' "${STUB_EVEXIST:-0}" ;;
	# dream_card 落账 RETURNING
	*'dream_card'*RETURNING\ id*) printf '%s\n' "777" ;;
	# recall 双料面卡查询
	*DISTINCT\ ON*'scope='*'60 days'*) printf '%s\n' "${STUB_CARDS:-}" ;;
	# rollup 主查询
	*'ev:'*'string_agg'*'方言mint'*) printf '%s\n' "${STUB_ROLLUP:-}" ;;
	*INSERT*ops_event*) printf '%s\n' "" ;;
	*INSERT*) printf '%s\n' "" ;;
	*) printf '%s\n' "" ;;
esac
exit 0
STUB

# ── 桩 systemd-run：捕 env/unit 落 args 档 ─────────────────────────
cat > "$T/bin/systemd-run" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$@" >> "${SRUN_LOG:-/dev/null}"
exit "${STUB_SRUN_RC:-0}"
STUB
chmod +x "$T/bin/"*

run() { # $1=script 余参——统一桩环境（STUB_* 全谱透传——env -i 抹不净）
	local script=$1; shift
	rm -f "$T/psql.log" "$T/srun.log"
	env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" T="$T" \
		O_WORKER_RUNTIME_DIR="$T/rt" REPORT_ENV_FILE="$T/env" \
		PSQL_LOG="$T/psql.log" SRUN_LOG="$T/srun.log" \
		STUB_TRIG="${STUB_TRIG:-}" STUB_MODEL="${STUB_MODEL:-}" \
		STUB_PMODE="${STUB_PMODE:-}" STUB_WON="${STUB_WON:-}" \
		STUB_SNAP="${STUB_SNAP:-}" STUB_LESSONS="${STUB_LESSONS:-}" \
		STUB_SESS="${STUB_SESS:-}" STUB_KV="${STUB_KV:-}" \
		STUB_DMAX="${STUB_DMAX:-}" STUB_DUSED="${STUB_DUSED:-}" \
		STUB_SESS_USED="${STUB_SESS_USED:-}" STUB_PROMPT_USED="${STUB_PROMPT_USED:-}" \
		STUB_EVEXIST="${STUB_EVEXIST:-}" STUB_CARDS="${STUB_CARDS:-}" \
		STUB_ROLLUP="${STUB_ROLLUP:-}" STUB_SRUN_RC="${STUB_SRUN_RC:-}" \
		DREAM_INPUT_BYTES="${DREAM_INPUT_BYTES:-}" \
		DREAM_WM="${DREAM_WM:-}" DREAM_UNIT="${DREAM_UNIT:-}" "$@" \
		bash "$HERE/$script" >/dev/null 2>&1
}

echo "── ①触发阈"
# 未达阈：100 行<500 ∧ 收口 2<8 ∧ age 100s<12h
STUB_TRIG="0 100 2 100" run dream.sh
[ ! -s "$T/srun.log" ] && ok "未达阈→零 spawn 静默" || bad "未达阈竟 spawn"
! grep -q "'做梦机','唤起'" "$T/psql.log" && ok "未达阈→零唤起行" || bad "未达阈落唤起行"
# 达阈：600 行≥500→唤
STUB_TRIG="0 600 0 100" STUB_WON=9101 run dream.sh
grep -q "'做梦机','唤起'" "$T/psql.log" && ok "≥500增量行→唤起行落账" || bad "达阈无唤起行"
grep -q "COG_ROLE=dream" "$T/srun.log" && grep -q "COG_RUNBOOK=.*dream_runbook" "$T/srun.log" \
	&& ok "spawn 携 role=dream+dream_runbook" || bad "spawn env 缺 dream 装"
grep -q "COG_DREAM_WM=0" "$T/srun.log" && ok "spawn 携覆盖水印 COG_DREAM_WM" || bad "COG_DREAM_WM 缺"
# 收口阈：closes≥8 同触
STUB_TRIG="0 10 9 100" STUB_WON=9102 run dream.sh
grep -q "'做梦机','唤起'" "$T/psql.log" && ok "≥8收口行→触发" || bad "收口阈未触"
# 12h 兜底：age≥43200 且新料≥1
STUB_TRIG="0 5 0 99999" STUB_WON=9103 run dream.sh
grep -q "'做梦机','唤起'" "$T/psql.log" && ok "12h兜底+新料→触发" || bad "12h兜底未触"
# 12h 但零增量=静默（canonical 零增量不跑）
STUB_TRIG="0 0 0 99999" run dream.sh
[ ! -s "$T/srun.log" ] && ok "12h+零增量→静默（零增量不跑钦定）" || bad "零增量竟 spawn"

echo "── ②截断"
# 原料 110KB > 桩帽 100KB（env 单参 128KB 限——帽值经 DREAM_INPUT_BYTES
# 覆写等比缩，截断径同构）
rm -f "$T/rt"/dream_input.*.txt
BIG=$(printf 'x%.0s' $(seq 1 110000))
STUB_TRIG="0 600 0 100" STUB_WON=9110 DREAM_INPUT_BYTES=100000 run dream.sh \
	STUB_SNAP="$BIG" STUB_LESSONS="$BIG" STUB_SESS="$BIG"
INB=$(ls -t "$T/rt"/dream_input.*.txt 2>/dev/null | head -1)
if [ -n "$INB" ]; then
	SZ=$(wc -c < "$INB")
	[ "$SZ" -le 101000 ] && [ "$SZ" -ge 99900 ] && ok "原料档帽内截断（${SZ}B≈cap+注）" || bad "原料档体积异 ${SZ}B"
	grep -q "截断注" "$INB" && ok "超帽截断注如实载" || bad "超帽无截断注"
else
	bad "原料档未产出"
fi
rm -f "$T/rt"/dream_input.*.txt

echo "── ③指针强制"
runc() { # dream_cards 专用——脚本位置参不能走 env 变参列（env 误当命令名）
	rm -f "$T/psql.log"
	env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" REPORT_ENV_FILE="$T/env" \
		PSQL_LOG="$T/psql.log" DREAM_WM="$1" DREAM_UNIT="$2" \
		bash "$HERE/dream_cards.sh" "$3" >/dev/null 2>&1
}
cat > "$T/cards.txt" <<'EOF'
v=- scope=o-core rev=3 sup=#9 asof=2026-12-05 10:00 hz=72h | st=部署健康_三绿 ev=#101,#102 | conf=hi
v=- scope=no-ev rev=1 sup=- asof=2026-12-05 10:00 hz=72h | st=无指针断言 ev= | conf=mid
v=- scope=bad-form rev=x sup=#9 asof=2026-12-05 hz=foo | st=x ev=#101 | conf=zzz
v=- scope=phantom rev=1 sup=- asof=2026-12-05 10:00 hz=72h | st=幻影指针 ev=#999999 | conf=hi
EOF
# ev 存在闸：#101,#102 存在,#999999 不存在——stub 按 ids_csv 词面回
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""; for a in "$@"; do
	[ "$prev" = "-c" ] && sql="$a"
	[ "$prev" = "-v" ] && printf 'varg:%s\n' "$a" >> "${PSQL_LOG:-/dev/null}"
	prev="$a"
done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
	*'count(*)'*'id IN (101,102)'*) printf '2\n' ;;
	*'count(*)'*'id IN (999999)'*) printf '0\n' ;;
	*'count(*)'*id\ IN*) printf '9\n' ;;
	*'dream_card'*RETURNING\ id*) printf '777\n' ;;
	*INSERT*) printf '' ;;
	*) printf '' ;;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
runc 777 u-t1 "$T/cards.txt"
grep -q "scope=o-core" "$T/psql.log" && grep -q "ev=#101,#102" "$T/psql.log" \
	&& ok "合格卡→落账（指针实存在案）" || bad "合格卡未落"
! grep -q "scope=no-ev" "$T/psql.log" && ok "无 ev 断言→废行不录（钦定钉）" || bad "无指针卡竟落账"
! grep -q "scope=bad-form" "$T/psql.log" && ok "形坏行（rev/hz/conf 非法）→废" || bad "形坏卡竟落账"
! grep -q "scope=phantom" "$T/psql.log" && ok "幻影指针（id 不存在）→废行" || bad "幻影指针竟落账"
grep -q "dream_run" "$T/psql.log" && grep -q "wm=777" "$T/psql.log" \
	&& ok "dream_run 水印账行落（wm=777 cards=1 dropped=3）" || bad "dream_run 账行缺"
grep -q "cards=1 dropped=3" "$T/psql.log" && ok "废行计数如实（dropped=3）" || bad "dropped 计数错"
# 零产出场：dream_run 照落防水印滞留
: > "$T/empty.txt"
runc 888 u-t2 "$T/empty.txt"
grep -q "cards=0 dropped=0" "$T/psql.log" && ok "零产出场→wm 账行照落（防水印滞留）" || bad "零产出场 dream_run 缺"

echo "── ④腐烂降权"
# ④段桩：recall 卡查询径（60 days 词面）
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""; for a in "$@"; do
	[ "$prev" = "-c" ] && sql="$a"; prev="$a"
done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
case "$sql" in
	*'60 days'*) printf '%s\n' "${STUB_CARDS:-}" ;;
	*) printf '' ;;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
# 卡档：stale 卡（asof 80h 前 hz=72h）+fresh 卡——token 全命中
OLD=$(date -d '80 hours ago' '+%Y-%m-%d %H:%M' 2>/dev/null || date -v-80H '+%Y-%m-%d %H:%M')
STUB_CARDS="11|v=a1 scope=okxgrid rev=2 sup=- asof=$OLD hz=72h src=mech wm=5 | st=判官环_正常 ev=#1,#2 | conf=hi
22|v=b2 scope=o-core rev=1 sup=- asof=$(date '+%Y-%m-%d %H:%M') hz=72h src=mech wm=9 | st=部署链_绿 ev=#3,#4 | conf=hi"
OUT=$(env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" \
	REPORT_ENV_FILE="$T/env" PSQL_LOG=/dev/null \
	STUB_CARDS="$STUB_CARDS" \
	bash "$HERE/recall.sh" -w "okxgrid core 部署" 2>/dev/null)
printf '%s\n' "$OUT" | grep -q "dream_card#11" \
	&& printf '%s\n' "$OUT" | grep -q "【stale" \
	&& ok "stale 卡降权标注在案（不删不隐）" || bad "stale 卡未降权标: $(printf '%s' "$OUT" | head -3)"
printf '%s\n' "$OUT" | grep -q "dream_card#22" \
	&& printf '%s\n' "$OUT" | grep "dream_card#22" | grep -qv "stale" \
	&& ok "fresh 卡正常出（无降权标）" || bad "fresh 卡误标/缺席"

echo "── ⑤预算帽阻断"
# 恢复通用桩
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""; for a in "$@"; do
	[ "$prev" = "-c" ] && sql="$a"
	[ "$prev" = "-v" ] && printf 'varg:%s\n' "$a" >> "${PSQL_LOG:-/dev/null}"
	prev="$a"
done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
	*'cognition.autonomy.enabled'*|*autonomy.enabled*tripped*)
		printf 'cognition.autonomy.enabled|true\ncognition.budget.tripped|false\ncognition.budget.daily_sessions|12\ncognition.budget.daily_prompt_tokens|8000000\n' ;;
	*dream_daily_tokens*) printf '%s\n' "${STUB_DMAX:-400000}" ;;
	*seat\ IN*) printf '3\n' ;;
	*role=*dream*) printf '%s\n' "${STUB_DUSED:-1000}" ;;
	*'sum(prompt_delta)'*) printf '2000\n' ;;
	*INSERT*) printf '' ;;
	*) printf '' ;;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
# 未破→admit
env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" REPORT_ENV_FILE="$T/env" \
	PSQL_LOG="$T/psql.log" STUB_DUSED=1000 \
	bash "$HERE/budget_gate.sh" dream "test" >/dev/null 2>&1
RC=$?
[ "$RC" = 0 ] && grep -q "budget_admit" "$T/psql.log" && ok "dream 未破帽→放行 admit" || bad "未破帽竟 block rc=$RC"
# 破帽→block+账行
rm -f "$T/psql.log"
env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" REPORT_ENV_FILE="$T/env" \
	PSQL_LOG="$T/psql.log" STUB_DUSED=500000 \
	bash "$HERE/budget_gate.sh" dream "test" >/dev/null 2>&1
RC=$?
[ "$RC" = 1 ] && grep -q "budget_block" "$T/psql.log" \
	&& grep -q "dream_daily_tokens" "$T/psql.log" \
	&& ok "dream 破日帽→block+budget_block 账行（reason 载帽键）" || bad "破帽竟放行 rc=$RC"
# 键型坏→fail-closed（非数值=读败同径——键缺/读败/型坏同 cfg_unreadable）
rm -f "$T/psql.log"
env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" REPORT_ENV_FILE="$T/env" \
	PSQL_LOG="$T/psql.log" STUB_DMAX="bad" \
	bash "$HERE/budget_gate.sh" dream "test" >/dev/null 2>&1
RC=$?
[ "$RC" = 1 ] && grep -q "cfg_unreadable" "$T/psql.log" && ok "帽键型坏→fail-closed block（不猜默认）" || bad "型坏竟放行"

echo "── ⑥rollup 幂等"
# 恢复 rollup 桩径
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""; for a in "$@"; do
	[ "$prev" = "-c" ] && sql="$a"
	[ "$prev" = "-v" ] && printf 'varg:%s\n' "$a" >> "${PSQL_LOG:-/dev/null}"
	prev="$a"
done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
	*'方言mint'*|*mwm*|*latest*) printf '%s\n' "${STUB_ROLLUP:-}" ;;
	*INSERT*) printf '' ;;
	*) printf '' ;;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
# 零新行→零卡（断言锚 INSERT——psql.log 亦载查询原文含 dream_card 词不可词面直判）
STUB_ROLLUP="" run dream_rollup.sh
! grep -q "INSERT INTO" "$T/psql.log" && ok "零新行→零卡静默（幂等常态）" || bad "零新行竟产卡"
# 新行→卡携 wm/ev/rev 链
STUB_ROLLUP="o-core|3|500|500,499,498|升件×2+处置×1|12-04|12-05 10:00|9|2" run dream_rollup.sh
grep -q "INSERT INTO" "$T/psql.log" && grep -q "scope=o-core" "$T/psql.log" && grep -q "rev=3" "$T/psql.log" \
	&& grep -q "sup=#9" "$T/psql.log" && grep -q "wm=500" "$T/psql.log" \
	&& ok "新行→mech 卡落账（rev/sup/wm/ev 链全）" || bad "mech 卡字段缺"
grep -q "src=mech" "$T/psql.log" && grep -q "conf=hi" "$T/psql.log" \
	&& ok "mech 卡 src/conf 钦定位" || bad "src/conf 位错"
# ticket 域键派生（ticket# 前缀形在 scope 内——桩行直给 scope 词证流通）
STUB_ROLLUP="ticket#O-60770|2|510|510,509|接票×1+施工收口×1|12-05|12-05 11:00|0|0" run dream_rollup.sh
grep -q "scope=ticket#O-60770" "$T/psql.log" && grep -q "rev=1 sup=-" "$T/psql.log" \
	&& ok "ticket 域键卡→新链 rev=1 sup=-（无先卡）" || bad "ticket 域键链错"

echo "== dream_build_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
