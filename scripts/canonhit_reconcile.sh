#!/usr/bin/env bash
# canonhit_reconcile.sh —— o-canonhit 常驻闭路 reconcile（工单O-99396）：
# 仓内正本 deploy/o-canonhit.{service,timer} → $HOME/.config/systemd/user
# 单向收敛+enable/start timer。治 unit-file-installed-never-enabled 坑
# 复发变体——resident_units 登记+deploy 件在仓而本机 systemd 零 unit
# （canon_hit_stat.sh 本体随 /opt/o git 树更新，无拷贝面，只收敛单元件）。
# deploy_watch 15min 拍调本件=落地后首装径，此后每拍幂等复核；
# timer 声明语义=应常驻 enabled，人工 disable=漂移由本件复正（同
# pipewatch/opstool reconcile 先例——登记面即期望面）。
# 测试缝：O_CH_DEPLOY_DIR/O_CH_SYSTEMD_DIR/O_CH_SYSTEMCTL/O_CH_DSN/
#   O_CH_LOCK/O_CH_ENV_FILE（systemd/psql 全可桩）。
set -euo pipefail
cd "$(dirname "$0")/.."
DEPLOY_DIR=${O_CH_DEPLOY_DIR:-deploy}
UNIT_DIR=${O_CH_SYSTEMD_DIR:-$HOME/.config/systemd/user}
SYSTEMCTL=${O_CH_SYSTEMCTL:-systemctl --user}
LOCK=${O_CH_LOCK:-/tmp/o-canonhit-reconcile.lock}
ENVF=${O_CH_ENV_FILE:-/opt/o-research/env}
DSN=${O_CH_DSN-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"' || true)} # tolerate: env缺席=DSN空,簿记段自跳过不翻物理reconcile；O_CH_DSN显式空=桩测禁写实库
SERVICE=o-canonhit.service
TIMER=o-canonhit.timer
say(){ echo "[canonhit] $*"; }

exec 9>"$LOCK" || { say "锁件开败 $LOCK"; exit 1; }
if ! flock -w 20 9; then
	say "reconcile锁忙——让位下拍"
	exit 0
fi

unit_changed=0
for un in "$SERVICE" "$TIMER"; do
	src="$DEPLOY_DIR/$un"
	[ -f "$src" ] || { say "单元源缺席 $src"; exit 1; }
	mkdir -p "$UNIT_DIR"
	if [ ! -f "$UNIT_DIR/$un" ] || ! cmp -s "$src" "$UNIT_DIR/$un"; then
		cp "$src" "$UNIT_DIR/$un.tmp"
		mv -f "$UNIT_DIR/$un.tmp" "$UNIT_DIR/$un"
		unit_changed=1
	fi
done
if [ "$unit_changed" = 1 ]; then
	$SYSTEMCTL daemon-reload >/dev/null 2>&1 || { say "daemon-reload 败"; exit 1; }
fi
if ! $SYSTEMCTL is-enabled "$TIMER" >/dev/null 2>&1; then
	$SYSTEMCTL enable "$TIMER" >/dev/null 2>&1 || { say "enable $TIMER 败"; exit 1; }
fi
timer_active=0
$SYSTEMCTL is-active "$TIMER" >/dev/null 2>&1 && timer_active=1
if [ "$unit_changed" = 1 ] && [ "$timer_active" = 1 ]; then
	$SYSTEMCTL restart "$TIMER" >/dev/null 2>&1 || { say "restart $TIMER 败"; exit 1; }
elif [ "$timer_active" != 1 ]; then
	$SYSTEMCTL start "$TIMER" >/dev/null 2>&1 || { say "start $TIMER 败"; exit 1; }
fi

if [ "$unit_changed" = 1 ]; then
	sha=$(git rev-parse --short=12 HEAD 2>/dev/null || echo '?')
	say "reconcile: unit（head=$sha）"
	if [ -n "$DSN" ]; then
		note="canonhit-sync:$sha rc=0 actions=unit——deploy/o-canonhit.* 单向覆 ~/.config/systemd/user+timer enable/start"
		psql "$DSN" -c "INSERT INTO ops_event(seat,event,ticket,note) VALUES('DEPLOY','部署','','$note')" >/dev/null 2>&1 \
			|| say "簿记写败（物理面已收敛，不翻 rc）"
	fi
else
	say "已一致——unit 零漂移"
fi
