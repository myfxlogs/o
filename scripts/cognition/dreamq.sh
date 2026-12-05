#!/usr/bin/env bash
# dreamq.sh —— 做梦器官质量账日更 cell（O-60770/canonical §3 召回质量
# 判据机读面）。dispatch 15min 槽调用，当日首拍落一行 量表
# dream_quality（幂等——NOT EXISTS 当日同行即退）。账面四数：
#   cite=收口行引 dream_card# 占比（引用率——「产了有人用吗」判据①）
#   inj_p50=session_inject 行注入字节中位（≤15KB 迁移判据③读源）
#   cards/stale=dream_card 产速+腐烂存量（hz 降权执行面健康）
#   rfx=收口行自标 重取证 占比（重复发现率判据④代理——session 判词
#     自标「重取证:<因>」为计，未标=不可测如实 0 不虚构）
# 静默=常态（写败/读败=下拍补——账页细胞 fail-open）。
set -u
SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
[ -n "$DSN" ] || exit 0

psql "$DSN" -qAt <<'SQL' >/dev/null 2>&1 || true # tolerate: 账页写败=下拍补（当日幂等）
INSERT INTO ops_event(seat,event,ticket,note)
SELECT '探测席','量表','dream_quality',
 'cite='||c.cite||'/'||c.tot||' inj_p50='||COALESCE(i.p50::text,'?')
 ||' inj_mode='||COALESCE(i.mode::text,'?')
 ||' cards_24h='||d.n24||' cards_tot='||d.tot||' stale='||d.stale
 ||' rfx='||r.n
FROM (SELECT count(*) FILTER (WHERE note ~ 'dream_card#[0-9]+') cite,
             count(*) tot
      FROM ops_event WHERE event='会话收口' AND ts>now()-interval '7 days') c,
     (SELECT percentile_cont(0.5) WITHIN GROUP
        (ORDER BY substring(note from 'inj_bytes=([0-9]+)')::int) p50,
             mode() WITHIN GROUP
        (ORDER BY substring(note from 'mode=([a-z]+)')) mode
      FROM ops_event WHERE ticket='session_inject' AND ts>now()-interval '7 days') i,
     (SELECT count(*) FILTER (WHERE ts>now()-interval '24 hours') n24,
             count(*) tot,
             count(*) FILTER (WHERE
               substring(note from 'hz=([0-9]+)h') IS NOT NULL
               AND to_timestamp(substring(note from 'asof=([0-9-]+ [0-9:]+)'),
                    'YYYY-MM-DD HH24:MI')
                 + (substring(note from 'hz=([0-9]+)h')||'h')::interval < now()) stale
      FROM ops_event WHERE ticket='dream_card') d,
     (SELECT count(*) n FROM ops_event
      WHERE event='会话收口' AND ts>now()-interval '7 days'
        AND note LIKE '%重取证%') r
WHERE NOT EXISTS (SELECT 1 FROM ops_event x
  WHERE x.ticket='dream_quality' AND x.ts>current_date)
SQL
exit 0
