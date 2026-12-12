#!/usr/bin/env bash
# 审计/部署管道 RED 锚（audit/1210-deploypipe）：check_all 的同 SHA 戳复用
# 必须先证明工作树净。测面=已提交面∪porcelain 面（check_all.sh 自分档钦定），
# 因此脏树时「同 SHA 旧戳已在」不能推出「当前测面已验证」。正确语义=
# ①戳复用条件显式含 git status --porcelain 净树判，或②脏树拒/处理段位于
# 戳复用点之前；修好本断言自然绿。
set -u
F=${1:-scripts/check_all.sh}
[ -f "$F" ] || { echo "assert: check_all.sh 缺席 $F"; exit 2; }

REUSE=$(grep -nE 'if \[ -f "\$STAMP" \].*CHECK_ALL_FORCE' "$F" | head -1 | cut -d: -f1)
[ -n "$REUSE" ] || { echo "assert: 同 SHA 戳复用块未找到（结构变更需重审本断言）"; exit 2; }

START=$((REUSE-4)); [ "$START" -lt 1 ] && START=1
if sed -n "${START},$((REUSE+4))p" "$F" | grep -q 'git status --porcelain\|porcelain'; then
	echo "assert GREEN: 戳复用条件内嵌净树判（行 $REUSE 附近）"
	exit 0
fi

DIRTY_REJECT=$(awk '
	/git status --porcelain/ {seen=NR}
	seen && /fail|die|exit 1/ && /工作树脏|dirty|未提交/ {print NR; exit}
' "$F")
if [ -n "$DIRTY_REJECT" ] && [ "$DIRTY_REJECT" -lt "$REUSE" ]; then
	echo "assert GREEN: 脏树拒/处理段（行 $DIRTY_REJECT）先于戳复用点（行 $REUSE）"
	exit 0
fi

echo "assert RED: check_all 同 SHA 戳复用先于脏树判——净树跑绿后任意弄脏工作树，再跑 check_all 会在行 $REUSE 直接 exit 0 复用旧戳，porcelain 面未编译未测试未落 dirty-ok；测面=已提交面∪工作树面与『同码同结果』注释相矛盾"
exit 1
