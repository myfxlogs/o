#!/usr/bin/env bash
# 审计/部署管道 RED 锚（audit/1210-deploypipe）：image_face_clean 的
# 「构建输入硬列」必须覆盖 Dockerfile.core 显式 COPY 的 proto/buf 契约面。
# proto/** 不是 cmd/core 的 Go 包依赖闭包成员，但 Dockerfile.core 用它
# 生成 Go/TS 代码；纯 proto 变更若被判证空，o-core 镜像不重建不重启，
# 新 RPC/字段契约永不上产线。正确语义=纯 proto 构建输入变更时
# image_face_clean 返回非 0（不可证空）；修好本断言自然绿。
set -u
cd "$(dirname "$0")/../../.." || exit 2
[ -f scripts/image_face_lib.sh ] || { echo "assert: image_face_lib.sh 缺席"; exit 2; }

T=$(mktemp -d /tmp/audit-image-face-XXXXXX)
trap 'rm -rf "$T"' EXIT
mkdir -p "$T/r/scripts" "$T/r/cmd/core" "$T/r/proto/dashboardv1"
cp scripts/image_face_lib.sh "$T/r/scripts/image_face_lib.sh"
cat > "$T/r/go.mod" <<'EOF'
module o

go 1.24
EOF
cat > "$T/r/cmd/core/main.go" <<'EOF'
package main

func main() {}
EOF
cat > "$T/r/proto/dashboardv1/core.proto" <<'EOF'
syntax = "proto3";
package dashboardv1;
service DashboardService {}
EOF

git init -q -b master "$T/r" || exit 2
git -C "$T/r" config user.email audit@example.invalid
git -C "$T/r" config user.name audit
git -C "$T/r" add -A >/dev/null
git -C "$T/r" commit -qm base || exit 2
BASE=$(git -C "$T/r" rev-parse HEAD) || exit 2

cat >> "$T/r/proto/dashboardv1/core.proto" <<'EOF'
message AuditBuildInputProbe { string cursor = 1; }
EOF
git -C "$T/r" add proto/dashboardv1/core.proto >/dev/null
git -C "$T/r" commit -qm proto-contract-change || exit 2

(
	cd "$T/r" || exit 2
	# shellcheck disable=SC1091
	. scripts/image_face_lib.sh
	image_face_clean "$BASE"
)
rc=$?
if [ "$rc" = 0 ]; then
	echo "assert RED: 纯 proto/dashboardv1 契约变更被 image_face_clean 判证空——proto 是 Dockerfile.core 显式构建输入但不在 Go dep 闭包/硬列，镜像面会零重建零重启，RPC/字段契约变更不上产线"
	exit 1
fi

echo "assert GREEN: proto 契约构建输入变更判证内（image_face_clean rc=$rc）"
