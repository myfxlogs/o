-- fin_0285: ops_esc_pending 读径提速（工单#49000——中负载下 30s 超时
--   常发，轮285三连/306/308三拍实证，本拍双杀伴读败升件）。
--
-- 病灶：fin_0230 视图三层相关 EXISTS（升件#id 直引/区间引/簇签处置销）
--   每个候选升件行对 ops_event 全表做正则扫描——734 候选×47k 行×3 谓词
--   ≈100M 行正则求值，实测单读 ~40s（验收线 <10s 三连拍不可达）。
--
-- 修法=候选①简化视图 join（票面取舍自裁）：引用抽取一次物化
--   （regexp_matches 'g' 全表扫一遍出 idrefs/rangerefs/sigrefs 小集），
--   反连接改对物化集 EXISTS——正则成本从 O(候选×全表) 降为 O(全表×1)。
--   AS MATERIALIZED 钉死——否则优化器把 CTE 内联回相关子查询逐行重扫
--   （EXPLAIN 实证 loops=239/40 复扫，提速只剩 2×）。
--   语义逐条对拍 fin_0230 原文：直引/区间引不限 event（后随任意行引
--   升件#id 即销）；簇销限 event='处置' 且 note '#sig' 边界词 ∨
--   ticket 首个>=4位数字根=sig；xts>e.ts 时序约束逐行保留；
--   簇折/valence=max/DISTINCT ON 最新行口径原样。
--   验收对拍（生产 FIN_DSN 实测）：旧视图 39-41s/读 → 新查询 0.95s；
--   base/pend/latest 三阶段 id 集合与旧版逐行 diff=空（真库 734 候选）。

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
	WHERE x.note LIKE '%升件#%' AND x.ts > (SELECT t FROM min_ts)
),
rangerefs AS MATERIALIZED (
	SELECT x.ts AS xts, (m.mm[1])::bigint AS lo, (m.mm[2])::bigint AS hi
	FROM ops_event x
	CROSS JOIN LATERAL regexp_matches(x.note, '升件#([0-9]+)-([0-9]+)', 'g') AS m(mm)
	WHERE x.note LIKE '%升件#%' AND x.ts > (SELECT t FROM min_ts)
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

COMMENT ON VIEW ops_esc_pending IS '未决升件+惧值+同根簇折叠(fin_0230 O-27914语义不变;fin_0285 #49000读径提速:引用抽取物化集反连接,40s→<1s)——议程排序真源(valence DESC,age DESC;dispatch/会话/自态帧三面同读)';
