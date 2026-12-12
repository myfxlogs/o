#!/usr/bin/env bash
# intake_freeze_gate.sh —— WIP帽背压闸读面（O-68300 件A消费端）：
# 最新 intake_freeze 行新于 intake_resume 且无更新的业主放行行=冻结。
# rc: 0=未冻/已放行；4=冻结；1=读径败或DSN缺（消费方须 fail-closed）。
# 测试缝：O_IFG_DSN/O_IFG_PSQL/O_IFG_ENV_FILE。
set -uo pipefail

ENVF="${O_IFG_ENV_FILE:-/opt/o-research/env}"
DSN="${O_IFG_DSN:-${FIN_PG_DSN:-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')}}"
PSQL="${O_IFG_PSQL:-psql}"
[ -n "$DSN" ] || { echo "intake_freeze_gate: FIN_PG_DSN 缺——冻结态不可证 fail-closed" >&2; exit 1; }

SQL="WITH f AS (
	SELECT max(ts) ts FROM ops_event
	WHERE event='观测' AND esc_scope='intake_freeze'
), r AS (
	SELECT max(ts) ts FROM ops_event
	WHERE event='观测' AND esc_scope='intake_resume'
), o AS (
	SELECT max(ts) ts FROM ops_event
	WHERE seat='业主' AND event LIKE '%放行%'
)
SELECT CASE
	WHEN f.ts IS NOT NULL
	 AND f.ts > COALESCE(r.ts, '-infinity'::timestamptz)
	 AND COALESCE(o.ts, '-infinity'::timestamptz) <= f.ts
	THEN 'frozen' ELSE 'clear' END
	|| '|' || COALESCE(f.ts::text,'-')
	|| '|' || COALESCE(r.ts::text,'-')
	|| '|' || COALESCE(o.ts::text,'-')
FROM f,r,o"

if out=$("$PSQL" "$DSN" -qAt -v ON_ERROR_STOP=1 -c "$SQL" 2>&1); then
	:
else
	echo "intake_freeze_gate: 冻结态读败——fail-closed（$(printf '%s' "$out" | head -1 | cut -c1-160)）" >&2
	exit 1
fi
state=${out%%|*}
rest=${out#*|}
fts=${rest%%|*}; rest=${rest#*|}
rts=${rest%%|*}; ots=${rest#*|}
case "$state" in
	clear) exit 0;;
	frozen)
		echo "intake_freeze_gate: 冻结中 freeze=$fts resume=$rts owner_release=$ots——停派新件（业主放行=seat=业主 event=放行 新于freeze）" >&2
		exit 4;;
	*)
		echo "intake_freeze_gate: 冻结态返回异常[$out]——fail-closed" >&2
		exit 1;;
esac
