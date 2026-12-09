#!/usr/bin/env bash
# reflex_revive_test.sh —— O-71090 反射弧复活机读径桩测（零真库零真机）：
#   psql 桩按 SQL 词面应答（$T 数据件驱动）——册行/烙痕/证据/现值四面
#   注入，断言放行序与拒因分流。
# 案：①全配放行（UPDATE+INSERT 同 -c 原子）②册行缺席拒 ③烙痕缺席拒
#   ④证据不在册拒 ⑤反射席自审拒 ⑥证据陈于烙痕拒 ⑦证据案不绑定拒
#   ⑧real 缺 rootfix 拒 ⑨false 带 rootfix 拒 ⑩词表外参数拒
#   ⑪false 放行 ⑫fresh 布尔表征矩阵 t/true/false/NULL/缺行（O-71110）。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/rr-test-XXXXXX)
export T # 桩 psql 子进程同读数据件径
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin"
cat > "$T/bin/psql" <<'EOF'
#!/usr/bin/env bash
# 桩 psql：-c 取末参 SQL；按词面分派数据件；写径落 writes.log
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
printf '%s\n' "$sql" >> "$T/psql.log"
case "$sql" in
	*fin_reflex_arc*)        cat "$T/arc" 2>/dev/null; exit 0;;
	*急诊反射*ORDER\ BY\ id\ DESC*) cat "$T/scorch" 2>/dev/null; exit 0;;
	*FROM\ ops_event\ WHERE\ id=*) cat "$T/ev" 2>/dev/null; exit 0;;
	*value#*app_config*)     cat "$T/cur" 2>/dev/null; exit 0;;
	*UPDATE\ app_config*)    cat "$T/cur" > /dev/null; printf '%s\n' "$sql" >> "$T/writes.log"; exit "${T_WRITE_RC:-0}";;
	*) exit 0;;
esac
EOF
chmod +x "$T/bin/psql"

run() { # $1..=args → rc 入 $RC，stdout 入 $OUT
	OUT=$(O_RR_PSQL="$T/bin/psql" O_RR_DSN="stub-dsn" SEAT_NAME=Land \
		bash "$HERE/reflex_revive.sh" "$@" 2>&1); RC=$?
}

# 基线数据件（全配态）
echo "risk.kill_switch|true" > "$T/arc"
echo "98325" > "$T/scorch"
printf 'Land|t|复审判复：密钥泄弧系误触发（#98291/#98324 非泄露证据）——翻回 kill_switch\n' > "$T/ev"
echo "true" > "$T/cur"
: > "$T/writes.log"

echo "== ①全配放行（real+rootfix）=="
run 密钥泄 real 90001 --rootfix "venue侧key已吊销换新#99100"
[ $RC -eq 0 ] && ok "放行 rc=0" || bad "放行 rc=$RC out=$OUT"
grep -q "UPDATE app_config" "$T/writes.log" && grep -q "INSERT INTO ops_event" "$T/writes.log" \
	&& ok "复位+审计同 -c 原子写" || bad "写径缺件"
grep -q "急诊反射复活" "$T/writes.log" && grep -q "判词=real" "$T/writes.log" \
	&& ok "审计行载判词" || bad "审计行缺判词"

echo "== ②册行缺席=="
: > "$T/arc"
run 密钥泄 false 90001
[ $RC -eq 3 ] && ok "册行缺席 rc=3" || bad "册行缺席 rc=$RC"
echo "risk.kill_switch|true" > "$T/arc"

echo "== ③烙痕缺席=="
: > "$T/scorch"
run 密钥泄 false 90001
[ $RC -eq 3 ] && ok "烙痕缺席 rc=3" || bad "烙痕缺席 rc=$RC"
echo "98325" > "$T/scorch"

echo "== ④证据不在册=="
: > "$T/ev"
run 密钥泄 false 90001
[ $RC -eq 3 ] && ok "证据缺席 rc=3" || bad "证据缺席 rc=$RC"

echo "== ⑤反射席自审=="
printf '探测席|t|密钥泄复审判复\n' > "$T/ev"
run 密钥泄 false 90001
[ $RC -eq 3 ] && ok "自审拒 rc=3" || bad "自审拒 rc=$RC"

echo "== ⑥证据陈于烙痕=="
printf 'Land|f|密钥泄复审判复\n' > "$T/ev"
run 密钥泄 false 90001
[ $RC -eq 3 ] && ok "陈迹拒 rc=3" || bad "陈迹拒 rc=$RC"

echo "== ⑦证据案不绑定=="
printf 'Land|t|无关运维记录\n' > "$T/ev"
run 密钥泄 false 90001
[ $RC -eq 3 ] && ok "不绑定拒 rc=3" || bad "不绑定拒 rc=$RC"

echo "== ⑧real 缺 rootfix=="
printf 'Land|t|密钥泄复审判复——属实\n' > "$T/ev"
run 密钥泄 real 90001
[ $RC -eq 2 ] && ok "real 缺 rootfix rc=2" || bad "real 缺 rootfix rc=$RC"

echo "== ⑨false 带 rootfix=="
run 密钥泄 false 90001 --rootfix x
[ $RC -eq 2 ] && ok "false 带 rootfix rc=2" || bad "false 带 rootfix rc=$RC"

echo "== ⑩词表外参数/verdict=="
run 密钥泄 bogus 90001
[ $RC -eq 2 ] && ok "verdict 词表外 rc=2" || bad "verdict 词表外 rc=$RC"
run 密钥泄 false abc
[ $RC -eq 2 ] && ok "evidence_id 非数字 rc=2" || bad "evidence_id 非数字 rc=$RC"
run 密钥泄 false 90001 --bogus x
[ $RC -eq 2 ] && ok "词表外参数 rc=2" || bad "词表外参数 rc=$RC"

echo "== ⑪false 放行（误触判——无 rootfix 义务）=="
: > "$T/writes.log"
run 密钥泄 false 90001
[ $RC -eq 0 ] && ok "误触放行 rc=0" || bad "误触放行 rc=$RC out=$OUT"
grep -q "判词=false" "$T/writes.log" && grep -q "rootfix=-" "$T/writes.log" \
	&& ok "误触审计行无 rootfix" || bad "误触审计行形误"

echo "== ⑫fresh 布尔表征矩阵（O-71110——::text 误判根修验收面）=="
# 桩返真 psql -qAt 表征：裸 bool=t/f，::text=true/false，NULL=空字段，缺行=空件
printf 'Land|true|密钥泄复审判复\n' > "$T/ev"
run 密钥泄 false 90001
[ $RC -eq 0 ] && ok "fresh=true 放行（双表征兼容）" || bad "fresh=true rc=$RC out=$OUT"
printf 'Land|false|密钥泄复审判复\n' > "$T/ev"
run 密钥泄 false 90001
{ [ $RC -eq 3 ] && printf '%s' "$OUT" | grep -q 'fresh=.false.'; } \
	&& ok "fresh=false 拒 rc=3+错误明细载值" || bad "fresh=false rc=$RC out=$OUT"
printf 'Land||密钥泄复审判复\n' > "$T/ev"   # NULL→空字段（psql 忠实表征）
run 密钥泄 false 90001
{ [ $RC -eq 3 ] && printf '%s' "$OUT" | grep -q '未晚于烙痕'; } \
	&& ok "fresh=NULL(空场)拒 rc=3 fail-closed" || bad "fresh=NULL rc=$RC out=$OUT"
: > "$T/ev"                                  # 缺行
run 密钥泄 false 90001
[ $RC -eq 3 ] && ok "证据缺行拒 rc=3" || bad "证据缺行 rc=$RC"
printf 'Land|t|密钥泄复审判复\n' > "$T/ev"    # 复位基线

echo "──────────────────────────"
echo "reflex_revive_test: PASS=$PASS FAIL=$FAILN"
[ $FAILN -eq 0 ]
