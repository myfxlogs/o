#!/usr/bin/env bash
# worker_push.sh —— 施工支入面推送唯一径（工单O-55342）：
# land_queue 消费面=fix/feat/t/audit/revfix/hotfix/canon 七族前缀；
# research/*、plainbranch 等面外支不再原样推远端（推出即滞留尸），
# 本件在产生源自动改名 feat/<去前缀名> 推同一支尖——零闸改动、
# 面外件从根不产。已入面支名原样推送。
#
# 用法：scripts/worker_push.sh [本地支名]（缺省=当前支）
#   rc0=尖已推 origin（入面支/别名支）；rc非0=推败或碰撞非ff。
#   面外支只推别名，不推原名；既有面外远端尸不代删（删支=处置件）。
#
# 碰撞语义：别名远端已存在且非快进=git_push 重试后仍败，显式红——
# 不静默另造随机支名（滞留尸换形）；同尖重推=幂等绿。
set -uo pipefail

SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
br="${1:-$(git branch --show-current 2>/dev/null)}"
[ -n "$br" ] || { echo "[worker_push] 支名空——detached HEAD 须显式传本地支名" >&2; exit 2; }
case "$br" in
	master|origin/*|HEAD|*:*|*..*)
		echo "[worker_push] 非法施工支名: $br——禁推 master/远端引用/引用表达式" >&2; exit 2 ;;
esac
git show-ref --verify --quiet "refs/heads/$br" \
	|| { echo "[worker_push] 本地支不在册: $br——面外远端支请先改名/建本地支" >&2; exit 2; }
tip=$(git rev-parse --verify "refs/heads/$br^{commit}" 2>/dev/null) \
	|| { echo "[worker_push] 支尖不可解: $br" >&2; exit 2; }

case "$br" in
	fix/*|feat/*|t/*|audit/*|revfix/*|hotfix/*|canon/*)
		target="$br"; aliased=0 ;;
	*)
		leaf="${br#*/}" # research/54605-x→54605-x；plainbranch 无斜线=原名
		[ -n "$leaf" ] && [ "$leaf" != "*" ] || { echo "[worker_push] 面外支别名不可推: $br" >&2; exit 2; }
		target="feat/$leaf"; aliased=1 ;;
esac
case "$target" in
	master|*' '*|*'..'*|*:*)
		echo "[worker_push] 目标支名非法: $target" >&2; exit 2 ;;
esac

bash "$SCRIPT_DIR/git_push.sh" origin "$tip:refs/heads/$target" || exit 1
if [ "$aliased" = 1 ]; then
	echo "[worker_push] 面外支 $br 未推——已按入面别名 $target 推尖 ${tip:0:12}（原远端尸不代删）"
else
	echo "[worker_push] 入面支 $target 尖 ${tip:0:12} 已推 origin"
fi
