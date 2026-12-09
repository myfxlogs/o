#!/bin/bash
# ticket_done.sh —— 施工席收口正径:收口行+签字+踢Land一个动作(§13)
# 用法: SEAT_NAME=Dev ticket_done.sh <票号> <40位sha> [direct|train|lane=direct|lane=train]
# 兼治今夜三连bind败根因:收口行格式手工写必错——机器写永不错
# O-70930: lane 第三参归一——lane= 前缀可选,落账统一 lane=direct|train;
#   双前缀 lane=lane=direct 事故根修(#97472/#97505 实证,消费端正则
#   lane=([a-z]+) 读成 lane=lane 必跳 digest/landq)。
set -euo pipefail

# _lane_norm <raw> —— lane 归一唯一口:stdout=归一值,rc2=拒(明示得值+合法域)
_lane_norm() {
  local raw="${1:-direct}" v
  v="${raw#lane=}"   # 只剥一层前缀——lane=lane=direct 剥后仍 lane=direct 必拒
  case "$v" in
    direct|train) printf '%s' "$v" ;;
    *) echo "拒收:lane须 direct|train 或 lane=direct|lane=train（得'$raw'）" >&2; return 2 ;;
  esac
}

# --selftest：归一面四案合法+坏值物理拒（O-70930 验收锚——不触 ops_event）
if [ "${1:-}" = "--selftest" ]; then
  fail=0
  nt() { # $1=raw $2=want-lane(""=应拒)
    local got rc
    got="$(_lane_norm "$1" 2>/dev/null)" && rc=0 || rc=$?
    if [ -n "$2" ]; then
      [ "$rc" = 0 ] && [ "$got" = "$2" ] || { echo "FAIL raw='$1' got='$got' rc=$rc want='$2'"; fail=1; }
    else
      [ "$rc" != 0 ] || { echo "FAIL raw='$1' 应拒却归一为'$got'"; fail=1; }
    fi
  }
  nt direct direct; nt train train
  nt lane=direct direct; nt lane=train train
  nt lane=lane=direct ""; nt foo ""; nt lane= ""; nt LANE=DIRECT ""
  [ "$fail" = 0 ] && { echo "lane_norm selftest 绿（4合法归一+4坏值拒）"; exit 0; }
  exit 1
fi

T="$1"; SHA="$2"
if ! LANE="$(_lane_norm "${3:-direct}")"; then exit 2; fi
SEAT="${SEAT_NAME:-}"
[ -n "$SEAT" ] || { echo "SEAT_NAME未设"; exit 2; }
echo "$SHA" | grep -qE '^[0-9a-f]{40}$' || { echo "拒收:sha须全40位(得${#SHA}位)"; exit 2; }
# ①收口行进ops_event(机写格式精确——三票bind败教训)
# O-70800 实证补丁:①seat 列必填——fin_0154 sem_gate 按 (seat,event)
#   白名单闸,seat=NULL 必拒(合法值=施工席/施工);②ON_ERROR_STOP=1——
#   psql 缺省 SQL 错误仍 rc=0 静默吞,闸拒不炸=假收口讫(本票首跑即踩)
BR=$(git -C /opt/o branch -a --contains "$SHA" 2>/dev/null | head -1 | sed 's/^[+* ]\+//;s/\s\+$//' || echo "?")  # 排^[+* ]前缀——+=worktree标 *=current(70780首踩)
NOTE="[施工收口:$T] @ sha=$SHA lane=$LANE 支=$BR——ticket_done机写[$SEAT]"
ssh sg "docker exec -i o-postgres psql -U o -d o -qAt -v ON_ERROR_STOP=1" 2>/dev/null <<SQL
INSERT INTO ops_event(seat,event,ticket,note) VALUES('施工席','施工收口','$T','$(printf '%s' "$NOTE" | sed "s/'/''/g")') RETURNING '收口行落id='||id;
SQL
# ②签字closed(矩阵闸验过+自动踢Land)
bash /opt/o-research/bin/seat_ticket.sh "$T" closed "收口sha=$SHA lane=$LANE[$SEAT]" "$SHA" >/dev/null
echo "✓ $T 收口讫——closed签字落+Land已自动收复审通知"
