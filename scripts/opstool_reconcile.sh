#!/usr/bin/env bash
# opstool_reconcile.sh —— 总工办脚本族运行面 reconcile（工单O-70950）：
# 仓内正本 tools/opstool/*.sh → 运行 artifact /opt/o-research/bin/<同名>
# 单向拷贝；黑箱改运行位=下拍内容对拍覆回（禁 symlink 直读 /opt/o——
# 同 pipewatch_reconcile 注释先例：黑箱改经 symlink 会脏部署树且 ff 拒走）。
# 治 O-70940 #97569 blob-hash 冒 commit / O-70930 master 产线锚收口根因：
# 仓外工件无可审 commit——正本入仓后收口 sha 恒有义。
# 自举：首跑顺带把 deploy/o-opstool-reconcile.{service,timer} 装进
# $HOME/.config/systemd/user 并 enable+start timer——deploy_watch 15min 拍
# 调本件=落地后首装径（仓缺件=旧树兼容空转，同 pipewatch 挂点先例），
# 此后 o-opstool-reconcile.timer 1min 自走。
# O-99770：单元对清单化——o-cto-dispatch.{service,timer}（CTO supervisor
#   判定拍壳）同径收敛；可选对旧树缺席=跳过（必需对缺席仍 exit 1）。
# 测试缝：O_OT_SRC_DIR/O_OT_DST_DIR/O_OT_DEPLOY_DIR/O_OT_SYSTEMD_DIR/
#   O_OT_SYSTEMCTL/O_OT_DSN/O_OT_LOCK/O_OT_ENV_FILE（systemd/psql 全可桩）。
set -euo pipefail
cd "$(dirname "$0")/.."
SRCDIR=${O_OT_SRC_DIR:-tools/opstool}
DSTDUR=${O_OT_DST_DIR:-/opt/o-research/bin}
DEPLOY_DIR=${O_OT_DEPLOY_DIR:-deploy}
UNIT_DIR=${O_OT_SYSTEMD_DIR:-$HOME/.config/systemd/user}
SYSTEMCTL=${O_OT_SYSTEMCTL:-systemctl --user}
LOCK=${O_OT_LOCK:-/tmp/o-opstool-reconcile.lock}
ENVF=${O_OT_ENV_FILE:-/opt/o-research/env}
DSN=${O_OT_DSN-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"' || true)} # tolerate: env缺席=DSN空,簿记段自跳过不翻物理reconcile；O_OT_DSN显式空=桩测禁写实库
say(){ echo "[opstool] $*"; }

exec 9>"$LOCK" || { say "锁件开败 $LOCK"; exit 1; }
if ! flock -w 20 9; then
	say "reconcile锁忙——让位下拍"
	exit 0
fi

[ -d "$SRCDIR" ] || { say "正本目录缺席 $SRCDIR"; exit 1; }
shopt -s nullglob
SRCFILES=("$SRCDIR"/*.sh)
[ "${#SRCFILES[@]}" -gt 0 ] || { say "正本目录无 *.sh 件 $SRCDIR"; exit 1; }

# 语法闸先行：任一正本 bash -n 败=全件不拷（半部署=运行面混血版本）。
for f in "${SRCFILES[@]}"; do
	bash -n "$f" || { say "正本语法闸拒 $f"; exit 1; }
done

actions=""
copy_if_diff(){ # $1=src $2=dst → rc0；变更时全局 actions 追加 tag=basename
	local src="$1" dst="$2" tmp
	if [ -f "$dst" ] && cmp -s "$src" "$dst"; then
		# O-105827 exec位漂臂：内容同≠mode同——src 644→755 同文不拷则
		# dst 永续坏模（cto_supervisor 203/EXEC 实证）；exec位对拍不
		# 一致落重拷径，chmod --reference 顺带归位
		if [ -x "$src" ] && [ -x "$dst" ]; then return 0; fi
		if [ ! -x "$src" ] && [ ! -x "$dst" ]; then return 0; fi
	fi
	mkdir -p "$(dirname "$dst")"
	tmp=$(mktemp "${dst}.tmp.XXXXXX")
	cat "$src" > "$tmp"
	chmod --reference="$src" "$tmp" 2>/dev/null || { rm -f "$tmp"; say "chmod reference 败 $src"; exit 1; }
	mv -f "$tmp" "$dst"
	actions="${actions}$(basename "$src") "
}

for f in "${SRCFILES[@]}"; do
	copy_if_diff "$f" "$DSTDUR/$(basename "$f")"
done

# ── reconcile 拍壳单元自举（同 pipewatch 件内装机闭路：unit 入仓不等于
# 启用；变更须 daemon-reload+timer restart 排程面，未 enable/active 则
# enable+start。service=oneshot 不需 restart）──
# O-99770：单元对清单化——o-opstool-reconcile=必需件（源缺席 exit 1，
#   reconcile 自身生命线不容缺）；o-cto-dispatch/o-escfile=可选件（旧树
#   deploy/ 尚无本对件=整对跳过不翻 reconcile——部署树未含=本票未落地）。
# O-99960：o-escfile 入册——O-70870 落地后单元对零安装静默死亡实证
#   （立案环 12-09 01:47 后零拍，unit 文件在 deploy/ 但 systemd 面从未
#   装机；reconcile 收养=落地后下拍自举+停摆自愈，unit_watch 注册表
#   另案登记差分）。
unit_changed=0; timers_seen=""; changed_timers=""
for ub in o-opstool-reconcile o-cto-dispatch o-escfile; do
	pair_ok=1; pair_chg=0
	for un in "$ub.service" "$ub.timer"; do
		[ -f "$DEPLOY_DIR/$un" ] || pair_ok=0
	done
	if [ "$pair_ok" != 1 ]; then
		[ "$ub" = "o-opstool-reconcile" ] && { say "单元源缺席 $DEPLOY_DIR/$ub.*"; exit 1; }
		continue
	fi
	for un in "$ub.service" "$ub.timer"; do
		src="$DEPLOY_DIR/$un"
		mkdir -p "$UNIT_DIR"
		if [ ! -f "$UNIT_DIR/$un" ] || ! cmp -s "$src" "$UNIT_DIR/$un"; then
			cp "$src" "$UNIT_DIR/$un.tmp"
			mv -f "$UNIT_DIR/$un.tmp" "$UNIT_DIR/$un"
			unit_changed=1; pair_chg=1
			actions="${actions}unit "
		fi
	done
	[ "$pair_chg" = 1 ] && changed_timers="$changed_timers $ub.timer"
	timers_seen="$timers_seen $ub.timer"
done
if [ "$unit_changed" = 1 ]; then
	$SYSTEMCTL daemon-reload >/dev/null 2>&1 || { say "daemon-reload 败"; exit 1; }
fi
for TIMER in $timers_seen; do
	if ! $SYSTEMCTL is-enabled "$TIMER" >/dev/null 2>&1; then
		$SYSTEMCTL enable "$TIMER" >/dev/null 2>&1 || { say "enable $TIMER 败"; exit 1; }
		actions="${actions}timer-enable "
	fi
	timer_active=0
	$SYSTEMCTL is-active "$TIMER" >/dev/null 2>&1 && timer_active=1
	case " $changed_timers " in
		*" $TIMER "*)
			if [ "$timer_active" = 1 ]; then
				$SYSTEMCTL restart "$TIMER" >/dev/null 2>&1 || { say "restart $TIMER 败"; exit 1; }
				actions="${actions}timer-restart "
			else
				$SYSTEMCTL start "$TIMER" >/dev/null 2>&1 || { say "start $TIMER 败"; exit 1; }
				actions="${actions}timer-start "
			fi;;
		*)
			[ "$timer_active" != 1 ] && {
				$SYSTEMCTL start "$TIMER" >/dev/null 2>&1 || { say "start $TIMER 败"; exit 1; }
				actions="${actions}timer-start "; };;
	esac
done

if [ -n "$actions" ]; then
	sha=$(git rev-parse --short=12 HEAD 2>/dev/null || echo '?')
	say "reconcile: $actions（head=$sha）"
	if [ -n "$DSN" ]; then
		note="opstool-sync:$sha rc=0 actions=$(printf '%s' "$actions" | sed 's/ /,/g;s/,$//')——仓内正本单向覆/opt/o-research/bin,黑箱改运行位已被覆盖"
		psql "$DSN" -c "INSERT INTO ops_event(seat,event,ticket,note) VALUES('DEPLOY','部署','','$note')" >/dev/null 2>&1 \
			|| say "簿记写败（物理面已收敛，不翻 rc）"
	fi
else
	say "已一致——runtime/unit 零漂移"
fi
