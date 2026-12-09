#!/usr/bin/env bash
# 审计/部署管道 RED 锚（audit/1210-deploypipe）：o-core compose 已钦定
# healthcheck，部署后健康闸必须把 missing/none 当失败而非通过。「none」
# 不是健康态，是 Docker 没有 Health 配置的实证；接受 none=健康验证面
# 自身缺席时假绿。正确语义=deploy_image 与 landpipe 部署后对拍都只接受
# healthy（或显式红），修好本断言自然绿。
set -u
cd "$(dirname "$0")/../../.." || exit 2
for f in docker-compose.yml scripts/deploy_image.sh scripts/landpipe.sh; do
	[ -f "$f" ] || { echo "assert: $f 缺席"; exit 2; }
done

awk '/^  o-core:/{in_core=1} in_core && /healthcheck:/{found=1} in_core && /^  o-postgres:/{exit} END{exit found?0:1}' docker-compose.yml || {
	echo "assert: docker-compose.yml o-core healthcheck 缺席——前提变了，需重审本断言"
	exit 2
}

bad=0
if grep -n '\[ "\$st" = healthy \].*\[ "\$st" = none \]' scripts/deploy_image.sh >/dev/null; then
	echo "assert RED: deploy_image 健康闸把 none 当通过——o-core 有钦定 healthcheck，none=健康验证面缺失/compose未按预期重建，不是健康证据"
	bad=1
fi
if grep -nF '"$EXP|healthy"|"$EXP|none")' scripts/landpipe.sh >/dev/null; then
	echo "assert RED: landpipe 部署后 SG 对拍接受 \$EXP|none——镜像 tag 正确但健康闸缺席也记 deploy ok，部署假绿"
	bad=1
fi
[ "$bad" = 0 ] || exit 1

echo "assert GREEN: o-core healthcheck 在案，部署/验收双径均只认 healthy，none fail-closed"
