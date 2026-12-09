#!/usr/bin/env bash
# venue_screen.sh —— venue_inst_new 机筛环拍壳（工单O-70890；o-vcscreen.timer 驱，
# 宿主 dev(models)——/opt/o 部署树+OKX公共面+DSN 账通道）
# 本体=venue_screen.py（同目录）——ExecStart 契约 scripts/*.sh 起，
# resident_units 定时脚本 payload 口径。
set -uo pipefail
exec python3 "$(dirname "$0")/venue_screen.py" "$@"
