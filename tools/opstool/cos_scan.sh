#!/bin/bash
# cos_scan.sh —— COS 值守扫描器（O-71180 控制面瓶颈根修）
#
# 定位：tickets.db+ops_event/ops_esc_pending 的**派生视图**——只产
# 「需要 COS 动作」的压缩态势，不是新真相源、不改票态、不自动派票、
# 不替 COS 决策。报完即退（cron 拍/手动触发皆可），无驻留。
#
# 分级（2026-12-09 编制令：CTO 接手工程运营——复审/部署/返工/催办）：
#   P0=高valence升件→seat_send COS（资金/风险裁决仍归 COS）；
#   P1=工程运营聚合→seat_send CTO；普通=只落快照。
#   COS_SCAN_DST_P0/COS_SCAN_DST_P1 可覆写。
# 去重：state 目录 fingerprint 记忆——同状态不重复通知；状态升级/
# 新增/超时越阈才通知；恢复发一条 resolved 摘要不刷屏；每 key
# 30min 最小通知间隔防 flap 轰炸（notified=0 挂起态下拍冷却过再补）。
#
# 用法：
#   cos_scan.sh                 真跑（通知+状态+快照）——cron 径
#   cos_scan.sh --dry-run       全量扫描打印 top actions，零通知零状态写
#   cos_scan.sh --trigger <key> 事件踢醒补点——他件可调强制重评
#
# 测试缝（桩测用，缺省真值）：COS_SCAN_DB / COS_SCAN_PSQL(脚本径,
# stdin 吃 SQL stdout 出行) / COS_SCAN_SEND(seat_send 替身) /
# COS_SCAN_STATE_DIR / COS_SCAN_NOW(epoch 覆写) / COS_SCAN_TRIAGE
# (deployed 终检分类 CSV——缺省 share/deployed47_triage_*.csv 实件,
# 后续 PG 派生分类面落地后换径不换语义)。
set -uo pipefail

DB="${COS_SCAN_DB:-/opt/o-research/share/tickets.db}"
# O-99990：公池 WIP 判据单源=tools/opstool/ticket_wip.sh（与
# ticket_nudge_watch 共用——防第三套漂移口径）。lib 缺席/半载=
# fail-open 退无 WIP 闸旧径（告警保守向——宁可误报不哑火，
# O-99600 stderr 吞 finding 静默丢实证教训）。
_WIPLIB="$(dirname "$0")/ticket_wip.sh"
[ -f "$_WIPLIB" ] && . "$_WIPLIB"
_WIPOK=0
declare -F pool_free_seats >/dev/null 2>&1 && declare -F seat_wip_full >/dev/null 2>&1 \
  && declare -F is_pool_seat >/dev/null 2>&1 && _WIPOK=1
[ "$_WIPOK" = 0 ] && echo "cos_scan: ticket_wip 判据缺席 $_WIPLIB——dispatched 走无WIP闸旧径" >&2
STATE_DIR="${COS_SCAN_STATE_DIR:-/opt/o-research/share/cos_scan}"
SEND="${COS_SCAN_SEND:-/opt/o-research/bin/seat_send.sh}"
SNAP="$STATE_DIR/latest.md"
STATE="$STATE_DIR/state.tsv"
NOW="${COS_SCAN_NOW:-$(date +%s)}"
NOWTS="$(date -u +%s)"
MODE="${1:---run}"
DST0="${COS_SCAN_DST_P0:-COS}"   # P0 高valence/钱径裁决→COS
DST1="${COS_SCAN_DST_P1:-CTO}"   # P1 工程运营聚合→CTO（编制令 2026-12-09）
COOLDOWN="${COS_SCAN_COOLDOWN:-1800}" # 每 key 最小通知间隔——flap 阻尼（桩测可覆 0）
# O-99610：deployed 终检分类面——cos_required=涉钱径/风险闸按保守
# 升COS（P0→COS）；cto_final=工程控制面 CTO 终检闭环；noise_closed=
# 验收噪声不进终检队列；track_only=转 COS 记事本/intake 持续跟踪
# 不阻塞工程终检（计数入快照不另件通知——跟踪非行动件）；CSV 未列=
# 待 CTO 分类（并入 CTO 面保守向）。CSV 缺席/读败=全未列退化——
# 标题口径仍对，分类计数如实报 unlisted。
TRIAGE_FILE="${COS_SCAN_TRIAGE:-$(ls -t /opt/o-research/share/deployed47_triage_*.csv 2>/dev/null | head -1)}" # tolerate: ls 败=空→TRIAGE_FILE 空→全未列退化（下方 -f 判守）
mkdir -p "$STATE_DIR"
# 并发闸：cron */15 与手动/--trigger 可叠跑——同拍双扫=双投递实证
# （13:30 cron+手动并发双发 P1→CTO）。flock -n 拍级互斥，后至即退。
if exec 9>"$STATE_DIR/.lock" 2>/dev/null; then # tolerate: 锁件开败退化无锁径继续扫
  flock -n 9 2>/dev/null || { echo "$(date -u '+%H:%M:%SZ') cos_scan skip——前拍在跑"; exit 0; }
fi

FINDINGS_FILE="$STATE_DIR/.findings.$$"
DEPLOYED_FILE="$STATE_DIR/.deployed.$$"
DEPLOYED_TS_FILE="$STATE_DIR/.deployed_ts.$$"  # O-100013：deployed票×末次转移epoch——裁决消费对拍基线
WIPB_FILE="$STATE_DIR/.wipblocked.$$"   # O-99990：WIP-blocked/排队 dispatched 计数面（只进快照不进 findings）
: > "$FINDINGS_FILE"; : > "$DEPLOYED_FILE"; : > "$WIPB_FILE"; : > "$DEPLOYED_TS_FILE"

# emit <key> <sev> <title> <detail> <sig>
emit() {
  printf '%s|%s|%s|%s|%s\n' "$1" "$2" "$3" "$4" "$5" >> "$FINDINGS_FILE"
}

# ── 采集①：票面停留超阈 ────────────────────────────────────────
# 阈值沿用 ticket_nudge_watch 责任链口径：
#   dispatched 60m / building 120m / closed 30m / reviewing 60m /
#   landed 30m / rejected 60m / deployed<24h=待 COS 终检窗
collect_tickets() {
  sqlite3 -separator '|' "$DB" "
SELECT t.ticket,t.state,COALESCE(t.assignee,''),COALESCE(t.prio,''),
  (SELECT (tr.ts-2440587.5)*86400 FROM transitions tr
    WHERE tr.ticket=t.ticket ORDER BY tr.id DESC LIMIT 1),
  (SELECT tr.seat FROM transitions tr
    WHERE tr.ticket=t.ticket ORDER BY tr.id DESC LIMIT 1),
  (SELECT substr(COALESCE(tr.note,''),1,400) FROM transitions tr
    WHERE tr.ticket=t.ticket ORDER BY tr.id DESC LIMIT 1)
FROM tickets t" 2>/dev/null | while IFS='|' read -r tk st asn prio lts lstseat lstnote; do
    [ -n "$tk" ] || continue
    [ -n "$lts" ] || lts=0
    age=$(( NOW - ${lts%.*} ))
    # O-100013 裁④：末次转移=裁决席(CTO/COS)延期/解禁/负载守恒裁→扫描
    # 消费裁决不产超时件（O-100003 实证：带解禁时点延期裁在账仍逐拍
    # 重报）。解禁时点可解=段内 ISO 绝对时/Nh/Nd 相对裁时点——未来压至
    # 时点、已过照报；不可解=压 24h 帽（裁决陈旧须复审再裁，防永久静默）。
    case "$lstseat" in CTO|COS) ;; *) lstseat="";; esac
    if [ -n "$lstseat" ] && printf '%s' "$lstnote" | grep -qE '延期|解禁|负载守恒裁|排期裁'; then
      _seg=$(printf '%s' "$lstnote" | grep -oE '解禁[^;；|]+' | head -1)
      _unban=""
      _iso=$(printf '%s' "$_seg" | grep -oE '20[0-9]{2}-[0-9]{2}-[0-9]{2}[T ][0-9]{2}:[0-9]{2}(:[0-9]{2})?(\.[0-9]+)?(Z|[+-][0-9]{2}:?[0-9]{2})?' | head -1)
      [ -n "$_iso" ] && _unban=$(date -u -d "$_iso" +%s 2>/dev/null || true) # tolerate: ISO解析败=空→落Nh/24h帽分支（裁决消费保守向，不产误抑也不误放）
      if [ -z "$_unban" ]; then
        _nh=$(printf '%s' "$_seg" | grep -oE '[0-9]+[hd]' | head -1)
        case "$_nh" in
          *h) _unban=$(( ${lts%.*} + ${_nh%h}*3600 ));;
          *d) _unban=$(( ${lts%.*} + ${_nh%d}*86400 ));;
        esac
      fi
      _sup=0
      if [ -n "$_unban" ]; then
        [ "$_unban" -gt "$NOW" ] && _sup=1
      else
        [ "$age" -lt 86400 ] && _sup=1
      fi
      [ "$_sup" = 1 ] && continue
    fi
    case "$st" in
      dispatched)
        # O-99990 WIP 语义对齐 ticket_nudge_watch（判据单源 ticket_wip.sh）：
        # 公池双席满WIP=WIP-blocked 非欠债不emit只计数；指定席满编=
        # 排队不报警；空席在册/席闲才按超时归责。lib 缺席=fail-open 旧径。
        _wb=""
        if [ "$_WIPOK" = 1 ]; then
          if [ -z "$asn" ]; then
            [ -z "$(pool_free_seats "$DB")" ] && _wb="pool"
          elif is_pool_seat "$asn" && seat_wip_full "$DB" "$asn"; then
            _wb="seat"
          fi
        fi
        if [ -n "$_wb" ]; then
          echo "$_wb|$tk" >> "$WIPB_FILE"
        elif [ "$age" -ge 3600 ]; then
          emit "tk:$tk:dispatched" P1 "票 $tk dispatched 超时未接" \
            "assignee=${asn:-公池} 阈60m 实停$((age/60))m prio=$prio" "dispatched"
          # 空席在册仍无人领≥6h（nudge DISP_CTO_THR 同阈）=疑spec/优先级/
          # 依赖阻塞「无法领」面——升CTO裁派单质量，防黑洞
          [ -z "$asn" ] && [ "$age" -ge 21600 ] && \
            emit "tk:$tk:pool_unclaimed" P1 "票 $tk 公池空席不领超6h疑无法领" \
              "空席在册仍无人领 实停$((age/60))m prio=$prio——CTO裁派单质量/改派/废票" "pool_unclaimed"
        fi;;
      building)   [ "$age" -ge 7200 ] && \
        emit "tk:$tk:building" P1 "票 $tk building 超时" \
          "assignee=$asn 阈120m 实停$((age/60))m prio=$prio" "building";;
      closed)     [ "$age" -ge 1800 ] && \
        emit "tk:$tk:unreviewed" P1 "票 $tk closed 未复审" \
          "Land 阈30m 实停$((age/60))m——收口踢回链卡点" "closed";;
      reviewing)  [ "$age" -ge 3600 ] && \
        emit "tk:$tk:reviewstuck" P1 "票 $tk reviewing 卡住" \
          "Land 阈60m 实停$((age/60))m" "reviewing";;
      landed)     [ "$age" -ge 1800 ] && \
        emit "tk:$tk:landedwait" P1 "票 $tk landed 待部署" \
          "阈30m 实停$((age/60))m" "landed";;
      rejected)   [ "$age" -ge 3600 ] && \
        emit "tk:$tk:reworkwait" P1 "票 $tk rejected 未返工" \
          "assignee=$asn 阈60m 实停$((age/60))m——驳回三件套在 note" "rejected";;
      deployed)   [ "$age" -lt 86400 ] && [ "$age" -ge 0 ] && {
        echo "$tk" >> "$DEPLOYED_FILE"
        echo "$tk|${lts%.*}" >> "$DEPLOYED_TS_FILE";};;  # 聚合——逐票轰炸=噪音非信号；lts 供裁决消费对拍
    esac
  done
}
# 注意：emit 写文件不走变量——管道子壳写文件安全（上行同型先例）。

# ── 采集②：PG 面（esc_pending+部署/landpipe 败+transit stuck）─────
# 单条 ssh+psql 批查——行首标签定族，解析零猜。
PGSQL='SELECT '"'"'ESC|'"'"'||id||'"'"'|'"'"'||esc_class||'"'"'|'"'"'||esc_scope||'"'"'|'"'"'||valence||'"'"'|'"'"'||age_s
  FROM ops_esc_pending ORDER BY valence DESC, id LIMIT 12;
SELECT '"'"'TRANSIT|'"'"'||n||'"'"'|'"'"'||oldest_s FROM
  (SELECT count(*) n, COALESCE(max(extract(epoch from now()-initiated_at))::int,0) oldest_s
   FROM fin_transit_intent WHERE state='"'"'stuck'"'"') x;
SELECT '"'"'DEPLOYFAIL|'"'"'||n||'"'"'|'"'"'||mx FROM
  (SELECT count(*) n, COALESCE(max(id),0) mx FROM ops_event
   WHERE seat='"'"'DEPLOY'"'"' AND event='"'"'部署'"'"' AND note ~ '"'"'rc=[1-9]'"'"'
     AND ts>now()-interval '"'"'24 hours'"'"') x;
SELECT '"'"'LANDFAIL|'"'"'||n||'"'"'|'"'"'||mx FROM
  (SELECT count(*) n, COALESCE(max(id),0) mx FROM ops_event
   WHERE event='"'"'落地'"'"' AND note ~ '"'"'deploy=fail'"'"'
     AND ts>now()-interval '"'"'24 hours'"'"') x;
SELECT concat_ws('"'"'|'"'"','"'"'ADJUD'"'"',m[1],max(extract(epoch from e.ts))::bigint) FROM
  ops_event e, regexp_matches(e.note,'"'"'O-[0-9]{4,}'"'"','"'"'g'"'"') AS m
  WHERE (e.event='"'"'裁决'"'"' OR (e.seat IN ('"'"'COS'"'"','"'"'CTO'"'"')
    AND e.note ~ '"'"'终检|裁决|裁定|验收通过'"'"'))
    AND e.ts>now()-interval '"'"'14 days'"'"' GROUP BY m[1];
SELECT concat_ws('"'"'|'"'"','"'"'INTAKE'"'"',untr,tri,wcos,wown,blk,prom,closed,p1,tmo,maxage_h) FROM
  (SELECT count(*) FILTER (WHERE state='"'"'open'"'"') untr,
          count(*) FILTER (WHERE state='"'"'triaged'"'"') tri,
          count(*) FILTER (WHERE state='"'"'waiting_cos'"'"') wcos,
          count(*) FILTER (WHERE state='"'"'waiting_owner'"'"') wown,
          count(*) FILTER (WHERE state='"'"'blocked'"'"') blk,
          count(*) FILTER (WHERE state='"'"'promoted'"'"') prom,
          count(*) FILTER (WHERE state='"'"'closed'"'"') closed,
          count(*) FILTER (WHERE prio=1 AND state NOT IN ('"'"'closed'"'"','"'"'promoted'"'"')) p1,
          count(*) FILTER (WHERE timeout_ts<now() AND state NOT IN ('"'"'closed'"'"','"'"'promoted'"'"')) tmo,
          COALESCE((max(EXTRACT(EPOCH FROM now()-first_seen)) FILTER (WHERE state NOT IN ('"'"'closed'"'"','"'"'promoted'"'"')))::int/3600,0) maxage_h
   FROM ops_cto_intake) x;'

collect_pg_rows() {
  if [ -z "${COS_SCAN_PSQL:-}" ]; then
    # O-99600：pg stderr 不再吞——SQL 错（如类型错）静默丢 finding 实证
    # （INTAKE text||bigint 整批断供门铃永不响）；stderr 直通脚本面
    # cron 落 /tmp/cos_scan.log、手动跑即见 ERROR 行。
    printf '%s\n' "$PGSQL" | ssh sg "docker exec -i o-postgres psql -U o -d o -qAt"
  else
    printf '%s\n' "$PGSQL" | bash "$COS_SCAN_PSQL"
  fi
}

collect_tickets   # 票面停留超阈
# deployed<24h 聚合——O-99610 口径修正：不再「N 票待 COS 终检」全量
# 压 COS——经 triage CSV 三分类：cos_required=涉钱径/风险闸按保守
# 升COS（独立 P0 件直达 COS）；cto_final=CTO 工程终检闭环；
# noise_closed=验收噪声不进终检队列；CSV 未列=待 CTO 分类并入 CTO 面。
# 聚合标题=「待 CTO 分类终检」——终检权属 CTO，COS 只收 cos_required
# 子集（编制令 2026-12-09：工程终检归 CTO，资金/风险裁决仍归 COS）。
if [ -s "$DEPLOYED_FILE" ]; then
  # O-100013 裁①：裁决消费——deployed 票若裁决行（event='裁决'∨
  # COS/CTO 席 note 载终检/裁决/裁定/验收通过且引票号）epoch 晚于本票
  # deployed 转移→出签名不重报（O-99995 #103221 终检后仍重报三例实证）。
  # 归 track_only 计数面：快照可见、不进通知清单。裁决早于部署=不消费。
  declare -A ADJTS=() LTS=()
  [ -f "$DEPLOYED_TS_FILE" ] && while IFS='|' read -r _t _e; do
    [ -n "$_t" ] && LTS["$_t"]="${_e:-0}"
  done < "$DEPLOYED_TS_FILE"
  while IFS='|' read -r _tag _tk _ts; do
    [ "$_tag" = "ADJUD" ] && [ -n "$_tk" ] && ADJTS["$_tk"]="${_ts:-0}"
  done < <(collect_pg_rows | grep '^ADJUD|' || true) # tolerate: ADJUD行缺席=零裁决在案全量照报（保守向——宁可多报不吞真阳性）
  # 分类表装载：ticket→class（CSV 二列，reason 列用全角逗号不撞 -F,）
  declare -A TCLASS=()
  if [ -n "$TRIAGE_FILE" ] && [ -f "$TRIAGE_FILE" ]; then
    while IFS=, read -r tt tc _rest; do
      [ "$tt" = "ticket" ] && continue
      [ -n "$tt" ] && [ -n "$tc" ] && TCLASS["$tt"]="$tc"
    done < "$TRIAGE_FILE"
  fi
  cn=0; cf=0; nu=0; nz=0; ntot=0; nk=0
  COSL=""; CTOL=""; TKOL=""
  while IFS= read -r tk; do
    [ -n "$tk" ] || continue
    # 裁决消费：裁决epoch>deployed转移epoch→track_only 面不重报
    if [ "${ADJTS[$tk]:-0}" -gt "${LTS[$tk]:-0}" ] 2>/dev/null; then
      nk=$((nk+1)); TKOL="$TKOL $tk"; continue
    fi
    tc="${TCLASS[$tk]:-}"
    case "$tc" in
      cos_required) cn=$((cn+1)); COSL="$COSL $tk"; ntot=$((ntot+1));;
      cto_final)    cf=$((cf+1)); CTOL="$CTOL $tk"; ntot=$((ntot+1));;
      noise_closed) nz=$((nz+1));;
      track_only)   nk=$((nk+1)); TKOL="$TKOL $tk";;
      *)            nu=$((nu+1)); CTOL="$CTOL $tk"; ntot=$((ntot+1));;
    esac
  done < "$DEPLOYED_FILE"
  # 清单截12票——全量清单属快照面；注字面实证 ~2KB 消息注字三败
  dlist=$(printf '%s\n' "$COSL $CTOL" | tr ' ' '\n' | sed '/^$/d' | sort | head -12 | paste -sd, -)
  [ "$ntot" -gt 12 ] && dlist="$dlist,…等$ntot票"
  dh=$(sort "$DEPLOYED_FILE" | sha256sum | cut -c1-12)
  tklist=$(printf '%s' "$TKOL" | tr ' ' '\n' | sed '/^$/d' | sort | head -8 | paste -sd, -)
  emit "tk:deployed:finalcheck" P1 \
    "deployed 待 CTO 分类终检 $ntot 票（cos_required=$cn cto_final=$cf noise_closed=$nz track_only=$nk 未列=$nu）" \
    "24h窗:$dlist——cos_required 子集已另件升COS；未列=CSV外新票待CTO分类${tklist:+；track_only:$tklist}" \
    "n$ntot.c$cn.f$cf.u$nu.z$nz.k$nk.h$dh"
  # cos_required 子集升 COS——涉钱径/风险闸按保守原则，P0 即时件
  # 只载子集清单（不混 cto_final/noise）——COS 压力面=真裁决域
  if [ "$cn" -gt 0 ]; then
    clist=$(printf '%s' "$COSL" | tr ' ' '\n' | sed '/^$/d' | sort | head -12 | paste -sd, -)
    [ "$cn" -gt 12 ] && clist="$clist,…等${cn}票"
    emit "tk:deployed:cosreq" P0 \
      "deployed cos_required 终检 $cn 票——涉钱径/风险面升COS" \
      "清单:$clist——CTO 整理事实包后 COS 终检" "c$cn.h$dh"
  fi
fi
declare -A ADJTS=()   # O-100013：票→末次裁决epoch（COS/CTO终检·裁决·裁定行载票号）
while IFS='|' read -r tag f1 f2 f3 f4 f5 f6 f7 f8 f9 f10; do
  case "$tag" in
    ADJUD) [ -n "$f1" ] && ADJTS["$f1"]="${f2:-0}";;
    ESC)
      # valence>=80=P0 立即；>=55=P1 聚合；余=快照面不通知
      sev=""
      [ "${f4:-0}" -ge 80 ] 2>/dev/null && sev=P0
      { [ "${f4:-0}" -ge 55 ] 2>/dev/null && [ -z "$sev" ]; } && sev=P1
      [ -n "$sev" ] && emit "esc:$f1" "$sev" "升件#$f1 $f2/$f3 valence=$f4" \
        "age=$(( ${f5:-0} / 3600 ))h 待裁" "v$f4";;
    TRANSIT)
      [ "${f1:-0}" -gt 0 ] 2>/dev/null && emit "transit:stuck" P1 \
        "transit stuck 在途 $f1 条" "最老$(( ${f2:-0} / 3600 ))h——venue 凭据/对账面" "n$f1";;
    DEPLOYFAIL)
      [ "${f1:-0}" -gt 0 ] 2>/dev/null && emit "deploy:rcfail24h" P1 \
        "24h 部署 rc≠0 共 $f1 笔" "最新ops_event#$f2——deployed-sha 基线核对" "n$f1.m$f2";;
    LANDFAIL)
      [ "${f1:-0}" -gt 0 ] 2>/dev/null && emit "landpipe:deployfail24h" P1 \
        "24h landpipe deploy=fail 共 $f1 笔" "最新ops_event#$f2" "n$f1.m$f2";;
    INTAKE)
      # O-99560 票B门铃+O-99670 五段口径+O-99720 门铃语义根修：
      # INTAKE|untriaged|triaged|waiting_cos|waiting_owner|blocked|
      # promoted|closed|prio1|timeout|maxage_h——禁 open 总数混淆
      # 未处理与在途。O-99720：响铃=untriaged>20 ∨ prio1/timeout/
      # blocked 任一>0（修前要求可动作面∧告警面双满，untriaged=57
      # 无告警旗标时永静默=假阴性实证）；resolved 仅在 untriaged
      # <=20 且三闸全 0 时自然出账。门铃非清单本体，指路
      # ctointake.sh top。
      if [ $(( ${f1:-0} )) -gt 20 ] 2>/dev/null || \
         [ $(( ${f8:-0}+${f9:-0}+${f5:-0} )) -gt 0 ] 2>/dev/null; then
        # 指路须在 title——P1 聚合件剥 detail（' — ' 后全删），放 detail=永不到席
        emit "intake:backlog" P1 \
          "CTO intake 积压 untriaged=$f1 triaged=$f2 waiting_cos=$f3 prio1=$f8 超时=$f9 阻塞=$f5 最老${f10}h——ctointake.sh top" \
          "在途余段 waiting_owner=$f4 promoted=$f6 closed=$f7——门铃非清单本体——明细 share/cos_scan/latest.md" \
          "u$f1.t$f2.w$f3.wo$f4.b$f5.p$f6.c$f7.p1$f8.to$f9.m$f10"
      fi;;
  esac
done < <(collect_pg_rows)

# ── 快照恒写（普通状态唯一面+dry-run 取证面）─────────────────────
write_snapshot() {
  local _wp _ws
  _wp=$(grep -c '^pool|' "$WIPB_FILE" 2>/dev/null); _wp=${_wp:-0}
  _ws=$(grep -c '^seat|' "$WIPB_FILE" 2>/dev/null); _ws=${_ws:-0}
  {
    echo "# cos_scan 快照 $(date -u '+%Y-%m-%dT%H:%M:%SZ') mode=$MODE findings=$(grep -c . "$FINDINGS_FILE" 2>/dev/null || echo 0) wipblk_pool=$_wp wipblk_seat=$_ws"
    echo
    while IFS='|' read -r k s t d g; do
      [ -n "$k" ] && printf -- '- **%s** %s — %s\n' "$s" "$t" "$d"
    done < "$FINDINGS_FILE"
    if [ "$((_wp+_ws))" -gt 0 ]; then
      echo
      echo "## WIP-blocked/排队 dispatched（非欠债不归责——O-99990 对齐 nudge 语义）"
      sed -e 's/^pool|/pool /' -e 's/^seat|/seat /' "$WIPB_FILE" | while IFS= read -r _l; do
        [ -n "$_l" ] && echo "- $_l"
      done
    fi
  } > "$SNAP" 2>/dev/null || true # tolerate: 快照写败不翻扫面 rc——下拍重写
}

# ── 指纹比对+通知决策 ──────────────────────────────────────────
# state.tsv 行：fp \t key \t sev \t first_ts \t last_notify_ts \t notified(0/1)
P0MSG=""; P1LINES=""; RESOLVED0=""; RESOLVED1=""
NEWSTATE="$STATE_DIR/.state.$$"
: > "$NEWSTATE"

# findings 侧：fp=sha1(key|sig)——sig 变=状态变=新指纹
TRIGKEY="${2:-}"
while IFS='|' read -r key sev title detail sig; do
  [ -n "$key" ] || continue
  fp=$(printf '%s|%s' "$key" "$sig" | sha256sum | cut -c1-16)
  # state 查找（key 唯一）
  srow=$(awk -F'\t' -v k="$key" '$2==k{print; exit}' "$STATE" 2>/dev/null)
  soldfp=""; snts=0; sntf=0; sfts=0
  if [ -n "$srow" ]; then
    soldfp=$(echo "$srow" | cut -f1)
    sfts=$(echo "$srow" | cut -f4)
    snts=$(echo "$srow" | cut -f5)
    sntf=$(echo "$srow" | cut -f6)
  fi
  do_notify=0
  if [ -n "$TRIGKEY" ] && [ "$key" = "$TRIGKEY" ]; then
    do_notify=1            # --trigger 显式点名=强制重报（事件踢醒补点）
  elif [ -z "$srow" ]; then
    do_notify=1            # 新 key=新增态
  elif [ "$soldfp" != "$fp" ]; then
    # fp 变=状态变——冷却过则通知（升级/新增证据）
    [ $(( NOWTS - ${snts:-0} )) -ge "$COOLDOWN" ] && do_notify=1
  elif [ "${sntf:-0}" = "0" ]; then
    # 同 fp 但上次通知被冷却挂起——冷却过补发
    [ $(( NOWTS - ${snts:-0} )) -ge "$COOLDOWN" ] && do_notify=1
  fi
  nts=$NOWTS; ntf=0
  if [ "$do_notify" = 1 ]; then
    case "$sev" in
      P0) P0MSG+="• $title — $detail"$'\n';;
      P1) P1LINES+="• $title — $detail"$'\n';;
    esac
    nts=$NOWTS; ntf=1
  else
    # 未通知：保留下拍再评的 last_notify（新 key 无通知面=sev 外不记）
    nts=${snts:-0}; ntf=${sntf:-0}
  fi
  # sev 无通知面（理论上不会——emit 只产 P0/P1）也落 state 防丢
  [ -n "$sfts" ] || sfts=$NOWTS
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$fp" "$key" "$sev" "$sfts" "$nts" "$ntf" >> "$NEWSTATE"
done < "$FINDINGS_FILE"

# resolved：state 有 notified=1 而本拍 findings 无 key=已恢复
if [ -f "$STATE" ]; then
  while IFS=$'\t' read -r fp key sev fts nts ntf; do
    [ -n "$key" ] || continue
    [ "${ntf:-0}" = "1" ] || continue
    if ! grep -qF "$key|" "$FINDINGS_FILE"; then
      [ "$sev" = "P0" ] && RESOLVED0+="• $key"$'\n' || RESOLVED1+="• $key"$'\n'
    fi
  done < "$STATE"
fi

write_snapshot # 快照恒写——dry-run 亦留取证面（零通知零状态记忆）

# ── dry-run：打印 top actions 即退，零通知零状态写 ──────────────
if [ "$MODE" = "--dry-run" ]; then
  echo "== cos_scan dry-run $(date -u '+%H:%M:%SZ') =="
  while IFS='|' read -r k s t d g; do
    [ -n "$k" ] && printf '  [%s] %s — %s\n' "$s" "$t" "$d"
  done < "$FINDINGS_FILE"
  echo "-- 通知面: P0=$(printf '%s' "$P0MSG" | grep -c . || true) P1=$(printf '%s' "$P1LINES" | grep -c . || true) resolved=$(( $(printf '%s' "$RESOLVED0" | grep -c . || true) + $(printf '%s' "$RESOLVED1" | grep -c . || true) ))" # tolerate: 计数回退零值非失败面
  rm -f "$FINDINGS_FILE" "$NEWSTATE" "$DEPLOYED_FILE" "$DEPLOYED_TS_FILE" "$WIPB_FILE"
  exit 0
fi

notify_cos() { # <dst> <标题> <正文> —— rc 透传（0=已达）
  # 自动件恒标 machine 真源（O-99610 补scope）：TMUX 上下文里 seat_send
  # src=#S 会把宿主席名冒充扫描器来源（Dev2 实证 22:16Z 误显）——
  # env -u TMUX 走白名单位；投递径 send-keys -t 席名 不依赖 TMUX 变量。
  local dst="$1" msg="[COS扫描] $2
$3"
  env -u TMUX SEAT_NAME=machine bash "$SEND" "$dst" "$msg" >>"$STATE_DIR/send.log" 2>&1
}

# 注字面治理（seat_send 注字三败实证：~2KB 多行消息被 TUI 折叠成
# [Pasted text] 占位→tok 验字永不现形→注字三败且粘贴滞留输入框）：
#   P0 留 detail 截6条；P1 剥 detail 只留标题截8条；resolved 截8条。
#   明细一律指路 share/cos_scan/latest.md 快照面。
capmsg(){ # <max> —— stdin 行截断+余量指路（先整吞再计——grep -c 会吃光 stdin）
  local max="$1" buf n
  buf=$(cat)
  n=$(printf '%s\n' "$buf" | grep -c . || true) # tolerate: 计数回退非失败面
  if [ "$n" -gt "$max" ]; then
    printf '%s\n' "$buf" | head -"$max"
    echo "…余$((n-max))件——明细 share/cos_scan/latest.md"
  else
    printf '%s\n' "$buf"
  fi
}
p1n=$(printf '%s' "$P1LINES" | grep -c . || true) # tolerate: 计数回退非失败面
P0MSG=$(printf '%s' "$P0MSG" | capmsg 6)
P1LINES=$(printf '%s' "$P1LINES" | sed 's/ — .*$//' | capmsg 8)
RESOLVED0=$(printf '%s' "$RESOLVED0" | capmsg 8)
RESOLVED1=$(printf '%s' "$RESOLVED1" | capmsg 8)

P0FAIL=0; P1FAIL=0
[ -n "$P0MSG" ] && { notify_cos "$DST0" "P0 即时裁决 $(printf '%s' "$P0MSG" | grep -c .)件" "$P0MSG" || P0FAIL=1; }
sleep 0.3 # seat_send 串行——同拍两条防注字竞态
[ -n "$P1LINES" ] && { notify_cos "$DST1" "P1 聚合 ${p1n:-$(printf '%s' "$P1LINES" | grep -c .)}件" "$P1LINES" || P1FAIL=1; }
sleep 0.3
[ -n "$RESOLVED0" ] && notify_cos "$DST0" "已恢复 $(printf '%s' "$RESOLVED0" | grep -c .)件" "$RESOLVED0"
[ -n "$RESOLVED1" ] && notify_cos "$DST1" "已恢复 $(printf '%s' "$RESOLVED1" | grep -c .)件" "$RESOLVED1"

# 发送败→对应 sev 键 ntf=0 nts=0——下拍即重试，升级/新增不被吞
# （state 先记后送的次序坑：拒发行若 ntf=1 落账=永判已报）
if [ "$P0FAIL" = 1 ] || [ "$P1FAIL" = 1 ]; then
  # 只复位本拍真通知的键（nts=NOWTS 且 ntf=1）——同 fp 老已报键不动，
  # 否则 P0 发送败会把历史 P0 全部打回待重报=过度通知
  awk -F'\t' -v p0="$P0FAIL" -v p1="$P1FAIL" -v nt="$NOWTS" 'BEGIN{OFS="\t"}
    (($3=="P0"&&p0==1)||($3=="P1"&&p1==1)) && $5==nt && $6==1 {$5=0;$6=0} {print}' \
    "$NEWSTATE" > "$NEWSTATE.adj" 2>/dev/null && mv "$NEWSTATE.adj" "$NEWSTATE"
fi

# state 落盘：新态文件=本拍 findings 全键（消亡键自然出账=resolved 已记）
mv "$NEWSTATE" "$STATE" 2>/dev/null || true # tolerate: state写败下拍findings重建记忆
rm -f "$FINDINGS_FILE" "$DEPLOYED_FILE" "$DEPLOYED_TS_FILE" "$WIPB_FILE" "$NEWSTATE.adj"

# O-99770：扫描拍尾踹 CTO supervisor 判定件——state 有已报键(ntf=1)即踹
# （触发面/空闲/冷却/预算全归 cto_supervisor 自判——钦定：扫描器只踹
# 不判，防扫描器散踹 tmux；unit 未装/踹败=静默，o-cto-dispatch.timer 兜底）。
# 测试缝：COS_SCAN_CTO_KICK=覆写踹命令（置空=禁踹）。
_ctokick="${COS_SCAN_CTO_KICK-systemctl --user start o-cto-dispatch.service}"
if [ -n "$_ctokick" ] && [ -f "$STATE" ] \
   && awk -F'\t' '$6==1{f=1} END{exit !f}' "$STATE" 2>/dev/null; then
  $_ctokick >/dev/null 2>&1 || true # tolerate: 踹败不翻扫描面
fi
echo "$(date -u '+%H:%M:%SZ') cos_scan done p0=$(printf '%s' "$P0MSG" | grep -c . || true) p1=$(printf '%s' "$P1LINES" | grep -c . || true) resolved=$(( $(printf '%s' "$RESOLVED0" | grep -c . || true) + $(printf '%s' "$RESOLVED1" | grep -c . || true) )) findings=$(grep -c . "$STATE" 2>/dev/null || echo 0) sendfail=$((P0FAIL+P1FAIL))" # tolerate: done行计数回退非失败面
