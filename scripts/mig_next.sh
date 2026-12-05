#!/usr/bin/env bash
# mig_next.sh —— 迁移号支侧取号助手（O-69600 件①，直跑件）：
# 病灶=并行支各抓「下一个号」必撞号（业主亲历血脉：撞号=embed init
# panic 二进制起不来；fd6 整机串行曾是按落地序安全配号的保守解——
# 本件=号分配机制化的轻量径：取号前先看占用集再建议）。
#
# 占用集三源并集（宁宽勿漏——漏=建议号撞在飞支）：
#   ①本树已提交面   git ls-tree HEAD migrations/
#   ②远端全支面     git ls-tree refs/remotes/origin/*（含未合在飞支）
#   ③活 worktree 面 git worktree list + 逐树 ls（含未提交新文件——
#     并行支常先写文件后提交，纯 git 面会漏）
# 建议号=master 链内最大号之上、跳过占用集的第一个空位（链内号序
# 由 check_migrations ⑤钉单调——空位在 master_max 上方不扰序）。
# 用法：bash scripts/mig_next.sh [fin|md]   （缺省 fin；双链各取）
# 输出：suggest=N + 占用集摘要（源×链计数+在飞占用号清单）。
# 边界：建议≠登记——取号后仍须 check_migrations ①链内唯一钉死；
# 两支同刻取号仍可撞（check_all/land_queue 合流闸兜底拦）。
set -uo pipefail
cd "$(git rev-parse --show-toplevel)" || exit 1

CHAIN="${1:-fin}"
case "$CHAIN" in fin|md) ;; *) echo "用法: $0 [fin|md]" >&2; exit 2;; esac

# collect：stdin=文件名/路径行 → stdout=链内规范号（去前导零，
# lexicographic 排序由调用侧定——comm 只要求两侧同序）。
# 判据同 check_migrations ③：^(fin|md)_([0-9]+)_.+\.sql$
collect() {
	sed -nE "s|.*/?${1}_0*([0-9]+)_[^/]*\.sql$|\1|p"
}

# 源①+②：git 面（HEAD+origin 全支）——ls-tree 名清单。
gitnames() {
	{
		git ls-tree -r --name-only HEAD -- migrations/ 2>/dev/null
		git for-each-ref --format='%(refname)' refs/remotes/origin 2>/dev/null \
			| while IFS= read -r r; do
				git ls-tree -r --name-only "$r" -- migrations/ 2>/dev/null
			  done
	} | sort -u
}

# 源③：活 worktree 未提交面——逐树 ls migrations/（败树跳过不阻）。
wt_names() {
	git worktree list --porcelain 2>/dev/null | awk '/^worktree /{print $2}' \
		| while IFS= read -r w; do
			[ -d "$w/migrations" ] && ls "$w/migrations" 2>/dev/null
		  done | sort -u
}

ALL_USED=$( { gitnames; wt_names; } | collect "$CHAIN" | sort -u )
MASTER_USED=$( git ls-tree -r --name-only origin/master -- migrations/ 2>/dev/null \
	| collect "$CHAIN" | sort -u )
[ -z "$MASTER_USED" ] && MASTER_USED=$( git ls-tree -r --name-only HEAD -- migrations/ \
	| collect "$CHAIN" | sort -u )

MASTER_MAX=$(printf '%s\n' "$MASTER_USED" | sort -n | tail -1)
MASTER_MAX=${MASTER_MAX:-0}

# 在飞占用=全集−master 集（worktree 未提交件也计入——保守侧；
# comm 两侧同 lexicographic 序）。
INFLIGHT=$(comm -23 <(printf '%s\n' "$ALL_USED") <(printf '%s\n' "$MASTER_USED") | tr '\n' ' ')

# 建议号=master_max 起向上找全集未占用的第一个空位（10# 防八进制）。
N=$((10#$MASTER_MAX + 1))
while printf '%s\n' "$ALL_USED" | grep -qx "$N"; do N=$((N + 1)); done

echo "chain=$CHAIN master_max=$MASTER_MAX suggest=$N"
echo "occupied_total=$(printf '%s\n' "$ALL_USED" | grep -c .) master_occupied=$(printf '%s\n' "$MASTER_USED" | grep -c .)"
[ -n "${INFLIGHT// /}" ] && echo "inflight_occupied=[$INFLIGHT]" || echo "inflight_occupied=[]"
echo "note=建议号非登记——取号后 check_migrations ①链内唯一闸兜底；同刻双支取号仍可撞（land_queue 合流闸拦）"
