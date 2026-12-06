#!/usr/bin/env bash
# pipewatch_reconcile.sh —— pipewatch 运行面 reconcile（工单O-70100）：
# 仓内正本 tools/pipewatch/pipewatch.py → 运行 artifact /opt/o-research/bin/
# pipewatch.py 单向拷贝；黑箱改运行位=下拍内容对拍覆回（禁 symlink 直读
# /opt/o——黑箱改经 symlink 会脏部署树且 ff 拒走，反成断部署）。同拍幂等
# 收敛 user systemd gen 单元与 tmux show 面；物理变更才簿记，稳态零刷屏。
# 测试缝：O_PW_SRC/O_PW_DST/O_PW_UNIT_SRC/O_PW_SYSTEMD_DIR/O_PW_SYSTEMCTL/
#   O_PW_TMUX/O_PW_DSN/REPORT_ENV_FILE（systemd/tmux/psql 全可桩）。
set -euo pipefail
cd "$(dirname "$0")/.."
SRC=${O_PW_SRC:-tools/pipewatch/pipewatch.py}
DST=${O_PW_DST:-/opt/o-research/bin/pipewatch.py}
UNIT_SRC=${O_PW_UNIT_SRC:-deploy/o-pipewatch.service}
UNIT=o-pipewatch.service
UNIT_DIR=${O_PW_SYSTEMD_DIR:-$HOME/.config/systemd/user}
SYSTEMCTL=${O_PW_SYSTEMCTL:-systemctl --user}
TMUX_BIN=${O_PW_TMUX:-tmux}
tmuxdo(){ env -u TMUX "$TMUX_BIN" "$@"; } # tmux 标准 env 名禁占用——内层发起须剥 TMUX 防嵌套/server分裂
ENVF=${REPORT_ENV_FILE:-/opt/o-research/env}
DSN=${O_PW_DSN-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"' || true)} # tolerate: env缺席=DSN空,簿记段自跳过不翻物理reconcile；O_PW_DSN显式空=桩测禁写实库
say(){ echo "[pipewatch] $*"; }

[ -f "$SRC" ] || { say "正本缺席 $SRC"; exit 1; }
python3 - "$SRC" <<'PY'
import sys
p=sys.argv[1]
compile(open(p,'rb').read(),p,'exec')
PY

actions=""
copy_if_diff(){ # $1=src $2=dst $3=tag → rc0；变更时全局 actions 追加
	local src="$1" dst="$2" tag="$3" tmp
	if [ -f "$dst" ] && cmp -s "$src" "$dst"; then return 0; fi
	mkdir -p "$(dirname "$dst")"
	tmp=$(mktemp "${dst}.tmp.XXXXXX")
	cat "$src" > "$tmp"
	chmod --reference="$src" "$tmp" 2>/dev/null || chmod 0644 "$tmp"
	mv -f "$tmp" "$dst"
	actions="${actions}${tag} "
}

copy_if_diff "$SRC" "$DST" runtime
unit_changed=0
if [ -f "$UNIT_SRC" ]; then
	mkdir -p "$UNIT_DIR"
	if [ ! -f "$UNIT_DIR/$UNIT" ] || ! cmp -s "$UNIT_SRC" "$UNIT_DIR/$UNIT"; then
		cp "$UNIT_SRC" "$UNIT_DIR/$UNIT.tmp"
		mv -f "$UNIT_DIR/$UNIT.tmp" "$UNIT_DIR/$UNIT"
		unit_changed=1
		actions="${actions}unit "
		$SYSTEMCTL daemon-reload >/dev/null 2>&1 || { say "daemon-reload 败"; exit 1; }
	fi
else
	say "单元源缺席 $UNIT_SRC"; exit 1
fi

if ! $SYSTEMCTL is-enabled "$UNIT" >/dev/null 2>&1; then
	$SYSTEMCTL enable "$UNIT" >/dev/null 2>&1 || { say "enable $UNIT 败"; exit 1; }
	actions="${actions}enable "
fi
if [ "$unit_changed" = 1 ] && $SYSTEMCTL is-active "$UNIT" >/dev/null 2>&1; then
	$SYSTEMCTL restart "$UNIT" >/dev/null 2>&1 || { say "restart $UNIT 败"; exit 1; }
	actions="${actions}restart "
elif ! $SYSTEMCTL is-active "$UNIT" >/dev/null 2>&1; then
	# 旧 ad-hoc gen 迁移：先灭同径散件再交 systemd——双 gen 同写状态文件=帧面竞态。
	if pgrep -f 'pipewatch[.]py gen' >/dev/null 2>&1; then
		pkill -f 'pipewatch[.]py gen' 2>/dev/null || true # tolerate: 竞态自尽/权限 mismatch=下句pgrep复判,真未清仍fail-closed
		sleep 1
		pgrep -f 'pipewatch[.]py gen' >/dev/null 2>&1 && { say "旧 ad-hoc gen 未清——拒起双源"; exit 1; }
		actions="${actions}migrate-adhoc "
	fi
	$SYSTEMCTL start "$UNIT" >/dev/null 2>&1 || { say "start $UNIT 败"; exit 1; }
	actions="${actions}start "
fi

if ! tmuxdo has-session -t pipe 2>/dev/null; then
	if tmuxdo new-session -d -s pipe -x 220 -y 50 "/usr/bin/python3 $DST show" 2>/dev/null; then
		actions="${actions}show "
	elif ! tmuxdo has-session -t pipe 2>/dev/null; then
		say "tmux pipe 重造败"; exit 1
	fi
fi

if [ -n "$actions" ]; then
	sha=$(git rev-parse --short=12 HEAD 2>/dev/null || echo '?')
	say "reconcile: $actions（head=$sha）"
	if [ -n "$DSN" ]; then
		note="pipewatch-sync:$sha rc=0 actions=$(printf '%s' "$actions" | sed 's/ /,/g;s/,$//')——仓内正本单向覆运行artifact,黑箱改运行位已被覆盖"
		psql "$DSN" -c "INSERT INTO ops_event(seat,event,ticket,note) VALUES('DEPLOY','部署','','$note')" >/dev/null 2>&1 \
			|| say "簿记写败（物理面已收敛，不翻 rc）"
	fi
else
	say "已一致——runtime/unit/gen/show 零漂移"
fi
