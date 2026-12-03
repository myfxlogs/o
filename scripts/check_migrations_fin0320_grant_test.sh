#!/usr/bin/env bash
# check_migrations_fin0320_grant_test.sh —— fin_0320 roster_rw 最小授权
# 迁移文本桩测（工单O-60065②回归锚）：
#   钉五件——①表级 GRANT SELECT,INSERT ON fin_llm_usage TO roster_rw
#   在案；②序列 GRANT USAGE,SELECT ON SEQUENCE fin_llm_usage_id_seq
#   TO roster_rw 在案；③两授权同处 pg_roles 存在性门 DO 块内
#   （rolname='roster_rw'——fresh 测试库无此角色不炸链，
#   grant-role-missing-freshdb-chain-bomb canon）；④授权面=最小
#   两对且谓词词表只许 SELECT/INSERT/USAGE（禁 UPDATE/DELETE/ALL
#   等越权——用量账 append-only，工单禁线明文）；⑤depends_on 头
#   声明+回滚 REVOKE 备案在案。
# 授权面实机对拍=check_bridge_registry ①e GRANTCOV-DYN 动态全谱
# （fin_0320 声明对自动收编——部署后 has_table_privilege/
# has_sequence_privilege 实查，schema_migrations 未含 320=pending
# grace 部署窗自绿）。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/.." && pwd)
M="$ROOT/migrations/fin_0320_llm_usage_roster_rw_grant.sql"
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

if [ ! -f "$M" ]; then
	bad "迁移件缺席: migrations/fin_0320_llm_usage_roster_rw_grant.sql"
	echo "== 汇总: PASS=$PASS FAIL=$FAILN =="
	exit 1
fi

# ①② 授权文本三件（EXECUTE 串内——形漂移即红）
grep -qE 'GRANT +SELECT *, *INSERT +ON +fin_llm_usage +TO +roster_rw' "$M" \
	&& ok "① fin_llm_usage SELECT+INSERT→roster_rw 在案" \
	|| bad "① 表级授权缺/形漂移（须 GRANT SELECT, INSERT ON fin_llm_usage TO roster_rw）"

grep -qE 'GRANT +USAGE *, *SELECT +ON +SEQUENCE +fin_llm_usage_id_seq +TO +roster_rw' "$M" \
	&& ok "② fin_llm_usage_id_seq USAGE+SELECT→roster_rw 在案" \
	|| bad "② 序列授权缺/形漂移（须 GRANT USAGE, SELECT ON SEQUENCE fin_llm_usage_id_seq TO roster_rw）"

# ③ pg_roles 存在性门+两授权同处 DO 块内（块外授权=裸 GRANT 炸链面）
if awk '
	/^[[:space:]]*DO[[:space:]]+\$[a-zA-Z_0-9]*\$/ { blk=1 }
	/^[[:space:]]*END[[:space:]]+\$[a-zA-Z_0-9]*\$[[:space:]]*;/ { blk=0 }
	blk==1 && /pg_roles/ && /roster_rw/ { gate=1 }
	blk==1 && /GRANT +SELECT *, *INSERT +ON +fin_llm_usage +TO +roster_rw/ { g1=1 }
	blk==1 && /GRANT +USAGE *, *SELECT +ON +SEQUENCE +fin_llm_usage_id_seq +TO +roster_rw/ { g2=1 }
	END { exit !(gate && g1 && g2) }
' "$M"; then
	ok "③ pg_roles 门+两授权同处 DO 块内"
else
	bad "③ pg_roles 存在性门缺/授权出 DO 块（裸 GRANT=链外角色炸链面）"
fi

# ④ 授权面最小两对+谓词词表白名单（SELECT/INSERT/USAGE 之外=越权）
GRANTS=$(grep -oE 'GRANT +[A-Za-z(), ]+ +ON +[A-Za-z_ ]+ +TO +[a-z_]+' "$M" || true) # tolerate: grep 无匹配=空集→下游 NG=0 由④判红自报（桩测断言径非吞败）
NG=$(printf '%s\n' "$GRANTS" | grep -c .)
OVER=""
while IFS= read -r g; do
	[ -n "$g" ] || continue
	privs=$(printf '%s' "$g" | sed -E 's/^GRANT +//I; s/ +ON .*$//')
	for p in ${privs//,/ }; do
		case "$p" in SELECT|INSERT|USAGE) ;; *) OVER="${OVER:+$OVER,}$p";; esac
	done
done <<< "$GRANTS"
if [ "$NG" -eq 2 ] && [ -z "$OVER" ]; then
	ok "④ 授权面=最小两对（n=$NG，谓词全白名单）"
else
	bad "④ 授权面异常（n=$NG 越权谓词=[$OVER]——禁 UPDATE/DELETE/ALL）"
fi

# ⑤ depends_on 头声明+回滚 REVOKE 备案
grep -qE '^-- depends_on: +fin_[0-9]+_[A-Za-z0-9_]+\.sql' "$M" \
	&& ok "⑤ depends_on 头声明在案" \
	|| bad "⑤ depends_on 头声明缺（⑨判据+land_queue时序闸依赖）"
grep -qE 'REVOKE .*(fin_llm_usage|fin_llm_usage_id_seq)' "$M" \
	&& ok "⑥ 回滚 REVOKE 备案在案" \
	|| bad "⑥ 回滚 REVOKE 备案缺"

echo "== 汇总: PASS=$PASS FAIL=$FAILN =="
[ "$FAILN" -eq 0 ]
