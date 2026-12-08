#!/usr/bin/env bash
# bill_recon.sh —— O-70820 账实核销环·日级对账探壳（SG cron 日拍）：
# o-core:latest 镜像内 /bin/billrecon——fin_venue_bill 未投影源行
# 重投影核销+日报落账；二进制随部署 sha 零漂移（simdrill_matrix 同构）。
# 用法：crontab `40 4 * * * /opt/o/scripts/bill_recon.sh >> /var/log/o-billrecon.log 2>&1`
set -uo pipefail
IMG="${BILLRECON_IMG:-o-core:latest}"
DSN="${DB_DSN:-postgres://o:o@127.0.0.1:15433/o?sslmode=disable}"
# --entrypoint 必给——镜像 ENTRYPOINT=/bin/core（exec 形），
# 裸 docker run img /bin/billrecon 会被拼成「/bin/core /bin/billrecon」。
exec docker run --rm --network host --entrypoint /bin/billrecon \
	-e "DB_DSN=$DSN" "$IMG"
