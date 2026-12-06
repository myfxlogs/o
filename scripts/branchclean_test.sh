#!/usr/bin/env bash
# branchclean_test.sh —— O-70190 桩测：真 git 夹具（本地 bare=origin）
# +桩 psql 记账。四案钉死：祖先支删/非祖先支留/活跃 worktree 留/脏 worktree 留，
# 外加干净未合 worktree 留+本地支双断言。
set -uo pipefail
T=$(mktemp -d); trap 'rm -rf "$T"; [ -n "${BPID:-}" ] && kill "$BPID" 2>/dev/null' EXIT
PASS=0; FAIL=0
ok()  { PASS=$((PASS+1)); echo "  ok $1"; }
bad() { FAIL=$((FAIL+1)); echo "  FAIL $1"; }
ck()  { if eval "$2"; then ok "$1"; else bad "$1"; fi; }

ORIGIN="$T/origin.git"; REPO="$T/repo"
git init --bare -q "$ORIGIN"
git init -q -b master "$REPO"
git -C "$REPO" config user.email t@t; git -C "$REPO" config user.name t
git -C "$REPO" remote add origin "$ORIGIN"
echo base > "$REPO/f.txt"; git -C "$REPO" add f.txt; git -C "$REPO" commit -qm base
BASE=$(git -C "$REPO" rev-parse HEAD)
git -C "$REPO" push -qu origin master
# 祖先支：BASE 上分出→master 前进后 tip 即祖先
git -C "$REPO" branch feat/ancestor "$BASE"; git -C "$REPO" push -qu origin feat/ancestor
# 非祖先支：独有 commit 不入 master
git -C "$REPO" checkout -qb feat/live; echo live >> "$REPO/f.txt"
git -C "$REPO" commit -qam live; LIVE=$(git -C "$REPO" rev-parse HEAD)
git -C "$REPO" push -qu origin feat/live; git -C "$REPO" checkout -q master
# master 前进（ancestor 判据成立面）
echo m2 >> "$REPO/f.txt"; git -C "$REPO" commit -qam m2; git -C "$REPO" push -qu origin master
# 本地支：祖先+非祖先各一
git -C "$REPO" branch local/old "$BASE"; git -C "$REPO" branch local/live "$LIVE"
# worktree 四案（全 detached——HEAD 谓词独立于支面）
git -C "$REPO" worktree add -q --detach "$T/wt-clean" "$BASE"
git -C "$REPO" worktree add -q --detach "$T/wt-dirty" "$BASE"
echo dirty >> "$T/wt-dirty/f.txt"
git -C "$REPO" worktree add -q --detach "$T/wt-busy" "$BASE"
git -C "$REPO" worktree add -q --detach "$T/wt-unmerged" "$LIVE"
( cd "$T/wt-busy" && exec sleep 300 ) & BPID=$!
sleep 0.3
# 桩 psql：记账行落 $T/psql.log
cat > "$T/psql" <<'EOF'
#!/usr/bin/env bash
echo "$*" >> "$PSQL_LOG"
exit 0
EOF
chmod +x "$T/psql"
export PSQL_LOG="$T/psql.log"; : > "$PSQL_LOG"

echo "── 跑 branchclean（O_BC_FETCH=0——origin 本地径 fetch 平凡但桩测取确定性）"
O_BC_REPO="$REPO" O_BC_DSN=x O_BC_PSQL="$T/psql" O_BC_FETCH=0 O_BC_LOCK="$T/lock" \
	bash "$(dirname "$0")/branchclean.sh" 2>&1 | sed 's/^/  /'

echo "── 断言"
ck "远端祖先支 feat/ancestor 已删（bare 侧无 ref）" \
	"! git -C '$ORIGIN' rev-parse --verify -q refs/heads/feat/ancestor >/dev/null"
ck "远端非祖先支 feat/live 保留" \
	"git -C '$ORIGIN' rev-parse --verify -q refs/heads/feat/live >/dev/null"
ck "远端 tracking ref 同步清" \
	"! git -C '$REPO' rev-parse --verify -q refs/remotes/origin/feat/ancestor >/dev/null"
ck "本地祖先支 local/old 已删" \
	"! git -C '$REPO' rev-parse --verify -q refs/heads/local/old >/dev/null"
ck "本地非祖先支 local/live 保留" \
	"git -C '$REPO' rev-parse --verify -q refs/heads/local/live >/dev/null"
ck "master 本体零触" \
	"git -C '$REPO' rev-parse --verify -q refs/heads/master >/dev/null"
ck "干净祖先 worktree wt-clean 已拆" \
	"[ ! -d '$T/wt-clean' ]"
ck "脏 worktree wt-dirty 保留且改动在" \
	"[ -d '$T/wt-dirty' ] && grep -q dirty '$T/wt-dirty/f.txt'"
ck "活跃 worktree wt-busy 保留（/proc cwd 实证）" \
	"[ -d '$T/wt-busy' ]"
ck "未合干净 worktree wt-unmerged 保留（HEAD 非祖先=有未推）" \
	"[ -d '$T/wt-unmerged' ]"
ck "簿记行已落（支清场×N）" \
	"grep -c '支清场' '$PSQL_LOG' | grep -vq '^0$'"
N1=$(grep -c '支清场' "$PSQL_LOG")
O_BC_REPO="$REPO" O_BC_DSN=x O_BC_PSQL="$T/psql" O_BC_FETCH=0 O_BC_LOCK="$T/lock2" \
	bash "$(dirname "$0")/branchclean.sh" >/dev/null 2>&1
N2=$(grep -c '支清场' "$PSQL_LOG")
ck "幂等重入零新增簿记（第二跑无事可做）" "[ '$N1' = '$N2' ]"

echo "── 结果: $PASS 过 / $FAIL 败"
[ "$FAIL" = 0 ]
