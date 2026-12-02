#!/usr/bin/env bash
# 审计/探测面 RED 锚（audit/1130-probe）：仓内所有写 ops_event 升件行的
# esc_class 字面量——不分写径（escEdgeUV 第3参 / escpost.Insert 第2参 /
# 裸 INSERT VALUES 位）——每个类都须在判词档集（runbook.md + runbook.d/*.md
# 合集）出现（最弱形=档内有词即计；节头/同档同裁行皆认）。
# 现状实发缺档 6 类（arm 在而零档）：margin_ratio_kill/margin_ratio_warn/
# margin_flatten_fail/margin_naked_liab（marginLoanTick 装臂在 margin.go:149
# 借仓拍内——钱径信号）/dcd_baseline_fail（dcdrecon.go:188）/venue上岗
# （internal/venue/survey/evidence.go:120）——火时唤知环无判词档=「系统
# 看得见但脑不会判」（esc_runbook_align_test 只检 escEdge scope 名；
# esc-class-runbook.sh arm③硬编码 CJK 词表看不到非 CJK 类字面量，且节头
# 严格形对 learn_canon 等异形档恒 RED=死断言失效闸）。
# 修好（补档节）断言自然绿——断言的是正确语义不是 bug 存在。
set -u
cd "${1:-/opt/o-wt/audit-1130-probe}"
DOCS=(scripts/cognition/runbook.md scripts/cognition/runbook.d/*.md)
CLASSES=$(
  # ① escEdgeU?V 第3参类字面量（cmd/core）
  grep -rhoE 'escEdgeUV?\(ctx, +deadSince, +"[^"]+"' cmd/core/*.go \
    | sed -E 's/.*"([^"]+)"$/\1/'
  # ② escpost.Insert 第2参类字面量（统一写径产者）
  grep -rhoE 'escpost\.Insert\(ctx, *[^,]+, *"[^"]+"' cmd/ internal/ --include='*.go' \
    | sed -E 's/.*"([^"]+)"$/\1/'
  # ③ 裸 INSERT 升件行的 esc_class 位字面量（VALUES 元组含 '升件' 的
  #   引号词——票号/占位/席位/散文列用形态滤剔除,类名形=snake/短CJK/
  #   latin+CJK 混形如 venue上岗）
  grep -rhE "VALUES\('?[A-Za-z0-9_\$]*'?, *'升件'" cmd/ internal/ --include='*.go' \
    | grep -oE "'升件'.*" \
    | grep -oE "'[^']+'" | tr -d "'" \
    | grep -vE "^升件$|^\$|^[A-Z0-9-]+$|席$|件$|词$|报$|裁$|^[0-9]| |:：'|^[a-z]{3,}$" \
    | grep -E "^[a-z][a-z0-9_]{2,}$|^.{2,6}$"
  # ④ esc_class='X' SQL 字面（写面/查面同词,查面顺带无害）
  grep -rhoE "esc_class='[^']+'" cmd/ internal/ --include='*.go' \
    | sed -E "s/.*esc_class='([^']+)'.*/\1/"
  # ⑤ .esc(ctx,"scope","class" 包装径第2参（okxgrid r.esc 形——
  #   esc_class 走包装函数内部 INSERT,参面仍字面量）
  grep -rhoE '\besc\(ctx, *"[^"]+", *"[^"]+"' cmd/ internal/ --include='*.go' \
    | sed -E 's/.*"([^"]+)"$/\1/'
)
MISS=""
for c in $(printf '%s\n' "$CLASSES" | sort -u | grep -v '^$'); do
  # 判词档两形皆认：粗体节头（「- **…**」或缩进「**…**」两钦定形，
  #   死刑梯度节=缩进无dash形在案）∨ esc_class=类 显式引词行
  # （同档同裁行载 esc_class=learn_canon 形——异形档钦定形在案）。
  if ! grep -qF "esc_class=$c" "${DOCS[@]}" \
    && ! grep -qE "^[[:space:]]*-*[[:space:]]*\*\*${c}" "${DOCS[@]}"; then
    MISS="$MISS $c"
  fi
done
if [ -n "$MISS" ]; then
  echo "assert RED: 产者 esc_class 判词档集零命中:$MISS"
  exit 1
fi
echo "assert GREEN: 全量 esc_class（四写径枚举）判词档集有词"
