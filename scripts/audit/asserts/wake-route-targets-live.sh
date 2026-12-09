#!/usr/bin/env bash
# 审计/唤知环脚本 RED 锚（audit/1209-cognition）：事件唤醒链不许把
# 工单/升件/回执路由到已退役或仓内不存在的 dispatch unit。
# 正确语义：wakebus/mechwake 正径代码中出现的每个 o-*-dispatch.service
# 目标，必须仍有 deploy/<unit> 正本（即可被部署/启用）；若该道已除编，
# 则路由键必须同时拆除或改指现役接替面。修好（删路由/改路由/恢复unit）
# 本断言自然 GREEN；断言的不是 bug 存在。
set -u
cd "$(dirname "$0")/../../.." || exit 2
MISS=""
# 只扫激活路由/唤醒件源码，不扫文档与已退役测试注释。
UNITS=$(grep -rhoE 'o-[a-z-]+-dispatch\.service' tools/wakebus tools/mechwake 2>/dev/null | sort -u)
[ -n "$UNITS" ] || { echo "assert RED: wakebus/mechwake 零 dispatch 路由键——唤醒链本体消失（若整机退役应同步撤 unit/注册表）"; exit 1; }
for u in $UNITS; do
	if [ ! -f "deploy/$u" ]; then
		MISS="$MISS $u"
	fi
done
if [ -n "$MISS" ]; then
	echo "assert RED: 活跃唤醒链路由到死 unit:$MISS——tools/wakebus+tools/mechwake 仍踹仓内无 deploy 正本的 dispatch；生产 systemctl 实报 Unit not found，工单/升件事件唤醒落黑洞"
	exit 1
fi
echo "assert GREEN: wakebus/mechwake dispatch 路由目标均有 deploy 正本"
exit 0
