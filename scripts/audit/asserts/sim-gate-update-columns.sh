#!/usr/bin/env bash
# sim-gate-update-columns.sh —— 审计/法证对拍 RED：
# fin_cashflow venue='sim' 的物理不变量是「任意终态行必须可溯 simdrill
# 演习仓/腿链」。fin_0225 触发器只声明 UPDATE OF position_ref——
# venue/source_table/source_ref 单改不触发闸门：真账行可事后改成 sim
# 域，演习腿链也可事后断链或改指实链。正确语义=UPDATE 触发面无列白名单
# 洞（不写 OF 列表面全列触发，或列表面至少含 venue/source_table/source_ref/
# position_ref）。修后本断言自然 GREEN。
set -u
cd "$(git rev-parse --show-toplevel)"
M=migrations/fin_0225_simdrill_domain_gate.sql
[ -f "$M" ] || { echo "RED: $M 缺席——fin_0225 域闸迁移不在册" >&2; exit 1; }
line=$(grep -E 'BEFORE[[:space:]]+INSERT[[:space:]]+OR[[:space:]]+UPDATE' "$M" | head -1 | tr '\t' ' ' | tr -s ' ')
[ -n "$line" ] || { echo "RED: fin_cashflow_sim_gate_trg INSERT/UPDATE 触发声明缺席" >&2; exit 1; }
if printf '%s' "$line" | grep -Eq 'UPDATE[[:space:]]+ON[[:space:]]+fin_cashflow'; then
  echo "GREEN: sim 域闸 UPDATE 全列触发——单改 venue/source_table/source_ref 不绕闸"
  exit 0
fi
cols=$(printf '%s' "$line" | sed -nE 's/.*UPDATE[[:space:]]+OF[[:space:]]+([^O]+)[[:space:]]+ON[[:space:]]+fin_cashflow.*/\1/p' | tr -d ' ,')
[ -n "$cols" ] || { echo "RED: 触发声明形不可判——$line" >&2; exit 1; }
miss=""
for c in position_ref source_table source_ref venue; do
  printf '%s' "$cols" | grep -q "$c" || miss="$miss $c"
done
if [ -n "$miss" ]; then
  echo "RED: fin_0225 UPDATE 列表面漏:$miss——声明=[$line]；venue/source_table/source_ref 单改不触发 sim 域闸" >&2
  exit 1
fi
echo "GREEN: sim 域闸 UPDATE 列表面覆盖 venue/source_table/source_ref/position_ref"
