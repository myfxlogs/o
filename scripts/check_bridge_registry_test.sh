#!/usr/bin/env bash
# check_bridge_registry_test.sh —— 桥域对账闸桩测（工单O-51979 验收）：
# 桩 ssh（PATH 注入按远端命令词面应答+按侧传输失败注入）——验
# ①绿基线四列全绿 rc=0；
# ②传输瞬断（rc=255 首发）退避重试一次后绿=不误报；
# ③传输终败（rc=255 连发）=FAIL[bridge-audit] 桥查询败 行（side/logic/rc/
#   stderr尾四要素）+rc≠0+dead 熔断（ssh 调用数封顶=不重放全表）；
# ④非传输败（rc=1）不重试不熔断=每查询一 FAIL 行（死路不断语义对照）；
# ⑤水印布尔三态：源有行∧arch零行=闸死红 / lag>86400=滞红 / 源空arch空=绿；
# ⑥模板列 oci 传输死=实机读缺红+熔断 break。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
LINT="$HERE/check_bridge_registry.sh"
T=$(mktemp -d /tmp/bq-test-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

# ── 桩 ssh：探针(cmd=true)恒通；docker exec 面按侧分派应答；
#    cat 面喂模板对拍 env；STUB_<SIDE>_MODE=fail<N>:<rc>|failall:<rc>
#    注入传输败（N=前 N 次调用败，计数文件 $SSH_CNT_FILE.<side>）──
mkdir -p "$T/bin"
cat > "$T/bin/ssh" <<'STUB'
#!/usr/bin/env bash
set -uo pipefail
cmd="${@: -1}"
[ "$cmd" = "true" ] && exit 0   # oci_ssh_route 连通探针——恒通（路由面不在测域）
# 侧别判定：md=含 o-postgres-md / oci=cat / sg=余 docker exec o-postgres
side=sg
case "$cmd" in
  *o-postgres-md*) side=md;;
  cat\ *) side=oci;;
esac
# 全量计数（ok 也计——调用数/熔断封顶断言面；探针 cmd=true 前置已出局）
_cf="${SSH_CNT_FILE:-/dev/null}.$side"
_n=0; [ -f "$_cf" ] && _n=$(cat "$_cf")
_n=$((_n+1)); echo "$_n" > "$_cf"
# 失败注入（先于应答——败则不产生 stdout）
_svar="STUB_$(printf '%s' "$side" | tr '[:lower:]' '[:upper:]')_MODE"
_mode="${!_svar:-ok}"
if [ "$_mode" != "ok" ]; then
	case "$_mode" in
		failall:*) _lim=999999; _rc="${_mode#failall:}";;
		fail*:*)   _lim="${_mode#fail}"; _lim="${_lim%%:*}"; _rc="${_mode##*:}";;
		*) _lim=0; _rc=0;;
	esac
	if [ "$_n" -le "$_lim" ] && [ "$_rc" != "0" ]; then
		echo "ssh: connect to host stub-$side port 22: Connection timed out" >&2
		exit "$_rc"
	fi
fi
# cat 面：模板对拍 env 应答（值须与 deploy/*.example 抽取同形 user@host:port）
case "$cmd" in
	*o-projector.env*)
		printf 'SG_PG_DSN=postgres://projector_rw:PW@127.0.0.1:15433/o\nMD_PG_DSN=postgres://o:PW@127.0.0.1:5435/o\n'; exit 0;;
	*o-research/env*|*o-research/env*)
		printf 'SG_PG_DSN=postgres://o:PW@127.0.0.1:5435/o\nROSTER_PG_DSN=postgres://roster_rw:PW@127.0.0.1:15433/o\nFIN_PG_DSN=postgres://review_rw:PW@127.0.0.1:15433/o\n'; exit 0;;
	cat\ *) echo "stub-ssh: unstubbed cat $cmd" >&2; exit 1;;
esac
# SQL 面分派（序敏感：VALUES 批→EXTRACT 水印→EXISTS→to_regclass→
# schema_migrations→role_table_grants→pg_trigger→兜底显红）
case "$cmd" in
	*has_table_privilege*|*has_column_privilege*|*has_sequence_privilege*|*to_regrole*|*VALUES*)
		_i=0; while [ $_i -lt 300 ]; do echo "d|r|SELECT||0|t"; _i=$((_i+1)); done; exit 0;;
	*EXTRACT*EPOCH*|*max\(ts\)*)
		_src=$(printf '%s' "$cmd" | grep -oE 'max\(ts\) FROM [a-z_0-9]+' | head -1 | awk '{print $3}')
		_lvar="STUB_LAG_$(printf '%s' "${_src:-x}" | tr '[:lower:]' '[:upper:]')"
		echo "${!_lvar:-0}"; exit 0;;
	*EXISTS*SELECT*1*FROM*)
		_tbl=$(printf '%s' "$cmd" | grep -oE 'FROM [a-z_0-9]+ LIMIT' | head -1 | awk '{print $2}')
		_hvar="STUB_HAS_$(printf '%s' "${_tbl:-x}" | tr '[:lower:]' '[:upper:]')"
		echo "${!_hvar:-t}"; exit 0;;
	*to_regclass*IS\ NULL*|*to_regclass*'IS NULL'*)
		echo "f"; exit 0;;
	*schema_migrations*version=*)
		echo "0"; exit 0;;   # 226/229/252 全 grace——法证/域视图列不展开
	*role_table_grants*)
		echo "1"; exit 0;;
	*pg_trigger*)
		echo "1"; exit 0;;
esac
echo "stub-ssh: UNSTUBBED-SQL ${cmd:0:160}" >&2
exit 1
STUB
chmod +x "$T/bin/ssh"

run() { # 余参=env 覆写 → rc 入 $RC，out/err 落 $T/out|$T/err
	rm -f "$T"/cnt.*
	env -u STUB_SG_MODE -u STUB_MD_MODE -u STUB_OCI_MODE \
		-u STUB_LAG_FIN_OPP_EVAL -u STUB_LAG_MD_SIGNAL -u STUB_LAG_FIN_EVAL_REJECT \
		-u STUB_HAS_FIN_OPP_EVAL -u STUB_HAS_MD_SIGNAL -u STUB_HAS_FIN_EVAL_REJECT \
		-u STUB_HAS_ARCH_EVAL -u STUB_HAS_ARCH_SIGNAL -u STUB_HAS_ARCH_EVAL_REJECT \
		PATH="$T/bin:$PATH" SSH_CNT_FILE="$T/cnt" "$@" \
		bash "$LINT" >"$T/out" 2>"$T/err"
	RC=$?
}
sg_calls() { [ -f "$T/cnt.sg" ] && cat "$T/cnt.sg" || echo 0; }

echo "== 桥闸桩测 O-51979 =="

# ═══ ① 绿基线 ═══
run
if [ "$RC" -eq 0 ] && grep -q 'OK\[bridge-audit\] 四列全绿' "$T/out" \
	&& ! grep -q 'FAIL\[' "$T/err"; then ok "绿基线四列全绿"; else
	bad "绿基线 rc=$RC err=$(head -3 "$T/err" | tr '\n' '|')"; fi

# ═══ ② 传输瞬断首发败→退避重试→绿（rc=255×1 不误报）═══
run   # 先取绿基线 sg 调用数
n0=$(sg_calls)
run STUB_SG_MODE=fail1:255
if [ "$RC" -eq 0 ] && grep -q '四列全绿' "$T/out" \
	&& ! grep -q '桥查询败:' "$T/err"; then ok "瞬断重试绿不误报"; else
	bad "瞬断重试 rc=$RC err=$(head -3 "$T/err" | tr '\n' '|')"; fi
# 重试实证：sg ssh 调用数=基线+1（首查询 attempt 双发）
n1=$(sg_calls)
[ "$n1" -eq $((n0+1)) ] && ok "瞬断重试=多一次ssh调用($n0→$n1)" \
	|| bad "重试调用数异常 base=$n0 now=$n1"

# ═══ ③ 传输终败（rc=255 连发）→ FAIL 行四要素+rc≠0+dead 熔断 ═══
run STUB_SG_MODE=failall:255
if [ "$RC" -ne 0 ]; then ok "传输终败 rc≠0"; else bad "传输终败竟 rc=0"; fi
grep -q 'FAIL\[bridge-audit\] 桥查询败: side=sg .*rc=255' "$T/err" \
	&& grep -q 'stderr=\[ssh: connect to host stub-sg' "$T/err" \
	&& ok "FAIL行四要素(side/rc/stderr尾)" || bad "FAIL行要素缺 err=$(grep '桥查询败' "$T/err" | head -1)"
[ "$(grep -c '桥查询败:' "$T/err")" -eq 1 ] && ok "dead熔断=桥查询败仅一行" \
	|| bad "熔断失效败行数=$(grep -c '桥查询败:' "$T/err")"
# dead-sg 后续查询零 ssh 重放：sg 调用数=2（首查询 attempt1+2 后全短路）
[ "$(sg_calls)" -eq 2 ] && ok "dead熔断ssh调用封顶=2" \
	|| bad "熔断后仍重放 sg_calls=$(sg_calls)"

# ═══ ④ 非传输败 rc=1：不重试不熔断——每查询一 FAIL 行 ═══
run STUB_SG_MODE=failall:1
_nrc1=$(grep -c '桥查询败:' "$T/err")
if [ "$RC" -ne 0 ] && [ "$_nrc1" -gt 1 ]; then
	ok "rc=1逐查询FAIL不熔断(行数=$_nrc1)"
else bad "rc=1语义 rc=$RC 败行=$_nrc1"; fi

# ═══ ⑤ 水印布尔三态 ═══
# ⑤a 源有行∧arch零行=闸死红
run STUB_HAS_ARCH_EVAL=f
if [ "$RC" -ne 0 ] && grep -q 'FAIL\[bridge-audit\] arch 闸死: md fin_opp_eval 源有行 arch_eval 零行' "$T/err"; then
	ok "水印闸死红(src有arch零)"
else bad "闸死判失 rc=$RC $(grep '闸死\|水印' "$T/err" | head -2 | tr '\n' '|')"; fi
# ⑤b lag>86400=滞红
run STUB_LAG_FIN_OPP_EVAL=90000
if [ "$RC" -ne 0 ] && grep -q 'FAIL\[bridge-audit\] 水印滞: md fin_opp_eval' "$T/err"; then
	ok "水印滞红(lag>86400)"
else bad "滞判失 rc=$RC $(grep '水印滞' "$T/err" | head -2 | tr '\n' '|')"; fi
# ⑤c 源空∧arch空=不红（残留历史语义——旧 srcn=0 分支同判）
run STUB_HAS_FIN_OPP_EVAL=f STUB_HAS_ARCH_EVAL=f STUB_LAG_FIN_OPP_EVAL=0
if [ "$RC" -eq 0 ]; then ok "源空arch空不红"; else bad "空表判红 rc=$RC"; fi

# ═══ ⑥ 模板列 oci 传输死=实机读缺红+熔断 ═══
run STUB_OCI_MODE=failall:255
if [ "$RC" -ne 0 ] && grep -q '桥查询败: side=oci' "$T/err" \
	&& grep -q '实机读缺' "$T/err"; then ok "oci传输死=读缺红+FAIL行"; else
	bad "oci死判失 rc=$RC err=$(head -3 "$T/err" | tr '\n' '|')"; fi

echo "== 汇总: PASS=$PASS FAIL=$FAILN =="
[ "$FAILN" -eq 0 ]
