#!/usr/bin/env bash
# canonhit_reconcile_test.sh —— O-99396 canonhit 常驻闭路桩测：
# 首装三件（unit 落位+enable+start）/幂等零漂移/单元件漂移覆回+timer
# restart/单元源缺席 fail-closed/systemctl 败面如实翻 rc。systemctl/psql
# 全桩零真机副作用（O_CH_DSN="" 显式空=禁写真库，O_CH_* 全缝注入）。
set -uo pipefail
cd "$(dirname "$0")/.."
PASS=0; FAIL=0
ok(){ PASS=$((PASS+1)); echo "ok - $1"; }
bad(){ FAIL=$((FAIL+1)); echo "❌ $1"; }

mkfix(){ # → fixture根
	local t
	t=$(mktemp -d /tmp/chrec-test.XXXXXX)
	mkdir -p "$t/deploy" "$t/units" "$t/state"
	cat > "$t/deploy/o-canonhit.service" <<'UNIT'
[Service]
ExecStart=/opt/o/scripts/canon_hit_stat.sh
UNIT
	cat > "$t/deploy/o-canonhit.timer" <<'UNIT'
[Timer]
OnCalendar=Mon *-*-* 09:00:00
UNIT
	cat > "$t/systemctl" <<'SH'
#!/usr/bin/env bash
echo "$*" >> "$CH_STUB_LOG"
unit="${@: -1}"
case "${1:-}" in
  is-enabled) [ -f "$CH_STUB_STATE/enabled_$unit" ] && exit 0 || exit 1;;
  is-active)  [ -f "$CH_STUB_STATE/active_$unit" ] && exit 0 || exit 1;;
  enable)     touch "$CH_STUB_STATE/enabled_$unit";;
  start|restart) touch "$CH_STUB_STATE/active_$unit";;
esac
exit 0
SH
	chmod +x "$t/systemctl"
	echo "$t"
}

mkenv(){ # $1=fixture根
	local t="$1"
	export O_CH_DEPLOY_DIR="$t/deploy" O_CH_SYSTEMD_DIR="$t/units"
	export O_CH_SYSTEMCTL="$t/systemctl" O_CH_DSN="" O_CH_LOCK="$t/lock"
	export CH_STUB_LOG="$t/state/calls.log" CH_STUB_STATE="$t/state"
}

# ── 案1 首装：双 unit 落位+daemon-reload+enable+start ──
T=$(mkfix); mkenv "$T"
OUT=$(bash scripts/canonhit_reconcile.sh 2>&1); RC=$?
if [ $RC = 0 ] && cmp -s "$T/deploy/o-canonhit.service" "$T/units/o-canonhit.service" \
	&& cmp -s "$T/deploy/o-canonhit.timer" "$T/units/o-canonhit.timer" \
	&& grep -q "daemon-reload" "$CH_STUB_LOG" \
	&& grep -q "enable o-canonhit.timer" "$CH_STUB_LOG" \
	&& grep -q "start o-canonhit.timer" "$CH_STUB_LOG"; then
	ok "首装：双 unit 落位+reload+enable+start"
else
	bad "首装 rc=$RC out=$OUT"; fi

# ── 案2 幂等：二拍零动作 ──
: > "$CH_STUB_LOG"
OUT2=$(bash scripts/canonhit_reconcile.sh 2>&1); RC2=$?
if [ $RC2 = 0 ] && printf '%s' "$OUT2" | grep -q "已一致" \
	&& ! grep -qwE 'enable|start|restart|daemon-reload' "$CH_STUB_LOG"; then
	ok "幂等：二拍已一致零 systemctl 动作"
else
	bad "幂等 rc=$RC2 out=$OUT2 log=$(cat "$CH_STUB_LOG" 2>/dev/null)"; fi

# ── 案3 unit 件漂移：正本覆回+reload+timer restart ──
echo '# drifted' >> "$T/units/o-canonhit.timer"
: > "$CH_STUB_LOG"
OUT3=$(bash scripts/canonhit_reconcile.sh 2>&1); RC3=$?
if [ $RC3 = 0 ] && cmp -s "$T/deploy/o-canonhit.timer" "$T/units/o-canonhit.timer" \
	&& ! grep -q drifted "$T/units/o-canonhit.timer" \
	&& grep -q "restart o-canonhit.timer" "$CH_STUB_LOG"; then
	ok "漂移覆回：unit 篡改复写+timer restart 排程面"
else
	bad "漂移覆回 rc=$RC3 out=$OUT3"; fi

# ── 案4 人工 disable=漂移复正（登记面即期望面）──
rm -f "$T/state/enabled_o-canonhit.timer"
: > "$CH_STUB_LOG"
OUT4=$(bash scripts/canonhit_reconcile.sh 2>&1); RC4=$?
if [ $RC4 = 0 ] && grep -q "enable o-canonhit.timer" "$CH_STUB_LOG"; then
	ok "disable 复正：未 enabled 下拍重 enable"
else
	bad "disable 复正 rc=$RC4 out=$OUT4"; fi

# ── 案5 单元源缺席 fail-closed ──
T5=$(mkfix); mkenv "$T5"; rm "$T5/deploy/o-canonhit.timer"
OUT5=$(bash scripts/canonhit_reconcile.sh 2>&1); RC5=$?
if [ $RC5 -ne 0 ] && printf '%s' "$OUT5" | grep -q "单元源缺席"; then
	ok "源缺席：deploy 件缺=rc 非零显式拒"
else
	bad "源缺席 rc=$RC5 out=$OUT5"; fi

# ── 案6 enable 败面如实翻 rc ──
T6=$(mkfix); mkenv "$T6"
cat > "$T6/systemctl" <<'SH'
#!/usr/bin/env bash
case "${1:-}" in
  is-enabled|is-active) exit 1;;
  enable) exit 1;;
esac
exit 0
SH
chmod +x "$T6/systemctl"
OUT6=$(bash scripts/canonhit_reconcile.sh 2>&1); RC6=$?
if [ $RC6 -ne 0 ] && printf '%s' "$OUT6" | grep -q "enable o-canonhit.timer 败"; then
	ok "enable 败：systemctl 拒=rc 非零显式报"
else
	bad "enable 败 rc=$RC6 out=$OUT6"; fi

echo "canonhit_reconcile_test: PASS=$PASS FAIL=$FAIL"
[ "$FAIL" -eq 0 ]
