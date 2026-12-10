#!/usr/bin/env bash
# check_migrations_fin0394_grant_test.sh —— fin_0394 review_rw 最小
# SELECT 授权迁移文本桩测（工单O-99998 验收⑥回归锚）：
#   钉四件——①五表 GRANT SELECT ... TO review_rw 全在案
#   （fin_account/fin_order_leg/fin_risk_decision/fin_known_residual/
#   fin_transit_hold——qtywatch ReconSets/ledgerQty/costReplay/
#   venueQty 实读面，fin_position/fin_cashflow/ops_event/
#   ops_event_act 已有权不重复授）；②五授权同处 pg_roles 存在性门
#   DO 块内（rolname='review_rw'——fresh 测试库无此角色不炸链，
#   grant-role-missing-freshdb-chain-bomb canon）；③授权面=最小
#   五对且谓词词表只许 SELECT（禁 INSERT/UPDATE/DELETE/ALL——
#   观测臂纯读面，工单禁线明文）；④不授 app_config/fin_position/
#   fin_cashflow（EscGate fail-open 容忍面+已有权面——授越=激活
#   全域经济闸/重复授，双双出验收面）。
# 授权面实机对拍=check_bridge_registry ①e GRANTCOV-DYN 动态全谱
# （迁移 GRANT 声明对自动收编——部署后 has_table_privilege 实查，
# schema_migrations 未含 394=pending grace 部署窗自绿）。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/.." && pwd)
M="$ROOT/migrations/fin_0394_qtywatch_review_rw_grant.sql"
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

if [ ! -f "$M" ]; then
	bad "迁移件缺席: migrations/fin_0394_qtywatch_review_rw_grant.sql"
	echo "== 汇总: PASS=$PASS FAIL=$FAILN =="
	exit 1
fi

# ① 五表授权文本逐件钉（EXECUTE 串内——形漂移即红）
for tb in fin_account fin_order_leg fin_risk_decision fin_known_residual fin_transit_hold; do
	grep -qE "GRANT +SELECT +ON +${tb} +TO +review_rw" "$M" \
		&& ok "① ${tb} SELECT→review_rw 在案" \
		|| bad "① ${tb} 授权缺/形漂移（须 GRANT SELECT ON ${tb} TO review_rw）"
done

# ② pg_roles 存在性门+五授权同处 DO 块内（块外授权=裸 GRANT 炸链面）
if awk '
	/^[[:space:]]*DO[[:space:]]+\$[a-zA-Z_0-9]*\$/ { blk=1 }
	/^[[:space:]]*END[[:space:]]+\$[a-zA-Z_0-9]*\$[[:space:]]*;/ { blk=0 }
	blk==1 && /pg_roles/ && /review_rw/ { gate=1 }
	blk==1 && /GRANT +SELECT +ON +fin_account +TO +review_rw/ { g1=1 }
	blk==1 && /GRANT +SELECT +ON +fin_order_leg +TO +review_rw/ { g2=1 }
	blk==1 && /GRANT +SELECT +ON +fin_risk_decision +TO +review_rw/ { g3=1 }
	blk==1 && /GRANT +SELECT +ON +fin_known_residual +TO +review_rw/ { g4=1 }
	blk==1 && /GRANT +SELECT +ON +fin_transit_hold +TO +review_rw/ { g5=1 }
	END { exit !(gate && g1 && g2 && g3 && g4 && g5) }
' "$M"; then
	ok "② pg_roles 门+五授权同处 DO 块内"
else
	bad "② pg_roles 存在性门缺/授权出 DO 块（裸 GRANT=链外角色炸链面）"
fi

# ③ 授权面最小五对+谓词词表白名单（SELECT 之外=越权）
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
if [ "$NG" -eq 5 ] && [ -z "$OVER" ]; then
	ok "③ 授权面=最小五对（n=$NG，谓词全白名单 SELECT-only）"
else
	bad "③ 授权面异常（n=$NG 越权谓词=[$OVER]——禁 INSERT/UPDATE/DELETE/ALL）"
fi

# ④ 越面禁授钉——app_config（EscGate 容忍面）/fin_position/fin_cashflow
#    （已有权面）出现 GRANT 即红（授越=激活全域经济闸/重复授双病）。
for tb in app_config fin_position fin_cashflow; do
	if grep -qE "GRANT +[A-Za-z(), ]+ +ON +${tb} +TO +" "$M"; then
		bad "④ 越面禁授被触：${tb}（${tb}=容忍面/已有权面——授越验收面）"
	else
		ok "④ ${tb} 零授在案"
	fi
done

echo "== 汇总: PASS=$PASS FAIL=$FAILN =="
[ "$FAILN" -eq 0 ]
