-- fin_0307_escpending_recovery_close.sql —— 工单#54285：ops_esc_pending
--   销判闭集放宽 event IN ('处置','恢复')（fin_0305 回归修·票荐①最小语义修）。
--
-- 回归病灶：fin_0305 销判限 event='处置' 单值谓词修掉叙事行「提到即销」，
--   但同时误伤 feed_esc 恢复行原设计——探测席机器恢复行（event='恢复',
--   形「升件#<id> 复绿——…恢复」）是受控自闭行非叙事引用：升件复绿=
--   信号物理消失,探测席自证自闭,不该耗处置拍。实证升件#52329恢复行
--   #52332 在案仍复见 pending 直至人工处置;intake_dry#41130/#41158 同型;
--   产线恢复行引 id 量级 140 行（每 2min flap 都耗认知拍=结构性不可行）。
-- 修法=idrefs/rangerefs 双 CTE 谓词改 event IN ('处置','恢复')——只白名单
--   机器恢复事件,工单/在办/收口/认领叙事误销面不放回;sigrefs 簇签销判
--   径不扩（恢复行引的是行 id 非簇签——行id与票号簇签同数字空间,扩
--   sigrefs 有误销邻簇风险,票面也未要求）。簇折/valence/时序/物化口径
--   全不动（fin_0305 语义全继承）。
CREATE OR REPLACE VIEW ops_esc_pending AS
WITH esc AS MATERIALIZED (
	SELECT e.id, e.ts, e.seat, e.esc_class, e.esc_scope, e.note,
		COALESCE(vs.weight, vc.weight, 50) AS valence,
		EXTRACT(EPOCH FROM (now()-e.ts))::int AS age_s,
		COALESCE(
			(regexp_match(e.note, '#([0-9]+)'))[1],
			CASE WHEN e.ticket ~ '[0-9]{4,}'
				THEN (regexp_match(e.ticket, '([0-9]{4,})'))[1] END
		) AS cluster_sig
	FROM ops_event e
	LEFT JOIN ops_esc_valence vs ON vs.esc_key = e.esc_class||'/'||e.esc_scope
	LEFT JOIN ops_esc_valence vc ON vc.esc_key = e.esc_class
	WHERE e.event='升件' AND e.ts > now()-interval '7 days'
),
min_ts AS MATERIALIZED (SELECT min(ts) AS t FROM esc),
idrefs AS MATERIALIZED (
	SELECT x.ts AS xts, m.mm[1] AS ref_id
	FROM ops_event x
	CROSS JOIN LATERAL regexp_matches(x.note, '升件#([0-9]+)', 'g') AS m(mm)
	WHERE x.event IN ('处置','恢复') AND x.note LIKE '%升件#%' AND x.ts > (SELECT t FROM min_ts)
),
rangerefs AS MATERIALIZED (
	SELECT x.ts AS xts, (m.mm[1])::bigint AS lo, (m.mm[2])::bigint AS hi
	FROM ops_event x
	CROSS JOIN LATERAL regexp_matches(x.note, '升件#([0-9]+)-([0-9]+)', 'g') AS m(mm)
	WHERE x.event IN ('处置','恢复') AND x.note LIKE '%升件#%' AND x.ts > (SELECT t FROM min_ts)
),
sigrefs AS MATERIALIZED (
	SELECT x.ts AS xts, (m.mm[1]) AS sig
	FROM ops_event x
	CROSS JOIN LATERAL regexp_matches(x.note, '#([0-9]+)', 'g') AS m(mm)
	WHERE x.event='处置' AND x.note LIKE '%#%' AND x.ts > (SELECT t FROM min_ts)
	UNION
	SELECT x.ts, (regexp_match(x.ticket, '([0-9]{4,})'))[1]
	FROM ops_event x
	WHERE x.event='处置' AND x.ticket ~ '[0-9]{4,}' AND x.ts > (SELECT t FROM min_ts)
),
base AS (
	SELECT e.* FROM esc e
	WHERE NOT EXISTS (SELECT 1 FROM idrefs r WHERE r.xts > e.ts AND r.ref_id = e.id::text)
	  AND NOT EXISTS (SELECT 1 FROM rangerefs r WHERE r.xts > e.ts AND e.id BETWEEN r.lo AND r.hi)
),
pend AS (
	SELECT b.* FROM base b
	WHERE b.cluster_sig IS NULL OR NOT EXISTS (
		SELECT 1 FROM sigrefs r WHERE r.xts > b.ts AND r.sig = b.cluster_sig
	)
),
folded AS (
	SELECT p.*,
		MAX(p.valence) OVER (
			PARTITION BY COALESCE(p.cluster_sig, 'id:'||p.id::text)
		) AS cval
	FROM pend p
),
latest AS (
	SELECT DISTINCT ON (COALESCE(cluster_sig, 'id:'||id::text))
		id, ts, seat, esc_class, esc_scope, note, age_s, cval
	FROM folded
	ORDER BY COALESCE(cluster_sig, 'id:'||id::text), ts DESC, id DESC
)
SELECT id, ts, seat, esc_class, esc_scope, note, cval AS valence, age_s
FROM latest;

COMMENT ON VIEW ops_esc_pending IS '未决升件+惧值+同根簇折叠(fin_0230 O-27914簇折语义;fin_0285 #49000读径提速40s→<1s;fin_0305 #54032销判限处置行——叙事行引id不销;fin_0307 #54285恢复行白名单回归修——探测席机器恢复行(event=恢复)复归销判闭集,工单/在办/收口叙事仍不销)——议程排序真源(valence DESC,age DESC;dispatch/会话/自态帧三面同读)';
