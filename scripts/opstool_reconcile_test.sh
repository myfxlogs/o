#!/usr/bin/env bash
# opstool_reconcile_test.sh —— O-70950 运行面闭路桩测：首拷/幂等/黑箱覆回/
# 执行位保留/正本语法闸拒/单元自举/真基线逐件对拍。systemctl/psql 全桩，
# 零真机副作用（O_OT_DSN="" 显式空=禁写真库，O_OT_* 全缝注入）。
set -uo pipefail
cd "$(dirname "$0")/.."
PASS=0; FAIL=0
ok(){ PASS=$((PASS+1)); echo "ok - $1"; }
bad(){ FAIL=$((FAIL+1)); echo "❌ $1"; }

mkfix(){ # → fixture根
	local t
	t=$(mktemp -d /tmp/otrec-test.XXXXXX)
	mkdir -p "$t/src" "$t/dst" "$t/deploy" "$t/units" "$t/state"
	printf '#!/bin/bash\necho alpha-v1\n' > "$t/src/alpha.sh"
	printf '#!/bin/bash\necho beta-v1\n' > "$t/src/beta.sh"
	cat > "$t/deploy/o-opstool-reconcile.service" <<'UNIT'
[Service]
ExecStart=/opt/o/scripts/opstool_reconcile.sh
UNIT
	cat > "$t/deploy/o-opstool-reconcile.timer" <<'UNIT'
[Timer]
OnUnitActiveSec=1min
UNIT
	cat > "$t/systemctl" <<'SH'
#!/usr/bin/env bash
echo "$*" >> "$OT_STUB_LOG"
unit="${@: -1}"
case "${1:-}" in
  is-enabled) [ -f "$OT_STUB_STATE/enabled_$unit" ] && exit 0 || exit 1;;
  is-active)  [ -f "$OT_STUB_STATE/active_$unit" ] && exit 0 || exit 1;;
  enable)     touch "$OT_STUB_STATE/enabled_$unit";;
  start|restart) touch "$OT_STUB_STATE/active_$unit";;
esac
exit 0
SH
	chmod +x "$t/systemctl" "$t"/src/*.sh
	echo "$t"
}

mkenv(){ # $1=fixture根 —— 全缝注入(子壳调用方 source 后跑 reconcile)
	local t="$1"
	export O_OT_SRC_DIR="$t/src" O_OT_DST_DIR="$t/dst"
	export O_OT_DEPLOY_DIR="$t/deploy" O_OT_SYSTEMD_DIR="$t/units"
	export O_OT_SYSTEMCTL="$t/systemctl" O_OT_DSN="" O_OT_LOCK="$t/lock"
	export OT_STUB_LOG="$t/state/calls.log" OT_STUB_STATE="$t/state"
}

# ── 案1 首拷+执行位+单元自举 ──
T=$(mkfix); mkenv "$T"
OUT=$(bash scripts/opstool_reconcile.sh 2>&1); RC=$?
if [ $RC = 0 ] && cmp -s "$T/src/alpha.sh" "$T/dst/alpha.sh" \
	&& cmp -s "$T/src/beta.sh" "$T/dst/beta.sh" \
	&& [ -x "$T/dst/alpha.sh" ] && [ -f "$T/units/o-opstool-reconcile.timer" ] \
	&& grep -q "enable o-opstool-reconcile.timer" "$OT_STUB_LOG" \
	&& grep -q "start o-opstool-reconcile.timer" "$OT_STUB_LOG"; then
	ok "首拷：正本→运行位逐件落+exec位+timer enable/start"
else
	bad "首拷 rc=$RC out=$OUT"; fi

# ── 案2 幂等：二拍零漂移 ──
OUT2=$(bash scripts/opstool_reconcile.sh 2>&1); RC2=$?
if [ $RC2 = 0 ] && printf '%s' "$OUT2" | grep -q "已一致"; then
	ok "幂等：二拍已一致零动作"
else
	bad "幂等 rc=$RC2 out=$OUT2"; fi

# ── 案3 黑箱覆回：运行位被改→下拍复正本 ──
echo '#!/bin/bash
echo HACKED' > "$T/dst/alpha.sh"
OUT3=$(bash scripts/opstool_reconcile.sh 2>&1); RC3=$?
if [ $RC3 = 0 ] && cmp -s "$T/src/alpha.sh" "$T/dst/alpha.sh" \
	&& ! grep -q HACKED "$T/dst/alpha.sh"; then
	ok "黑箱覆回：运行位篡改被正本复写"
else
	bad "黑箱覆回 rc=$RC3 out=$OUT3"; fi

# ── 案4 非管理面不碰：dst 独有件原样留 ──
echo keep > "$T/dst/unmanaged.sh"
bash scripts/opstool_reconcile.sh >/dev/null 2>&1
if [ "$(cat "$T/dst/unmanaged.sh")" = keep ]; then
	ok "非管理面：dst 独有件不受 reconcile 影响"
else
	bad "非管理面被误删/改写"; fi

# ── 案4b O-99960：可选对件在册即收养——o-escfile 对件落 systemd 面 ──
T4=$(mkfix); mkenv "$T4"
cp deploy/o-escfile.service deploy/o-escfile.timer "$T4/deploy/"
OUT4=$(bash scripts/opstool_reconcile.sh 2>&1); RC4=$?
if [ $RC4 = 0 ] && [ -f "$T4/units/o-escfile.timer" ] && [ -f "$T4/units/o-escfile.service" ] \
	&& grep -q "enable o-escfile.timer" "$OT_STUB_LOG" \
	&& grep -q "start o-escfile.timer" "$OT_STUB_LOG"; then
	ok "可选对件收养：o-escfile.service/.timer 落 units+enable+start"
else
	bad "可选对件收养 rc=$RC4 out=$OUT4 units=$(ls "$T4/units" 2>/dev/null)"; fi
# 对件缺席=整对跳过不翻 reconcile（旧树兼容面不回退）
T4b=$(mkfix); mkenv "$T4b"
OUT4b=$(bash scripts/opstool_reconcile.sh 2>&1); RC4b=$?
if [ $RC4b = 0 ] && [ ! -f "$T4b/units/o-escfile.timer" ] \
	&& ! grep -q "o-escfile" "$OT_STUB_LOG" 2>/dev/null; then
	ok "对件缺席跳过：deploy 无 o-escfile.*=零动作零翻"
else
	bad "对件缺席跳过 rc=$RC4b out=$OUT4b"; fi

# ── 案5 语法闸：正本 bash -n 败=全件不拷 ──
T2=$(mkfix); mkenv "$T2"
printf '#!/bin/bash\nif then\n' > "$T2/src/bad.sh"
OUT5=$(bash scripts/opstool_reconcile.sh 2>&1); RC5=$?
if [ $RC5 != 0 ] && [ ! -f "$T2/dst/alpha.sh" ] && printf '%s' "$OUT5" | grep -q "语法闸拒"; then
	ok "语法闸：坏正本拒拷(半部署禁)"
else
	bad "语法闸 rc=$RC5 out=$OUT5 dst=$(ls "$T2/dst" 2>/dev/null)"; fi

# ── 案6 真基线逐件对拍：仓内 tools/opstool 全量→tmp dst 无损搬运 ──
T3=$(mktemp -d /tmp/otrec-real.XXXXXX); mkdir -p "$T3/dst" "$T3/deploy" "$T3/units" "$T3/state"
cp deploy/o-opstool-reconcile.service deploy/o-opstool-reconcile.timer "$T3/deploy/"
cat > "$T3/systemctl" <<'SH'
#!/usr/bin/env bash
unit="${@: -1}"
case "${1:-}" in
  is-enabled|is-active) exit 1;;
  enable) exit 0;; start|restart|daemon-reload) exit 0;;
esac
exit 0
SH
chmod +x "$T3/systemctl"
export O_OT_SRC_DIR=tools/opstool O_OT_DST_DIR="$T3/dst" O_OT_DEPLOY_DIR="$T3/deploy" \
	O_OT_SYSTEMD_DIR="$T3/units" O_OT_SYSTEMCTL="$T3/systemctl" O_OT_DSN="" \
	O_OT_LOCK="$T3/lock" OT_STUB_LOG="$T3/state/calls.log" OT_STUB_STATE="$T3/state"
OUT6=$(bash scripts/opstool_reconcile.sh 2>&1); RC6=$?
DIFFN=0
for f in tools/opstool/*.sh; do
	b=$(basename "$f")
	cmp -s "$f" "$T3/dst/$b" || DIFFN=$((DIFFN+1))
done
if [ $RC6 = 0 ] && [ "$DIFFN" = 0 ] && [ "$(ls "$T3/dst" | wc -l)" = "$(ls tools/opstool/*.sh | wc -l)" ]; then
	ok "真基线：tools/opstool 十件→dst 逐件 cmp 全同(搬运零回退)"
else
	bad "真基线 rc=$RC6 diffN=$DIFFN out=$OUT6"; fi

# ── 案7 ticket_done --selftest 仍绿（O-70930 归一面不回退）──
if bash tools/opstool/ticket_done.sh --selftest >/dev/null 2>&1; then
	ok "ticket_done --selftest 绿"
else
	bad "ticket_done --selftest 红"; fi

echo "── opstool_reconcile_test: PASS=$PASS FAIL=$FAIL ──"
[ "$FAIL" = 0 ]
