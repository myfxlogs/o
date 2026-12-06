#!/usr/bin/env bash
# verify_guard_test.sh —— O-70180 验证链自卫件桩测：
#   ①结构钉：check_all source+TERM trap+闸段 fd 关域子壳+verify_exec
#     接线在码；testrun/land_queue 锁 fd 不传子件在码；
#   ②verify_descendants/kill：造后代树（直子/子壳/setsid/nohup/
#     双fork+setsid）→TERM 全收——ppid 链枚举实证；
#   ③verify_exec fd 关域：持 fd8 锁壳→子件 /proc/fd 零锁 fd 实证
#     （含阴性对照——裸 spawn 子件可见锁 fd）；
#   ④systemd-run transient unit 中段 stop→cgroup 杀树零残留+锁自还
#     ——含 --scope 逃逸对照组：裸 scope 子件存活且持 fd8（泄漏形
#     实证），verify_exec scope 子件存活但零锁 fd（根修形实证），
#     亡后 flock -n 重夺=租约/槽归还路径断言（skip=systemd-run
#     --user 不可达）；
#   ⑤非 systemd 径 TERM trap：直跑自卫壳→kill -TERM 父壳→后代树
#     亡+flock 锁可重夺+父壳 rc=143。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/vguard-XXXXXX)
UNIT=""; ESCUNIT=""
_cleanup() {
	systemctl --user stop "$UNIT" >/dev/null 2>&1 || true # tolerate: 未起/已停=空转
	systemctl --user stop "$ESCUNIT" >/dev/null 2>&1 || true # tolerate: 同上
	pkill -f 'VGCP|VGES|VGBD|VGTP|VGTR' >/dev/null 2>&1 || true # tolerate: 标记清场尽力件
	rm -rf "$T"
}
trap _cleanup EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }
. "$HERE/verify_guard.sh"

echo "== ① 结构钉 =="
grep -q 'verify_guard.sh' "$HERE/check_all.sh" \
	&& grep -q 'verify_install_term_trap' "$HERE/check_all.sh" \
	&& ok "check_all source+TERM trap 在码" || bad "check_all 自卫接线缺"
grep -q 'exec 6>&- 7>&- 8>&- 9>&-' "$HERE/check_all.sh" \
	&& ok "check_all 闸段 fd 关域子壳在码" || bad "闸段 fd 关域子壳缺"
[ "$(grep -c 'verify_exec' "$HERE/check_all.sh")" -ge 15 ] \
	&& ok "check_all verify_exec 接线≥15 处（$(grep -c 'verify_exec' "$HERE/check_all.sh")）" \
	|| bad "check_all verify_exec 接线不足"
grep -q 'verify_exec go test' "$HERE/testrun.sh" \
	&& grep -q 'verify_install_term_trap' "$HERE/testrun.sh" \
	&& ok "testrun 自卫接线在码" || bad "testrun 自卫接线缺"
grep -q '9>&-' "$HERE/land_queue.sh" \
	&& ok "land_queue 队列锁 fd 不传子件在码" || bad "land_queue 9>&- 缺"

echo "== ② 后代树枚举+TERM 全收 =="
bash -c 'sleep 300 & bash -c "sleep 300 & wait" & setsid sleep 300 & nohup sleep 300 & bash -c "setsid bash -c '"'"'exec -a VGTR sleep 300'"'"' & exit" & wait' &
TREE=$!
sleep 0.5
KIDS=$(verify_descendants "$TREE")
NKID=$(printf '%s\n' "$KIDS" | grep -c . || true) # tolerate: 空集=0 合法形
[ "$NKID" -ge 5 ] && ok "后代枚举收全树（${NKID} 件——直子/子壳/setsid/nohup/双fork）" \
	|| bad "后代枚举不足 ${NKID}<5"
verify_kill_descendants "$TREE"
"${VERIFY_GUARD_KILL}" -TERM "$TREE" 2>/dev/null || true # tolerate: 根壳 TERM 收尾
sleep 0.3
ALIVE=0
for p in $TREE $KIDS; do kill -0 "$p" 2>/dev/null && ALIVE=$((ALIVE+1)); done
[ "$ALIVE" = 0 ] && ok "TERM 后后代树零残留（${NKID} 件全收）" || bad "TERM 后残留 ${ALIVE} 件"

echo "== ③ verify_exec fd 关域 =="
exec 8>>"$T/fdprobe.lock"; flock -n 8 || { bad "fdprobe 锁占败"; exit 1; }
# 阴性对照：裸 spawn 子件应见 fd8→锁件
RAW=$(bash -c 'ls -l /proc/$$/fd 2>/dev/null | grep -c fdprobe' || true) # tolerate: 探针取数——零=合法形由断言判
[ "$RAW" -ge 1 ] && ok "阴性对照：裸子件继承锁 fd（见 ${RAW}）" || bad "阴性对照失效——锁 fd 未被继承?"
# verify_exec 子件：锁 fd 全关域
CLOSED=$(verify_exec bash -c 'ls -l /proc/$$/fd 2>/dev/null | grep -c fdprobe' || true) # tolerate: 探针取数——零=合法形由断言判
[ "$CLOSED" = 0 ] && ok "verify_exec 子件零锁 fd（6..15 全关）" || bad "verify_exec 子件仍见锁 fd×${CLOSED}"
exec 8>&-

echo "== ④ systemd unit stop→cgroup 杀树+锁自还 =="
if ! systemd-run --user --unit="vguard-avail-$$" --collect true >/dev/null 2>&1; then
	echo "  SKIP systemd-run --user 不可达——④⑤systemd 径跳过（⑤TERM 径仍跑）"
else
	PROBE="$T/probe.sh"
	cat > "$PROBE" <<EOF
#!/usr/bin/env bash
set -uo pipefail
. "$HERE/verify_guard.sh"
verify_install_term_trap
exec 8>>"$T/unit.lock"
flock -n 8 || exit 9
touch "$T/unit.ready"
bash -c 'exec -a VGCP sleep 300' &          # 直子
setsid bash -c 'exec -a VGCP sleep 300' &   # setsid 形——cgroup 不脱实证
nohup bash -c 'exec -a VGCP sleep 300' &    # nohup 形
bash -c 'setsid bash -c "exec -a VGCP sleep 300" & exit' &  # 双fork+setsid
bash -c 'bash -c "exec -a VGCP sleep 300" & wait' &          # 子壳+孙进程
verify_exec systemd-run --user --scope --unit="vguard-esc-$$" --collect bash -c 'exec -a VGES sleep 300' &  # 逃逸件·关域
# 逃逸件·裸持锁（泄漏对照）：双fork 壳 spawn——壳即退使 scope 件
# reparent 出 probe 后代域，确定性逃逸 TERM trap 枚举（ppid 链
# 逃逸=cgroup 逃逸同族残留形；fd8 随 systemd-run 继承=持锁实证）
bash -c 'systemd-run --user --scope --unit="vguard-bad-$$" --collect bash -c "exec -a VGBD sleep 300" >/dev/null 2>&1 & exit' &
sleep 0.5
wait
EOF
	chmod +x "$PROBE"
	UNIT="vguard-test-$$"
	systemd-run --user --unit="$UNIT" --collect bash "$PROBE" >/dev/null 2>&1
	for i in $(seq 1 40); do [ -f "$T/unit.ready" ] && break; sleep 0.25; done
	# scope 迁移异步——is-active 双 scope 就绪才算逃逸件真出本 cgroup
	# （未迁完即 stop=逃逸件仍在本 cgroup 被杀=假残留，实证竞态窗）
	for i in $(seq 1 40); do
		systemctl --user is-active --quiet "vguard-esc-$$.scope" \
			&& systemctl --user is-active --quiet "vguard-bad-$$.scope" && break
		sleep 0.25
	done
	if [ ! -f "$T/unit.ready" ]; then
		bad "验证 unit 未就绪（probe 未起/锁占）"
	else
		NGCP=$(pgrep -cf 'VGCP' || true); NGES=$(pgrep -cf 'VGES' || true); NGBD=$(pgrep -cf 'VGBD' || true) # tolerate: 探针取数——零=合法形由断言判
		[ "${NGCP:-0}" -ge 5 ] && ok "unit 内子树在跑（VGCP=${NGCP} setsid/nohup/双fork/子壳全形）" \
			|| bad "unit 内子树未齐 VGCP=${NGCP:-0}<5"
		[ "${NGES:-0}" -ge 1 ] && [ "${NGBD:-0}" -ge 1 ] \
			&& ok "scope 逃逸对照组在跑（VGES=${NGES} 关域/VGBD=${NGBD} 裸持锁）" \
			|| bad "scope 逃逸组未齐 VGES=${NGES:-0} VGBD=${NGBD:-0}"
		systemctl --user stop "$UNIT" >/dev/null 2>&1
		sleep 2
		RESID=$(pgrep -f 'VGCP' || true) # tolerate: 探针取数——空集=零残留合法形由断言判
		[ -z "$RESID" ] && ok "unit stop 后 cgroup 内子树零残留（pgrep VGCP 空）" \
			|| bad "unit stop 后残留: $RESID"
		# 逃逸件存活面——trap/cgroup 双径收编时序决定死活（活=逃逸
		# 实证，收=自净同向皆合法）；不变量=活件零持锁+全灭后锁可夺。
		EP=$(pgrep -f 'VGES 300' | head -1 || true) # tolerate: 探针取数——空集=已收合法形由断言判
		BP=$(pgrep -f 'VGBD 300' | head -1 || true) # tolerate: 探针取数——空集=已收合法形由断言判
		if [ -n "$EP" ]; then
			EFDS=$(ls -l "/proc/$EP/fd" 2>/dev/null | grep -c unit.lock || true) # tolerate: 探针取数——零=零持锁合法形由断言判
			[ "${EFDS:-0}" = 0 ] \
				&& ok "VGES 存活零锁fd（verify_exec 关域实证——逃逸不持锁）" \
				|| bad "VGES 存活仍持锁fd×${EFDS:-?}——关域失效"
		else
			ok "VGES 本跑已收（trap/cgroup 竞态收编——零残留同向）"
		fi
		if [ -n "$BP" ]; then
			BFDS=$(ls -l "/proc/$BP/fd" 2>/dev/null | grep -c unit.lock || true) # tolerate: 探针取数——零=零持锁合法形由断言判
			[ "${BFDS:-0}" -ge 1 ] \
				&& ok "VGBD 存活持fd8（裸继承泄漏形实证——对照组在案）" \
				|| bad "VGBD 存活零锁fd——泄漏对照失效"
		else
			ok "VGBD 本跑已收（逃逸存活竞态——泄漏机制=fd 继承见 verify_guard.sh 头注）"
		fi
		# 租约归还路径：活逃逸件持锁→flock 应败；清场后应成
		if [ -n "$BP" ] && flock -n "$T/unit.lock" -c true 2>/dev/null; then
			bad "VGBD 存活期锁已可夺——泄漏对照失效"
		elif [ -n "$BP" ]; then
			ok "VGBD 存活期持锁实证（flock -n 被拒=fd8 继承泄漏形在案）"
		fi
		pkill -f 'VGES|VGBD' >/dev/null 2>&1 || true # tolerate: 逃逸件清场
		sleep 0.5
		flock -n "$T/unit.lock" -c true 2>/dev/null \
			&& ok "全灭后 flock -n 重夺=租约/槽归还路径实证" \
			|| bad "全灭后锁仍不可夺——归还路径断"
	fi
fi

echo "== ⑤ 非 systemd 径 TERM trap =="
cat > "$T/termless.sh" <<EOF
#!/usr/bin/env bash
set -uo pipefail
. "$HERE/verify_guard.sh"
verify_install_term_trap
exec 8>>"$T/term.lock"
flock -n 8 || exit 9
bash -c 'exec -a VGTP sleep 300' &
setsid bash -c 'exec -a VGTP sleep 300' &
bash -c 'bash -c "exec -a VGTP sleep 300" & wait' &
wait
EOF
bash "$T/termless.sh" & TP=$!
sleep 0.5
NTP=$(pgrep -cf 'VGTP' || true) # tolerate: 探针取数——零=合法形由断言判
kill -TERM "$TP" 2>/dev/null || true # tolerate: 父壳已退=空转
wait "$TP" 2>/dev/null; TRC=$? # tolerate: wait 败=rc 如实取
sleep 2.5 # trap 内 TERM→1s→KILL 兜底窗
[ "${NTP:-0}" -ge 3 ] && ok "TERM 前后代树在跑（VGTP=${NTP}）" || bad "TERM 前树未齐 VGTP=${NTP:-0}"
RESID=$(pgrep -f 'VGTP' || true) # tolerate: 探针取数——空集=零残留合法形由断言判
[ -z "$RESID" ] && ok "kill -TERM 父壳→后代树零残留（非 systemd 径自净实证）" \
	|| bad "TERM 后残留: $RESID"
[ "$TRC" = 143 ] && ok "父壳 rc=143（128+SIGTERM 如实）" || bad "父壳 rc=${TRC}≠143"
flock -n "$T/term.lock" -c true 2>/dev/null \
	&& ok "TERM 后 flock -n 重夺=租约归还路径实证" \
	|| bad "TERM 后锁仍不可夺——归还路径断"

echo "── verify_guard_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
