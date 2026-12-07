#!/usr/bin/env bash
# worker_push_test.sh —— O-55342 支前缀入面导引桩测：
# ①入面支 fix/* 原样推；②research/* 面外支不推原名、自动 feat/ 别名推同尖；
# ③无斜线 plainbranch→feat/plainbranch；④同尖重推幂等；⑤runbook/工单规约
# 唯一径接线在账。夹具=真 git bare origin+本地 clone，不桩 git 语义。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/workerpushXXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

git init -q --bare "$T/origin.git"
git clone -q "$T/origin.git" "$T/w" 2>/dev/null
cd "$T/w" || exit 1
git config user.email test@example.com
git config user.name test
echo base > f && git add f && git commit -qm base
git push -q origin HEAD:refs/heads/master
mkdir -p scripts
cp "$HERE/worker_push.sh" "$HERE/git_push.sh" scripts/
chmod +x scripts/worker_push.sh scripts/git_push.sh

remote_heads() { git ls-remote --heads origin 2>/dev/null | awk '{print $2}' | sort; }
run_push() { bash scripts/worker_push.sh "$1" >"$T/out" 2>"$T/err"; }

# ① 入面支 fix/* 原样推
git checkout -q -b fix/55342-x
echo x > x && git add x && git commit -qm x
tip=$(git rev-parse HEAD)
run_push fix/55342-x; rc=$?
[ "$rc" = 0 ] && git ls-remote origin "refs/heads/fix/55342-x" | grep -q "$tip" \
	&& ok "fix/* 入面支原样推同尖" || bad "fix/* 原样推败 rc=$rc out=$(cat "$T/out" "$T/err")"
remote_heads | grep -q 'refs/heads/feat/55342-x' \
	&& bad "fix/* 误造 feat 别名" || ok "fix/* 不造 feat 别名"

# ② research/* 面外支——原名不入远端，feat/<leaf> 同尖入面
git checkout -q -b research/54605-skew-replay
echo r > r && git add r && git commit -qm r
rtip=$(git rev-parse HEAD)
run_push research/54605-skew-replay; rc=$?
[ "$rc" = 0 ] && git ls-remote origin "refs/heads/feat/54605-skew-replay" | grep -q "$rtip" \
	&& ok "research/* 自动 feat 别名推同尖" || bad "research/* 别名推败 rc=$rc out=$(cat "$T/out" "$T/err")"
remote_heads | grep -q 'refs/heads/research/54605-skew-replay' \
	&& bad "research/* 原名被推出（面外尸再产）" || ok "research/* 原名不推"
grep -q '面外支 research/54605-skew-replay 未推' "$T/out" \
	&& ok "别名推出力明示原名未推" || bad "别名推输出缺明示: $(cat "$T/out")"

# ③ plainbranch 无斜线→feat/plainbranch
git checkout -q -b plainbranch
echo p > p && git add p && git commit -qm p
ptip=$(git rev-parse HEAD)
run_push plainbranch; rc=$?
[ "$rc" = 0 ] && git ls-remote origin "refs/heads/feat/plainbranch" | grep -q "$ptip" \
	&& ok "plainbranch 自动 feat/plainbranch" || bad "plainbranch 别名推败 rc=$rc"
remote_heads | grep -q 'refs/heads/plainbranch' \
	&& bad "plainbranch 原名被推出" || ok "plainbranch 原名不推"

# ④ 同尖重推幂等
run_push research/54605-skew-replay; rc=$?
[ "$rc" = 0 ] && ok "同尖别名重推幂等" || bad "同尖重推败 rc=$rc out=$(cat "$T/out" "$T/err")"

# ⑤ master/远端引用/表达式拒径
git checkout -q -b mastercopy
run_push master; rc=$?
[ "$rc" != 0 ] && grep -q '禁推 master' "$T/err" && ok "master 拒推" || bad "master 拒径失效 rc=$rc"
run_push origin/research/54605-skew-replay; rc=$?
[ "$rc" != 0 ] && ok "origin/* 引用拒推" || bad "origin/* 未拒 rc=$rc"

# ⑥ 接线锚：施工 runbook/工单规约改引 worker_push 唯一径
grep -q 'scripts/worker_push.sh' "$HERE/cognition/worker_runbook.md" \
	&& ! grep -q 'git push origin <支>' "$HERE/cognition/worker_runbook.md" \
	&& ok "worker_runbook 入面唯一径接线" || bad "worker_runbook 仍引裸 git push"
grep -q 'worker_push.sh' "$HERE/../docs/工单规约.md" \
	&& ok "工单规约 pipe 接线" || bad "工单规约 pipe 未接线"

echo "worker_push_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
