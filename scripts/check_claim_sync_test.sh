#!/usr/bin/env bash
# check_claim_sync_test.sh —— O-53498 claim面同步对拍闸桩测。
# 夹具=最小面（ops_event/app_config/ops_act_parse桩/ops_ticket_desk表），
# 喂六案：①有效接票+claimed=t→绿 ②同形claimed=f→闸红列犯
# ③同wt接票退→不算有效→绿 ④超死线窗→绿 ⑤已闭票→绿
# ⑥未武装(探针非claim)→warn rc0。测试库不可达→SKIP rc0（不打生产）。
set -uo pipefail
BASE="${O_CLAIM_SYNC_TEST_BASE:-${O_TEST_PG_DSN:-postgres://o:o@localhost:5434/postgres?sslmode=disable}}"
GATE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/check_claim_sync.sh"
FXDB="o_claimsync_fx_$$"
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }
T=$(mktemp -d /tmp/csyncfx.XXXXXX)
trap 'psql "$BASE" -X -qAt -c "DROP DATABASE IF EXISTS '"$FXDB"'" >/dev/null 2>&1; rm -rf "$T"' EXIT

psql "$BASE" -X -qAt -c "SELECT 1" >/dev/null 2>&1 \
	|| { echo "SKIP: 测试库不可达 $BASE"; exit 0; }
psql "$BASE" -X -qAt -c "DROP DATABASE IF EXISTS $FXDB" >/dev/null 2>&1
psql "$BASE" -X -qAt -c "CREATE DATABASE $FXDB" >/dev/null 2>&1 \
	|| { echo "SKIP: scratch 建库败"; exit 0; }
FXDSN=$(printf '%s' "$BASE" | sed "s#/postgres?#/$FXDB?#")

psql "$FXDSN" -X -qAt -v ON_ERROR_STOP=1 <<'SQL'
CREATE TABLE ops_event(id bigserial PRIMARY KEY, ts timestamptz NOT NULL DEFAULT now(),
  seat text NOT NULL, event text NOT NULL, ticket text NOT NULL DEFAULT '',
  note text NOT NULL DEFAULT '', sem jsonb);
CREATE TABLE app_config(key text PRIMARY KEY, value text NOT NULL);
INSERT INTO app_config VALUES('ticket_desk.claim_ttl_hours','8');
CREATE TABLE ops_ticket_desk(id bigint PRIMARY KEY, claimed boolean, closed boolean);
CREATE FUNCTION ops_act_parse(p_event text, p_note text, p_ticket text, p_sem jsonb)
 RETURNS TABLE(rel bigint, act text, susp_cls text, susp_hours integer, level integer, tkind text)
 LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE WHEN p_event='接票' THEN 1 ELSE NULL END,
         CASE WHEN p_event='接票' THEN 'claim'::text ELSE NULL END,
         NULL::text, NULL::int, NULL::int, NULL::text $$;
SQL
[ $? -eq 0 ] || { echo "FAIL: 夹具建库败"; exit 1; }

q() { psql "$FXDSN" -X -qAt -c "$1"; }
# seed_claim <wt尾号> <desk_claimed> <desk_closed> [claim_age interval] ——
# 票号=工单行 id（desk.id 同值）；返回 tid
seed_claim() {
	local wt="$1" cl="$2" cd="$3" age="${4:-now()}"
	local tid
	tid=$(q "INSERT INTO ops_event(seat,event,ticket,note,ts) VALUES('施工席','工单','O-x','工单/x',$age) RETURNING id")
	q "INSERT INTO ops_event(seat,event,ticket,note,ts) VALUES('施工席','接票','O-$tid','[接票:O-$tid] seat=devin wt=fx$wt——claim_ticket机械闸',$age)"
	q "INSERT INTO ops_ticket_desk VALUES($tid,$cl,$cd)"
	echo "$tid"
}
run_gate() { O_CLAIM_SYNC_DSN="$FXDSN" bash "$GATE" 2>&1; echo "rc=$?"; }

echo "== ①有效接票+claimed=t → 绿 =="
T1=$(seed_claim 1 true false)
OUT=$(run_gate); RC=${OUT##*rc=}
if [ "$RC" = 0 ] && printf '%s' "$OUT" | grep -q '对拍绿'; then ok "①"; else bad "① rc=$RC out=$OUT"; fi

echo "== ②有效接票+claimed=f → 闸红列犯 =="
T2=$(seed_claim 2 false false)
OUT=$(run_gate); RC=${OUT##*rc=}
if [ "$RC" = 1 ] && printf '%s' "$OUT" | grep -q "$T2"; then ok "②"; else bad "② rc=$RC out=$OUT"; fi

echo "== ③同wt接票退 → ②票不算有效 → 绿 =="
q "INSERT INTO ops_event(seat,event,ticket,note) VALUES('施工席','接票退','O-$T2','[接票退:O-$T2] seat=devin 对手=x wt=fx2')"
OUT=$(run_gate); RC=${OUT##*rc=}
if [ "$RC" = 0 ]; then ok "③"; else bad "③ rc=$RC out=$OUT"; fi

echo "== ④超死线窗（9h前接票）→ 不算有效 → 绿 =="
T4=$(seed_claim 4 false false "now()-interval '9 hours'")
OUT=$(run_gate); RC=${OUT##*rc=}
if [ "$RC" = 0 ]; then ok "④"; else bad "④ rc=$RC out=$OUT"; fi

echo "== ⑤已闭票（closed=t）+claimed=f → 不算犯 → 绿 =="
T5=$(seed_claim 5 false true)
OUT=$(run_gate); RC=${OUT##*rc=}
if [ "$RC" = 0 ]; then ok "⑤"; else bad "⑤ rc=$RC out=$OUT"; fi

echo "== ⑥未武装（探针非claim）→ warn rc0 =="
psql "$FXDSN" -X -qAt -c "CREATE OR REPLACE FUNCTION ops_act_parse(p_event text,p_note text,p_ticket text,p_sem jsonb) RETURNS TABLE(rel bigint,act text,susp_cls text,susp_hours integer,level integer,tkind text) LANGUAGE sql IMMUTABLE AS \$\$ SELECT NULL::bigint,NULL::text,NULL::text,NULL::int,NULL::int,NULL::text \$\$" >/dev/null
OUT=$(run_gate); RC=${OUT##*rc=}
if [ "$RC" = 0 ] && printf '%s' "$OUT" | grep -q '未武装'; then ok "⑥"; else bad "⑥ rc=$RC out=$OUT"; fi

echo "== 结果: $PASS 过 / $FAILN 败 =="
[ "$FAILN" -eq 0 ]
