#!/usr/bin/env bash
# docker_prune.sh —— O-70250 buildkit cache 治理闭路本体（o-docker-prune.timer
# 每小时驱 + deploy_image 尾步共用——单一 prune 政策源）。
#
# 病灶（2026-12-06 实证）：build cache 3 天积 122G（日增~40G）——deploy_image
# 尾步 until=72h 窗=3 天日增量直存，值守席手动清释 111G 但无定期化=必复发。
# 根修两面：①Dockerfile 层序/缓存挂载（层命中可修面）②本件=大小封顶剪枝
# ——`--max-used-space` LRU 逐出最冷记录，热层（工具链/npm ci）跨构建保活，
# 不用 until 年龄窗误剪热层。
#
# 边界（工单 ban 钉死）：只剪 build cache——禁 volumes/镜像本体/容器；
# 在跑构建持有的 cache 记录 buildkit 引用计数保护天然不逐（不误清在跑构建）。
# 幂等可重入；flock 单飞；有回收落簿记行（seat=自我 event=处置 纯账）。
set -uo pipefail

DOCKER="${O_DP_DOCKER:-docker}"
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN="${O_DP_DSN:-${FIN_PG_DSN:-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')}}"
PSQL="${O_DP_PSQL:-psql}"
CAP="${O_DP_CAP:-30gb}"   # 封顶窗载明：日增~40G→30G≈18h 产量，450G 盘占比<7%
DRY="${O_DP_DRY:-0}"
LOCK="${O_DP_LOCK:-/tmp/o-docker-prune.lock}"

say() { echo "[docker-prune] $*"; }
sqlq() { printf '%s' "$1" | sed "s/'/''/g"; } # tolerate: sed 恒 rc0——纯转义器非闸
fact() { # $1=note ——簿记行 seat=自我 event=处置（无工单#=act NULL 纯账）
	local n; n=$(sqlq "$1")
	[ -n "$DSN" ] || { say "（无DSN——簿记行未落账）$1"; return 0; }
	"$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('自我','处置','','docker清场：$n')" >/dev/null 2>&1 \
		|| say "簿记行写败（不阻断）——$1" # tolerate: 写败下拍补，主径不依账
}

[ "${O_DP_DRY:-0}" = 1 ] && { say "DRY=1——只验不剪"; }

# 单飞（flock 独立文件——timer 拍与 deploy 尾步并发不叠剪）。
exec 9>"$LOCK" 2>/dev/null || { say "锁文件不可开——让位本拍"; exit 0; } # tolerate: /tmp 满等极端=下拍再试
flock -n 9 || { say "前拍在途——让位"; exit 0; }

if [ "$DRY" = 1 ]; then
	say "DRY：将跑 docker builder prune -af --max-used-space=$CAP"
	exit 0
fi

OUT=$("$DOCKER" builder prune -af --max-used-space="$CAP" 2>&1) # tolerate: prune 败=记 stderr 让位不阻部署链
RC=$?
if [ $RC -ne 0 ]; then
	say "builder prune 败 rc=$RC——$OUT" >&2
	exit 1
fi

# 解析回收量——buildx 新版输出「Total:\t0B」，旧版「Total reclaimed space: X」，
# 双形都取 Total 行尾尺寸段；零回收不落账防刷屏。
RECLAIM=$(printf '%s\n' "$OUT" | grep -E 'Total' | tail -1 | grep -oE '[0-9.]+[A-Za-z]+' | tail -1)
if [ -n "$RECLAIM" ] && [ "$RECLAIM" != "0B" ]; then
	say "回收 $RECLAIM（cap=$CAP）"
	fact "builder cache 回收=$RECLAIM cap=$CAP（--max-used-space LRU 封顶，O-70250）"
else
	say "零回收（cache 在 cap 内或本已净）"
fi
exit 0
