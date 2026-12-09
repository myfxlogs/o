#!/usr/bin/env bash
# 审计/唤知环脚本 RED 锚（audit/1209-cognition）：breaker_heal.sh 是
# 预算闸日界自愈+cognition_daily 量表的唯一本体，必须有非注释活调用点。
# 正确语义：至少一个现役 shell/service 调用它（dispatcher/timer/落地拍均可）；
# 若预算自愈机制退役，则本体与 budget_gate 注释/量表预期须同步退役。
# 修好（接线任一现役拍壳或正式退役）断言自然 GREEN。
set -u
cd "$(dirname "$0")/../../.." || exit 2
LIVE=""
while IFS= read -r line; do
	file=${line%%:*}; rest=${line#*:}; text=${rest#*:}
	case "$file" in
		scripts/cognition/breaker_heal.sh|scripts/cognition/breaker_heal_test.sh|scripts/audit/asserts/budget-healer-live-caller.sh) continue ;;
	esac
	trim=$(printf '%s' "$text" | sed 's/^[[:space:]]*//')
	case "$trim" in \#*|'') continue ;; esac
	LIVE="$LIVE$line
"
done < <(git grep -n 'breaker_heal\.sh' -- '*.sh' '*.service' 2>/dev/null)
if [ -z "$LIVE" ]; then
	echo "assert RED: breaker_heal.sh 零非注释活调用点——dispatch.sh 除编后预算日界自愈/cognition_daily 成孤儿；budget_gate 仍宣称自愈在案但无任何现役拍壳执行"
	exit 1
fi
printf 'assert GREEN: breaker_heal.sh 活调用点在案\n%s' "$LIVE"
exit 0
