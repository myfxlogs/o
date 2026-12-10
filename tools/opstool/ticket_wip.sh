# ticket_wip.sh —— 公池施工席 WIP 判据单源（O-99990：cos_scan 与
# ticket_nudge_watch 共用——防第三套漂移口径）。
# 口径钉死（=ticket_nudge_watch O-99750 责任链语义）：
#   在建占用=state IN ('accepted','building')——accepted/building
#   并集，ticket_start 原子双签间瞬态也计防超派；
#   席册=O_POOL_SEATS（缺省"Dev Dev2"空格串）；帽=O_POOL_WIP_MAX
#   （缺省1——编制令一席一个 active）。
# 用法：. "$(dirname "$0")/ticket_wip.sh" 后：
#   pool_free_seats "$DB"  → stdout=空格分隔空席名（全满=空串）
#   seat_wip_count "$DB" "$seat" → stdout=该席在建占用数
# 注意：本件非独立可跑件——reconcile 按 *.sh 全量拷 bin 无碍
# （lib 只被 source，bash -n 语法闸兼容）。

pool_free_seats() { # $1=sqlite db 路径
	local db="$1" out="" s n
	for s in ${O_POOL_SEATS:-Dev Dev2}; do
		n=$(sqlite3 "$db" "SELECT count(*) FROM tickets
			WHERE assignee='$s' AND state IN ('accepted','building')" 2>/dev/null)
		[ "${n:-0}" -lt "${O_POOL_WIP_MAX:-1}" ] && out="$out $s"
	done
	echo "${out# }"
}

seat_wip_count() { # $1=db $2=seat → 在建占用数（dispatched 本席排队判）
	sqlite3 "$1" "SELECT count(*) FROM tickets
		WHERE assignee='$2' AND state IN ('accepted','building')" 2>/dev/null
}

is_pool_seat() { # $1=seat → rc0=在册公池施工席（WIP 帽只约束池内席）
	local s; for s in ${O_POOL_SEATS:-Dev Dev2}; do
		[ "$s" = "$1" ] && return 0
	done
	return 1
}

seat_wip_full() { # $1=db $2=seat → rc0=在建占用≥帽（满编=排队判）
	local n; n=$(seat_wip_count "$1" "$2")
	[ "${n:-0}" -ge "${O_POOL_WIP_MAX:-1}" ]
}
