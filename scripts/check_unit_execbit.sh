#!/usr/bin/env bash
# check_unit_execbit.sh —— systemd ExecStart 直执目标执行位对拍闸
# （O-100012②——O-100009 dispatch_verdict.sh 入仓 100644：o-verdict-
# dispatch.service 203/EXEC deployed-but-dark，CTO 本机 chmod 救急仓内
# 未修=部署树重置即复发）。
# 判据：deploy/**/*.service 每个 ExecStart 首词（程序位，剥 systemd
# 前缀 -@+!）解析进仓——/opt/o/X→X、./X→X、裸仓相对径→X——git
# ls-files 模式必须 100755；解释器前缀（/bin/bash|sh|python3|go 等）
# 与仓外径（/opt/o-research、%h、/usr/bin/ssh、部署产物）不判——不经
# 仓执行位。桩测面：UNIT_EXECBIT_ROOT 可指夹具树（非 git 目录回退
# 文件系统 -x 位判）。
set -uo pipefail
ROOT=${UNIT_EXECBIT_ROOT:-$(git rev-parse --show-toplevel)}
[ -d "$ROOT/deploy" ] || { echo "❌ [unit-execbit] $ROOT/deploy 缺席" >&2; exit 1; }
cd "$ROOT" || exit 1

mode_of() { # <repo相对径> → git模式 / fs位 / missing
	if git rev-parse --git-dir >/dev/null 2>&1; then
		git ls-files -s -- "$1" | awk '{print $1; exit}'
	else
		[ -f "$1" ] || { echo missing; return; }
		[ -x "$1" ] && echo 100755 || echo 100644
	fi
}

fail=0; n=0
while IFS= read -r f; do
	unit=${f#"$ROOT"/deploy/}
	while IFS= read -r line; do
		# ExecStart=<prog> <args…>——首词=程序位；systemd 允许 -@+! 前缀
		prog=$(printf '%s' "$line" | sed 's/^ExecStart=//' \
			| tr -d "\"'" | awk '{print $1}' | sed 's/^[-@+!]//')
		[ -n "$prog" ] || continue
		rel=""
		case "$prog" in
			/opt/o/*)   rel=${prog#/opt/o/} ;;
			./*)        rel=${prog#./} ;;
			/*|%*|*[!A-Za-z0-9_./-]*) continue ;;  # 绝对仓外径/说明符/含怪字符=仓外
			*/*)        rel=$prog ;;               # 裸仓相对径（scripts/x.sh 形）
			*)          continue ;;               # PATH 裸名（go/bash/python3）=解释器面不判
		esac
		[ -n "$rel" ] || continue
		n=$((n+1))
		m=$(mode_of "$rel")
		if [ -z "$m" ] || [ "$m" = missing ]; then
			echo "❌ [unit-execbit] $unit ExecStart→$rel 不在仓/不可判——ExecStart 指空件" >&2; fail=1
		elif [ "$m" != 100755 ]; then
			echo "❌ [unit-execbit] $unit ExecStart→$rel 模式=$m≠100755——直执目标缺执行位=deployed-but-dark（O-100012②）" >&2; fail=1
		fi
	done < <(grep -E '^ExecStart=' "$f")
done < <(find "$ROOT/deploy" -name '*.service' | sort)

[ "$fail" = 0 ] || exit 1
echo "✅ [unit-execbit] 对拍绿——$n 个 ExecStart 仓内直执目标全 100755" >&2
exit 0
