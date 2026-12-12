#!/usr/bin/env bash
# pipewatch_reconcile.sh —— pipewatch 运行面 reconcile（工单O-70100/O-70160）：
# 仓内正本 tools/pipewatch/pipewatch.py → 运行 artifact /opt/o-research/bin/
# pipewatch.py 单向拷贝；黑箱改运行位=下拍内容对拍覆回（禁 symlink 直读
# /opt/o——黑箱改经 symlink 会脏部署树且 ff 拒走，反成断部署）。同拍幂等
# 收敛 user systemd gen 单元与 tmux show 面；物理变更才簿记，稳态零刷屏。
# O-70160：本件兼作 pipewatchdog 拍本体——o-pipewatchdog.timer 1min 调
# 本件；gen 死/缺席=systemd 拉起，gen 活但状态文件陈=restart，tmux show
# 缺失或命令漂移=重造/respawn。旧 /opt/o-research/bin/pipeup.sh+
# pipewatchdog.sh 黑箱 loop 退役（watchdog 自身也必须被 scheduler 管）。
# 测试缝：O_PW_SRC/O_PW_DST/O_PW_UNIT_SRC/O_PW_SYSTEMD_DIR/O_PW_SYSTEMCTL/
#   O_PW_TMUX/O_PW_DSN/O_PW_STATUS_FILE/O_PW_STALE_S/O_PW_LOCK/
#   O_PW_DOG_UNIT_SRC/O_PW_DOG_TIMER_SRC/O_PW_PIPEUP_SRC/O_PW_PIPEUP_DST/
#   O_PW_DOGSH_SRC/O_PW_DOGSH_DST/REPORT_ENV_FILE（systemd/tmux/psql 全可桩）。
set -euo pipefail
cd "$(dirname "$0")/.."
SRC=${O_PW_SRC:-tools/pipewatch/pipewatch.py}
DST=${O_PW_DST:-/opt/o-research/bin/pipewatch.py}
PIPEUP_SRC=${O_PW_PIPEUP_SRC:-tools/pipewatch/pipeup.sh}
PIPEUP_DST=${O_PW_PIPEUP_DST:-/opt/o-research/bin/pipeup.sh}
DOGSH_SRC=${O_PW_DOGSH_SRC:-tools/pipewatch/pipewatchdog.sh}
DOGSH_DST=${O_PW_DOGSH_DST:-/opt/o-research/bin/pipewatchdog.sh}
UNIT_SRC=${O_PW_UNIT_SRC:-deploy/o-pipewatch.service}
DOG_UNIT_SRC=${O_PW_DOG_UNIT_SRC:-deploy/o-pipewatchdog.service}
DOG_TIMER_SRC=${O_PW_DOG_TIMER_SRC:-deploy/o-pipewatchdog.timer}
UNIT=o-pipewatch.service
DOG_UNIT=o-pipewatchdog.service
DOG_TIMER=o-pipewatchdog.timer
UNIT_DIR=${O_PW_SYSTEMD_DIR:-$HOME/.config/systemd/user}
SYSTEMCTL=${O_PW_SYSTEMCTL:-systemctl --user}
TMUX_BIN=${O_PW_TMUX:-tmux}
tmuxdo(){ env -u TMUX "$TMUX_BIN" "$@" 9>&-; } # tmux 标准 env 名禁占用——剥TMUX防server分裂；且关flock fd9防tmux server继承后永久持锁
STATUS_FILE=${O_PW_STATUS_FILE:-/tmp/pipeline-status.txt}
STALE_S=${O_PW_STALE_S:-180}
case "$STALE_S" in ''|*[!0-9]*) STALE_S=180;; esac
LOCK=${O_PW_LOCK:-/tmp/o-pipewatch-reconcile.lock}
ENVF=${REPORT_ENV_FILE:-/opt/o-research/env}
DSN=${O_PW_DSN-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"' || true)} # tolerate: env缺席=DSN空,簿记段自跳过不翻物理reconcile；O_PW_DSN显式空=桩测禁写实库
say(){ echo "[pipewatch] $*"; }

exec 9>"$LOCK" || { say "锁件开败 $LOCK"; exit 1; }
if ! flock -w 20 9; then
	say "reconcile锁忙——让位下拍"
	exit 0
fi

[ -f "$SRC" ] || { say "正本缺席 $SRC"; exit 1; }
python3 - "$SRC" <<'PY'
import sys
p=sys.argv[1]
compile(open(p,'rb').read(),p,'exec')
PY

actions=""
copy_if_diff(){ # $1=src $2=dst $3=tag → rc0；变更时全局 actions 追加
	local src="$1" dst="$2" tag="$3" tmp
	if [ -f "$dst" ] && cmp -s "$src" "$dst"; then
		# O-105827 exec位漂臂（同 opstool_reconcile）：内容同≠mode同
		# 不归位=dst 永续坏模；exec位对拍不一致落重拷径
		if [ -x "$src" ] && [ -x "$dst" ]; then return 0; fi
		if [ ! -x "$src" ] && [ ! -x "$dst" ]; then return 0; fi
	fi
	mkdir -p "$(dirname "$dst")"
	tmp=$(mktemp "${dst}.tmp.XXXXXX")
	cat "$src" > "$tmp"
	chmod --reference="$src" "$tmp" 2>/dev/null || { rm -f "$tmp"; echo "[pipewatch] chmod reference 败 $src" >&2; exit 1; }
	mv -f "$tmp" "$dst"
	actions="${actions}${tag} "
}

copy_if_diff "$SRC" "$DST" runtime
copy_if_diff "$PIPEUP_SRC" "$PIPEUP_DST" pipeup-shim
copy_if_diff "$DOGSH_SRC" "$DOGSH_DST" watchdog-shim

# 旧常驻 loop 清尸：覆盖 shim 只治文件面；已在内存中跑的 exec -a pipewatchdog
# 循环仍会继续按旧逻辑重启 gen/show。argv 实探形="pipewatchdog -c ..."——
# 精确锚定，禁泛配 pipewatchdog（会误杀手工shim/取证命令自身）。
if pgrep -f '^pipewatchdog -c ' >/dev/null 2>&1; then
	pkill -f '^pipewatchdog -c ' 2>/dev/null || true # tolerate: 竞态自尽/权限mismatch=下句pgrep复判,真未清fail-closed
	sleep 1
	pgrep -f '^pipewatchdog -c ' >/dev/null 2>&1 && { say "旧 pipewatchdog loop 未清——拒留双 watchdog"; exit 1; }
	actions="${actions}legacy-dog-killed "
fi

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

# dog service/timer 同拍装机闭路：unit 入仓不等于启用（unit-file-installed-
# never-enabled 案）。service=oneshot 不需 restart；timer 变更须 restart
# 排程面，未 enable/active 则 enable+start。deploywatch 15min 调本件，
# 故新单元首装最长滞后一拍；装后 dog timer 1min 自走。
dog_changed=0
for pair in "$DOG_UNIT_SRC:$DOG_UNIT" "$DOG_TIMER_SRC:$DOG_TIMER"; do
	src=${pair%%:*}; un=${pair#*:}
	[ -f "$src" ] || { say "dog单元源缺席 $src"; exit 1; }
	if [ ! -f "$UNIT_DIR/$un" ] || ! cmp -s "$src" "$UNIT_DIR/$un"; then
		cp "$src" "$UNIT_DIR/$un.tmp"
		mv -f "$UNIT_DIR/$un.tmp" "$UNIT_DIR/$un"
		dog_changed=1
		actions="${actions}dogunit "
	fi
done
if [ "$dog_changed" = 1 ]; then
	$SYSTEMCTL daemon-reload >/dev/null 2>&1 || { say "dog daemon-reload 败"; exit 1; }
fi
if ! $SYSTEMCTL is-enabled "$DOG_TIMER" >/dev/null 2>&1; then
	$SYSTEMCTL enable "$DOG_TIMER" >/dev/null 2>&1 || { say "enable $DOG_TIMER 败"; exit 1; }
	actions="${actions}dog-enable "
fi
dog_active=0
$SYSTEMCTL is-active "$DOG_TIMER" >/dev/null 2>&1 && dog_active=1
if [ "$dog_changed" = 1 ] && [ "$dog_active" = 1 ]; then
	$SYSTEMCTL restart "$DOG_TIMER" >/dev/null 2>&1 || { say "restart $DOG_TIMER 败"; exit 1; }
	actions="${actions}dog-restart "
elif [ "$dog_active" != 1 ]; then
	$SYSTEMCTL start "$DOG_TIMER" >/dev/null 2>&1 || { say "start $DOG_TIMER 败"; exit 1; }
	actions="${actions}dog-start "
fi

if ! $SYSTEMCTL is-enabled "$UNIT" >/dev/null 2>&1; then
	$SYSTEMCTL enable "$UNIT" >/dev/null 2>&1 || { say "enable $UNIT 败"; exit 1; }
	actions="${actions}enable "
fi
was_active=0
$SYSTEMCTL is-active "$UNIT" >/dev/null 2>&1 && was_active=1
if [ "$unit_changed" = 1 ] && [ "$was_active" = 1 ]; then
	$SYSTEMCTL restart "$UNIT" >/dev/null 2>&1 || { say "restart $UNIT 败"; exit 1; }
	actions="${actions}restart "
elif [ "$was_active" != 1 ]; then
	# 旧 ad-hoc gen 迁移：先灭同径散件再交 systemd——双 gen 同写状态文件=帧面竞态。
	if pgrep -f 'pipewatch[.]py gen' >/dev/null 2>&1; then
		pkill -f 'pipewatch[.]py gen' 2>/dev/null || true # tolerate: 竞态自尽/权限 mismatch=下句pgrep复判,真未清仍fail-closed
		sleep 1
		pgrep -f 'pipewatch[.]py gen' >/dev/null 2>&1 && { say "旧 ad-hoc gen 未清——拒起双源"; exit 1; }
		actions="${actions}migrate-adhoc "
	fi
	$SYSTEMCTL start "$UNIT" >/dev/null 2>&1 || { say "start $UNIT 败"; exit 1; }
	actions="${actions}start "
elif [ "$unit_changed" != 1 ]; then
	# watchdog 面：gen active 不代表会写帧——活但状态文件陈=僵尸，restart。
	# 本拍刚 start/restart 的不查（冷启动宽限）；缺席文件同 stale 判。
	mt=$(stat -c %Y "$STATUS_FILE" 2>/dev/null || echo 0)
	now=$(date +%s)
	age=$((now-mt))
	if [ "$mt" = 0 ] || [ "$age" -gt "$STALE_S" ]; then
		$SYSTEMCTL restart "$UNIT" >/dev/null 2>&1 || { say "stale restart $UNIT 败"; exit 1; }
		actions="${actions}restart-stale "
	fi
fi

showcmd="/usr/bin/python3 $DST show"
if ! tmuxdo has-session -t pipe 2>/dev/null; then
	if tmuxdo new-session -d -s pipe -x 220 -y 50 "$showcmd" 2>/dev/null; then
		actions="${actions}show "
	elif ! tmuxdo has-session -t pipe 2>/dev/null; then
		say "tmux pipe 重造败"; exit 1
	fi
else
	# show 存在≠正确：旧 pipeup 以 python3 拉起、黑箱改径、错 artifact 都会留
	# 「有 session」假绿。start_command 只认 pipewatch.py show 指同一 DST；
	# python3 与 /usr/bin/python3 皆合法（当前tmux实态两形并存），其余 respawn。
	pane_cmd=$(tmuxdo list-panes -t pipe -F '#{pane_start_command}' 2>/dev/null | head -1 || true) # tolerate: has-session后list竞态败=空命令→下行respawn显式成败自报，不静默
	# tmux 对含空格 start_command 返 shell 引号形（实探 "sleep 60"）——比较前剥外层引号，
	# 否则正解也会被误判漂移而每分钟 respawn。
	pane_cmd=${pane_cmd#\"}; pane_cmd=${pane_cmd%\"}
	pane_cmd=${pane_cmd#\'}; pane_cmd=${pane_cmd%\'}
	case "$pane_cmd" in
		"python3 $DST show"|"$showcmd") ;;
		*)
			if tmuxdo respawn-pane -t pipe:0.0 -k "$showcmd" 2>/dev/null; then
				actions="${actions}show-respawn "
			else
				say "tmux pipe 命令漂移但 respawn 败（pane=${pane_cmd:-?}）"; exit 1
			fi;;
	esac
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
