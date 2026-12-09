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
if grep -q 'md_margin_borrow' internal/research/funding/borrowquote.go && grep -q 'r\.pool\.QueryRow' internal/research/funding/borrowquote.go; then
  echo "RED: md_margin_borrow 域=fin（SG正本）而 funding/borrowquote.go 仍经 r.pool（PG-md研究主池）直读——生产 PG-md relation absent，margin-short 借币证据结构性失明" >&2
  exit 1
fi
echo "GREEN: 借币证据读取不再经研究主池直连 fin 域表"
