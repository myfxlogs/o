#!/usr/bin/env bash
# checktest_slot.sh —— go test 全局谱 N 槽信号量（O-69600 件②，source 件非执行件）：
# check_all.sh source 后调 checktest_slots_acquire/release 语义嵌段内。
#
# 设计（对照退役 fd10 单槽互斥 /tmp/o-checktest-global.lock）：
#   槽位=/tmp/o-checktest-slot-<i>.lock，i∈1..CHECKTEST_SLOTS
#   （O_CHECKTEST_SLOTS 钦定，缺省 2——N=实测上限见
#   docs/运维/O-69600-pipeline-throughput.md；钳 [1,5]=testdb 池宽）。
#   固定 fd 映射：槽 i → fd 10+i（11..15）——run_go_test 对子进程
#   关 11..15>&- 防「go test 子进程继承持锁 fd」锁泄漏饿死邻槽
#   （fd8 租约/fd7 戳域/fd9 TOPKEY 同防泄律，票#24623 在案）。
#   抢槽=逐槽 flock -n（先到先得，低槽号优先——偏斜可接受，
#   公平性让位吞吐）；全忙→sleep 重试至 CHECKTEST_SLOT_WAIT
#   （O_CHECKTEST_GLOBAL_WAIT 缺省 5400s 同旧上界）超时 rc1 报
#   各槽 holder——不假绿。
#   失败隔离：每槽独立 OFD——一路崩 flock 随进程亡自释只放本槽，
#   邻路槽位不受影响（单槽互斥时代崩=全谱停）。
#   观测缝：CHECKTEST_SLOT_WAIT_CB=回调函件名——首次检出全忙时
#   以「槽位全忙 holders=…」单参调用一次（check_all 注入 oe_lock
#   落 ops_event；缺省静默——桩测零 DB 依赖）。
#   O-70110 件①车道数三级解析：O_CHECKTEST_SLOTS env（应急/桩测显式）
#   > app_config verify.test_slots（dmwrite 可调 SSOT——缺省 2 钉
#   fin_0343 种子；N=3+ 须 IO 余量实证，env-contention .mode 标判
#   在案为超载实证闸）> 缺省 2。config 读径=env FIN_PG_DSN→psql
#   （deploy_watch cfg_get 同式）；读败/键缺/非数=回退缺省——车道数
#   属吞吐面非正确性面，判不准取保守缺省不 fail-closed。
#   桩测缝：O_CHECKTEST_SLOTS_PSQL/O_CHECKTEST_SLOTS_ENVF（O_CLAIM_PSQL
#   同形先例——注入假 psql/假 env 件）。
#
# pipefail 纪律同租约件：fuser/grep 全走变量化非管道早退形。

CHECKTEST_SLOTS_PSQL="${O_CHECKTEST_SLOTS_PSQL:-psql}"
CHECKTEST_SLOTS_ENVF="${O_CHECKTEST_SLOTS_ENVF:-${REPORT_ENV_FILE:-/opt/o-research/env}}"
# _checktest_slots_cfg —— app_config verify.test_slots 只读（env 显式
# 在时本函不被调——${VAR:-$(fn)} 短路语义）；rc0=得数，rc1=键缺/读败。
_checktest_slots_cfg() {
	local dsn v
	dsn=$(grep '^FIN_PG_DSN=' "$CHECKTEST_SLOTS_ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"') # tolerate: env 缺=空→config 跳过回缺省
	[ -n "$dsn" ] || return 1
	# O-70180：source 径在 check_all 持锁段内——psql 子件继承 fd6..15
	# 验证锁=挂死孤儿持锁根；关域同 verify_exec 谱（fd 未开=关无害）。
	v=$(PGCONNECT_TIMEOUT=2 "$CHECKTEST_SLOTS_PSQL" "$dsn" -qAt -c \
		"SELECT value #>> '{}' FROM app_config WHERE key='verify.test_slots'" 6>&- 7>&- 8>&- 9>&- 10>&- 11>&- 12>&- 13>&- 14>&- 15>&- 2>/dev/null | head -1) || true # tolerate: 读败=空→缺省（吞吐面非正确性面不 fail-closed）
	v=$(printf '%s' "$v" | tr -d '[:space:]')
	case "$v" in ''|*[!0-9]*) return 1;; esac
	printf '%s\n' "$v"
}
CHECKTEST_SLOTS="${O_CHECKTEST_SLOTS:-$(_checktest_slots_cfg)}"
case "$CHECKTEST_SLOTS" in ''|*[!0-9]*) CHECKTEST_SLOTS=2;; esac
[ "$CHECKTEST_SLOTS" -lt 1 ] && CHECKTEST_SLOTS=1
[ "$CHECKTEST_SLOTS" -gt 5 ] && CHECKTEST_SLOTS=5 # testdb 池=5 端口——槽>池宽必在租约段排队，CPU 面先爆不取
CHECKTEST_SLOT_WAIT="${O_CHECKTEST_SLOT_WAIT:-${O_CHECKTEST_GLOBAL_WAIT:-5400}}"

# checktest_slot_fd <i> —— 槽 i 定 fd（11..15 固定谱——子进程关域字面量可写）。
checktest_slot_fd() { printf '%s\n' $((10 + $1)); }

# checktest_slot_path <i> —— 槽 i 锁件径（CHECKTEST_SLOT_DIR 沙箱缝，
# 桩测隔离生产 /tmp 面——testdb_lease TESTDB_LEASE_LOCKDIR 同形先例）。
checktest_slot_path() {
	printf '%s/o-checktest-slot-%s.lock\n' "${CHECKTEST_SLOT_DIR:-/tmp}" "$1"
}

# checktest_slots_try —— 非阻塞抢一槽；rc0=得（CHECKTEST_SLOT_HELD/
# CHECKTEST_SLOT_FD 落位），rc1=全忙。败槽 fd 即关不泄漏。
checktest_slots_try() {
	local i fd slot
	CHECKTEST_SLOT_HELD=""; CHECKTEST_SLOT_FD=""
	for ((i = 1; i <= CHECKTEST_SLOTS; i++)); do
		fd=$(checktest_slot_fd "$i"); slot=$(checktest_slot_path "$i")
		if ! eval "exec $fd>>\"\$slot\"" 2>/dev/null; then continue; fi
		if flock -n "$fd" 2>/dev/null; then
			CHECKTEST_SLOT_HELD="$slot"; CHECKTEST_SLOT_FD="$fd"
			return 0
		fi
		eval "exec $fd>&-" 2>/dev/null || true # tolerate: 关败槽 fd——下槽重试
	done
	return 1
}

# checktest_slots_busy_report —— 各槽 holder pid 串（观测/超时报用；
# 空槽段如实省略不虚构 holder）。
checktest_slots_busy_report() {
	local i slot hp
	for ((i = 1; i <= CHECKTEST_SLOTS; i++)); do
		slot=$(checktest_slot_path "$i")
		hp=$(fuser "$slot" 2>/dev/null | tr -s ' ' '\n' | grep -v '^$' | head -3 | tr '\n' ' ' || true) # tolerate: fuser 败/空集=该槽空闲或判不准如实省
		[ -n "${hp// /}" ] && printf 'slot%s=[%s] ' "$i" "$hp"
	done
}

# checktest_slots_acquire —— 阻塞等槽主入口；rc0=得槽，rc1=超时。
# 副作用变量：CHECKTEST_SLOT_HELD/FD（得槽）、CHECKTEST_SLOT_WAITED
# （实等过=1——调用方据此落"到手续跑"账行，快路零噪声）。
checktest_slots_acquire() {
	local deadline first=1
	CHECKTEST_SLOT_WAITED=0
	deadline=$(( $(date +%s) + CHECKTEST_SLOT_WAIT ))
	while :; do
		if checktest_slots_try; then return 0; fi
		if [ "$first" = 1 ]; then
			first=0; CHECKTEST_SLOT_WAITED=1
			echo "⏳ [check-all] go test 槽位全忙（${CHECKTEST_SLOTS} 槽）——holders=[$(checktest_slots_busy_report)]（阻塞上界 ${CHECKTEST_SLOT_WAIT}s，超时 fail 不假绿）" >&2
			[ -n "${CHECKTEST_SLOT_WAIT_CB:-}" ] && $CHECKTEST_SLOT_WAIT_CB \
				"check_all go test 槽位全忙 holders=[$(checktest_slots_busy_report)]" || true # tolerate: 观测件败不阻断等槽主径
		fi
		[ "$(date +%s)" -ge "$deadline" ] && return 1
		sleep 10
	done
}

# checktest_slot_release —— 显式释槽（fd 关=OFD 释；常规径不必须——
# 进程退出自动释，调用供提前放槽场景/桩测）。
checktest_slot_release() {
	[ -n "${CHECKTEST_SLOT_FD:-}" ] && eval "exec ${CHECKTEST_SLOT_FD}>&-" 2>/dev/null || true # tolerate: 未得槽/已释=空转合法
	CHECKTEST_SLOT_HELD=""; CHECKTEST_SLOT_FD=""
}
