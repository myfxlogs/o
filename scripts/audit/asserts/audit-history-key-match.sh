#!/usr/bin/env bash
# 审计/唤知环脚本 RED 锚（audit/1209-cognition）：审计 runbook 的
# 「查本域历史」查询键必须与同 runbook 钦定的升件/疑点/收口 note 格式相容。
# 正确语义：要么历史查询按实际格式「审计/<name>」检索，要么簿记格式显式
# 携带 scope=<name>；两者至少其一。修好断言自然 GREEN。
set -u
cd "$(dirname "$0")/../../.." || exit 2
RB=scripts/audit/runbook.md
Q_SCOPE=0; F_SCOPE=0
grep -q "note LIKE '%scope=<name>%'" "$RB" && Q_SCOPE=1
grep -qE "审计/<name>[^\n]*scope=|scope=<name>[^\n]*审计/<name>" "$RB" && F_SCOPE=1
if [ "$Q_SCOPE" = 1 ] && [ "$F_SCOPE" = 0 ]; then
	echo "assert RED: runbook 历史查询要求 note LIKE '%scope=<name>%',但升件/疑点/收口模板均写「审计/<name>」且不带 scope=——历史/疑点回查恒空（生产查询实证0行）"
	exit 1
fi
echo "assert GREEN: 审计历史查询键与簿记格式相容"
exit 0
