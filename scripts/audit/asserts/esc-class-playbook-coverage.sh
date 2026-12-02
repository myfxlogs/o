#!/usr/bin/env bash
# 审计/唤知环脚本 RED 锚（audit/1129-cogring）：仓内实发 esc_class 字面量
# 须在判词档集（runbook.md + runbook.d/*.md——判词档已迁 playbook-esc.md，
# esc-class-runbook.sh 靶文件漂移后本断言盯合集）有「esc_class=<类>」或
# 「- **<类>**」判词档节。
# 产线实证：live_drought 实发 5 次升件（最末 2026-11-28——live 终局断流
# 10.6d 连续报），playbook-esc.md 46 档节零 live_drought 节（仅作
# idle_verdict_gate 节内被质量闸的对象名提及，无处置判词）；desk_stale/
# unexploited_opp 注册类零发=潜同病。处置会话对无档类只能凭印象销——
# 「runbook 档 ⊇ 探针 scope 集」域不变量破口。
# 正确语义=每个注册可发 esc_class 有判词档节（实发或待发一视同仁——
# 判词档是「火前的药」不是「火后的悼词」）。修好断言自然绿。
set -u
ROOT="${1:-.}"
cd "$ROOT"
MISS=""
CLASSES=$(
  # ① 类常量字面量（*EscClass/escClass/esc_class const——仓内产者真源）
  grep -rhoE '(EscClass|escClass|Class[A-Za-z]*)[[:space:]]*=[[:space:]]*"[^"]+"' \
    internal/ cmd/ --include='*.go' | sed -E 's/.*"([^"]+)"/\1/'
  # ② escEdgeUV/escEdgeU 第三参类字面量（cmd/core esc 写径）
  grep -rhoE 'escEdgeUV?\(ctx, +[a-zA-Z_]+, +"[^"]+"' cmd/core/*.go \
    | sed -E 's/.*"([^"]+)"$/\1/'
  # ③ escInsert/escDup 直参类字面量（hunger 探针族）
  grep -rhoE 'esc(Insert|Dup)\(ctx, +"[^"]+"' internal/ cmd/ --include='*.go' \
    | sed -E 's/.*"([^"]+)".*/\1/'
)
DOCS="scripts/cognition/runbook.md"
for f in scripts/cognition/runbook.d/*.md; do DOCS="$DOCS $f"; done
for c in $(printf '%s\n' "$CLASSES" | sort -u | grep -v '^$'); do
  # 类词须作锚位现（wordform-gate-anchor-position 判例：散文提及不算档）：
  # ① esc_class=<类> ② - **<类>** 节头 ③ <类>/<scope> 键对锚（死刑/
  # death_clinical 机制档形——判词「只宣告不执行」同档语义在案）
  grep -hqE "esc_class=[\"']?${c}([^a-zA-Z0-9_]|$)|^[[:space:]]*- \*\*[^*]*${c}[^*]*\*\*|${c}/[a-z_]+" \
    $DOCS || MISS="$MISS $c"
done
if [ -n "$MISS" ]; then
  echo "assert RED: 注册可发 esc_class 缺判词档节（档集=runbook.md+runbook.d/*.md）:$MISS"
  exit 1
fi
echo "assert GREEN: 全量注册 esc_class 有判词档节"
