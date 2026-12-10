#!/bin/bash
# ticket_nudge_watch.sh —— 责任链催办哨(cron15min)
# 原理:票任何时刻有且仅有一个责任人;停留超阈=欠债,哨兵直催责任人本人
#   (不经过COS——催办是结构力非人情)。冷却1h/票防轰炸。
# O-99750 dispatched责任归属根修（编制令事件驱动——派后责任在assignee，
#   机械归CTO=把「已派未接」全压回派单席违背架构）：
#   ①assignee非空→责任归被派席（直派径——签字时已通知，超时=其欠债）；
#   ②assignee空=公池径→扫 Dev/Dev2 WIP（accepted|building 在建占用，
#     一席一件）：有空席且龄超阈→逐空席催领（先取先得 ticket_start
#     原子领语义同 seat_ticket dispatched 广播）；双席满WIP→记
#     WIP-blocked 只落快照(/tmp/ticket_nudge_wipblocked.tsv 每拍重写)
#     +cron日志行，不催任何席（WIP-blocked非欠债——快照体现不归责）；
#   ③空席在册而票龄≥DISP_CTO_THR(6h)仍无人领=疑spec不清/优先级不明/
#     依赖未决「无法领」面→才升CTO（派单质量裁决域，非默认债务）；
#   ④CTO不再承接普通无人领默认债务——dispatched 固定 who=CTO 已废。
#   拒领/冷却事实：transitions 无拒领态（ticket_start 原子领败=他席已领
#   零写零账）——冷却=本哨 CD 1h/票文件，判责输出审计字段齐
#   （ticket/state/assignee/free_seats/wip_blocked/reason/target 全行携）。
set -uo pipefail
DB="${O_NUDGE_DB:-/opt/o-research/share/tickets.db}"
SEND="${O_NUDGE_SEND:-/opt/o-research/bin/seat_send.sh}"
export SEAT_NAME=machine   # O-70940：cron 无 tmux——seat_send 来源 fail-closed 须显式机器身份
CD="${O_NUDGE_CD:-/tmp/ticket_nudge_cooldown}"; mkdir -p "$CD"
SNAP="${O_NUDGE_SNAP:-/tmp/ticket_nudge_wipblocked.tsv}"
: > "$SNAP"   # WIP-blocked 快照每拍重写=当前态非累积账
now=$(date +%s)

# 公池施工面册+WIP 上限（编制令一席一个 active building；accepted/
# building 并集=在建占用——ticket_start 原子双签间瞬态也计防超派）
POOL_SEATS="${O_NUDGE_POOL:-Dev Dev2}"
WIP_MAX="${O_NUDGE_WIP_MAX:-1}"
DISP_THR=90      # dispatched 超龄阈(分)——公池催领/直派催签同阈
DISP_CTO_THR=360 # 空席不领升级CTO阈(分)——4轮 hourly 冷却后仍无人领=无法领疑面

# free_seats —— 公池空席集（stdout=空格串；逐席 WIP 计数<上限=空）
free_seats() {
  local out="" s n
  for s in $POOL_SEATS; do
    n=$(sqlite3 "$DB" "SELECT count(*) FROM tickets
      WHERE assignee='$s' AND state IN ('accepted','building')" 2>/dev/null)
    [ "${n:-0}" -lt "$WIP_MAX" ] && out="$out $s"
  done
  echo "${out# }"
}

# audit —— 判责输出审计行（ticket/state/assignee/free_seats/wip_blocked/
#   reason/target 六字段全携——cron 日志 /tmp/ticket_nudge.log 可对账）
audit() { # $1=tk $2=st $3=asn $4=free $5=wipblocked $6=reason $7=target $8=mins
  echo "$(date +%H:%M:%S) nudge-audit tk=$1 state=$2 assignee=${3:-公池} free_seats=${4:-0} wip_blocked=$5 reason=$6 target=$7 age=${8}m"
}

sqlite3 -separator '|' "$DB" "
SELECT t.ticket,t.state,COALESCE(t.assignee,''),
  (SELECT (tr.ts-2440587.5)*86400 FROM transitions tr WHERE tr.ticket=t.ticket ORDER BY tr.id DESC LIMIT 1)
FROM tickets t WHERE t.state NOT IN ('deployed','dropped')" 2>/dev/null | \
while IFS='|' read -r tk st asn ts; do
  [ -n "$ts" ] || continue
  mins=$(( (now - ${ts%.*}) / 60 ))
  # 状态→责任人+阈值(分)；dispatched=O-99750 分族判责（who 可能多值=逐空席）
  who=""; thr=0; arm=""; free=""; wipb=0; reason=""
  case "$st" in
    accepted)            who="$asn"; thr=30;;
    building)            who="$asn"; thr=120;;
    closed)              who=Land;   thr=30;;
    reviewing)           who=Land;   thr=60;;
    landed)              who=Land;   thr=30;;
    rejected)            who="$asn"; thr=60;;
    dispatched)
      thr="$DISP_THR"
      if [ -n "$asn" ]; then
        who="$asn"; arm="assignee"; reason="直派超时未接"
      else
        free=$(free_seats); nf=$(echo "$free" | wc -w)
        if [ "$nf" -gt 0 ]; then
          if [ "$mins" -ge "$DISP_CTO_THR" ]; then
            who="CTO"; thr="$DISP_CTO_THR"; arm="pool_cto"
            reason="空席不领${mins}m疑spec/优先级/依赖阻塞"
          else
            who="$free"; arm="pool_free"; reason="公池空席催领"
          fi
        else
          # 双席满WIP→WIP-blocked：不催任何席，只落快照+日志行（非欠债不归责）
          printf '%s\t%s\t%s\tfree=0\twip_blocked=1\treason=pool_wip_full\tage=%sm\n' \
            "$tk" "$st" "${asn:-公池}" "$mins" >> "$SNAP"
          audit "$tk" "$st" "$asn" "$free" 1 "pool_wip_full" "-" "$mins"
          continue
        fi
      fi
      ;;
    *) continue;;
  esac
  [ -n "$who" ] || continue
  [ "$mins" -ge "$thr" ] || continue
  cdkey="$CD/${tk}_${st}"
  [ -f "$cdkey" ] && [ $((now - $(stat -c %Y "$cdkey"))) -lt 3600 ] && continue
  for tgt in $who; do
    case "$arm" in
      pool_free) msg="[催办]$tk 公池派单已停留${mins}分(阈${thr})——空席在册(${free})先取先得:ticket_start原子领,领到即 yours;卡住即报阻塞";;
      pool_cto)  msg="[催办]$tk 公池派单停留${mins}分超${DISP_CTO_THR}m阈——空席在册无人领,疑spec/优先级/依赖阻塞面:裁决派单质量或改派/废票";;
      *)         msg="[催办]$tk 状态=$st 已停留${mins}分(阈${thr})——责任在你:推进或签字移交,卡住即报阻塞";;
    esac
    bash "$SEND" "$tgt" "$msg" >/dev/null 2>&1
  done
  touch "$cdkey"
  audit "$tk" "$st" "$asn" "${free:-$who}" "$wipb" "${reason:-state=$st 超阈}" "$who" "$mins"
  echo "$(date +%H:%M:%S) 催办 $tk→$who ($st ${mins}m)"
done
