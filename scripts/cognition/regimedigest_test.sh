#!/usr/bin/env bash
# regimedigest_test.sh —— regimedigest.sh 体制读数机械层桩测（工单O-32603）。
# 桩 psql 按 SQL 词面分派应答（全量落 PSQL_LOG 可查）：
#   regime_score=对拍 INSERT / md5(=到期判据 SELECT / regime_due=标件 INSERT。
# 案件（spec 桩测四案+接线/契约锚）：
#   ①到期 flag=1→标件 INSERT 发出且回显 regime读数到期
#   ②末读数新鲜 flag=0→零标件写
#   ③标件已在未消费（DB 幂等闸返空）→stdout 零产
#   ④对拍段：horizon 满读数→regime_score INSERT 发出（hit 机算在 SQL 内）
#   ⑤无凭据环境（env 无 FIN_PG_DSN）→不报错静默退
#   ⑥dispatch.sh 接线+runbook 指引+模板契约锚（闭集/NOT EXISTS/24h 窗）
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
DS="$HERE/regimedigest.sh"
T=$(mktemp -d /tmp/regimedigestXXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin"
printf 'FIN_PG_DSN=stub://regimedigest\n' > "$T/env"
printf '' > "$T/env.nodsn"

cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""; varfp=""
for a in "$@"; do
	[ "$prev" = "-c" ] && sql="$a"
	[ "$prev" = "-v" ] && varfp="$a"
	prev="$a"
done
[ -z "$sql" ] && sql="$(cat)"
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
	*regime_score*) printf '%s\n' "${STUB_SCORE:-}" ;;
	*md5*) printf '%s\n' "${STUB_DUE:-0|deadbeef00}" ;;
	*regime_due*) printf '%s\n' "${STUB_MARKER:-}" ;;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
export PATH="$T/bin:$PATH" PSQL_LOG="$T/psql.log" REPORT_ENV_FILE="$T/env"
export STUB_SCORE STUB_DUE STUB_MARKER

run() { : > "$PSQL_LOG"; OUT=$("$DS" 2>/dev/null); }
has() { printf '%s' "$OUT" | grep -q "$1"; }

echo "== 案① 到期→标件落账 =="
STUB_DUE='1|a1b2c3d4e5f60718'
STUB_MARKER='regime读数到期 fp=a1b2c3d4e5f60718——唤知会话按 scripts/cognition/regime_prompt.md 契约产 regime_digest 行(evid 须载 fp:a1b2c3d)'
STUB_SCORE=''
run
has 'regime读数到期' && has 'fp=a1b2c3d4' \
	&& ok "① 标件回显含 fp 与模板指针" || bad "① OUT=[$OUT]"
grep -q 'regime_due' "$PSQL_LOG" \
	&& ok "①b 标件 INSERT 发出（ops_event 量表/regime_due）" \
	|| bad "①b PSQL_LOG=$(cat "$PSQL_LOG")"

echo "== 案② 末读数新鲜→零标件 =="
STUB_DUE='0|a1b2c3d4e5f60718'; STUB_MARKER=''
run
[ -z "$OUT" ] && ! grep -q 'regime_due' "$PSQL_LOG" \
	&& ok "② flag=0：零标件写零产（对拍段 INSERT 属常态面不计）" \
	|| bad "② OUT=[$OUT] LOG=$(cat "$PSQL_LOG")"

echo "== 案③ 标件未消费幂等（DB 返空）=="
STUB_DUE='1|a1b2c3d4e5f60718'; STUB_MARKER=''
run
[ -z "$OUT" ] && grep -q 'regime_due' "$PSQL_LOG" \
	&& ok "③ INSERT 发出但 RETURNING 空=未消费标件不重复（DB 侧 NOT EXISTS 闸）" \
	|| bad "③ OUT=[$OUT]"

echo "== 案④ 对拍段评分行 =="
STUB_SCORE='regime_digest#99 hit=1 ret=2.50% label=liq_ease+risk_on conf=mid horizon=24h——对拍md_klines BTC-USDT-SWAP 1D确认棒 risk轴(薄=|ret|≤3%);hit_rate30d=55.0%'
STUB_DUE='0|x'
run
has 'regime_digest#99' && has 'hit=1' \
	&& ok "④ score 行回显（hit/ret/label/hit_rate30d 全帧）" || bad "④ OUT=[$OUT]"
grep -q 'regime_score' "$PSQL_LOG" \
	&& ok "④b 对拍 INSERT 发出（ticket=regime_score）" || bad "④b LOG=$(cat "$PSQL_LOG")"
! grep -qiE 'UPDATE|DELETE' "$PSQL_LOG" \
	&& ok "④c 全程零 UPDATE/DELETE（append-only）" || bad "④c LOG=$(cat "$PSQL_LOG")"

echo "== 案⑤ 无凭据环境静默退 =="
REPORT_ENV_FILE="$T/env.nodsn" OUT=$("$DS" 2>/dev/null); rc=$?
[ $rc -eq 0 ] && [ -z "$OUT" ] \
	&& ok "⑤ env 无 FIN_PG_DSN：rc=0 零输出零报错" || bad "⑤ rc=$rc OUT=[$OUT]"
REPORT_ENV_FILE="$T/env"

echo "== 案⑥ 接线+契约锚 =="
grep -q 'regimedigest.sh' "$HERE/dispatch.sh" \
	&& ok "⑥a dispatch.sh 拍前预扫调 regimedigest.sh" || bad "⑥a"
grep -q 'regime:due' "$HERE/dispatch.sh" \
	&& ok "⑥b dispatch.sh trigger 携 regime:due（随行+独立双径）" || bad "⑥b"
grep -q 'regime_prompt.md' "$HERE/runbook.md" \
	&& ok "⑥c runbook 指引 regime:due→模板" || bad "⑥c"
TPL_OK=1
for tok in 'regime=<liq_*+risk_*>' 'conf=<low|mid|high>' 'horizon=<24h|7d>' 'evid=fp:' 'NOT EXISTS' '24 hours' 'liq_ease' 'risk_thin'; do
	grep -qF "$tok" "$HERE/regime_prompt.md" || { TPL_OK=0; bad "⑥d 模板缺契约锚: $tok"; }
done
[ "$TPL_OK" = 1 ] && ok "⑥d 模板契约锚齐（闭集/去重窗/evid/龄界）"

# ═══ 案⑦ 到期判据 SQL 语义沙箱（工单#57728 验收判据——真件 verbatim
# 跑 regimedigest_due.sql 非复制件）:initdb 一次性沙箱 PG(uds 免端口争),
# 夹具表 ops_event/md_klines/md_funding 极简列——fp 由夹具数据真算,
# digest 行 fp 从真算值截取构造,两侧皆真:
#   ⑦a fp稳定+digest龄3h(2-12h窗)→flag=0（票面验收一——修前恒不等假红）
#   ⑦b fp漂移+龄>2h→flag=1（票面验收二）
#   ⑦c 龄>12h→flag=1 fp匹配亦压不住（票面验收三——43200s 时序绝对界）
#   ⑦d fp稳定+龄1h(<2h)→flag=0（时序窗内静默回归）
#   ⑦e 零digest→flag=1（冷启动界）
# initdb 缺/pgsql 起败=skip 如实记不红（环境缺非语义证伪）。
echo "== 案⑦ 到期判据SQL语义沙箱 =="
PGBIN=""
for d in /usr/lib/postgresql/*/bin; do [ -x "$d/initdb" ] && PGBIN="$d" && break; done
[ -z "$PGBIN" ] && command -v initdb >/dev/null 2>&1 && PGBIN=$(dirname "$(command -v initdb)")
if [ -z "$PGBIN" ] || [ "$(id -u)" = 0 ]; then
	echo "  skip ⑦ 沙箱PG不可用(initdb缺或root)——语义案未跑如实记"
else
	PGS="$T/pgsb"; mkdir -p "$PGS/sock"
	"$PGBIN/initdb" -D "$PGS/data" -U postgres --auth=trust -E UTF8 >/dev/null 2>&1
	PGPORT=$(( 55440 + RANDOM % 500 ))
	"$PGBIN/pg_ctl" -D "$PGS/data" -o "-p $PGPORT -k $PGS/sock -c listen_addresses=''" 		-l "$PGS/boot.log" -w start >/dev/null 2>&1
	SBQ() { "$PGBIN/psql" -h "$PGS/sock" -p "$PGPORT" -U postgres -d postgres -qAt -c "$1" 2>/dev/null; }
	if ! SBQ "SELECT 1" | grep -q 1; then
		echo "  skip ⑦ 沙箱PG起败——语义案未跑如实记"
	else
		SBQ "CREATE TABLE ops_event(id serial,event text,ticket text,note text,ts timestamptz DEFAULT now());
		     CREATE TABLE md_klines(venue text,bar text,confirm bool,inst_id text,c numeric,ts timestamptz);
		     CREATE TABLE md_funding(venue text,ts timestamptz,inst_id text,funding_rate numeric)" >/dev/null
		for inst in BTC-USDT-SWAP ETH-USDT-SWAP SOL-USDT-SWAP; do
			SBQ "INSERT INTO md_klines VALUES('okx','1D',true,'$inst',100.0,now())" >/dev/null
		done
		SBQ "INSERT INTO md_funding VALUES('okx',now(),'BTC-USDT-SWAP',0.0001),('okx',now(),'ETH-USDT-SWAP',0.0002)" >/dev/null
		R0=$(SBQ "$(cat "$HERE/regimedigest_due.sql")")
		FP0=${R0#*|}
		[ "${R0%%|*}" = 1 ] && echo "$FP0" | grep -qE '^[0-9a-f]{32}$' 			&& ok "⑦e 零digest→flag=1 fp真算32hex" || bad "⑦e 零digest应flag=1实=[$R0]"
		# digest 行 fp=真算值前8位(digest契约粒度),龄3h
		SBQ "INSERT INTO ops_event(event,ticket,note,ts) VALUES('量表','regime_digest','regime=x evid=fp:$(printf '%s' "$FP0" | cut -c1-8)',now()-interval '3 hours')" >/dev/null
		R1=$(SBQ "$(cat "$HERE/regimedigest_due.sql")")
		[ "${R1%%|*}" = 0 ] && ok "⑦a fp稳定+龄3h→flag=0（假火环绝根——验收一）" || bad "⑦a fp稳定龄3h应0实=[$R1]"
		# fp漂移:klines c 全改→fp变,龄仍3h>2h
		SBQ "UPDATE md_klines SET c=101.5" >/dev/null
		R2=$(SBQ "$(cat "$HERE/regimedigest_due.sql")")
		[ "${R2%%|*}" = 1 ] && ok "⑦b fp漂移+龄>2h→flag=1（验收二）" || bad "⑦b fp漂移龄3h应1实=[$R2]"
		# 复位 c→fp回 FP0;digest 龄改 13h(>12h绝对界)
		SBQ "UPDATE md_klines SET c=100.0" >/dev/null
		SBQ "UPDATE ops_event SET ts=now()-interval '13 hours' WHERE ticket='regime_digest'" >/dev/null
		R3=$(SBQ "$(cat "$HERE/regimedigest_due.sql")")
		[ "${R3%%|*}" = 1 ] && ok "⑦c 龄13h>12h→flag=1 fp匹配压不住（验收三）" || bad "⑦c 龄13h应1实=[$R3]"
		# 龄改 1h(<2h窗内)+fp稳定→静默
		SBQ "UPDATE ops_event SET ts=now()-interval '1 hours' WHERE ticket='regime_digest'" >/dev/null
		R4=$(SBQ "$(cat "$HERE/regimedigest_due.sql")")
		[ "${R4%%|*}" = 0 ] && ok "⑦d fp稳定+龄1h→flag=0（时序窗内静默）" || bad "⑦d 龄1h应0实=[$R4]"
	fi
	"$PGBIN/pg_ctl" -D "$PGS/data" -m fast stop >/dev/null 2>&1 || true # tolerate: 停败=trap 清目录收尸
fi

echo "== 结果 PASS=$PASS FAIL=$FAILN =="
[ "$FAILN" = 0 ]
