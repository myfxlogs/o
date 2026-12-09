#!/bin/bash
# ctointake.sh —— CTO 需求自取环 CLI（工单O-99560 票B/L3）
#
# 定位：ops_cto_intake（fin_0385 只读派生 view）+ ops_cto_triage
# （唯一分诊写径）的**薄壳**——PG ops_event 语义层是唯一真源；
# 本件零平行账、零状态写（除 metrics --write 量表与 triage 分诊，
# 皆走既有写径）。快照件=derived/rebuildable，非真相。
#
# 用法：
#   ctointake.sh top [N]                    最该处理项（prio→valence→aging）
#   ctointake.sh list [--state S] [--class C] [--source SRC] [--limit N]
#   ctointake.sh show <dedupe_key>          单件全字段+最新分诊+下一步
#   ctointake.sh metrics [--write]          积压量表（五段 open_untriaged/
#                                           triaged/waiting_cos/promoted/closed
#                                           +aging/top_prio/分类/超时/阻塞）；
#                                           --write 落 ops_event 量表
#                                           ticket=cto_intake_backlog
#   ctointake.sh snapshot                   派生快照→share/cto_intake/latest.md
#   ctointake.sh triage <hou|esc|desk> <id> <cto_auto|cos_decision|
#                        owner_redline|noise_duplicate> [payload-json]
#
# 铁律：启动/压缩后/被踢醒/空闲先跑 top——seatmail/门铃只是铃，
# 清单本体=本 view（设计正本 cto_intake_design_20261209 §5）。
#
# 测试缝（桩测用，缺省真值）：CTO_INTAKE_PSQL(脚本径,stdin吃SQL
# stdout出行) / CTO_INTAKE_SNAP(快照件路径) / CTO_INTAKE_NOW(epoch)。
set -uo pipefail

PSQL_RUN() { # stdin=SQL → stdout=行；rc 透传（写径败 loud）
  # ON_ERROR_STOP=1：函数 RAISE/语法错→rc=3 不装成功；stderr 不吞——
  # 服务端拒因（evidence必填/escalate_to/复活闸…）须可读不静默
  if [ -n "${CTO_INTAKE_PSQL:-}" ]; then
    bash "$CTO_INTAKE_PSQL"
  else
    ssh sg "docker exec -i o-postgres psql -U o -d o -qAt -v ON_ERROR_STOP=1"
  fi
}
SNAP="${CTO_INTAKE_SNAP:-/opt/o-research/share/cto_intake/latest.md}"
NOW="${CTO_INTAKE_NOW:-$(date +%s)}"

# safe_key —— dedupe_key/过滤值只收机读字符集（SQL 注入面收窄：
# 参数直嵌 SQL 文本，白名单外 loud 拒）
safe_key() { [[ "$1" =~ ^[A-Za-z0-9:._/*-]+$ ]]; }

INTAKE_COLS='source,target_id,dedupe_key,class,scope,valence,first_seen,last_seen,hits,state,triage,prio,title,evidence,note,age_s,last_action,next_step,timeout_ts,blocked_reason,escalate_to'
ROWFMT='source||'"'"'|'"'"'||target_id||'"'"'|'"'"'||dedupe_key||'"'"'|'"'"'||COALESCE(class,'"'"'-'"'"')||'"'"'|'"'"'||COALESCE(scope,'"'"'-'"'"')||'"'"'|'"'"'||COALESCE(valence::text,'"'"'-'"'"')||'"'"'|'"'"'||state||'"'"'|'"'"'||COALESCE(prio::text,'"'"'-'"'"')||'"'"'|'"'"'||COALESCE(age_s::text,'"'"'-'"'"')||'"'"'|'"'"'||COALESCE(hits::text,'"'"'1'"'"')||'"'"'|'"'"'||left(regexp_replace(COALESCE(title,'"'"''"'"'),E'"'"'\\s+'"'"','"'"' '"'"','"'"'g'"'"'),70)'

# base_where —— 动作面=未终态（closed/promoted 不进待办）
BASE_WHERE="state NOT IN ('closed','promoted')"

# SEG_SQL —— 五段口径单源（O-99670）：state→规格名映射，open=无分诊
# →open_untriaged；waiting_owner/blocked 如实名保留不藏。metrics/top
# 同引——禁 open 总数混淆未处理与在途。
SEG_SQL="SELECT 'seg|'||seg||'|'||count(*) FROM (SELECT CASE state WHEN 'open' THEN 'open_untriaged' ELSE state END AS seg FROM ops_cto_intake) x GROUP BY seg ORDER BY CASE seg WHEN 'open_untriaged' THEN 1 WHEN 'triaged' THEN 2 WHEN 'waiting_cos' THEN 3 WHEN 'waiting_owner' THEN 4 WHEN 'blocked' THEN 5 WHEN 'promoted' THEN 6 WHEN 'closed' THEN 7 ELSE 8 END;"

cmd_top() {
  local n="${1:-20}"
  [[ "$n" =~ ^[0-9]+$ ]] || { echo "top N 须整数 got=$n" >&2; exit 2; }
  # 五段分桶行（O-99670）——seg 采集败不连坐主面（segs 空=行缺席）
  local segline
  segline=$(printf '%s\n' "$SEG_SQL" | PSQL_RUN | awk -F'|' '$1=="seg"{printf "%s=%s ",$2,$3}' | sed 's/ $//')
  printf "SELECT %s FROM ops_cto_intake WHERE %s ORDER BY prio ASC, COALESCE(valence,0) DESC, age_s DESC NULLS LAST, dedupe_key LIMIT %d;\n" \
    "$ROWFMT" "$BASE_WHERE" "$n" | PSQL_RUN | {
    echo "== cto_intake top（未终态 prio↑ valence↓ aging↓）=="
    [ -n "$segline" ] && echo "  分桶 $segline"
    local i=0
    while IFS='|' read -r src tid dk cls scp val st pr age hits title; do
      [ -n "$dk" ] || continue
      i=$((i+1))
      printf '%2d. [p%s v%s %sh×%s] %s:%s %s/%s — %s\n' \
        "$i" "${pr:--}" "${val:--}" "$(( ${age:-0} / 3600 ))" "${hits:-1}" \
        "$src" "$tid" "${cls:--}" "${scp:--}" "$title"
      printf '    dk=%s state=%s\n' "$dk" "$st"
    done
    if [ "$i" = 0 ]; then echo "（空——无未终态 intake 项）"; fi
  }
}

cmd_list() {
  local fstate="" fclass="" fsrc="" limit=50
  while [ $# -gt 0 ]; do
    case "$1" in
      --state)  fstate="$2"; shift 2;;
      --class)  fclass="$2"; shift 2;;
      --source) fsrc="$2";  shift 2;;
      --limit)  limit="$2"; shift 2;;
      *) echo "list 未知参 $1" >&2; exit 2;;
    esac
  done
  [[ "$limit" =~ ^[0-9]+$ ]] || { echo "limit 须整数" >&2; exit 2; }
  for v in "$fstate" "$fclass" "$fsrc"; do
    [ -z "$v" ] || safe_key "$v" || { echo "过滤值非法字符集: $v" >&2; exit 2; }
  done
  local w="$BASE_WHERE"
  [ -n "$fstate" ] && w="$w AND state='$fstate'"
  [ -n "$fclass" ] && w="$w AND class='$fclass'"
  [ -n "$fsrc" ]   && w="$w AND source='$fsrc'"
  printf "SELECT %s FROM ops_cto_intake WHERE %s ORDER BY prio ASC, age_s DESC NULLS LAST, dedupe_key LIMIT %d;\n" \
    "$ROWFMT" "$w" "$limit" | PSQL_RUN | {
    echo "== cto_intake list（$w）=="
    while IFS='|' read -r src tid dk cls scp val st pr age hits title; do
      [ -n "$dk" ] || continue
      printf '%s:%s p%s v%s %sh state=%s hits=%s %s/%s — %s\n' \
        "$src" "$tid" "${pr:--}" "${val:--}" "$(( ${age:-0} / 3600 ))" "$st" "${hits:-1}" "${cls:--}" "${scp:--}" "$title"
    done
  }
}

cmd_show() {
  local dk="$1"
  [ -n "$dk" ] || { echo "show 须 dedupe_key" >&2; exit 2; }
  safe_key "$dk" || { echo "dedupe_key 非法字符集: $dk" >&2; exit 2; }
  printf "SELECT 'src='||source||chr(10)||'target_id='||target_id||chr(10)||'dedupe_key='||dedupe_key||chr(10)||'class='||COALESCE(class,'-')||chr(10)||'scope='||COALESCE(scope,'-')||chr(10)||'valence='||COALESCE(valence::text,'-')||chr(10)||'first_seen='||first_seen||chr(10)||'last_seen='||last_seen||chr(10)||'hits='||hits||chr(10)||'state='||state||chr(10)||'triage='||COALESCE(triage,'-')||chr(10)||'prio='||prio||chr(10)||'title='||COALESCE(title,'-')||chr(10)||'evidence='||COALESCE(evidence,'-')||chr(10)||'note='||COALESCE(note,'-')||chr(10)||'age_s='||COALESCE(age_s::text,'-')||chr(10)||'last_action='||COALESCE(last_action,'-')||chr(10)||'next_step='||COALESCE(next_step,'-')||chr(10)||'timeout_ts='||COALESCE(timeout_ts::text,'-')||chr(10)||'blocked_reason='||COALESCE(blocked_reason,'-')||chr(10)||'escalate_to='||COALESCE(escalate_to,'-') FROM ops_cto_intake WHERE dedupe_key='%s';\n" "$dk" | PSQL_RUN | {
    local hit=0
    while IFS= read -r line; do
      [ -n "$line" ] || continue
      hit=1; echo "$line"
    done
    [ "$hit" = 0 ] && echo "dedupe_key=$dk 不在册（已销/不存在）" >&2
  }
}

# metrics_rows —— 量表数据面单发（--write 与 metrics 展示共用）
metrics_rows() {
  cat <<'SQL'
SELECT 'open_untriaged|'||count(*) FROM ops_cto_intake WHERE state='open';
SELECT 'actionable|'||count(*) FROM ops_cto_intake WHERE state NOT IN ('closed','promoted');
SELECT 'state|'||state||'|'||count(*) FROM ops_cto_intake GROUP BY state ORDER BY count(*) DESC;
SELECT 'src|'||source||'|'||count(*) FROM ops_cto_intake GROUP BY source ORDER BY count(*) DESC;
SELECT 'cls|'||COALESCE(class,'-')||'|'||count(*) FROM ops_cto_intake WHERE state NOT IN ('closed','promoted') GROUP BY COALESCE(class,'-') ORDER BY count(*) DESC LIMIT 10;
SELECT 'prio|'||prio||'|'||count(*) FROM ops_cto_intake WHERE state NOT IN ('closed','promoted') GROUP BY prio ORDER BY prio;
SELECT 'age|'||b||'|'||c FROM (SELECT CASE WHEN age_s<3600 THEN '<1h' WHEN age_s<86400 THEN '1-24h' WHEN age_s<604800 THEN '1-7d' ELSE '>7d' END b, count(*) c FROM ops_cto_intake WHERE state NOT IN ('closed','promoted') GROUP BY 1) x ORDER BY CASE b WHEN '<1h' THEN 1 WHEN '1-24h' THEN 2 WHEN '1-7d' THEN 3 ELSE 4 END;
SELECT 'timeout|'||count(*) FROM ops_cto_intake WHERE timeout_ts IS NOT NULL AND timeout_ts<now() AND state NOT IN ('closed','promoted');
SELECT 'blocked|'||count(*) FROM ops_cto_intake WHERE state='blocked';
SELECT 'maxage_s|'||COALESCE(max(age_s),0) FROM ops_cto_intake WHERE state NOT IN ('closed','promoted');
SELECT 'oldest|'||dedupe_key||'|'||COALESCE(age_s::text,'0')||'|'||left(regexp_replace(COALESCE(title,''),E'\\s+',' ','g'),50) FROM ops_cto_intake WHERE state NOT IN ('closed','promoted') ORDER BY age_s DESC NULLS LAST LIMIT 3;
SQL
  printf '%s\n' "$SEG_SQL"
}

cmd_metrics() {
  local write=0
  [ "${1:-}" = "--write" ] && write=1
  local rows
  rows=$(metrics_rows | PSQL_RUN) || { echo "metrics 采集败" >&2; return 1; }
  echo "== cto_intake metrics $(date -u -d "@$NOW" '+%Y-%m-%dT%H:%M:%SZ' 2>/dev/null || date -u '+%Y-%m-%dT%H:%M:%SZ') =="
  printf '%s\n' "$rows" | while IFS='|' read -r k a b c; do
    case "$k" in
      open_untriaged|actionable|timeout|blocked|maxage_s) printf '  %-14s %s\n' "$k" "$a";;
      state|src|cls|prio|age|seg) printf '  %-6s %-14s %s\n' "$k" "$a" "$b";;
      oldest) printf '  %-12s %s %sh — %s\n' "$k" "$a" "$(( ${b:-0} / 3600 ))" "$c";;
    esac
  done
  if [ "$write" = 1 ]; then
    # 量表行：压缩键值面——open_untriaged/actionable/五段seg/state分布/
    # aging/timeout/blocked/maxage/top3 oldest；event='量表' 非矩阵闸事件可写。
    local note
    note=$(printf '%s\n' "$rows" | awk -F'|' '
      $1=="open_untriaged"{o=$2} $1=="actionable"{ac=$2} $1=="timeout"{t=$2}
      $1=="blocked"{b=$2} $1=="maxage_s"{m=$2}
      $1=="state"{st=st" "$2":"$3} $1=="seg"{sg=sg" "$2":"$3}
      $1=="prio"{pr=pr" p"$2":"$3}
      $1=="age"{ag=ag" "$2":"$3} $1=="oldest"{old=old" "$2}
      END{printf "open_untriaged=%s actionable=%s timeout=%s blocked=%s maxage=%sh | state:%s | seg:%s | prio:%s | aging:%s | oldest:%s",
        o,ac,t,b,int(m/3600),st,sg,pr,ag,old}' | tr -s ' ' | cut -c1-1500)
    printf "INSERT INTO ops_event(seat,event,ticket,note) VALUES('CTO','量表','cto_intake_backlog','%s');\n" \
      "$(printf '%s' "$note" | sed "s/'/''/g")" | PSQL_RUN >/dev/null \
      && echo "  量表已落 ops_event ticket=cto_intake_backlog" \
      || { echo "  量表写败" >&2; return 1; }
  fi
}

cmd_snapshot() {
  mkdir -p "$(dirname "$SNAP")" 2>/dev/null || true # tolerate: 目录建败由重定向 loud 败接管
  {
    echo "# cto_intake snapshot $(date -u '+%Y-%m-%dT%H:%M:%SZ')"
    echo "> derived/rebuildable from PG ops_event via ops_cto_intake — **not truth**；真源=PG 事件溯源"
    echo
    echo "## metrics"
    metrics_rows | PSQL_RUN | sed 's/^/- /'
    echo
    echo "## top 15"
    printf "SELECT %s FROM ops_cto_intake WHERE %s ORDER BY prio ASC, COALESCE(valence,0) DESC, age_s DESC NULLS LAST, dedupe_key LIMIT 15;\n" \
      "$ROWFMT" "$BASE_WHERE" | PSQL_RUN | while IFS='|' read -r src tid dk cls scp val st pr age hits title; do
        [ -n "$dk" ] || continue
        printf -- '- **%s:%s** p%s v%s %sh state=%s — %s (%s/%s)\n' \
          "$src" "$tid" "${pr:--}" "${val:--}" "$(( ${age:-0} / 3600 ))" "$st" "$title" "${cls:--}" "${scp:--}"
      done
  } > "$SNAP" && echo "snapshot→$SNAP"
}

cmd_triage() {
  local tt="$1" tid="$2" tri="$3" payload="${4:-}"
  [ -n "$payload" ] || payload='{}'   # 注：${4:-{}} 会吃成 $4} 尾缀——默认值必引
  [ -n "$tt" ] && [ -n "$tid" ] && [ -n "$tri" ] || {
    echo "用法: ctointake.sh triage <hou|esc|desk> <id> <triage> [payload-json]" >&2; exit 2; }
  case "$tt" in hou|esc|desk) ;; *) echo "target_type 闭集=hou/esc/desk got=$tt" >&2; exit 2;; esac
  case "$tri" in cto_auto|cos_decision|owner_redline|noise_duplicate) ;; *)
    echo "triage 闭集=cto_auto/cos_decision/owner_redline/noise_duplicate got=$tri" >&2; exit 2;; esac
  [[ "$tid" =~ ^[0-9]+$ ]] || { echo "target_id 须整数 got=$tid" >&2; exit 2; }
  # payload JSON 校验：jq 权威（对象形）；缺 jq 退化首字符粗闸——
  # 服务端 '::jsonb' cast 终审兜底，两端 loud 拒不静默
  if command -v jq >/dev/null 2>&1; then
    printf '%s' "$payload" | jq -e 'type=="object"' >/dev/null 2>&1 \
      || { echo "payload 须 json object" >&2; exit 2; }
  else
    printf '%s' "$payload" | grep -qE '^\s*[\{\[]' || { echo "payload 须 json" >&2; exit 2; }
  fi
  # 单引号包 JSON——内嵌单引号先拒（payload 走参数位不该含引号文案）
  case "$payload" in *"'"*) echo "payload 禁单引号（SQL定界）" >&2; exit 2;; esac
  local out
  # 2>&1 合流：服务端 RAISE 拒因（evidence/escalate_to/复活闸）随 rc=3
  # 一并带回——拒因必须可读；rc=0 但返值非整数=异常同样 loud 拒
  if out=$(printf "SELECT ops_cto_triage('%s',%s,'%s','%s'::jsonb);\n" "$tt" "$tid" "$tri" "$payload" | PSQL_RUN 2>&1); then
    [[ "$out" =~ ^[0-9]+$ ]] || { echo "triage 返值异常（非行id）: $out" >&2; return 1; }
    echo "triage 落账 id=$out（dedupe 幂等——同键同参返既有id）"
  else
    echo "triage 拒/败: $out" >&2; return 1
  fi
}

case "${1:-}" in
  top)      shift; cmd_top "$@";;
  list)     shift; cmd_list "$@";;
  show)     shift; cmd_show "$@";;
  metrics)  shift; cmd_metrics "$@";;
  snapshot) shift; cmd_snapshot "$@";;
  triage)   shift; cmd_triage "$@";;
  *) echo "用法: ctointake.sh top|list|show|metrics|snapshot|triage —— 见件头注" >&2; exit 2;;
esac
