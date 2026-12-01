-- fin_0305_escpending_refclose_event.sql —— 工单#54032：ops_esc_pending
--   直引/区间引销判限 event='处置'（荐①最小语义修）。
--
-- 病灶（fin_0230 明文旧语义「直引/区间引不限 event」与 runbook 在办/
--   工单模板冲突=「提到即销」信号丢失）：
--   工单#53748 源引升件#53730→无处置即出 pending；工单#53947 源引
--   升件#48334→无销判即出 pending；在办#53729 开工提及即消#53697。
--   叙事行（工单立案引源/在办开工引题/收口复盘引链）非销判意图——
--   销判语义唯处置行载（处置记号契：「销——」判词归处置席/唤知席
--   处置行，叙事行引 id 是引用非结案）。
--
-- 修法=idrefs/rangerefs 双 CTE 加 x.event='处置' 谓词（sigrefs 双支
--   本已限处置——三销判径归一语义）；物化集反连接/时序 xts>e.ts/
--   簇折/valence 口径全不动。生产回放效果：被叙事行误消的升件
--   （#53730/#48334 族）自回 pending 面——销判史行若在案仍销
--   （处置行引 id 语义不变），无销判行者复见=票载「仍可见或未决态
--   可解释」验收径。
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
	WHERE x.event='处置' AND x.note LIKE '%升件#%' AND x.ts > (SELECT t FROM min_ts)
),
rangerefs AS MATERIALIZED (
	SELECT x.ts AS xts, (m.mm[1])::bigint AS lo, (m.mm[2])::bigint AS hi
	FROM ops_event x
	CROSS JOIN LATERAL regexp_matches(x.note, '升件#([0-9]+)-([0-9]+)', 'g') AS m(mm)
	WHERE x.event='处置' AND x.note LIKE '%升件#%' AND x.ts > (SELECT t FROM min_ts)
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

COMMENT ON VIEW ops_esc_pending IS '未决升件+惧值+同根簇折叠(fin_0230 O-27914簇折语义;fin_0285 #49000读径提速40s→<1s;fin_0305 #54032销判限处置行——叙事行引id不销,提到即销病灶根修)——议程排序真源(valence DESC,age DESC;dispatch/会话/自态帧三面同读)';
