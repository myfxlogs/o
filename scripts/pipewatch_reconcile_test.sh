#!/usr/bin/env bash
# pipewatch_reconcile_test.sh —— O-70100 运行面闭路桩测：首拷/幂等/黑箱覆回/
# 单元变更重启/ad-hoc gen 迁移五案。systemd/tmux/pgrep/pkill 全桩，零真机副作用。
set -uo pipefail
cd "$(dirname "$0")/.."
PASS=0; FAIL=0
ok(){ PASS=$((PASS+1)); echo "ok - $1"; }
bad(){ FAIL=$((FAIL+1)); echo "❌ $1"; }

mkfix(){ # → echo fixture根
	local t
	t=$(mktemp -d /tmp/pwrec-test.XXXXXX)
	mkdir -p "$t/bin" "$t/run" "$t/units" "$t/src"
	cat > "$t/src/pipewatch.py" <<'PY'
print('pw-v1')
PY
	cat > "$t/src/o-pipewatch.service" <<'UNIT'
[Service]
ExecStart=/usr/bin/python3 /opt/o-research/bin/pipewatch.py gen
UNIT
	cat > "$t/bin/systemctl" <<SH
#!/usr/bin/env bash
echo "systemctl \$*" >> '$t/syslog'
case "\$1" in
	is-enabled) [ -f '$t/enabled' ] ;;
	enable) touch '$t/enabled' ;;
	daemon-reload) : ;;
	is-active) [ -f '$t/active' ] ;;
	start|restart) touch '$t/active' ;;
esac
SH
	cat > "$t/bin/tmux" <<SH
#!/usr/bin/env bash
echo "tmux \$* envTMUX=\${TMUX-unset}" >> '$t/syslog'
if [ "\$1" = has-session ]; then [ -f '$t/tmuxpipe' ]; else touch '$t/tmuxpipe'; fi
SH
	cat > "$t/bin/psql" <<SH
#!/usr/bin/env bash
echo "psql \$*" >> '$t/syslog'
exit 0
SH
	cat > "$t/bin/pgrep" <<SH
#!/usr/bin/env bash
if [ -f '$t/adhoc' ] && [ ! -f '$t/pkilled' ]; then echo 999; exit 0; fi
exit 1
SH
	cat > "$t/bin/pkill" <<SH
#!/usr/bin/env bash
touch '$t/pkilled'
exit 0
SH
	chmod +x "$t/bin/systemctl" "$t/bin/tmux" "$t/bin/psql" "$t/bin/pgrep" "$t/bin/pkill"
	printf '%s' "$t"
}

runrec(){ # $1=fixture → stdout/stderr 合流
	local t="$1"
	PATH="$t/bin:$PATH" \
	O_PW_SRC="$t/src/pipewatch.py" O_PW_DST="$t/run/pipewatch.py" \
	O_PW_UNIT_SRC="$t/src/o-pipewatch.service" O_PW_SYSTEMD_DIR="$t/units" \
	O_PW_SYSTEMCTL="$t/bin/systemctl" O_PW_TMUX="$t/bin/tmux" O_PW_DSN= TMUX=/tmp/fakeinner,1,0 \
	bash scripts/pipewatch_reconcile.sh 2>&1
}

# ① 首拷+enable/start+show 重造
T=$(mkfix)
out=$(runrec "$T"); rc=$?
[ $rc = 0 ] && cmp -s "$T/src/pipewatch.py" "$T/run/pipewatch.py" \
	&& cmp -s "$T/src/o-pipewatch.service" "$T/units/o-pipewatch.service" \
	&& grep -q 'enable o-pipewatch.service' "$T/syslog" \
	&& grep -q 'start o-pipewatch.service' "$T/syslog" \
	&& grep -q 'tmux new-session' "$T/syslog" \
	&& ok "首拷收敛 runtime/unit/gen/show" || bad "首拷未收敛 rc=$rc out=$(tail -2 <<<"$out")"

# ② 二跑幂等零动作
before=$(wc -l < "$T/syslog")
out=$(runrec "$T"); rc=$?; after=$(wc -l < "$T/syslog")
[ $rc = 0 ] && grep -q '已一致' <<<"$out" && ok "二跑幂等零漂移" || bad "二跑非幂等 rc=$rc"
# is-enabled/is-active/has-session 探针行允许新增；禁 enable/start/restart/new-session
! sed -n "$((before+1)),${after}p" "$T/syslog" | grep -qE ' (enable|start|restart) o-pipewatch|^tmux new-session' \
	&& ok "幂等跑零物理动作" || bad "幂等跑仍做物理动作"

# ③ 黑箱改运行 artifact→下拍覆回
echo "print('blackbox')" > "$T/run/pipewatch.py"
out=$(runrec "$T"); rc=$?
[ $rc = 0 ] && cmp -s "$T/src/pipewatch.py" "$T/run/pipewatch.py" \
	&& grep -q 'runtime' <<<"$out" && ok "黑箱改运行位被覆回" || bad "黑箱改未覆回 rc=$rc"

# ④ 单元源变更→active 面 restart
printf '\n# v2\n' >> "$T/src/o-pipewatch.service"
out=$(runrec "$T"); rc=$?
[ $rc = 0 ] && grep -q 'restart o-pipewatch.service' "$T/syslog" \
	&& ok "单元变更触发 restart" || bad "单元变更未 restart rc=$rc"

# ⑤ active 缺席+旧 ad-hoc gen 在→先灭散件再交 systemd
T2=$(mkfix); touch "$T2/adhoc"
out=$(runrec "$T2"); rc=$?
[ $rc = 0 ] && [ -f "$T2/pkilled" ] && grep -q 'migrate-adhoc' <<<"$out" \
	&& grep -q 'start o-pipewatch.service' "$T2/syslog" \
	&& ok "ad-hoc gen 迁移 systemd 无双源" || bad "ad-hoc 迁移败 rc=$rc out=$(tail -2 <<<"$out")"

! grep -q '^psql ' "$T/syslog" && ! grep -q '^psql ' "$T2/syslog" \
	&& ok "O_PW_DSN显式空=桩测零真库写径" || bad "桩测仍触真库写径"
if grep '^tmux ' "$T/syslog" | grep -qE 'envTMUX=(tmux|/tmp/fakeinner)'; then bad "tmux标准环境被污染"; elif grep '^tmux ' "$T/syslog" | grep -q 'envTMUX=unset'; then ok "tmux标准环境不污染"; else bad "tmux环境证据缺"; fi

rm -rf "$T" "$T2"
echo "PASS=$PASS FAIL=$FAIL"
[ "$FAIL" = 0 ]
