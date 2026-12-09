#!/usr/bin/env bash
# 审计/唤知环脚本 RED 锚（audit/1209-cognition）：deploy/*.timer 的 Unit=
# 目标必须在仓内 deploy/ 有对应 service 正本；退役 service 而留 timer=
# 半尸态，重新部署/误启用即确定性炸拍，且违反 retire 三件套（文件/登记/
# 引用同步）卫生律。修好（删 timer 或恢复 service）断言自然 GREEN。
set -u
cd "$(dirname "$0")/../../.." || exit 2
MISS=""
for t in deploy/*.timer; do
	u=$(sed -n 's/^Unit=//p' "$t" | head -1)
	[ -n "$u" ] || continue
	case "$u" in
		o-*.service) [ -f "deploy/$u" ] || MISS="$MISS ${t##*/}->$u" ;;
	esac
done
if [ -n "$MISS" ]; then
	echo "assert RED: deploy timer Unit目标缺service正本:$MISS——o-cognition/o-worker dispatch已除编但timer尸件仍指死径，部署树/文档面半尸态"
	exit 1
fi
echo "assert GREEN: deploy timer Unit目标均有service正本"
exit 0
