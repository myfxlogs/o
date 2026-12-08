#!/usr/bin/env bash
# canon_lookup.sh —— canon 场景键消费点（O-70790②）
# 用法: canon_lookup.sh <scene>
#   场景键=教训签名域键同族（fin_eng_lesson numbers.scenes / 条目
#   frontmatter scenes: 同词表——升件 esc_class/手感 slug/订单归因
#   code/replay）。双库全扫（工程经验库+经济经验库），命中行
#   `id|kind|status|summary` 落 stdout；零命中=exit 1+stderr MISS
#   （消费侧据此走「显式否决留痕」径——canon_receipt.sh verdict=否决）。
# v1 观测面：只查不拦——零命中不阻断决策，留痕与否归调用席自律。
set -euo pipefail

scene="${1:-}"
if [ -z "$scene" ] || [[ "$scene" =~ [\|,] ]]; then
	echo "usage: canon_lookup.sh <scene>（scene 禁含 | ,——csv 键元）" >&2
	exit 2
fi
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck source=canon_lib.sh
. "$ROOT/scripts/canon_lib.sh"

hits=0
for d in "docs/工程经验库/条目" "docs/经济经验库/条目"; do
	while IFS='|' read -r _path id kind status scenes _fs summary; do
		[ -n "$id" ] || continue
		case ",$scenes," in
		*",$scene,"*)
			printf '%s|%s|%s|%s\n' "$id" "$kind" "$status" "$summary"
			hits=$((hits + 1)) ;;
		esac
	done < <(canon_entries "$ROOT" "$d")
done

if [ "$hits" -eq 0 ]; then
	echo "MISS scene=$scene（双库零场景命中——决策径若继续请 canon_receipt.sh <-> $scene 否决 <理由> 留痕）" >&2
	exit 1
fi
echo "HITS=$hits scene=$scene" >&2
