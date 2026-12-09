#!/usr/bin/env bash
# esc_auto_file.sh —— 机器升件自动立案环拍壳（工单O-70870；o-escfile.timer 驱，
# 宿主 dev(models)——/opt/o 部署树+ssh/DSN 账通道）
# 本体=esc_auto_file.py（同目录）——ExecStart 契约 scripts/*.sh 起，
# resident_units 定时脚本 payload 口径。
set -uo pipefail
exec python3 "$(dirname "$0")/esc_auto_file.py" "$@"
