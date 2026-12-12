#!/usr/bin/env bash
# 审计/部署管道 RED 锚（audit/1210-deploypipe）：deploy_tree_sync 的 DSN 是
# 水位/退避配置的可选增强件，不是同步本体前置条件。脚本尾段钦定「DSN 缺——
# 水位不可落,下拍重跑（不伪装已同步）」，但当前 set -euo pipefail 下从缺失
# env 文件派生 DSN 的命令替换管道非零，会让 shell 在第 31 行未声明 silent
# exit，rsync 本体根本不跑。正确语义=REPORT_ENV_FILE/ FIN_PG_DSN 缺席时仍
# 完成 HEAD archive→rsync，输出 DSN 缺提示并 rc=0；修好本断言自然绿。
set -u
cd "$(dirname "$0")/../../.." || exit 2
SRC=scripts/deploy_tree_sync.sh
[ -f "$SRC" ] || { echo "assert: deploy_tree_sync.sh 缺席"; exit 2; }

T=$(mktemp -d /tmp/audit-tree-sync-XXXXXX)
trap 'rm -rf "$T"' EXIT
mkdir -p "$T/r/scripts" "$T/bin"
cp "$SRC" "$T/r/scripts/deploy_tree_sync.sh"
chmod +x "$T/r/scripts/deploy_tree_sync.sh"
cat > "$T/r/tracked.go" <<'EOF'
package main
EOF

git init -q -b master "$T/r" || exit 2
git -C "$T/r" config user.email audit@example.invalid
git -C "$T/r" config user.name audit
git -C "$T/r" add -A >/dev/null
git -C "$T/r" commit -qm base || exit 2

cat > "$T/bin/rsync" <<'EOF'
#!/usr/bin/env bash
printf 'rsync %s\n' "$*" >> "${RSYNC_LOG:-/dev/null}"
exit 0
EOF
cat > "$T/bin/ssh" <<'EOF'
#!/usr/bin/env bash
# SG 陈旧清单查询：返回空集且成功；stale-prune 本案零差集。
exit 0
EOF
chmod +x "$T/bin/rsync" "$T/bin/ssh"

(
	cd "$T/r" || exit 2
	env PATH="$T/bin:/usr/bin:/bin" \
		REPORT_ENV_FILE="$T/no-such-env" \
		FIN_PG_DSN= \
		O_TREE_SYNC_RSYNC="$T/bin/rsync" \
		O_TREE_SYNC_BACKOFF_FILE="$T/backoff" \
		O_SG_HOST=stub-sg \
		RSYNC_LOG="$T/rsync.log" \
		bash scripts/deploy_tree_sync.sh >"$T/out.log" 2>&1
)
rc=$?
if [ "$rc" != 0 ]; then
	echo "assert RED: REPORT_ENV_FILE/FIN_PG_DSN 缺席时 deploy_tree_sync rc=$rc 早死，输出=$(tail -1 "$T/out.log" 2>/dev/null)——set -euo pipefail 下可选 DSN 派生管道反杀同步本体，rsync 未执行"
	exit 1
fi
if ! grep -q 'DSN 缺' "$T/out.log"; then
	echo "assert RED: DSN 缺席径 rc=0 但缺『DSN 缺』诚实提示——水位不可落语义不显形"
	exit 1
fi
if [ ! -s "$T/rsync.log" ]; then
	echo "assert RED: DSN 缺席径 rc=0 但 rsync 未执行——同步本体仍被跳过"
	exit 1
fi

echo "assert GREEN: DSN 缺席不阻 HEAD archive→rsync，水位缺失如实提示"
