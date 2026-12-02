#!/usr/bin/env bash
# run_pretrap_test.sh —— run.sh pre-trap exit 释锁契桩测（工单#55378 验收）：
# 史前形三 exit(runtime_dir/runbook缺/COG_ROLE非法)在 EXIT trap 装位前=
# 零释锁锁尸占 30min+spawn_fail 失明。修后trap前移文件首——验四案：
# ①runbook缺 exit2→唤起败 reason=runbook_missing 且锁释行唯一；
# ②COG_ROLE非法 exit2→唤起败 reason=cog_role_invalid；
# ③runtime_dir败 exit1→唤起败 reason=runtime_dir_fail；
# ④set -u 硬化命门——COG_ROLE=worker+runbook缺：closeout_write 先于
#   release_lock 跑,任一处 unbound 即吞释锁(trap内链式死亡)——唤起败
#   必须在案且壳兜底收口行同落(worker 专契)。桩谱同 run_test.sh 形
#   全程无真库。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
RUN="$HERE/run.sh"
T=$(mktemp -d /tmp/runpretrap-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin"
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
	SELECT*count*会话收口*) echo "0" ;;
	INSERT*) echo "INSERT 0 1" ;;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"
printf '# stub runbook\n' > "$T/runbook.md"

run_pretrap() { # $1=tag；环境余者由调用方 export 罩——COG_RUNBOOK/COG_ROLE/O_WORKER_RUNTIME_DIR 按案设
	local tag=$1
	rm -f "$T/psql.log"
	env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" \
		O_WORKER_RUNTIME_DIR="${CASE_RTDIR:-$T/rt}" O_WORKER_DEVIN_BIN=/bin/false \
		REPORT_ENV_FILE="$T/env" COG_RUNBOOK="${CASE_RUNBOOK:-$T/runbook.md}" \
		COG_UNIT="test-pretrap-$tag" COG_ROLE="${CASE_ROLE:-cognition}" \
		PSQL_LOG="$T/psql.log" \
		bash "$RUN" >/dev/null 2>&1
	echo "rc=$?"
}

# 案① runbook 缺（COG_RUNBOOK 指无件）→exit2+唤起败/reason 对+行唯一
CASE_RUNBOOK="$T/no-such-runbook.md" CASE_ROLE=cognition CASE_RTDIR="$T/rt" \
	out=$(run_pretrap rb)
echo "$out" | grep -q 'rc=2' && ok "runbook缺→exit2" || bad "runbook缺→应exit2实得 $out"
if grep -q "唤起败.*reason=runbook_missing" "$T/psql.log"; then
	ok "唤起败 reason=runbook_missing 在案"
else
	bad "runbook缺→唤起败行缺或reason错:$(grep 唤起 "$T/psql.log" 2>/dev/null | head -1)"
fi
n=$(grep -c '唤起' "$T/psql.log" 2>/dev/null || echo 0)
[ "$n" = "1" ] && ok "释锁行唯一(n=1)" || bad "释锁行应唯一实得 n=$n"

# 案② COG_ROLE 非法→exit2+唤起败 reason=cog_role_invalid
CASE_RUNBOOK="$T/runbook.md" CASE_ROLE=bogus CASE_RTDIR="$T/rt" out=$(run_pretrap role)
echo "$out" | grep -q 'rc=2' && ok "COG_ROLE非法→exit2" || bad "COG_ROLE非法→应exit2实得 $out"
grep -q "唤起败.*reason=cog_role_invalid" "$T/psql.log" && ok "唤起败 reason=cog_role_invalid 在案" || bad "COG_ROLE非法→唤起败缺:$(grep 唤起 "$T/psql.log" 2>/dev/null | head -1)"

# 案③ runtime_dir 败（RTDIR 指常件子径——mkdir -p 撞 file 必败）→exit1+唤起败
touch "$T/blocker"
CASE_RUNBOOK="$T/runbook.md" CASE_ROLE=cognition CASE_RTDIR="$T/blocker/sub" out=$(run_pretrap rtdir)
echo "$out" | grep -q 'rc=1' && ok "runtime_dir败→exit1" || bad "runtime_dir败→应exit1实得 $out"
grep -q "唤起败.*reason=runtime_dir_fail" "$T/psql.log" && ok "唤起败 reason=runtime_dir_fail 在案" || bad "runtime_dir败→唤起败缺:$(grep 唤起 "$T/psql.log" 2>/dev/null | head -1)"

# 案④ set -u 命门——worker+runbook缺：closeout_write 先跑若 unbound 死
#    即吞 release_lock——唤起败在案=硬化实证；壳兜底收口同落=worker契不破。
CASE_RUNBOOK="$T/no-such-runbook.md" CASE_ROLE=worker CASE_RTDIR="$T/rt" out=$(run_pretrap wmiss)
if grep -q "唤起败.*reason=runbook_missing" "$T/psql.log"; then
	ok "worker+runbook缺→唤起败在案(closeout先跑未吞释锁)"
else
	bad "worker+runbook缺→唤起败被吞=set -u硬化失效:$(grep 唤起 "$T/psql.log" 2>/dev/null | head -1)"
fi
grep -q '壳兜底收口' "$T/psql.log" && ok "worker pre-trap→壳兜底收口同落" || bad "worker pre-trap→壳兜底收口缺"

echo "run_pretrap_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
