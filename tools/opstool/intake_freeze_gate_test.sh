#!/usr/bin/env bash
# intake_freeze_gate_test.sh —— WIP帽背压闸读面桩测：
# clear/frozen/读败/DSN缺四态+SQL契约（业主放行座席过滤）零真库。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/ifg-test-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

cat > "$T/psql" <<'SH'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${IFG_LOG:-/dev/null}"
case "${T_IFG_MODE:-clear}" in
  clear)  echo 'clear|2026-12-05 04:57:23+00|2026-12-05 04:57:55+00|-';;
  frozen) echo 'frozen|2026-12-11 00:00:00+00|-|-';;
  badout) echo 'garbage';;
  fail)   echo 'psql: connection failed' >&2; exit 1;;
esac
SH
chmod +x "$T/psql"

run_gate() { # $1=mode [extra env...]
	env -u FIN_PG_DSN IFG_LOG="$T/psql.log" T_IFG_MODE="$1" \
	  O_IFG_DSN=stub O_IFG_PSQL="$T/psql" "${@:2}" \
	  bash "$HERE/intake_freeze_gate.sh" >"$T/out" 2>"$T/err"
}

echo "== ①clear=rc0 =="
: > "$T/psql.log"
RC=0; run_gate clear || RC=$?
[ "$RC" = 0 ] && ok "clear rc=0" || bad "clear rc=$RC"
grep -q "esc_scope='intake_freeze'" "$T/psql.log" && grep -q "esc_scope='intake_resume'" "$T/psql.log" \
  && ok "SQL读freeze/resume双信号" || bad "SQL缺freeze/resume读点"
grep -q "seat='业主' AND event LIKE '%放行%'" "$T/psql.log" \
  && ok "放行列 seat=业主精确过滤" || bad "放行列未过滤业主席"

echo "== ②frozen=rc4且报冻结详情 =="
RC=0; run_gate frozen || RC=$?
[ "$RC" = 4 ] && ok "frozen rc=4" || bad "frozen rc=$RC"
grep -q '冻结中' "$T/err" && ok "冻结详情可读" || bad "冻结详情缺: $(cat "$T/err")"

echo "== ③读败/畸形=rc1 fail-closed =="
RC=0; run_gate fail || RC=$?
[ "$RC" = 1 ] && ok "psql败 rc=1" || bad "psql败 rc=$RC"
RC=0; run_gate badout || RC=$?
[ "$RC" = 1 ] && ok "畸形返回 rc=1" || bad "畸形返回 rc=$RC"

echo "== ④DSN缺=rc1且不触库 =="
: > "$T/psql.log"
RC=0
env -u FIN_PG_DSN O_IFG_DSN= O_IFG_ENV_FILE="$T/no-env" O_IFG_PSQL="$T/psql" \
  bash "$HERE/intake_freeze_gate.sh" >/dev/null 2>"$T/err" || RC=$?
[ "$RC" = 1 ] && ok "DSN缺 rc=1" || bad "DSN缺 rc=$RC"
[ ! -s "$T/psql.log" ] && ok "DSN缺零触库" || bad "DSN缺仍触库"

echo "──────────────────────────"
echo "intake_freeze_gate_test: PASS=$PASS FAIL=$FAILN"
[ $FAILN -eq 0 ]
