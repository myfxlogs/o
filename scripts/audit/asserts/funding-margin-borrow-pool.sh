#!/usr/bin/env bash
# funding-margin-borrow-pool.sh —— 审计/评估枚举 RED：
# funding margin-short 评估臂在 PG-md 研究主池运行，却把 md_margin_borrow
# （migrations/domain.tsv=fin，正本在 SG fin/O-core 采集面）当本池表直读。
# 正确语义二选一：①借币证据表归 bridge/md 正本或投影，研究主池可读；
# ②Runner 显式挂 fin 读池并以 fin 池读取。任一修复落地后本断言自然 GREEN。
set -u
cd "$(git rev-parse --show-toplevel)"
dom=$(awk '$1=="md_margin_borrow" {print $2}' migrations/domain.tsv | head -1)
if [ "$dom" != "fin" ]; then
  echo "GREEN: md_margin_borrow 域=${dom:-absent}——研究主池可读域或已迁正本"
  exit 0
fi
# 精确对拍「md_margin_borrow 查询本身」是否经 r.pool——同文件 spotPx
# 读 md_mark_index/md_ticks 仍应合法使用研究主池，宽 grep 会把正修误判红。
bad=$(python3 - <<'PY'
import re
s = open('internal/research/funding/borrowquote.go', encoding='utf-8').read()
print(1 if re.search(r'r\.pool\.QueryRow\s*\([^`]*`[^`]*md_margin_borrow', s, re.S) else 0)
PY
) || { echo "RED: 审计断言自身读败" >&2; exit 2; }
if [ "$bad" = 1 ]; then
  echo "RED: md_margin_borrow 域=fin（SG正本）而 funding/borrowquote.go 仍经 r.pool（PG-md研究主池）直读——生产 PG-md relation absent，margin-short 借币证据结构性失明" >&2
  exit 1
fi
# 伴生授权洞：跨池接对但 review_rw 无 SELECT 仍 permission denied。
# 本断言离线形态只能钉迁移链授权事实；实库 has_table_privilege 对拍归处置证词。
if ! grep -Eq 'GRANT[[:space:]]+SELECT[[:space:]]+ON[[:space:]]+md_margin_borrow[[:space:]]+TO[[:space:]]+review_rw' migrations/fin_*.sql 2>/dev/null; then
  echo "RED洞②: md_margin_borrow 迁移链缺 review_rw SELECT 授权——o-research FIN_PG_DSN=review_rw 跨池接对仍 permission denied" >&2
  exit 1
fi
echo "GREEN: 借币证据经 fin 池读取且 review_rw 授权在迁移链"
