#!/usr/bin/env bash
# image_face_lib.sh —— o-core 镜像面谱系证空判公共件（工单O-70730
# 部署分级根修抽库——deploy_watch 滞差判与 deploy_image 出处闸后
# 共用同一判式，抽库防双写漂同 arm_faces_lib 先例）。
# 判式（对拍 deploy_oci arm_provably_clean 先例）：diff base..HEAD
# 全件在 `go list -deps ./cmd/core` 实算依赖闭包∪构建输入硬列之外
# =o-core 二进制运行行为不可变→镜像面可证空零重启；不可证空方向
# 保守照换（半截闭包/基线缺/谱系岔=fail-closed 照部署）。
# 用法：source scripts/image_face_lib.sh 后调 image_face_clean <base>
# （rc=0=证空可跳镜像；在 repo 根目录语境下跑——git diff/go list 均
# 取 CWD 树）。deployed_core_sha <dsn> 取最近 o-core rc=0 部署账 sha。

# image_dep_clean <repo相对路径> <dep包径集> → rc0=该件在 core 依赖闭包外
image_dep_clean() {
	local p="$1" dirs="$2" d
	while IFS= read -r d; do
		[ -n "$d" ] || continue
		case "$p" in "$d"/*|"$d") return 1;; esac
	done <<< "$dirs"
	return 0
}

# image_face_build_input_p <repo相对路径> → rc0=构建输入硬列命中。
# 本函数=o-core 镜像非 Go 构建输入唯一清单（升件#99974）——
# proto/** 与 buf.yaml/buf.gen*.yaml 是 Dockerfile.core 显式 COPY+
# buf generate 输入；新增同族输入只准改此单源，禁在调用面另抄。
image_face_build_input_p() {
	case "$1" in
		go.mod|go.sum|Dockerfile*|docker-compose*|.dockerignore|proto/*|buf.yaml|buf.gen*.yaml) return 0;;
	esac
	return 1
}

# image_face_clean <deployed基线sha> → rc0=diff 全件证外（镜像面可跳零重启）
image_face_clean() {
	local base="$1" files dirs p
	[ -n "$base" ] || return 1 # 基线缺（首部署）=不可证空照换
	git merge-base --is-ancestor "$base" HEAD 2>/dev/null || return 1 # 非祖先=谱系岔不可证空
	files=$(git diff --name-only "$base" HEAD 2>/dev/null) || return 1
	[ -n "$files" ] || return 1 # 空 diff 不应至此——不可证空
	local raw
	raw=$(go list -f '{{.ImportPath}}' -deps ./cmd/core 2>/dev/null) || return 1 # go list 败=闭包不完整→不可证空照换（半截闭包=假证空源）
	dirs=$(printf '%s\n' "$raw" | sed -n 's|^o/||p')
	[ -n "$dirs" ] || return 1 # go 面缺/空=不可证空照换
	printf '%s\n' "$dirs" | grep -qx 'cmd/core' || return 1 # 闭包不含主件自体=实算面失真不可证空
	while IFS= read -r p; do
		[ -n "$p" ] || continue
		p=${p##* -> } # rename 形取新名
		image_face_build_input_p "$p" && return 1 # 构建输入硬列命中——碰即不证空
		image_dep_clean "$p" "$dirs" || return 1
	done <<< "$files"
	return 0
}

# deployed_core_sha <dsn> → 最近 o-core rc=0 部署账 sha（deploy_watch
# DEPLOYED 同判据——T-13283 行类滤先：deploy-oci 臂行同 seat/event 无
# o-core: 标记，取最新行后 extract 必空=假滞差多余部署）。DSN 缺/查败
# =空串（调用面按「基线缺=不可证空照换」fail-closed）。
deployed_core_sha() {
	local dsn="${1:-}"
	[ -n "$dsn" ] || return 0
	timeout 15 psql "$dsn" -qAt -c "SELECT (regexp_match(note,'o-core:([0-9a-f]+)'))[1] FROM ops_event WHERE seat='DEPLOY' AND event='部署' AND note LIKE '%rc=0%' AND note LIKE '%o-core:%' ORDER BY id DESC LIMIT 1" 2>/dev/null || true # tolerate: 查败=空——调用面按基线缺照换（漏判方向为多部署非漏部署）
}
