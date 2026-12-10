#!/usr/bin/env bash
# check_migrations_fin0395_grant_test.sh —— fin_0395 projector_rw 补
# SELECT 授权迁移文本桩测（工单O-100008 验收回归锚）：
#   钉四件——①fin_hypothesis_recall_mark GRANT SELECT ... TO
#   projector_rw 在案（projectGhostTables 首步消费面——fin_0314 只授
#   o_fin_ro 漏本角=断流病灶本体）；②授权同处 pg_roles 存在性门
#   DO 块内（rolname='projector_rw'——fresh 测试库无此角色不炸链，
#   grant-role-missing-freshdb-chain-bomb canon）；③授权面=最小
#   一对且谓词词表只许 SELECT（禁 INSERT/UPDATE/DELETE/ALL——标记
#   表消费方纯读，cmd/core 写方径不受本票触）；④不授
#   fin_opp_hypothesis/fin_opp_template（fin_0099 已授
#   SELECT,INSERT,UPDATE,DELETE 全谱——重复授=迁移噪声非补权）。
# 授权面实机对拍=check_bridge_registry ①e GRANTCOV-DYN 动态全谱
# （迁移 GRANT 声明对自动收编——部署后 has_table_privilege 实查，
# schema_migrations 未含 395=pending grace 部署窗自绿）。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/.." && pwd)
M="$ROOT/migrations/fin_0395_projector_recall_mark_grant.sql"
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

if [ ! -f "$M" ]; then
	bad "迁移件缺席: migrations/fin_0395_projector_recall_mark_grant.sql"
	echo "== 汇总: PASS=$PASS FAIL=$FAILN =="
	exit 1
fi

# ① 授权文本钉（EXECUTE 串内——形漂移即红）
grep -qE "GRANT +SELECT +ON +fin_hypothesis_recall_mark +TO +projector_rw" "$M" \
	&& ok "① fin_hypothesis_recall_mark SELECT→projector_rw 在案" \
	|| bad "① 授权缺/形漂移（须 GRANT SELECT ON fin_hypothesis_recall_mark TO projector_rw）"

# ② pg_roles 存在性门+授权同处 DO 块内（块外授权=裸 GRANT 炸链面）
if awk '
	/^[[:space:]]*DO[[:space:]]+\$[a-zA-Z_0-9]*\$/ { blk=1 }
	/^[[:space:]]*END[[:space:]]+\$[a-zA-Z_0-9]*\$[[:space:]]*;/ { blk=0 }
	blk==1 && /pg_roles/ && /projector_rw/ { gate=1 }
	blk==1 && /GRANT +SELECT +ON +fin_hypothesis_recall_mark +TO +projector_rw/ { g1=1 }
	END { exit !(gate && g1) }
' "$M"; then
	ok "② pg_roles 门+授权同处 DO 块内"
else
	bad "② pg_roles 存在性门缺/授权出 DO 块（裸 GRANT=链外角色炸链面）"
fi

# ③ 授权面最小一对+谓词词表白名单（SELECT 之外=越权）
GRANTS=$(grep -oE 'GRANT +[A-Za-z(), ]+ +ON +[A-Za-z_ ]+ +TO +[a-z_]+' "$M" || true) # tolerate: grep 无匹配=空集→下游 NG=0 由③判红自报（桩测断言径非吞败）
NG=$(printf '%s\n' "$GRANTS" | grep -c .)
OVER=""
while IFS= read -r g; do
	[ -n "$g" ] || continue
	privs=$(printf '%s' "$g" | sed -E 's/^GRANT +//I; s/ +ON .*$//')
	for p in ${privs//,/ }; do
		case "$p" in SELECT) ;; *) OVER="${OVER:+$OVER,}$p";; esac
	done
done <<< "$GRANTS"
if [ "$NG" -eq 1 ] && [ -z "$OVER" ]; then
	ok "③ 授权面=最小一对（n=$NG，谓词全白名单 SELECT-only）"
else
	bad "③ 授权面异常（n=$NG 越权谓词=[$OVER]——禁 INSERT/UPDATE/DELETE/ALL）"
fi

# ④ 越面禁授钉——fin_opp_hypothesis/fin_opp_template 已有 fin_0099
#    全谱权，出现 GRANT 即红（重复授=迁移噪声非补权，验收面外）。
for tb in fin_opp_hypothesis fin_opp_template; do
	if grep -qE "GRANT +[A-Za-z(), ]+ +ON +${tb} +TO +" "$M"; then
		bad "④ 越面禁授被触：${tb}（fin_0099 已授全谱——重复授非本票面）"
	else
		ok "④ ${tb} 零授在案"
	fi
done

echo "== 汇总: PASS=$PASS FAIL=$FAILN =="
[ "$FAILN" -eq 0 ]
