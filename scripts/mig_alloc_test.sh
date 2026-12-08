#!/usr/bin/env bash
# mig_alloc_test.sh —— O-70550②迁移号中央预约桩测：
# 真目录夹具（migrations/fin_*.sql 文件面）+桩 psql（schema_migrations
# 水位应答+fin_mig_alloc UPDATE...RETURNING 计数器文件模拟行锁序号）——
# 验：原子取号递增/本地撞号顺延/md 未开通 rc2/缺 DSN fail-closed/
# 簿记写败不阻号/参数形。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
MA="$HERE/mig_alloc.sh"
T=$(mktemp -d /tmp/migalloc-test-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/repo/migrations" "$T/bin"
echo '-- x' > "$T/repo/migrations/fin_0361_mig_alloc.sql"
printf 'FIN_PG_DSN=postgres://stub.invalid/db\n' > "$T/env"

cat > "$T/bin/psql" <<'EOF'
#!/usr/bin/env bash
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
  *schema_migrations*) echo "${LP_MIG_LIVE:-361}"; exit 0;;
  *fin_mig_alloc*)
    # UPDATE...RETURNING next_no-1 模拟：计数文件=当前 next_no，
    # 取号 issued=n 后 next_no=n+1（行锁串行化=文件读改写序）。
    cf="${LP_MIG_COUNTER:?counter 缺}"
    n=$(cat "$cf" 2>/dev/null || echo "${LP_MIG_NEXT:-362}")
    echo $((n+1)) > "$cf"
    echo "$n"; exit 0;;
  INSERT*) exit "${LP_MIG_INSERT_RC:-0}";;
esac
exit 0
EOF
chmod +x "$T/bin/psql"

run_ma() {
	LP_MIG_COUNTER="$T/counter" LP_MIG_NEXT="${LP_MIG_NEXT:-362}" LP_MIG_LIVE="${LP_MIG_LIVE:-361}" \
	LP_MIG_INSERT_RC="${LP_MIG_INSERT_RC:-0}" \
	PSQL_LOG="$T/psql.log" \
	O_MIG_PSQL="$T/bin/psql" O_MIG_DSN="postgres://stub" O_MIG_ENVF="$T/env" O_MIG_REPO="$T/repo" \
	bash "$MA" "$@" 2>&1
}

# ══ 案① 原子取号递增——两次调用号不重（行锁序号单调）══
: > "$T/counter" 2>/dev/null || true; rm -f "$T/counter" # tolerate: 首建计数文件——不存在即删，败无碍（下次 cat 兜底 LP_MIG_NEXT）
OUT1=$(run_ma "tester-a" "首迁"); RC1=$?
OUT2=$(run_ma "tester-b" "次迁"); RC2=$?
N1=$(printf '%s' "$OUT1" | sed -n 's/^NUM=//p'); N2=$(printf '%s' "$OUT2" | sed -n 's/^NUM=//p')
[ "$RC1" = 0 ] && [ "$N1" = "362" ] && ok "首取 NUM=362" || { bad "首取异常 rc=$RC1 out=$OUT1"; }
[ "$RC2" = 0 ] && [ "$N2" = "363" ] && [ "$N2" != "$N1" ] && ok "次取 NUM=363 不重号" || { bad "次取异常 rc=$RC2 out=$OUT2"; }

# ══ 案② 本地撞号顺延——计数器已耗 362/363→下取 364；fin_0362 文件
#    在案→取 364 撞→顺延 365（号段跳空合法，撞号在源头消失）══
echo '-- y' > "$T/repo/migrations/fin_0364_taken.sql"
OUT3=$(run_ma "tester-c" "撞号面"); RC3=$?
N3=$(printf '%s' "$OUT3" | sed -n 's/^NUM=//p')
[ "$RC3" = 0 ] && [ "$N3" = "365" ] && echo "$OUT3" | grep -q '顺延' \
	&& ok "本地撞号顺延 NUM=365" || { bad "撞号未顺延 rc=$RC3 out=$OUT3"; }
rm -f "$T/repo/migrations/fin_0364_taken.sql"

# ══ 案③ md 链未开通→rc2 显式拒 ══
OUT4=$(run_ma md "tester-d"); RC4=$?
[ "$RC4" = 2 ] && echo "$OUT4" | grep -q '未开通' && ok "md 链 rc2 未开通显式" || { bad "md 未拒 rc=$RC4 out=$OUT4"; }

# ══ 案④ 缺 DSN→rc1 fail-closed（env/FIN_PG_DSN 皆不可解）══
OUT5=$(env -u FIN_PG_DSN O_MIG_PSQL="$T/bin/psql" O_MIG_DSN="" O_MIG_ENVF="$T/nonexistent" O_MIG_REPO="$T/repo" bash "$MA" "tester-e" 2>&1); RC5=$?
[ "$RC5" = 1 ] && echo "$OUT5" | grep -q 'DSN' && ok "缺 DSN rc1 fail-closed" || { bad "缺 DSN 未拒 rc=$RC5 out=$OUT5"; }

# ══ 案⑤ 簿记写败不阻号——ops_event INSERT 败仍 rc0 出 NUM ══
LP_MIG_INSERT_RC=1
OUT6=$(run_ma "tester-f" "簿记败面"); RC6=$?
N6=$(printf '%s' "$OUT6" | sed -n 's/^NUM=//p')
[ "$RC6" = 0 ] && [ -n "$N6" ] && echo "$OUT6" | grep -q '簿记行写败' \
	&& ok "簿记写败不阻号 NUM=$N6" || { bad "簿记败阻号 rc=$RC6 out=$OUT6"; }
LP_MIG_INSERT_RC=0

# ══ 案⑥ 预约簿记行形——who/note 入 ops_event INSERT ══
grep -q "迁移预约 chain=fin num=" "$T/psql.log" && grep -q "who=tester-f" "$T/psql.log" \
	&& ok "预约簿记行 who/num 在案" || { bad "簿记行形缺"; grep 预约 "$T/psql.log" | tail -3; }

echo "════ mig_alloc_test: $PASS ok / $FAILN fail ════"
[ "$FAILN" = 0 ]
