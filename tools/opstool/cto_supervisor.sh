#!/bin/bash
# cto_supervisor.sh —— CTO supervisor/goal re-arm 判定拍（工单O-99770）
#
# 定位：wakebus 路由踹 + o-cto-dispatch.timer 兜底双径驱动的**判定件**——
# 踹侧只负责叫醒本件（钦定形态：扫描器不散踹 tmux），触发面/空闲/
# 冷却/预算全在本件自判。复用 cos_scan state.tsv / ops_cto_intake /
# tickets.db / ops_event——零第二事实源，零资金/风险/策略语义面。
#
# 触发面（root→证据，任一命中=候选 goal）：
#   ① intake_open     ops_cto_intake state='open' > O_CS_INTAKE_MAX(20)
#   ② ticket_<态>     tickets.db dispatched/closed/reviewing/rejected 超阈
#   ③ scan_<key>      cos_scan state.tsv notified=1 且通知后
#                     O_CS_FIND_STALE_SEC(2h) 无对应处置行——id 键
#                     (esc:/desk:/hou:) 按 note 含键精确配；聚合键
#                     (transit:stuck 等) 退化=通知后任一 CTO 处置行即销
#
# 冷却/预算/防循环（ops_event seat='CTO机' 自审计面）：
#   同 root O_CS_COOLDOWN_SEC(6h) 内不重发；结果指纹 fp=sha256(eligible
#   roots 排序) 24h 内同指纹不重发；24h 内唤起 ≥
#   O_CS_BUDGET_24H(8) fail-closed 拒发+「唤起跳」落账（1h 节流）；
#   fp 记入唤起行——触发面处置毕自然消失=无重发面，「扫描→触发→扫描」
#   环断在触发面消解+指纹闸双保险。
#
# 空闲闸：tmux capture-pane CTO——忙标(w蹦/Guide Devin/Thinking)
#   在=只更新快照不发；「❭ Ask Devin」空闲占位+无忙标才发；
#   会话缺席/屏态未知=fail-closed 不发（快照照写）。
#
# 快照恒写 share/cto_supervisor/latest.md——busy/无触发/冷却/预算
#   各态判定全留痕（「只更新快照」钦定面）。
#
# 用法：o-cto-dispatch.service ExecStart 直调 / timer 兜底 / 手跑；
#   O_CS_DRY=1 干跑（判定全走零写零发零快照覆写——SNAP 照写 DRY 标）。
# 测试缝：O_CS_DSN/O_CS_PSQL/O_CS_DB/O_CS_SQLITE/O_CS_SCAN_DIR/
#   O_CS_TMUX/O_CS_TMUX_SESSION/O_CS_SEND/O_CS_SNAP_DIR/O_CS_NOW/
#   O_CS_{INTAKE_MAX,TICK_*,FIND_STALE_SEC,COOLDOWN_SEC,BUDGET_24H}
set -uo pipefail

ENVF="${O_CS_ENV_FILE:-/opt/o-research/env}"
DSN="${O_CS_DSN:-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')}"
DB="${O_CS_DB:-/opt/o-research/share/tickets.db}"
SQLITE="${O_CS_SQLITE:-sqlite3}"
PSQL="${O_CS_PSQL:-psql}"
SCAN_DIR="${O_CS_SCAN_DIR:-/opt/o-research/share/cos_scan}"
SESS="${O_CS_TMUX_SESSION:-CTO}"
TMUX="${O_CS_TMUX:-tmux}"
SEND="${O_CS_SEND:-/opt/o-research/bin/seat_send.sh}"
SNAP_DIR="${O_CS_SNAP_DIR:-/opt/o-research/share/cto_supervisor}"
SNAP="$SNAP_DIR/latest.md"
NOW="${O_CS_NOW:-$(date +%s)}"
DRY="${O_CS_DRY:-0}"

INTAKE_MAX="${O_CS_INTAKE_MAX:-20}"
TICK_DISPATCHED="${O_CS_TICK_DISPATCHED:-10}"
TICK_CLOSED="${O_CS_TICK_CLOSED:-10}"
TICK_REVIEWING="${O_CS_TICK_REVIEWING:-10}"
TICK_REJECTED="${O_CS_TICK_REJECTED:-5}"
FIND_STALE="${O_CS_FIND_STALE_SEC:-7200}"
COOLDOWN="${O_CS_COOLDOWN_SEC:-21600}"
BUDGET_24H="${O_CS_BUDGET_24H:-8}"

mkdir -p "$SNAP_DIR"
DEC=""   # 判定留痕行（快照面）
ROOTS=() # 候选 root 集
EVS=()   # 对应证据行
add_trig() { ROOTS+=("$1"); EVS+=("$2"); DEC+="trigger $1 — $2"$'\n'; }

# 神经判据同构（dispatch_* 先例）：每拍 headless beat——timer/踹起跑
# =单元活证，beat 尽力径不阻主判（写败下拍覆写自愈）。
if [ -n "$DSN" ] && [ "$DRY" != 1 ]; then
	$PSQL "$DSN" -qAt -c "INSERT INTO ops_headless(ticket,seat,state,last_activity)
		VALUES('CTOSUP','CTO机','alive',now())
		ON CONFLICT (ticket) DO UPDATE SET seat=EXCLUDED.seat,state=EXCLUDED.state,last_activity=now(),updated_at=now()" \
		>/dev/null 2>&1 || true # tolerate: beat=尽力径——写败不阻主径
fi

# ── ① intake 积压 ──────────────────────────────────────────────
if [ -n "$DSN" ]; then
	_n=$($PSQL "$DSN" -qAt -c "SELECT count(*) FROM ops_cto_intake WHERE state='open'" 2>/dev/null)
	if [ "${_n:-0}" -gt "$INTAKE_MAX" ] 2>/dev/null; then
		_top=$($PSQL "$DSN" -qAt -c "SELECT dedupe_key FROM ops_cto_intake WHERE state='open' ORDER BY prio,age_s DESC NULLS LAST LIMIT 1" 2>/dev/null)
		add_trig "intake_open" "open_untriaged=$_n>max$INTAKE_MAX top=${_top:-?}"
	fi
else DEC+="intake_open — DSN缺席跳判"$'\n'; fi

# ── ② 票链堵（tickets.db 五段阈——building 归 O-99760 WIP帽不重复管）─
for pair in "dispatched:$TICK_DISPATCHED" "closed:$TICK_CLOSED" "reviewing:$TICK_REVIEWING" "rejected:$TICK_REJECTED"; do
	st="${pair%%:*}"; mx="${pair##*:}"
	_n=$("$SQLITE" "$DB" "SELECT count(*) FROM tickets WHERE state='$st'" 2>/dev/null)
	if [ "${_n:-0}" -gt "$mx" ] 2>/dev/null; then
		add_trig "ticket_$st" "$st=$_n>max$mx"
	fi
done

# ── ③ cos_scan 门铃未决（notified=1 ∧ 通知后 FIND_STALE 无对应处置）──
_unans=()
if [ -f "$SCAN_DIR/state.tsv" ] && [ -n "$DSN" ]; then
	# 候选行 fp|key|sev|first|last_notify|notified → 只收 notified=1 且陈旧
	while IFS=$'\t' read -r _fp key _sev _f _nts _ntf; do
		[ "${_ntf:-0}" = "1" ] || continue
		[ $(( NOW - ${_nts:-0} )) -gt "$FIND_STALE" ] || continue
		_unans+=("$_nts|$key")
	done < "$SCAN_DIR/state.tsv"
	if [ "${#_unans[@]}" -gt 0 ]; then
		_oldest=$(printf '%s\n' "${_unans[@]}" | cut -d'|' -f1 | sort -n | head -1)
		# CTO 处置行面（自 oldest 起一窗——id 键精确配+聚合键兜底判）
		_cto=$($PSQL "$DSN" -qAt -F $'\t' -c \
			"SELECT extract(epoch from ts)::bigint, note FROM ops_event WHERE seat='CTO' AND event='处置' AND ts > to_timestamp($_oldest) ORDER BY ts" 2>/dev/null)
		for cand in "${_unans[@]}"; do
			nts="${cand%%|*}"; key="${cand##*|}"
			# id 键=前缀:数字（esc:97359/desk:85711/hou:x:y）→note 含键=已决
			case "$key" in
			  *:[0-9]*)
				if printf '%s\n' "$_cto" | awk -F'\t' -v k="$key" -v t="$nts" '($1+0)>(t+0) && index($0,k){f=1} END{exit !f}'; then continue; fi;;
			  *)
				# 聚合键——通知后任一 CTO 处置行=已决（兜底语义）
				if printf '%s\n' "$_cto" | awk -F'\t' -v t="$nts" '($1+0)>(t+0){f=1} END{exit !f}'; then continue; fi;;
			esac
			add_trig "scan_$key" "finding=$key notified=${_nts} stale>${FIND_STALE}s 无对应处置"
		done
	fi
fi

# ── 快照恒写（判定面留痕——busy/无触发/冷却/预算各态同此）─────────
write_snap() {
	{
		echo "# cto_supervisor 快照 $(date -u -d "@$NOW" '+%Y-%m-%dT%H:%M:%SZ' 2>/dev/null || date -u '+%Y-%m-%dT%H:%M:%SZ') dry=$DRY sess=$SESS"
		echo
		printf '%s' "$DEC"
		[ -n "$VERDICT" ] && { echo; echo "verdict: $VERDICT"; }
	} > "$SNAP" 2>/dev/null || true # tolerate: 快照写败不翻拍——下拍重写
}
VERDICT=""

# ── 无触发=收（快照留判定面）───────────────────────────────────
if [ "${#ROOTS[@]}" -eq 0 ]; then
	VERDICT="no-trigger——触发面全清"
	[ "$DRY" = 1 ] && { echo "[cto-supervisor] dry: $VERDICT"; write_snap; exit 0; }
	write_snap; exit 0
fi

# ── 空闲闸（忙=只更新快照不发——钦定「active goal 只更新快照」）────
_idle=0; _why=""
if ! "$TMUX" has-session -t "$SESS" 2>/dev/null; then
	_why="tmux会话$SESS缺席"
elif _cap=$("$TMUX" capture-pane -t "$SESS" -p 2>/dev/null | tail -40) && [ -n "$_cap" ]; then
	if printf '%s' "$_cap" | grep -qE 'Running tools ·|esc twice to interrupt|Thinking\.|Guide Devin while it works'; then
		_why="CTO忙态(跑/想/Guide占位)"
	elif printf '%s' "$_cap" | grep -q '❭ Ask Devin'; then
		_idle=1
	else
		_why="屏态未知(fail-closed)"
	fi
else
	_why="capture-pane读败"
fi
if [ "$_idle" != 1 ]; then
	VERDICT="suppressed——$_why（快照已更，不重发）"
	[ "$DRY" = 1 ] && { echo "[cto-supervisor] dry: $VERDICT roots=${ROOTS[*]}"; write_snap; exit 0; }
	write_snap; exit 0
fi

# ── 同 root 冷却（唤起行 note roots=<裸csv> 回读——6h 内同根不重发）─
_eligible=(); _supp=()
if [ -n "$DSN" ]; then
	_recent=$($PSQL "$DSN" -qAt -F $'\t' -c \
		"SELECT extract(epoch from ts)::bigint, note FROM ops_event WHERE seat='CTO机' AND event='唤起' AND ts > to_timestamp($(( NOW - COOLDOWN * 2 ))) ORDER BY ts DESC LIMIT 50" 2>/dev/null)
fi
for i in "${!ROOTS[@]}"; do
	_r="${ROOTS[$i]}"; _last=0
	while IFS=$'\t' read -r _ets _enote; do
		[ -n "$_ets" ] || continue
		_rcsv=$(printf '%s' "$_enote" | grep -o 'roots=[^ ]*' | head -1 | cut -d= -f2)
		case ",${_rcsv:-}," in *,"$_r",*) _last=$_ets;; esac
	done <<EOF2
$_recent
EOF2
	if [ "$_last" -gt 0 ] && [ "$(( NOW - _last ))" -lt "$COOLDOWN" ]; then
		_supp+=("$_r(cooldown $(( (NOW-_last)/60 ))min)")
	else
		_eligible+=("$i")
	fi
done
if [ "${#_eligible[@]}" -eq 0 ]; then
	VERDICT="suppressed——全根冷却中[${_supp[*]}]"
	[ "$DRY" = 1 ] && { echo "[cto-supervisor] dry: $VERDICT"; write_snap; exit 0; }
	write_snap; exit 0
fi

# ── 预算闸（24h 唤起数≥BUDGET=fail-closed+「唤起跳」落账 1h 节流）──
_sent24=0; _skip24=0
if [ -n "$DSN" ]; then
	_sent24=$($PSQL "$DSN" -qAt -c \
		"SELECT count(*) FROM ops_event WHERE seat='CTO机' AND event='唤起' AND ts > now()-interval '24 hours'" 2>/dev/null)
	_skip24=$($PSQL "$DSN" -qAt -c \
		"SELECT count(*) FROM ops_event WHERE seat='CTO机' AND event='唤起跳' AND ts > now()-interval '1 hour'" 2>/dev/null)
fi
if [ "${_sent24:-0}" -ge "$BUDGET_24H" ] 2>/dev/null; then
	VERDICT="suppressed——预算尽 sent24h=$_sent24>=max$BUDGET_24H（fail-closed）roots=${ROOTS[*]}"
	if [ "$DRY" != 1 ] && [ "${_skip24:-0}" -eq 0 ] && [ -n "$DSN" ]; then
		$PSQL "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note) VALUES('CTO机','唤起跳','','unit=cto-supervisor host=$(hostname) reason=budget sent24h=$_sent24 max=$BUDGET_24H roots=$(printf '%s,' "${ROOTS[@]}" | sed 's/,$//'))" >/dev/null 2>&1 || true # tolerate: 跳账写败不翻拒面——快照已载因
	fi
	write_snap; exit 0
fi

# ── 同指纹闸（24h 内同 fp 唤起已发=不重发——root 集合未变的重复
#    re-arm 结构性免疫；集合变=新 fp 放行，逐 root 冷却仍先裁）─────
ER=(); EL=()
for i in "${_eligible[@]}"; do EL+=("${ROOTS[$i]}=${EVS[$i]}"); ER+=("${ROOTS[$i]}"); done
FP=$(printf '%s\n' "${ER[@]}" | sort | sha256sum | cut -c1-12)
_fps24=""
if [ -n "$DSN" ]; then
	_fps24=$($PSQL "$DSN" -qAt -c \
		"SELECT note FROM ops_event WHERE seat='CTO机' AND event='唤起' AND ts > now()-interval '24 hours'" 2>/dev/null \
		| grep -o 'fp=[a-f0-9]*' | cut -d= -f2)
fi
if printf '%s\n' "$_fps24" | grep -qx "$FP"; then
	VERDICT="suppressed——同指纹 fp=$FP 24h内已发（root集未变不重发）"
	[ "$DRY" = 1 ] && { echo "[cto-supervisor] dry: $VERDICT"; write_snap; exit 0; }
	write_snap; exit 0
fi

# ── 指纹+组 goal（有界五要素：对象/时间盒/允许/禁止/验收）─────────
# ROOTCSV=裸 root csv（唤起行 roots= 机解析面——冷却回读判据同源）；
# GOALCSV=root=evidence 对（席面可读证据，禁入机解析域防 = 截断）
ROOTCSV=$(printf '%s,' "${ER[@]}" | sed 's/,$//')
GOALCSV=$(printf '%s,' "${EL[@]}" | sed 's/,$//')
EVIDTOP=$(printf '%s\n' "${EVS[@]}" | head -6 | paste -sd';' -)
MSG="[CTO supervisor goal re-arm]触发=$GOALCSV
目标:≤4项处置/60min时间盒(冷却${COOLDOWN}s 预算余$((BUDGET_24H-_sent24))/24h fp=$FP)。
允许:ctointake triage、seat_send派单、ticket_start领池票、ticket_done收口、desk处置行。
禁止:动资金/风险/策略语义、绕收口直改码、seat_send外投递径、同root冷却内重发。
验收:处置落ops_event(处置/工单)或triage落账——未决面下拍自消。"

if [ "$DRY" = 1 ]; then
	echo "[cto-supervisor] dry: WOULD-SEND sess=$SESS fp=$FP"
	printf '%s\n' "$MSG" | head -8
	VERDICT="dry-would-send roots=$ROOTCSV fp=$FP"
	write_snap; exit 0
fi

# ── 发+落账（唤起=闸内词须矩阵册——fin_0389；败=唤起败闸外词直通）─
if SEAT_NAME=machine bash "$SEND" "$SESS" "$MSG" >/dev/null 2>&1; then
	$PSQL "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note) VALUES('CTO机','唤起','','unit=cto-supervisor host=$(hostname) roots=$ROOTCSV fp=$FP evid=$EVIDTOP')" >/dev/null 2>&1 \
		&& VERDICT="sent fp=$FP roots=$ROOTCSV"
	[ -n "$VERDICT" ] || VERDICT="send-ok但唤起行写败(投递已发,账面缺——查PSQL)"
else
	$PSQL "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note) VALUES('CTO机','唤起败','','unit=cto-supervisor host=$(hostname) roots=$ROOTCSV fp=$FP send落败')" >/dev/null 2>&1 || true # tolerate: 败账写败仅 stderr
	VERDICT="send-fail roots=$ROOTCSV"
fi
[ -n "${_supp[*]:-}" ] && VERDICT="$VERDICT suppressed=${_supp[*]}"
write_snap
exit 0
