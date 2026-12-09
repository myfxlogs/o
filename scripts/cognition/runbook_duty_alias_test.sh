#!/usr/bin/env bash
# runbook_duty_alias_test.sh —— O-99550 锚测：runbook.md 顶部席别段
# legacy alias 警示在案（值守≠现役席/映射COS/工程权归CTO·Land/
# 标准称呼[角色:COS]/双正本指针）+ 销号权与 lane 段限定语不回归。
# 纯 grep 存在性断言——文档面不评语义，只防警示块被静默删改。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
RB="$HERE/runbook.md"
HEAD20=$(mktemp)
trap 'rm -f "$HEAD20"' EXIT
head -20 "$RB" > "$HEAD20"
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok: $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL: $1"; }
chk() { if eval "$2"; then ok "$1"; else bad "$1"; fi; }

chk "顶部席别段载 legacy alias 警示" "grep -q 'legacy' '$HEAD20' && grep -q 'alias' '$HEAD20'"
chk "警示明示非独立现役席位" "grep -q '不是独立现役席位' '$HEAD20'"
chk "投资值守/业主交互映射 COS" "grep -q '映射 \*\*COS\*\*' '$HEAD20'"
chk "工程权不随 alias 复活归 CTO/Land" "grep -q '不随 alias 复活' '$HEAD20' && grep -q 'CTO' '$HEAD20' && grep -q 'Land' '$HEAD20'"
chk "标准开工称呼=[角色:COS]" "grep -q '标准开工称呼=\`\[角色:COS\]\`' '$HEAD20'"
chk "指针 COS.md 正本" "grep -q 'prompts/roles/COS.md' '$HEAD20'"
chk "指针 总工办编制.md 正本" "grep -q 'prompts/总工办编制.md' '$HEAD20'"

chk "销号权段载 CTO 权属限定" "grep -q '工单验收销号权.*CTO\|权属现役归 \*\*CTO\*\*' '$RB'"
chk "lane 段值守 alias 限定语" "grep -q '值守=legacy alias' '$RB'"
chk "求助值守事件名未改（机器语义面不动）" "grep -q \"'求助值守'\" '$RB'"

echo "runbook_duty_alias_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
