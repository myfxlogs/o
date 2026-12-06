#!/usr/bin/env bash
# branchclean.sh —— 支树/worktree 卫生清扫独立细胞（O-70190 根修：
# deploypipe 清理面宿主 o-deploypipe.timer 停摆死亡——纯卫生面拆为
# 独立幂等 timer，不做施工接力不动 master=与「机器操作工程票停」
# 业主令不冲突；逻辑血统=deploypipe.sh cleanup_branch 取证无病）。
#
# 安全谓词（spec 钉死）：
#   支删：tip 必为 origin/master 祖先（merge-base --is-ancestor 实证），
#         非祖先绝不碰；本地支另须不被任何 worktree checkout。
#   worktree 拆：三断言全过——①/proc cwd 无活进程 ②status --porcelain
#         全净（无未提交/未跟踪改动）③HEAD 为 origin/master 祖先
#         （无未推 commit）。
# 幂等可重入；每动一件落簿记行（seat=自我 event=处置，act=NULL 纯账）。
#
# 用法：scripts/branchclean.sh（无参；o-branchclean.timer 每 30min 唤）
# 桩测缝：O_BC_REPO/O_BC_PSQL/O_BC_DSN/O_BC_DRY/O_BC_FETCH/O_BC_LOCK。
set -uo pipefail

REPO="${O_BC_REPO:-/opt/o}"
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN="${O_BC_DSN:-${FIN_PG_DSN:-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')}}"
PSQL="${O_BC_PSQL:-psql}"
DRY="${O_BC_DRY:-0}"
GD=$(git -C "$REPO" rev-parse --git-common-dir 2>/dev/null) # tolerate: 败=空→LOCK 退化无锁（单拍实例下无碍）
case "$GD" in /*) ;; "") GD="$REPO/.git";; *) GD="$REPO/$GD";; esac # relative→对 REPO 解（worktree 私有 .git 是文件非目录）
LOCK="${O_BC_LOCK:-$GD/branchclean.lock}"

say() { echo "[branchclean] $*"; }
sqlq() { printf '%s' "$1" | sed "s/'/''/g"; } # tolerate: sed 恒 rc0——纯转义器非闸
fact() { # $1=note ——簿记行 seat=自我 event=处置（无工单#=act NULL 纯账）
	local n; n=$(sqlq "$1")
	[ -n "$DSN" ] || { say "（无DSN——簿记行未落账）$1"; return 0; }
	"$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('自我','处置','','支清场：$n')" >/dev/null 2>&1 \
		|| say "簿记行写败（不阻断）——$1" # tolerate: 写败下拍补，主径不依账
}
anc_of_master() { # $1=rev → rc0=是 origin/master 祖先（实证非猜）
	git -C "$REPO" merge-base --is-ancestor "$1" origin/master 2>/dev/null
}
wt_busy() { # $1=worktree径 → rc0=有活进程 cwd 居内（/proc 实证）
	local p c
	for p in /proc/[0-9]*/cwd; do
		c=$(readlink "$p" 2>/dev/null) || continue # tolerate: 进程消失竞态=跳过
		case "$c" in "$1"|"$1"/*) return 0;; esac
	done
	return 1
}
wt_list() { # → "path head branch" 行（porcelain 解析同 deploypipe 先例）
	git -C "$REPO" worktree list --porcelain 2>/dev/null | awk '
		/^worktree /{w=$2} /^HEAD /{h=$2} /^branch /{br=$2; sub("refs/heads/","",br)}
		/^$/{if(w!=""){print w,h,br}; w=h=br=""}
		END{if(w!="")print w,h,br}'
}
branch_checked_out() { # $1=支 → rc0=被任一 worktree checkout（不论活否——git 自身亦拒删兜底）
	wt_list | awk -v b="$1" '$3==b{f=1} END{exit !f}'
}

sweep_remote() { # 远端祖先支删——push :refs/heads/X（删 ref 无 head 戳闸直通，pre-push:37 实证）
	local br sha
	git -C "$REPO" for-each-ref refs/remotes/origin --format='%(refname:strip=3) %(objectname)' \
	| while read -r br sha; do
		case "$br" in HEAD|master|"") continue;; esac
		anc_of_master "origin/$br" || { say "远端支 $br tip 非 origin/master 祖先——留"; continue; }
		if [ "$DRY" = 1 ]; then say "[dry] 将删远端支 $br (${sha:0:12})"; continue; fi
		if git -C "$REPO" push origin ":refs/heads/$br" >/dev/null 2>&1 \
			&& ! git -C "$REPO" rev-parse --verify -q "refs/remotes/origin/$br" >/dev/null 2>&1; then
			say "远端支删 $br（tip=${sha:0:12} ancestor-of-master 实证）"
			fact "远端支删 $br tip=${sha:0:12}"
		else
			say "远端支删败/未证实 $br——留待下拍或人工"
		fi
	done
}
sweep_worktrees() { # 三断言全过才拆——断一即留（活/脏/未合三面全保守）
	local wtpath wthead wbr
	wt_list | while read -r wtpath wthead wbr; do
		[ -n "$wtpath" ] && [ "$wtpath" != "$REPO" ] && [ -d "$wtpath" ] || continue
		wt_busy "$wtpath" && { say "worktree 有活进程占用不拆 $wtpath"; continue; }
		[ -n "$(git -C "$wtpath" status --porcelain 2>/dev/null)" ] \
			&& { say "worktree 有未提交/未跟踪改动不拆 $wtpath"; continue; }
		{ [ -n "$wthead" ] && anc_of_master "$wthead"; } \
			|| { say "worktree HEAD 非 origin/master 祖先（有未推 commit/缺失）不拆 $wtpath"; continue; }
		if [ "$DRY" = 1 ]; then say "[dry] 将拆 worktree $wtpath (HEAD=${wthead:0:12} 支=${wbr:-detached})"; continue; fi
		# 三断言已过——--force 仅越过 ignored 构建件（dist/ 等可再生面），tracked 面已由 status 断言钉净
		git -C "$REPO" worktree remove --force "$wtpath" >/dev/null 2>&1 \
			&& { say "worktree 拆 $wtpath（HEAD=${wthead:0:12} 三断言过）"; fact "worktree拆 $wtpath HEAD=${wthead:0:12}"; } \
			|| say "worktree 拆败 $wtpath——留待下拍或人工"
	done
	git -C "$REPO" worktree prune >/dev/null 2>&1 || true # tolerate: prune 败=登记残件无碍
}
sweep_local() { # 本地祖先支删——非 checkout+tip 祖先双断言
	local br sha
	git -C "$REPO" for-each-ref refs/heads --format='%(refname:short) %(objectname)' \
	| while read -r br sha; do
		[ "$br" = "master" ] && continue
		branch_checked_out "$br" && { say "本地支 $br 被 worktree checkout——留（worktree 面另判）"; continue; }
		anc_of_master "$sha" || { say "本地支 $br tip 非 origin/master 祖先——留"; continue; }
		if [ "$DRY" = 1 ]; then say "[dry] 将删本地支 $br (${sha:0:12})"; continue; fi
		git -C "$REPO" branch -D "$br" >/dev/null 2>&1 \
			&& { say "本地支删 $br（tip=${sha:0:12} ancestor-of-master 实证）"; fact "本地支删 $br tip=${sha:0:12}"; } \
			|| say "本地支删败 $br——留待下拍或人工"
	done
}

main() {
	[ -n "$LOCK" ] && { exec 9>"$LOCK"; flock -n 9 || { say "上一拍在途——让位"; exit 0; }; }
	[ "${O_BC_FETCH:-1}" = 1 ] \
		&& git -C "$REPO" fetch origin --quiet --prune 2>/dev/null || true # tolerate: 败=用现有 remote-tracking 视野（保守向）
	say "── 远端支扫（ancestor-of-master 谓词）"
	sweep_remote
	say "── worktree 扫（三断言）"
	sweep_worktrees
	say "── 本地支扫（非 checkout+祖先双断言）"
	sweep_local
	say "── 毕"
}
main "$@"
