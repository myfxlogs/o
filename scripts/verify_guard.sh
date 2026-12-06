#!/usr/bin/env bash
# verify_guard.sh —— 验证链自卫件（O-70180 source 件非执行件）：
# check_all/验证单元「stop 后子树残留+验证锁泄漏」根修两件——
#   ①verify_install_term_trap：TERM/INT/HUP 自净——杀本壳全部后代树
#     再退（非 systemd 径无 cgroup 兜底的唯一防线；systemd 径下与
#     control-group kill 同向叠加不冲突）；
#   ②verify_exec：子件统一唤起口——fd6..15 验证锁全关域 exec，子件
#     及其后代结构性零锁 fd——孤儿/逃逸件（systemd-run --scope 类
#     cgroup 逃逸、nohup/setsid/双fork 后于非 systemd 径）不持锁，
#     租约/槽/树/戳锁自还只依赖持锁壳自身生死。
#
# 取证底座（2026-12-06 实测，verify_guard_test.sh 桩证）：
#   ·systemd --user transient unit stop=control-group 杀全 cgroup——
#     setsid/nohup/双fork 不脱 cgroup（会话语义≠cgroup 成员）；
#     journal 12:59 三件 dpcheck unit Stopped→Consumed ~1s 全树亡；
#   ·真逃逸径=systemd-run --scope/--pipe——子进程入兄弟 cgroup
#     存活且继承父壳打开 fd（fd8 租约/fd9 树锁实证被持→unit 死后
#     锁仍被持=后续验证全堵的泄漏根）；本链现无此调用形，
#     verify_exec 关域使未来引入同径结构性不持锁；
#   ·detached sibling unit（--unit= service 形）系 manager 直生=
#     设计内独立存活——停 spawner 不级联，枚举面归值守席运行律；
#   ·非 systemd 径（手工/tmux/ssh 直跑）无 cgroup 兜底——壳亡
#     子树孤儿化持锁 fd=租约/槽/树锁假泄漏，TERM trap 为此径防线。
#
# 后代枚举=pgrep -P fixpoint（ppid 链——setsid 不脱 ppid 仍可收；
# 双fork reparent=1 的真孤儿结构性出域=如实不收，TERM 语义下
# 父壳将退不再生新子件，逃逸窗如实注释不假装全收）。
# 锁 fd 谱（check_all 持锁面）：6=整机锁(回退档)/7=SHA戳域/
# 8=testdb 租约/9=TOPKEY树锁/11..15=checktest 槽（10 预留谱位）。
# 边界如实注：瞬时本地 coreutils（sed/awk/grep/date/mv 级 ms 径）
# 不逐件包 verify_exec——孤儿窗 ms 级可接受；凡网络/子树/长命
# 子件（go build/vet/test、gate 脚本、docker/psql/ssh、桩测）
# 必经 verify_exec 或落在 fd 已关的子壳段内。
# 桩测缝：VERIFY_GUARD_PGREP/VERIFY_GUARD_KILL 缺省 pgrep/kill
# （注入记账壳断言调用面）。
VERIFY_GUARD_PGREP="${VERIFY_GUARD_PGREP:-pgrep}"
VERIFY_GUARD_KILL="${VERIFY_GUARD_KILL:-kill}"

# verify_descendants [pid] —— stdout 逐行列 pid 全部后代（不含自身；
# fixpoint 扩展防环——已见 pid 不重复入集）。
verify_descendants() {
	local root="${1:-$$}"
	local cur="$root" next="" d k out=""
	while [ -n "$cur" ]; do
		next=""
		for d in $cur; do
			for k in $("${VERIFY_GUARD_PGREP}" -P "$d" 2>/dev/null); do # tolerate: pgrep 败=空集合法径
				case " $out " in
					*" $k "*) ;;                        # 已收——防环
					*) out="$out $k"; next="$next $k";;
				esac
			done
		done
		cur="$next"
	done
	[ -n "$out" ] && printf '%s\n' $out # tolerate: 空集=无后代合法
	return 0
}

# verify_kill_descendants [pid] —— TERM 全后代→1s 复扫→KILL 仍活集
# （TERM 顽固件兜底——持锁 fd 结构性不外泄后 KILL 只为收 CPU/端口面）。
verify_kill_descendants() {
	local root="${1:-$$}"
	local pids
	pids=$(verify_descendants "$root")
	[ -n "$pids" ] || return 0
	# shellcheck disable=SC2086
	"${VERIFY_GUARD_KILL}" -TERM $pids 2>/dev/null || true # tolerate: 亡件 TERM 败=如实忽略
	sleep 1
	pids=$(verify_descendants "$root")
	[ -n "$pids" ] || return 0
	# shellcheck disable=SC2086
	"${VERIFY_GUARD_KILL}" -KILL $pids 2>/dev/null || true # tolerate: KILL 败=如实忽略
	return 0
}

# verify_install_term_trap —— TERM/INT/HUP 自净陷阱：杀后代树→按
# 128+sig 退（EXIT 陷阱——量表发射等——照常随 exit 径走不重装）。
verify_install_term_trap() {
	trap 'verify_kill_descendants "$$"; exit 143' TERM
	trap 'verify_kill_descendants "$$"; exit 130' INT
	trap 'verify_kill_descendants "$$"; exit 129' HUP
}

# verify_exec <cmd...> —— 验证锁 fd 全关域唤起子件：fd6..15（整机锁/
# 戳域/DB 租约/树锁/谱锁槽位全谱）对子件及其后代结构性关闭——
# 孤儿/逃逸件不持锁=锁泄漏面根除；持锁壳自身语义零变。flock/exec
# 持锁操作禁走本函（关域即失锁——本函只包数据面子件）。
verify_exec() { "$@" 6>&- 7>&- 8>&- 9>&- 10>&- 11>&- 12>&- 13>&- 14>&- 15>&-; }
