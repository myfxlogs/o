#!/usr/bin/env bash
# migrated-grant-pair-coverage.sh —— 审计/法证对拍 升件 RED：
#   迁移 GRANT 声明对（对象×角色）必须有对拍闸实查——漏授/回潮
#   目前只在生产 WARN 显形（fin_0294 实证 2026-11-30：fin_venue_roster
#   ×review_rw 漏授，binanceClientFor permission denied——fin_0249
#   授 roster_rw+o_fin_ro 三角漏 review_rw；判例 grant-base-forget-
#   view 同族第三发）。桥核 check_bridge_registry.sh 现只钉 14 对
#   （o_fin_ro×12+projector/research 桥面），迁移全谱 125 SELECT
#   声明对中 111 对零机检覆盖——任一对未来漏授/被撤=静默读洞。
# 判法：①从 migrations/*.sql 抽 GRANT 句（priv 含 SELECT 者）逐对
#   枚举（对象,角色）；②从 scripts/check_*.sh+scripts/audit/asserts/
#   *.sh 抽机检已钉对——按段（# ── 界）内 grantee='<r>'×本段对象集
#   配对（for t in 列表形与 table_name='X' 字面形两吃）；③声明对
#   非机检对=违例全列。修后自绿：桥核补全谱枚举断言（动态抽迁移
#   对实查 role_table_grants）或逐对补列/登记显式豁免。
set -u
cd "$(git rev-parse --show-toplevel)"
bad=0
# ① 迁移声明对（object role——SELECT 语义含 SELECT,INSERT 复合谓词）
declare -A decl
while read -r line; do
  # 剥 GRANT 主体：取 TO <role> 与 ON <objs>
  priv=$(printf '%s' "$line" | sed -E 's/.*GRANT +//I;s/ +ON .*//I')
  case "$priv" in *SELECT*|*select*) ;; *) continue;; esac
  objs=$(printf '%s' "$line" | sed -E 's/.* ON +//I;s/ +TO .*//I')
  role=$(printf '%s' "$line" | sed -E 's/.* TO +//I;s/[; ].*//I' | tr -d "'\"")
  for o in ${objs//,/ }; do
    o=$(printf '%s' "$o" | tr -d " '\";")
    case "$o" in SEQUENCE|FUNCTION|SCHEMA) continue;; esac
    [ -n "$o" ] && decl["$o|$role"]=1
  done
done < <(cat migrations/*.sql | tr '\n\t' '  ' | sed 's/  */ /g' | grep -oE "GRANT +[A-Z(), a-z_]+ +ON +[A-Za-z_, ]+ +TO +[a-z_]+")
# ② 机检已钉对——按 # ── 段界抽 grantee×对象集
declare -A cov
while IFS='|' read -r obj role; do
  cov["$obj|$role"]=1
done < <(awk '
  /# ──/ { if (nr>0) emit(); nr++; split("",gs); split("",os) }
  /grantee=.?[a-z_]+/ { for(i=1;i<=NF;i++) if ($i ~ /grantee=/) { g=$i; sub(/grantee=.?/,"",g); sub(/[^a-z0-9_].*/,"",g); gs[g]=1 } }
  /table_name=.?[a-z_]+/ { for(i=1;i<=NF;i++) if ($i ~ /table_name=/) { t=$i; sub(/table_name=.?/,"",t); sub(/[^a-z0-9_].*/,"",t); os[t]=1 } }
  /for t in/ { for(i=3;i<=NF;i++) { t=$i; sub(/;.*/,"",t); os[t]=1 } }
  function emit(){ for(g in gs) for(o in os) if(o ~ /^(fin|ops|md)_/) print o"|"g }
  END { emit() }' $(ls scripts/check_*.sh scripts/audit/asserts/*.sh 2>/dev/null | grep -v "migrated-grant-pair-coverage.sh") | sort -u)
# ②b 动态钉哨——check_*.sh 内 GRANTCOV-DYN 段在案=声明对全谱
# 由动态枚举实查（check_bridge_registry ①e 形）覆,静态钉法免列;
# 哨撤=回静态钉口径（修法退步=断言自重红）。
if grep -l 'GRANTCOV-DYN' scripts/check_*.sh >/dev/null 2>&1; then
  for k in "${!decl[@]}"; do cov["$k"]=1; done
fi

# ③ 声明对非机检=违例全列
n=0
for k in "${!decl[@]}"; do
  [ -n "${cov[$k]:-}" ] && continue
  printf "未钉: %s × %s\n" "${k%%|*}" "${k##*|}"; n=$((n+1)); bad=1
done
echo "—— 迁移 SELECT 声明对=${#decl[@]} 机检钉=$((${#decl[@]}-n)) 未钉=$n"
if [ "$bad" = 0 ]; then echo "GREEN: 授权声明对全谱机检覆盖"; else echo "RED: 授权声明对零机检面——漏授只在生产 WARN 显形（fin_0294 判例第三发）"; fi
exit "$bad"
