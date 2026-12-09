#!/usr/bin/env bash
# 审计/1206-closure-review RED 锚：挂票过期未复验=滞留。
# 正确语义：工单挂起期限耗尽后，必须有机器态后续——close（验收销）、
# resume（挂起解=复办）或一条新的 suspend（复审后续挂）；过期后只写
# 散文注记/级别调整不恢复机器态，票会从挂起保护面跌回 workable _pool_
# 或把已完工交付晾在验收外。生产实证锚：#52778 交付+落成+部署三证在案
# 但挂起 72h 过期未销；#26362 前提未熟挂起 168h 过期未续挂/复办。
set -u
DSN="${FIN_PG_DSN:?need FIN_PG_DSN}"
viol=$(psql "$DSN" -qAtc "
WITH tickets AS (
  SELECT id,ts,note FROM ops_event
  WHERE event='工单' AND ts>now()-interval '30 days'
), open_tickets AS (
  SELECT t.id,t.ts,t.note FROM tickets t
  WHERE NOT EXISTS (SELECT 1 FROM ops_event_act c
    WHERE c.rel=t.id AND c.act='close' AND c.ts>t.ts)
), susp AS (
  SELECT s.rel,s.id sid,s.ts,s.susp_cls,
    s.ts + COALESCE(s.susp_hours,
      COALESCE((regexp_match(t.note,'期限=([0-9]+)h'))[1]::int,72)
    )*interval '1 hour' AS expiry,
    NOT EXISTS (SELECT 1 FROM ops_event_act r
      WHERE r.rel=s.rel AND r.ts>s.ts AND r.act IN ('resume','close')) AS unresolved
  FROM ops_event_act s JOIN open_tickets t ON t.id=s.rel
  WHERE s.act='suspend' AND s.ts>t.ts
), active AS (
  SELECT DISTINCT rel FROM susp WHERE expiry>now() AND unresolved
), latest AS (
  SELECT DISTINCT ON (rel) rel,sid,ts,expiry,susp_cls,unresolved
  FROM susp ORDER BY rel,ts DESC,sid DESC
)
SELECT l.rel||'(sid='||l.sid||',exp='||to_char(l.expiry,'MM-DD HH24:MI')||')'
FROM latest l
WHERE l.unresolved AND l.expiry<now() AND NOT EXISTS (SELECT 1 FROM active a WHERE a.rel=l.rel)
ORDER BY l.expiry")
if [ -n "$viol" ]; then
  echo "RED: 挂票过期未复验滞留: $viol" >&2
  exit 1
fi
echo "GREEN: 挂票过期均有 close/resume/续挂机器态复验"
