#!/usr/bin/env bash
# stage_timing.sh —— O-71070 阶段耗时账（分段计时机读件）：
# landpipe/digest/deploy_image/deploy_at_sha 分段耗时落 append-only
# JSONL，供 stage_timing_report.py 聚合 P50/P90「慢在哪」。
#
# 用法（sourced 非执行）：
#   . scripts/stage_timing.sh
#   stg_begin <pipe> <ticket> [sha]     # 起跑锚（每进程一次）
#   stg_mark  <stage> [state] [detail]  # 段界——dur=自上段界至今
#   stg_end   <state> [detail]          # 终态——_run 总耗时行
#
# 账面：${O_STAGE_TIMING_LOG:-/opt/o-research/artifacts/stage_timing.jsonl}
#   每行 JSON：{ts,pipe,ticket,stage,state,dur_ms,detail}
#   stage='_run'=整跑终态行（dur_ms=全程）；段行 state=ok|fail|skip。
#
# 容错律：全函数 || true 静默降级——计时件绝不翻主径 rc（账写败/
#   DSN 缺/文件不可写=静默，主流程零感知）。O_STAGE_TIMING_OFF=1 全停。
# 桩测缝：O_STAGE_TIMING_LOG 指临时件即闭环（测试不污染产账）。

STG_FILE="${O_STAGE_TIMING_LOG:-/opt/o-research/artifacts/stage_timing.jsonl}"
STG_OFF="${O_STAGE_TIMING_OFF:-0}"
STG_T0=0 STG_LAST=0 STG_PIPE="" STG_TICKET=""

_stg_now_ms() { date +%s%3N 2>/dev/null || echo $(( $(date +%s) * 1000 )); }

_stg_json() { # $1=detail 原文 → stdout JSON 安全串（剥引号/反斜杠/控制符，截 200）
	printf '%s' "$1" | tr -d '"\\' | tr '\n\r\t' '   ' | cut -c1-200
}

_stg_write() { # $1=JSON 体（不含换行）——append-only 单行
	[ "$STG_OFF" = 1 ] && return 0
	[ -n "$STG_FILE" ] || return 0
	mkdir -p "$(dirname "$STG_FILE")" 2>/dev/null || return 0 # tolerate: 建目败=/tmp恒在案或写败下行静默
	printf '%s\n' "$1" >> "$STG_FILE" 2>/dev/null || true # tolerate: 写败=静默降级（主径不依账）
}

stg_begin() { # $1=pipe $2=ticket $3=sha(可选)
	STG_PIPE="$1"; STG_TICKET="$2"
	STG_T0=$(_stg_now_ms); STG_LAST=$STG_T0
	_stg_write "{\"ts\":\"$(date -Is)\",\"pipe\":\"$STG_PIPE\",\"ticket\":\"$STG_TICKET\",\"stage\":\"_begin\",\"state\":\"ok\",\"dur_ms\":0,\"detail\":\"$(_stg_json "${3:-}")\"}"
	return 0
}

stg_mark() { # $1=stage $2=state(缺省ok) $3=detail
	[ "${STG_T0:-0}" -gt 0 ] 2>/dev/null || return 0 # tolerate: 未 begin 的游离 mark 不落账
	local now; now=$(_stg_now_ms)
	local dur=$(( now - ${STG_LAST:-$now} ))
	[ "$dur" -lt 0 ] && dur=0
	STG_LAST=$now
	_stg_write "{\"ts\":\"$(date -Is)\",\"pipe\":\"${STG_PIPE:-?}\",\"ticket\":\"${STG_TICKET:-}\",\"stage\":\"$(_stg_json "$1")\",\"state\":\"${2:-ok}\",\"dur_ms\":$dur,\"detail\":\"$(_stg_json "${3:-}")\"}"
	return 0
}

stg_end() { # $1=state $2=detail——_run 终态行（dur_ms=自 begin 全程）
	[ "${STG_T0:-0}" -gt 0 ] 2>/dev/null || return 0 # tolerate: 未 begin 的游离 end 不落账
	local now; now=$(_stg_now_ms)
	local dur=$(( now - ${STG_T0:-$now} ))
	[ "$dur" -lt 0 ] && dur=0
	STG_LAST=$now
	_stg_write "{\"ts\":\"$(date -Is)\",\"pipe\":\"${STG_PIPE:-?}\",\"ticket\":\"${STG_TICKET:-}\",\"stage\":\"_run\",\"state\":\"$(_stg_json "$1")\",\"dur_ms\":$dur,\"detail\":\"$(_stg_json "${2:-}")\"}"
	return 0
}
