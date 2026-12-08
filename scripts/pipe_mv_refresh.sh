#!/usr/bin/env bash
# O-70560 pipe 投影 MV 刷新器（SG cron 每分钟）——探测驱动+回落双闸:
# 探针=簿记事件族 max(id)（落地落成族/复审过/核销族/候审/施工收口/立案——
# 业主面动作即此词汇,精确低噪; ticket 列密度 75% 不可用,act 链事件族
# 频密不可入探针——漏抓由回落闸兜底）;
# 回落=距上次刷新>20min 强制刷——探针词汇遗漏的有界陈旧保险;
# 状态落 fin_pipe_mv_state 单行——pipewatch staleness 诚实渲染消费同表。
set -uo pipefail
LOCK=/tmp/pipe_mv_refresh.lock
exec 9>"$LOCK"
flock -n 9 || exit 0

PSQL="docker exec -i o-postgres psql -U o -d o -qAt"
PROBE_SQL="SELECT COALESCE(max(id),0) FROM ops_event WHERE event IN ('落地拒','复审过','候审','施工收口','销案','销号','核销','废案','立案') OR (event='落地' AND note ~ '^(落成|列车入列|落地暂缓|落地败|结案)') OR event ~ '完工|回执'"

probe=$($PSQL -c "$PROBE_SQL" 2>/dev/null) || exit 0
[ -n "$probe" ] || exit 0
read -r stored probe_ts <<< $($PSQL -c "SELECT probe, extract(epoch from refreshed_at)::bigint FROM fin_pipe_mv_state" 2>/dev/null | tr '|' ' ')
now=$(date +%s)
age=$(( now - ${probe_ts:-0} ))
if [ "$probe" -le "${stored:-0}" ] && [ "$age" -lt 1200 ]; then exit 0; fi

t0=$(date +%s%3N)
docker exec -i o-postgres psql -U o -d o -qAc "REFRESH MATERIALIZED VIEW CONCURRENTLY fin_ticket_lifecycle_mv" >/dev/null 2>&1
rc=$?
t1=$(date +%s%3N)
if [ $rc -eq 0 ]; then
  $PSQL -c "UPDATE fin_pipe_mv_state SET probe=$probe, refreshed_at=now(), refresh_ms=$((t1-t0)) WHERE id=1" >/dev/null 2>&1
fi
