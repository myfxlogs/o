#!/usr/bin/env bash
# check_unit_execbit.sh —— systemd ExecStart 直执目标执行位对拍闸
# （O-100012②——O-100009 dispatch_verdict.sh 入仓 100644：o-verdict-
# dispatch.service 203/EXEC deployed-but-dark，CTO 本机 chmod 救急仓内
# 未修=部署树重置即复发）。
# 判据：deploy/**/*.service 每个 ExecStart 首词（程序位，剥 systemd
# 前缀 -@+!）解析进仓——/opt/o/X→X、./X→X、裸仓相对径→X——git
# ls-files 模式必须 100755；解释器前缀（/bin/bash|sh|python3|go 等）
# 与仓外径不判——不经仓执行位。桩测面：UNIT_EXECBIT_ROOT 可指夹具树
# （非 git 目录回退文件系统 -x 位判）。
# O-105827 仓外盲孔根修：/opt/o-research/bin|%h/o-research/bin 直执件
# 反解仓内正本（basename 同名映射 tools/opstool|tools/pipewatch——
# reconcile chmod --reference 忠实传播 src mode）——映射件 git mode
# 必须 100755；无映射须入豁免册 scripts/check_unit_execbit_exempt.txt
# （程序位字面值+理由），禁裸跳过。
set -uo pipefail
ROOT=${UNIT_EXECBIT_ROOT:-$(git rev-parse --show-toplevel)}
[ -d "$ROOT/deploy" ] || { echo "❌ [unit-execbit] $ROOT/deploy 缺席" >&2; exit 1; }
cd "$ROOT" || exit 1
EXEMPT=$ROOT/scripts/check_unit_execbit_exempt.txt

mode_of() { # <repo相对径> → git模式 / fs位 / missing
	if git rev-parse --git-dir >/dev/null 2>&1; then
		git ls-files -s -- "$1" | awk '{print $1; exit}'
	else
		[ -f "$1" ] || { echo missing; return; }
		[ -x "$1" ] && echo 100755 || echo 100644
	fi
}

fail=0; n=0
chk(){ # <unit> <prog> <rel> —— rel=仓内相对径，git/fs mode 必须 100755
	local unit=$1 prog=$2 rel=$3 m
	n=$((n+1))
	m=$(mode_of "$rel")
	if [ -z "$m" ] || [ "$m" = missing ]; then
		echo "❌ [unit-execbit] $unit ExecStart→$prog 仓内件 $rel 缺席/不可判——ExecStart 指空件" >&2; fail=1
	elif [ "$m" != 100755 ]; then
		echo "❌ [unit-execbit] $unit ExecStart→$prog 仓内件 $rel 模式=$m≠100755——直执目标缺执行位=deployed-but-dark（O-100012②）" >&2; fail=1
	fi
}
exempt_hit(){ # <prog字面位> → rc0=豁免册有行且理由域非空
	[ -f "$EXEMPT" ] || return 1
	awk -v p="$1" '!/^[[:space:]]*#/ && NF>=2 && $1==p {f=1} END{exit !f}' "$EXEMPT"
}
while IFS= read -r f; do
	unit=${f#"$ROOT"/deploy/}
	while IFS= read -r line; do
		# ExecStart=<prog> <args…>——首词=程序位；systemd 允许 -@+! 前缀
		prog=$(printf '%s' "$line" | sed 's/^ExecStart=//' \
			| tr -d "\"'" | awk '{print $1}' | sed 's/^[-@+!]//')
		[ -n "$prog" ] || continue
		case "$prog" in
			/opt/o/*)   chk "$unit" "$prog" "${prog#/opt/o/}"; continue ;;
			/opt/o-research/bin/*|%h/o-research/bin/*)
				# O-105827：reconcile 部署件反解仓内正本（basename 同名
				# 映射）——映射件逐件判 mode；零映射须豁免册在案
				name=${prog##*/}; hit=0
				for sd in tools/opstool tools/pipewatch; do
					[ -f "$sd/$name" ] || continue
					hit=1; chk "$unit" "$prog" "$sd/$name"
				done
				if [ "$hit" = 0 ]; then
					n=$((n+1))
					if ! exempt_hit "$prog"; then
						echo "❌ [unit-execbit] $unit ExecStart→$prog 仓外件无仓内映射且未入豁免册（$EXEMPT）——禁裸跳过（O-105827）" >&2; fail=1
					fi
				fi
				continue ;;
			./*)        chk "$unit" "$prog" "${prog#./}"; continue ;;
			/*|%*|*[!A-Za-z0-9_./-]*) continue ;;  # 其余绝对仓外径/说明符/怪字符=不判
			*/*)        chk "$unit" "$prog" "$prog"; continue ;;  # 裸仓相对径（scripts/x.sh 形）
			*)          continue ;;               # PATH 裸名（go/bash/python3）=解释器面不判
		esac
	done < <(grep -E '^ExecStart=' "$f")
done < <(find "$ROOT/deploy" -name '*.service' | sort)

[ "$fail" = 0 ] || exit 1
echo "✅ [unit-execbit] 对拍绿——$n 个 ExecStart 仓内直执目标全 100755" >&2
exit 0
