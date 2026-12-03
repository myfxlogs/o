#!/usr/bin/env bash
# research_audit_test.sh —— research_audit.sh 研究触发链审计拍桩测
# （工单O-60480/E1——spec 桩测矩阵：信号在案无产物=missing、产物可挂链=
# covered、抑制须带可审计理由；另覆盖 error/dup/pending/多键 token 匹配/
# 干跑不落账/无凭据静默/只审计不唤起静态锚）。
# 桩 psql 按 SQL 词面分派应答（全量落 PSQL_LOG 可查）：
#   research_trigger_audit+INSERT=落账 / 同词 SELECT=末审计行 /
#   event='唤起'=唤起面 / 会话收口=结局面 / 处置','恢复'=esc销件面 /
#   ops_ticket_desk=信号面。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
DS="$HERE/research_audit.sh"
T=$(mktemp -d /tmp/research_auditXXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin"
printf 'FIN_PG_DSN=stub://research_audit\n' > "$T/env"
printf '' > "$T/env.nodsn"

cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""; varnote=""
for a in "$@"; do
	[ "$prev" = "-c" ] && sql="$a"
	[ "$prev" = "-v" ] && varnote="$a"
	prev="$a"
done
[ -z "$sql" ] && sql="$(cat)"
printf 'SQL>>>%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
[ -n "$varnote" ] && printf 'NOTE>>>%s\n' "$varnote" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
	*audit:q6-insert*) printf '777001\n' ;;
	*audit:q5-lastaudit*) printf '%s\n' "${STUB_LAST:-}" ;;
	*audit:q2-wakes*) printf '%s\n' "${STUB_WAKES:-}" ;;
	*audit:q3-outcomes*) printf '%s\n' "${STUB_OUTC:-}" ;;
	*audit:q4-disposed*) printf '%s\n' "${STUB_DISP:-}" ;;
	*audit:q1-sigs*) printf '%s\n' "${STUB_SIGS:-}" ;;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
export PATH="$T/bin:$PATH" PSQL_LOG="$T/psql.log" REPORT_ENV_FILE="$T/env"
export STUB_SIGS STUB_WAKES STUB_OUTC STUB_DISP STUB_LAST

ago() { date -u -d "$1" '+%Y-%m-%d %H:%M:%S+00'; }
NOWTS=$(date -u '+%Y-%m-%d %H:%M:%S+00')
FRESH_LAST="$NOWTS"

run() { : > "$PSQL_LOG"; OUT=$("$DS" 2>/dev/null); RC=$?; }
has() { printf '%s' "$OUT" | grep -q "$1"; }
logged() { grep -q "$1" "$PSQL_LOG"; }

echo "== 案① 信号在案无产物=missing（esc 未唤超宽限）=="
STUB_SIGS="esc#9001|intake_dry|esc#9001:|$(ago '3 hours ago')|ops_event#9001|esc|-"
STUB_WAKES=""; STUB_OUTC=""; STUB_DISP=""; STUB_LAST=""
run
has 'sig=esc#9001.*outcome=missing.*unclaimed_pending' \
	&& ok "① missing/unclaimed_pending 判出" || bad "① OUT=[$OUT]"
logged "research_trigger_audit" && logged "INSERT INTO ops_event" \
	&& ok "①b 异常→量表行落账发出" || bad "①b PSQL_LOG=$(cat "$PSQL_LOG")"
logged 'miss_refs=,*esc#9001\|miss_refs=esc#9001' \
	&& ok "①c miss_refs 载信号键" || bad "①c LOG=$(cat "$PSQL_LOG" | tail -5)"

echo "== 案② 产物可挂链=researched（tk 唤起+收口触发=认领）=="
STUB_SIGS="tk#77|求知|tk#77:|$(ago '1 hour ago')|ops_ticket_desk#77|tk|open"
STUB_WAKES="501|$(ago '50 minutes ago')|unit=o-research-1 host=models trigger=venue=abc:recommended tk#77:求知:测试题"
STUB_OUTC="$(ago '40 minutes ago')|研究席|会话收口|900|unit=o-research-1 触发=venue=abc:recommended tk#77:求知:测试题 产出=digest一份"
STUB_DISP=""; STUB_LAST="$FRESH_LAST"
run
has 'sig=tk#77.*outcome=researched.*lat=600s' \
	&& ok "② researched+lat=600s（多键 token 命中非首键）" || bad "② OUT=[$OUT]"
! logged "INSERT INTO ops_event" \
	&& ok "②b 零异常+末审计新鲜→不落账（差分契）" || bad "②b 意外落账"

echo "== 案③ 抑制须带可审计理由（esc_disposed + ticket_closed）=="
STUB_SIGS="esc#9002|intake_dry|esc#9002:|$(ago '5 hours ago')|ops_event#9002|esc|-
tk#88|研究席|tk#88:|$(ago '4 hours ago')|ops_ticket_desk#88|tk|closed"
STUB_WAKES=""; STUB_OUTC=""
STUB_DISP="$(ago '4 hours ago')|9002"
STUB_LAST="$FRESH_LAST"
run
has 'sig=esc#9002.*outcome=suppressed.*esc_disposed' \
	&& ok "③a esc_disposed（销件晚于信号）" || bad "③a OUT=[$OUT]"
has 'sig=tk#88.*outcome=suppressed.*ticket_closed' \
	&& ok "③b ticket_closed" || bad "③b OUT=[$OUT]"
! logged "INSERT INTO ops_event" \
	&& ok "③c 全 suppressed 零异常不落账" || bad "③c 意外落账"

echo "== 案④ error=spawn_failed（唤起败在案）=="
STUB_SIGS="esc#9003|breed_dry|esc#9003:|$(ago '4 hours ago')|ops_event#9003|esc|-"
STUB_WAKES="502|$(ago '3 hours ago')|unit=o-research-2 host=models trigger=esc#9003:breed_dry"
STUB_OUTC="$(ago '3 hours ago')|研究机|唤起败|901|unit=o-research-2 host=models spawn落败"
STUB_DISP=""; STUB_LAST="$FRESH_LAST"
run
has 'sig=esc#9003.*outcome=error.*spawn_failed' \
	&& ok "④ spawn_failed 判出" || bad "④ OUT=[$OUT]"
logged "INSERT INTO ops_event" \
	&& ok "④b error→落账" || bad "④b 未落账"

echo "== 案⑤ dup=同键两唤起 =="
STUB_SIGS="esc#9004|intake_dry|esc#9004:|$(ago '5 hours ago')|ops_event#9004|esc|-"
STUB_WAKES="503|$(ago '4 hours ago')|unit=o-research-3 host=models trigger=esc#9004:intake_dry
504|$(ago '1 hour ago')|unit=o-research-4 host=models trigger=esc#9004:intake_dry"
STUB_OUTC="$(ago '50 minutes ago')|研究席|会话收口|902|unit=o-research-3 触发=esc#9004:intake_dry 产出=x"
STUB_DISP=""; STUB_LAST="$FRESH_LAST"
run
logged 'dup=1' && logged 'esc#9004' \
	&& ok "⑤ dup=1 计入量表（首唤归 researched 面不影响 dup 计）" || bad "⑤ LOG=$(tail -3 "$PSQL_LOG")"
OUT2=$(printf '%s' "$OUT" | grep 'sig=esc#9004')
printf '%s' "$OUT2" | grep -q 'outcome=researched' \
	&& ok "⑤b 首 claim 结局=researched" || bad "⑤b OUT2=[$OUT2]"

echo "== 案⑥ empty=唤起果在案零收口 =="
STUB_SIGS="tk#90|求知|tk#90:|$(ago '5 hours ago')|ops_ticket_desk#90|tk|open"
STUB_WAKES="505|$(ago '4 hours ago')|unit=o-research-5 host=models trigger=tk#90:求知:x"
STUB_OUTC="$(ago '4 hours ago')|研究机|唤起果|903|unit=o-research-5 host=models rc=0 reason=session_incomplete dur=10s"
STUB_DISP=""; STUB_LAST="$FRESH_LAST"
run
has 'sig=tk#90.*outcome=empty.*no_research_closeout' \
	&& ok "⑥ empty/no_research_closeout" || bad "⑥ OUT=[$OUT]"

echo "== 案⑦ pending=宽限内未唤不算漏 =="
STUB_SIGS="esc#9005|intake_dry|esc#9005:|$(ago '30 minutes ago')|ops_event#9005|esc|-"
STUB_WAKES=""; STUB_OUTC=""; STUB_DISP=""; STUB_LAST="$FRESH_LAST"
run
has 'sig=esc#9005.*outcome=pending.*awaiting_grace' \
	&& ok "⑦ awaiting_grace=pending 非 missing" || bad "⑦ OUT=[$OUT]"
! logged "INSERT INTO ops_event" \
	&& ok "⑦b pending 零异常不落账" || bad "⑦b 意外落账"

echo "== 案⑧ 全清+末审计陈旧→基线行仍落（每日覆盖底账）=="
STUB_SIGS=""; STUB_WAKES=""; STUB_OUTC=""; STUB_DISP=""
STUB_LAST="$(ago '2 days ago')"
run
logged "INSERT INTO ops_event" && logged 'sig=0' \
	&& ok "⑧ 末审计>24h→基线量表行" || bad "⑧ LOG=$(tail -3 "$PSQL_LOG")"

echo "== 案⑨ 无凭据环境→静默退 =="
REPORT_ENV_FILE="$T/env.nodsn"; export REPORT_ENV_FILE
OUT=$("$DS" 2>/dev/null); RC=$?
REPORT_ENV_FILE="$T/env"; export REPORT_ENV_FILE
[ "$RC" = 0 ] && [ -z "$OUT" ] \
	&& ok "⑨ 无 DSN exit0 零输出" || bad "⑨ RC=$RC OUT=[$OUT]"

echo "== 案⑩ 只审计不唤起静态锚 =="
! grep -qE 'systemd-run|run\.sh|COG_ROLE|COG_RUNBOOK|devin ' "$HERE/research_audit.sh" \
	&& ok "⑩ 审计件零唤起机制（systemd-run/run.sh/COG_*/devin 全无）" \
	|| bad "⑩ 审计件含唤起调用面"
grep -q 'research_audit.sh' "$HERE/dispatch_research.sh" \
	&& ok "⑩b dispatch_research.sh 已接线审计拍" || bad "⑩b 未接线"
[ -f "$HERE/../../docs/designs/research-intake-audit.md" ] \
	&& ok "⑩c canonical doc 在案" || bad "⑩c canonical doc 缺"
INS=$(grep -A3 'INSERT INTO ops_event' "$HERE/research_audit.sh")
printf '%s' "$INS" | grep -q 'seat,event,ticket,note' \
	&& ! printf '%s' "$INS" | grep -q 'esc_class\|esc_scope' \
	&& ok "⑩d 审计件只写量表列单不碰 esc 元数据列" || bad "⑩d 写径可疑 INS=[$INS]"

echo "== 案⑪ 同异常集 24h 内不重写（防恒漏刷账洪）=="
STUB_SIGS="esc#9100|intake_dry|esc#9100:|$(ago '5 hours ago')|ops_event#9100|esc|-"
STUB_WAKES=""; STUB_OUTC=""; STUB_DISP=""; STUB_LAST=""
run
FIRST_NOTE=$(grep 'NOTE>>>' "$PSQL_LOG" | tail -1 | sed 's/^NOTE>>>note=//')
AKEY=$(printf '%s' "$FIRST_NOTE" | grep -oE 'anom_key=[0-9a-f]+' | cut -d= -f2)
[ -n "$AKEY" ] && ok "⑪a 首报落账含 anom_key=$AKEY" || bad "⑪a 未落账/无指纹 LOG=$(tail -3 "$PSQL_LOG")"
STUB_LAST="$(ago '1 hour ago')|win=7d sig=1 claimed=0 res=0 unrep=0 empty=0 supp=0 miss=1 err=0 dup=0 pend=0 lat_avg_s=0 lat_max_s=0 anom_key=$AKEY kinds=intake_dry:1/0/0/0/0/0/1/0/0 miss_refs=esc#9100 err_refs= dup_refs="
run
! logged "INSERT INTO ops_event" \
	&& ok "⑪b 同指纹+末行新鲜→不重写" || bad "⑪b 同异常集重复落账"
STUB_LAST="$(ago '1 hour ago')|win=7d sig=1 claimed=0 res=0 unrep=0 empty=0 supp=0 miss=1 err=0 dup=0 pend=0 lat_avg_s=0 lat_max_s=0 anom_key=deadbeef kinds=x miss_refs=esc#9999 err_refs= dup_refs="
run
logged "INSERT INTO ops_event" \
	&& ok "⑪c 异集变更（异指纹）→即报" || bad "⑪c 异集未报"

echo "== 结果: $PASS 过 / $FAILN 败 =="
[ "$FAILN" = 0 ]
