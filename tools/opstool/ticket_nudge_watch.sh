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
# O-100004 编制§16律三 空载-滞留并存拍（实证锚=O-99998 绑席陪葬6h+
#   Dev空载4.5h无人察觉）：池席空载（无dispatched/accepted/building
#   绑票）持续≥30m ∧ 他席绑票 accepted>30m∨building>120m 未动
#   →升CTO裁（改派/入池/并行授权/带解禁时点延期）；30m无台账裁定痕
#   →升COS。机器只报警不改派——裁决归CTO/COS。episode 键
#   $CD/lb_<空载席> 态文件=epoch|cos_sent|ruled，条件消解即删档重计。
set -uo pipefail
DB="${O_NUDGE_DB:-/opt/o-research/share/tickets.db}"
SEND="${O_NUDGE_SEND:-/opt/o-research/bin/seat_send.sh}"
export SEAT_NAME=machine   # O-70940：cron 无 tmux——seat_send 来源 fail-closed 须显式机器身份
CD="${O_NUDGE_CD:-/tmp/ticket_nudge_cooldown}"; mkdir -p "$CD"
SNAP="${O_NUDGE_SNAP:-/tmp/ticket_nudge_wipblocked.tsv}"
: > "$SNAP"   # WIP-blocked 快照每拍重写=当前态非累积账
now=$(date +%s)

# 公池施工面册+WIP 判据单源=tools/opstool/ticket_wip.sh（O-99990：
# cos_scan dispatched 闸同判据共用——防第三套漂移口径）。
# 本件外部契约 O_NUDGE_POOL/O_NUDGE_WIP_MAX 映射保留（缺省同原值）。
. "$(dirname "$0")/ticket_wip.sh"
O_POOL_SEATS="${O_NUDGE_POOL:-Dev Dev2}"
O_POOL_WIP_MAX="${O_NUDGE_WIP_MAX:-1}"
export O_POOL_SEATS O_POOL_WIP_MAX
DISP_THR=90      # dispatched 超龄阈(分)——公池催领/直派催签同阈
DISP_CTO_THR=360 # 空席不领升级CTO阈(分)——4轮 hourly 冷却后仍无人领=无法领疑面

# free_seats —— 公池空席集（口径=lib pool_free_seats，stdout=空格串）
free_seats() { pool_free_seats "$DB"; }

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

# ══ O-100004 空载-滞留并存拍（编制§16律三——独立于上方逐票判责，
#   本拍判「席间错配」结构事实非单票债）：
LB_IDLE_MIN=30    # 空载持续阈(分)
LB_CTO_WIN=1800   # CTO裁决窗(秒)=30min,超时升COS
_pool_in=$(printf "'%s'," $O_POOL_SEATS); _pool_in="${_pool_in%,}"
for _is in $O_POOL_SEATS; do
  LB="$CD/lb_$_is"
  # ①本席负载=dispatched/accepted/building 绑票任一（编制§16口径三态）
  _ln=$(sqlite3 "$DB" "SELECT COUNT(*) FROM tickets WHERE assignee='$_is' AND state IN ('dispatched','accepted','building')" 2>/dev/null)
  if [ "${_ln:-0}" -gt 0 ]; then rm -f "$LB"; continue; fi
  # ②空载时长=本席最近签字龄（无签字史=视为空载满龄）
  _lts=$(sqlite3 "$DB" "SELECT MAX((ts-2440587.5)*86400) FROM transitions WHERE seat='$_is'" 2>/dev/null)
  _idle=9999
  if [ -n "$_lts" ]; then
    _idle=$(( (now - ${_lts%.*}) / 60 ))
    [ "$_idle" -ge "$LB_IDLE_MIN" ] || { rm -f "$LB"; continue; }
  fi
  # ③他席滞留集=池席绑票 accepted>30m∨building>120m（dispatched 不算滞留——
  #   直派超时归上方面判责，本拍不误报）
  _stuck=$(sqlite3 "$DB" "
    SELECT group_concat(tag,' ') FROM (
      SELECT t.ticket||'('||t.state||'/'||t.assignee||'/'||
        CAST(ROUND((julianday('now')-(
          SELECT tr.ts FROM transitions tr WHERE tr.ticket=t.ticket ORDER BY tr.id DESC LIMIT 1
        ))*1440) AS INTEGER)||'m)' AS tag
      FROM tickets t
      WHERE t.state IN ('accepted','building')
        AND t.assignee IN ($_pool_in) AND t.assignee != '$_is'
        AND (
          (t.state='accepted' AND (julianday('now')-(SELECT tr.ts FROM transitions tr WHERE tr.ticket=t.ticket ORDER BY tr.id DESC LIMIT 1))*1440 > 30)
          OR (t.state='building' AND (julianday('now')-(SELECT tr.ts FROM transitions tr WHERE tr.ticket=t.ticket ORDER BY tr.id DESC LIMIT 1))*1440 > 120)
        )
    )" 2>/dev/null)
  [ -n "$_stuck" ] || { rm -f "$LB"; continue; }
  _stk_in=$(echo "$_stuck" | tr ' ' '\n' | sed 's/(.*//' | sed "s/.*/'&'/" | paste -sd, -)
  _stk_seats=$(echo "$_stuck" | tr ' ' '\n' | sed 's/.*(\([^)]*\)).*/\1/' | cut -d/ -f2 | sort -u | sed "s/.*/'&'/" | paste -sd, -)
  if [ -f "$LB" ]; then
    _b=$(cat "$LB" 2>/dev/null); _ep="${_b%%|*}"; _rest="${_b#*|}"
    _cos="${_rest%%|*}"; _ru="${_rest##*|}"
    case "$_ep" in ''|*[!0-9]*) rm -f "$LB"; continue;; esac
    [ "${_ru:-0}" = "1" ] && continue   # 裁定在案——本episode压制不轰炸
    # 裁定痕三式(台账内可机判):①涉票CTO签字行(改派/重派/延期note)
    #   ②wip_auth涉票∨涉席(ticket NULL 席域授权)新行——表可能未建,败=0
    _jd="(${_ep}/86400.0+2440587.5)"
    _ct=$(sqlite3 "$DB" "SELECT COUNT(*) FROM transitions WHERE seat='CTO' AND ts > $_jd AND ticket IN ($_stk_in)" 2>/dev/null)
    _wa=$(sqlite3 "$DB" "SELECT COUNT(*) FROM wip_auth WHERE created_ts > $_jd AND (ticket IN ($_stk_in) OR (ticket IS NULL AND seat IN ('$_is',${_stk_seats})))" 2>/dev/null)
    if [ "${_ct:-0}" -gt 0 ] || [ "${_wa:-0}" -gt 0 ]; then
      echo "${_ep}|${_cos:-0}|1" > "$LB"
      audit "LB-${_is}" coexist "$_is" "-" 0 "idle_stuck_ruled" "-" "$_idle"
      echo "$(date +%H:%M:%S) 负载失衡裁定在案 $_is→抑制(滞留:$_stuck)"
      continue
    fi
    if [ "${_cos:-0}" != "1" ] && [ $((now - _ep)) -ge "$LB_CTO_WIN" ]; then
      bash "$SEND" COS "[负载失衡超时]${_is}空载+他席滞留并存超$((LB_CTO_WIN/60))m CTO未裁——${_stuck}；请COS裁决(改派/入池/并行授权/带解禁时点延期)" >/dev/null 2>&1
      echo "${_ep}|1|0" > "$LB"
      audit "LB-${_is}" coexist "$_is" "-" 0 "idle_stuck_cos" "COS" "$_idle"
      echo "$(date +%H:%M:%S) 负载失衡超时→COS $_is(滞留:$_stuck)"
    fi
    continue
  fi
  # 新episode:立档+升CTO(每episode各一报——条件消解删档后重报不属轰炸)
  echo "$now|0|0" > "$LB"
  bash "$SEND" CTO "[负载失衡升件]${_is}空载${_idle}m∧他席滞留在案: ${_stuck}——三选一裁决:①改派/释放入公池 ②wip_auth并行授权(带ttl) ③显式延期(带解禁时点/条件);台账裁定痕=wip_auth新行∨涉票CTO签;${LB_CTO_WIN}s无痕→升COS" >/dev/null 2>&1
  audit "LB-${_is}" coexist "$_is" "-" 0 "idle_stuck_cto" "CTO" "$_idle"
  echo "$(date +%H:%M:%S) 负载失衡升件→CTO $_is(空载${_idle}m 滞留:$_stuck)"
done
