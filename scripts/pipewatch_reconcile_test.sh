#!/usr/bin/env bash
# pipewatch_reconcile_test.sh —— O-70100/O-70160 运行面闭路桩测：首拷/幂等/
# 黑箱覆回/单元变更重启/ad-hoc gen 迁移/staleness 重启/show 命令漂移 respawn。
# systemd/tmux/pgrep/pkill 全桩，零真机副作用。
set -uo pipefail
cd "$(dirname "$0")/.."
PASS=0; FAIL=0
ok(){ PASS=$((PASS+1)); echo "ok - $1"; }
bad(){ FAIL=$((FAIL+1)); echo "❌ $1"; }

mkfix(){ # → echo fixture根
	local t
	t=$(mktemp -d /tmp/pwrec-test.XXXXXX)
	mkdir -p "$t/bin" "$t/run" "$t/units" "$t/src"
	printf 'fresh\n' > "$t/status"
	cat > "$t/src/pipewatch.py" <<'PY'
print('pw-v1')
PY
	cat > "$t/src/o-pipewatch.service" <<'UNIT'
[Service]
ExecStart=/usr/bin/python3 /opt/o-research/bin/pipewatch.py gen
UNIT
	cat > "$t/src/o-pipewatchdog.service" <<'UNIT'
[Service]
Type=oneshot
ExecStart=/opt/o/scripts/pipewatch_reconcile.sh
UNIT
	cat > "$t/src/o-pipewatchdog.timer" <<'UNIT'
[Timer]
OnUnitActiveSec=1min
UNIT
	printf '#!/usr/bin/env bash\nexec /opt/o/scripts/pipewatch_reconcile.sh\n' > "$t/src/pipeup.sh"
	printf '#!/usr/bin/env bash\nexec /opt/o/scripts/pipewatch_reconcile.sh\n' > "$t/src/pipewatchdog.sh"
	chmod +x "$t/src/pipeup.sh" "$t/src/pipewatchdog.sh"
	cat > "$t/bin/systemctl" <<SH
#!/usr/bin/env bash
echo "systemctl \$*" >> '$t/syslog'
last=""
for a in "\$@"; do last="\$a"; done
case "\$last" in
	o-pipewatchdog.service) key=dogsvc ;;
	o-pipewatchdog.timer) key=dogtimer ;;
	*) key=gen ;;
esac
case "\$1" in
	is-enabled) [ -f "$t/enabled-\$key" ] ;;
	enable) touch "$t/enabled-\$key" ;;
	daemon-reload) : ;;
	is-active) [ -f "$t/active-\$key" ] ;;
	start|restart) touch "$t/active-\$key" ;;
esac
SH
	cat > "$t/bin/tmux" <<SH
#!/usr/bin/env bash
echo "tmux \$* envTMUX=\${TMUX-unset}" >> '$t/syslog'
[ -e /proc/$$/fd/9 ] && touch '$t/tmux-fd9-open'
last=""
for a in "\$@"; do last="\$a"; done
case "\$1" in
	has-session) [ -f '$t/tmuxpipe' ] ;;
	new-session) touch '$t/tmuxpipe'; printf '"%s"\n' "\$last" > '$t/pane_cmd' ;;
	list-panes) [ -f '$t/pane_cmd' ] && cat '$t/pane_cmd' ;;
	respawn-pane) touch '$t/tmuxpipe'; printf '"%s"\n' "\$last" > '$t/pane_cmd' ;;
esac
SH
	cat > "$t/bin/psql" <<SH
#!/usr/bin/env bash
echo "psql \$*" >> '$t/syslog'
exit 0
SH
	cat > "$t/bin/pgrep" <<SH
#!/usr/bin/env bash
case "\$*" in
	*'pipewatch[.]py gen'*) [ -f '$t/adhoc' ] && [ ! -f '$t/pkilled' ] && { echo 999; exit 0; } ;;
	*'^pipewatchdog -c '*) [ -f '$t/legacydog' ] && [ ! -f '$t/legacydog-killed' ] && { echo 998; exit 0; } ;;
esac
exit 1
SH
	cat > "$t/bin/pkill" <<SH
#!/usr/bin/env bash
case "\$*" in
	*'pipewatch[.]py gen'*) touch '$t/pkilled' ;;
	*'^pipewatchdog -c '*) touch '$t/legacydog-killed' ;;
esac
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
		O_PW_DOG_UNIT_SRC="$t/src/o-pipewatchdog.service" O_PW_DOG_TIMER_SRC="$t/src/o-pipewatchdog.timer" \
		O_PW_PIPEUP_SRC="$t/src/pipeup.sh" O_PW_PIPEUP_DST="$t/run/pipeup.sh" \
		O_PW_DOGSH_SRC="$t/src/pipewatchdog.sh" O_PW_DOGSH_DST="$t/run/pipewatchdog.sh" \
	O_PW_SYSTEMCTL="$t/bin/systemctl" O_PW_TMUX="$t/bin/tmux" O_PW_DSN= \
	O_PW_STATUS_FILE="$t/status" O_PW_LOCK="$t/reconcile.lock" TMUX=/tmp/fakeinner,1,0 \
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
	&& cmp -s "$T/src/pipeup.sh" "$T/run/pipeup.sh" \
	&& cmp -s "$T/src/pipewatchdog.sh" "$T/run/pipewatchdog.sh" \
	&& cmp -s "$T/src/o-pipewatchdog.service" "$T/units/o-pipewatchdog.service" \
	&& cmp -s "$T/src/o-pipewatchdog.timer" "$T/units/o-pipewatchdog.timer" \
	&& grep -q 'enable o-pipewatchdog.timer' "$T/syslog" \
	&& grep -q 'start o-pipewatchdog.timer' "$T/syslog" \
	&& [ ! -f "$T/tmux-fd9-open" ] \
	&& ok "首拷收敛 runtime/unit/dogtimer/gen/show+tmux不继承锁fd" || bad "首拷未收敛 rc=$rc out=$(tail -2 <<<"$out") fd9=$(ls "$T"/tmux-fd9-open 2>/dev/null)"

# ② 二跑幂等零动作
before=$(wc -l < "$T/syslog")
out=$(runrec "$T"); rc=$?; after=$(wc -l < "$T/syslog")
[ $rc = 0 ] && grep -q '已一致' <<<"$out" && ok "二跑幂等零漂移" || bad "二跑非幂等 rc=$rc out=$(tail -2 <<<"$out")"
# is-enabled/is-active/has-session/list-panes 探针行允许新增；禁 enable/start/restart/new-session/respawn
! sed -n "$((before+1)),${after}p" "$T/syslog" | grep -qE '^systemctl (enable|start|restart) |^tmux (new-session|respawn-pane)' \
	&& ok "幂等跑零物理动作" || bad "幂等跑仍做物理动作"

# ③ 黑箱改运行 artifact→下拍覆回
echo "print('blackbox')" > "$T/run/pipewatch.py"
printf '#blackbox\n' > "$T/run/pipeup.sh"
printf '#blackbox\n' > "$T/run/pipewatchdog.sh"
out=$(runrec "$T"); rc=$?
[ $rc = 0 ] && cmp -s "$T/src/pipewatch.py" "$T/run/pipewatch.py" \
	&& cmp -s "$T/src/pipeup.sh" "$T/run/pipeup.sh" \
	&& cmp -s "$T/src/pipewatchdog.sh" "$T/run/pipewatchdog.sh" \
	&& grep -q 'runtime' <<<"$out" && grep -q 'pipeup-shim' <<<"$out" && grep -q 'watchdog-shim' <<<"$out" \
	&& ok "黑箱改运行artifact/shim全覆回" || bad "黑箱改未覆回 rc=$rc out=$(tail -2 <<<"$out")"

# ③c 旧常驻 pipewatchdog loop 在内存中→精确清尸，不留双 watchdog
touch "$T/legacydog"
out=$(runrec "$T"); rc=$?
[ $rc = 0 ] && [ -f "$T/legacydog-killed" ] && grep -q 'legacy-dog-killed' <<<"$out" \
	&& ok "旧pipewatchdog内存loop精确清尸" || bad "旧dog loop未清 rc=$rc out=$(tail -2 <<<"$out")"

# ④ 单元源变更→active 面 restart
printf '\n# v2\n' >> "$T/src/o-pipewatch.service"
out=$(runrec "$T"); rc=$?
[ $rc = 0 ] && grep -q 'restart o-pipewatch.service' "$T/syslog" \
	&& ok "单元变更触发 restart" || bad "单元变更未 restart rc=$rc"

# ④b dog timer 源变更→restart 排程面
printf '\n# v2\n' >> "$T/src/o-pipewatchdog.timer"
out=$(runrec "$T"); rc=$?
[ $rc = 0 ] && grep -q 'restart o-pipewatchdog.timer' "$T/syslog" \
	&& grep -q 'dog-restart' <<<"$out" \
	&& ok "dog timer变更触发restart" || bad "dog timer变更未restart rc=$rc out=$(tail -2 <<<"$out")"

# ⑤ active 缺席+旧 ad-hoc gen 在→先灭散件再交 systemd
T2=$(mkfix); touch "$T2/adhoc"
out=$(runrec "$T2"); rc=$?
[ $rc = 0 ] && [ -f "$T2/pkilled" ] && grep -q 'migrate-adhoc' <<<"$out" \
	&& grep -q 'start o-pipewatch.service' "$T2/syslog" \
	&& ok "ad-hoc gen 迁移 systemd 无双源" || bad "ad-hoc 迁移败 rc=$rc out=$(tail -2 <<<"$out")"

# ⑥ gen active 但状态文件 stale→restart-stale
T3=$(mkfix)
out=$(runrec "$T3"); rc1=$?
touch -d '10 minutes ago' "$T3/status"
before=$(grep -c 'restart o-pipewatch.service' "$T3/syslog" 2>/dev/null)
out=$(runrec "$T3"); rc=$?
after=$(grep -c 'restart o-pipewatch.service' "$T3/syslog" 2>/dev/null)
[ "$rc1" = 0 ] && [ $rc = 0 ] && [ "$after" -gt "$before" ] && grep -q 'restart-stale' <<<"$out" \
	&& ok "gen活但状态文件stale→restart" || bad "stale未触发restart rc1=$rc1 rc=$rc out=$(tail -2 <<<"$out")"

# ⑦ tmux show 命令漂移→respawn 到同一DST正解
printf 'python3 /opt/o-research/bin/pipewatch.py show\n' > "$T3/pane_cmd"
out=$(runrec "$T3"); rc=$?
[ $rc = 0 ] && grep -q '^tmux respawn-pane' "$T3/syslog" \
	&& grep -qx "\"/usr/bin/python3 $T3/run/pipewatch.py show\"" "$T3/pane_cmd" \
	&& grep -q 'show-respawn' <<<"$out" \
	&& ok "tmux show命令漂移→respawn正解" || bad "show漂移未修 rc=$rc out=$(tail -2 <<<"$out") pane=$(cat "$T3/pane_cmd" 2>/dev/null)"

! grep -q '^psql ' "$T/syslog" && ! grep -q '^psql ' "$T2/syslog" && ! grep -q '^psql ' "$T3/syslog" \
	&& ok "O_PW_DSN显式空=桩测零真库写径" || bad "桩测仍触真库写径"
if grep '^tmux ' "$T/syslog" | grep -qE 'envTMUX=(tmux|/tmp/fakeinner)'; then bad "tmux标准环境被污染"; elif grep '^tmux ' "$T/syslog" | grep -q 'envTMUX=unset'; then ok "tmux标准环境不污染"; else bad "tmux环境证据缺"; fi

rm -rf "$T" "$T2" "$T3"
echo "PASS=$PASS FAIL=$FAIL"
[ "$FAIL" = 0 ]
