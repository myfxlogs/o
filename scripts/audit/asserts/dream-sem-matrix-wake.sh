#!/usr/bin/env bash
# 审计/唤知环脚本 RED 锚（audit/1209-cognition）：dream.sh 若仍在册为
# 唤起径，其「做梦机×唤起」写账组合必须在 ops_event_sem_matrix 白名单；
# 否则语义闸在 INSERT 唤起行时 loud 拒，dispatcher 在 budget_admit 后静默死。
# 正确语义二择：①做梦唤起径存活→迁移册补矩阵行；②做梦径退役→dream.sh
# 同步除仓/除引用。修好断言自然 GREEN。
set -u
cd "$(dirname "$0")/../../.." || exit 2
if [ ! -f scripts/cognition/dream.sh ]; then
	echo "assert GREEN: dream.sh 已退役——矩阵无做梦机唤起行非缺口"
	exit 0
fi
if ! grep -q "seat='做梦机'" scripts/cognition/dream.sh; then
	echo "assert GREEN: dream.sh 不写做梦机唤起行——本断言不适用"
	exit 0
fi
if ! git grep -nE "唤起[^\n]*做梦机|做梦机[^\n]*唤起" -- migrations >/dev/null 2>&1; then
	echo "assert RED: dream.sh 写 seat='做梦机' event='唤起' 而 migrations 零矩阵白名单——fin_0154 语义闸对矩阵内 event=唤起按 seat 白名单拒写；产线只见 budget_admit(role=dream) 零唤起行"
	exit 1
fi
echo "assert GREEN: 做梦机唤起写账组合在语义矩阵册"
exit 0
