#!/usr/bin/env bash
# run_usage_test.sh —— O-59240 用量账桩测（run_test.sh 同型桩架——桩 devin+
# 桩 psql 全程零真库零真LLM）。验：
# ①新会话无水印→delta=total ②续会话→delta=cur−last ③重复total→delta0 不双计
# ④压缩重置 cur<last→delta=cur 禁负 ⑤export 坏→usage_unreadable 升件+禁续标
# ⑥禁续标在→resume 降级 new 零 --continue ⑦解析成→清标。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
RUN="$HERE/run.sh"
T=$(mktemp -d /tmp/runusage-XXXXXX)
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
	*INSERT*fin_llm_usage*) echo "1" ;; # RETURNING id 应答(复审#59866①——须先于 session_id 模式,INSERT 本体亦含 session_id)
	*fin_llm_usage*session_id*|*FROM\ fin_llm_usage*) printf '%s' "${STUB_LAST:-}" ;;
	SELECT*count*会话收口*) echo "0" ;;
	INSERT*|UPDATE*|SELECT\ ops_esc*) echo "1" ;;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
# 桩 devin:list 吐 STUB_LIST(会话在=resume 态);主跑按 STUB_EXPORT 形写
# export 件(good=合法 JSON/bad=坏 JSON/none=不写——静默败面)。
cat > "$T/bin/devin" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${DEVIN_ARGS_LOG:-/dev/null}"
[ "${1:-}" = "list" ] && { echo "${STUB_LIST:-[]}"; exit 0; }
export_path=""; prev=""
for a in "$@"; do [ "$prev" = "--export" ] && export_path="$a"; prev="$a"; done
echo "[stub-devin] ran"
case "${STUB_EXPORT:-good}" in
	good) printf '{"session_id":"%s","final_metrics":{"total_steps":%s,"total_prompt_tokens":%s,"total_cached_tokens":%s,"total_completion_tokens":%s}}\n' \
		"${STUB_SID:-sess-a}" "${STUB_ST:-10}" "${STUB_PT:-100}" "${STUB_CT:-90}" "${STUB_XT:-5}" > "$export_path" ;;
	bad) printf 'not-json{{{' > "$export_path" ;;
	none) ;;
esac
exit 0
STUB
chmod +x "$T/bin/devin"
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"
printf '# stub\n' > "$T/runbook.md"

run_case() { # $1=tag
	rm -f "$T/psql.log" "$T/devin-args.log"
	env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" \
		O_WORKER_RUNTIME_DIR="$T/rt" O_WORKER_DEVIN_BIN="$T/bin/devin" \
		REPORT_ENV_FILE="$T/env" COG_RUNBOOK="$T/runbook.md" \
		COG_UNIT="u-$1" COG_ROLE=cognition COG_EXPORT_WAIT_S=2 \
		PSQL_LOG="$T/psql.log" DEVIN_ARGS_LOG="$T/devin-args.log" \
		STUB_LIST="${STUB_LIST:-[]}" STUB_EXPORT="${STUB_EXPORT:-good}" \
		STUB_SID="${STUB_SID:-sess-a}" STUB_ST="${STUB_ST:-10}" STUB_PT="${STUB_PT:-100}" \
		STUB_CT="${STUB_CT:-90}" STUB_XT="${STUB_XT:-5}" STUB_LAST="${STUB_LAST:-}" \
		bash "$RUN" >/dev/null 2>&1
}

insert_line() { grep -A4 "INSERT INTO fin_llm_usage" "$T/psql.log" | tr -d '[:space:]'; }

# ①新会话无水印→delta=total（O-59241：INSERT 尾携 unit/outcome 列——
# 断言面照新列形）
rm -rf "$T/rt"; mkdir -p "$T/rt"
run_case new
insert_line | grep -qF "10,100,90,5,10,100,90,5,:'outcome')" \
	&& ok "无水印 delta=total(10,100,90,5)+outcome列" || bad "新会话 delta 错: $(insert_line | tail -1)"

# ②续会话 watermark(5,60,50,3)→delta=cur−last
STUB_LAST='5|60|50|3|' STUB_LIST='[{"session_id":"sess-a"}]' run_case resume
insert_line | grep -qF "10,100,90,5,5,40,40,2,:'outcome')" \
	&& ok "续会话 delta=cur−last(5,40,40,2)" || bad "水印差分错: $(insert_line | tail -1)"

# ③重复 total→delta 全 0 不双计
STUB_LAST='10|100|90|5|' STUB_LIST='[{"session_id":"sess-a"}]' run_case repeat
insert_line | grep -qF "10,100,90,5,0,0,0,0,:'outcome')" \
	&& ok "重复 total delta=0 不双计" || bad "重复双计: $(insert_line | tail -1)"

# ④压缩重置 cur<last→delta=cur 禁负
STUB_LAST='50|9000|8000|40|' STUB_LIST='[{"session_id":"sess-a"}]' run_case reset
insert_line | grep -qF "10,100,90,5,10,100,90,5,:'outcome')" \
	&& ok "压缩重置 delta=cur 禁负" || bad "重置 delta 错: $(insert_line | tail -1)"

# ⑤export 坏→usage_unreadable 升件+禁续标+零虚构行
STUB_EXPORT=bad STUB_LIST='[]' run_case badexp
[ -f "$T/rt/sessions/cognition/.usage-unreadable" ] \
	&& ok "export 坏→禁续标落" || bad "禁续标缺"
grep -q "usage_unreadable_cognition" "$T/psql.log" \
	&& ok "export 坏→usage_unreadable 升件" || bad "升件缺"
! grep -q "INSERT INTO fin_llm_usage" "$T/psql.log" \
	&& ok "export 坏→零虚构用量行" || bad "坏 export 仍落行=虚构零成本"

# ⑥禁续标在+会话在→resume 降级 new 零 --continue
STUB_EXPORT=good STUB_LIST='[{"session_id":"sess-a"}]' run_case noresume
if grep -q -- "--continue" "$T/devin-args.log"; then
	bad "禁续标在仍 --continue"
else
	ok "禁续标→resume 降级 new"
fi

# ⑦解析成→清标（⑥已跑好 export——标应已清）
[ ! -f "$T/rt/sessions/cognition/.usage-unreadable" ] \
	&& ok "解析成→禁续标清" || bad "解析成标未清"

# ⑧ O-70230 行缺降级：export 空档+db兜底零行→升件消隐+禁续标照落+
# usage_degraded 量表行留痕+零虚构用量行（#63796/#66683 死单元刷屏根修）
rm -rf "$T/rt"; mkdir -p "$T/rt"
STUB_EXPORT=none STUB_LIST='[]' run_case nodeg
[ -f "$T/rt/sessions/cognition/.usage-unreadable" ] \
	&& ok "行缺→禁续标照落(防续烧盲档)" || bad "行缺禁续标缺"
! grep -q "usage_unreadable" "$T/psql.log" \
	&& ok "行缺→usage_unreadable 升件消隐" || bad "行缺仍升件=刷屏未除"
grep -q "usage_degraded" "$T/psql.log" \
	&& ok "行缺→usage_degraded 量表行留痕" || bad "行缺降级行缺"
! grep -q "INSERT INTO fin_llm_usage" "$T/psql.log" \
	&& ok "行缺→零虚构用量行" || bad "行缺仍落行=虚构零成本"

echo "run_usage_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
