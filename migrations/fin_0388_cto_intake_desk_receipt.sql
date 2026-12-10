-- depends_on: fin_0385_cto_intake.sql, fin_0387_ticketdesk_open_null.sql
-- fin_0388_cto_intake_desk_receipt.sql —— O-99680 desk lane open/receipt
-- 一致性根修（生产实证 desk:97743：ops_cto_intake state=open/triage NULL
-- 可见，而 ops_cto_triage 拒写报「已closed/有效receipt」——写闸判
-- receipt 终态、读面只看 desk.closed/latest-of{close,reopen}，两判据
-- 漂移产出「看得见分不了」的幽灵 open）。
-- 修法=读面对齐写闸终态判据：desk lane 增 lateral 取 rel 最新
-- act（ops_event_act_rel_i 索引面，判据逐字镜像 ops_cto_triage 的
-- v_desk_latest——act IS NOT NULL、ts DESC,id DESC 同序），
-- latest='receipt' → src_closed=true → state='closed'。
-- 效果：①幽灵 open 消——receipt 在案件 intake 面归 closed 态，
-- BASE_WHERE(state NOT IN closed/promoted) 自然滤出可处置面；
-- ②视图行仍在（state=closed 可审计「已交付待票桌销」）不硬删；
-- ③与 ops_ticket_desk w CTE 派发面既有「latest<>'receipt'」判据
-- 同源——全消费面 receipt 语义归一；④reopen/后续 act 翻 latest
-- 即复活 open，与写闸 reopen 径同判据不误伤；⑤ops_cto_triage
-- 函数体零改——拒写语义不动，只消读写矛盾。
-- 注意：本迁移只 CREATE OR REPLACE VIEW——列名/列序/授权不动
-- （OR REPLACE 兼容律），queue_birth_registry 登记名不变无需重登。

CREATE OR REPLACE VIEW ops_cto_intake AS
WITH tri AS (
	SELECT DISTINCT ON (e.sem->>'dedupe_key')
		e.sem->>'dedupe_key' AS dk, e.id AS triage_id, e.ts AS triage_ts, e.sem
	FROM ops_event e
	WHERE e.seat='CTO' AND e.event='处置' AND e.ticket='ctointake'
	  AND e.sem->>'act'='triage' AND NULLIF(e.sem->>'dedupe_key','') IS NOT NULL
	ORDER BY e.sem->>'dedupe_key', e.id DESC
),
hou_raw AS (
	SELECT e.id, e.ts, e.esc_class, e.esc_scope, e.note,
		CASE WHEN NULLIF(e.esc_class,'') IS NOT NULL AND NULLIF(e.esc_scope,'') IS NOT NULL
		     THEN 'hou:'||e.esc_class||':'||e.esc_scope
		     ELSE 'hou:'||e.id END AS dk
	FROM ops_event e
	WHERE e.event='候票' AND e.ts > now()-interval '30 days'
),
hou_agg AS (
	SELECT dk, min(ts) AS first_seen, max(ts) AS last_seen, count(*) AS hits
	FROM hou_raw GROUP BY dk
),
hou_rep AS (
	SELECT DISTINCT ON (dk) dk, id, ts, esc_class, esc_scope, note
	FROM hou_raw ORDER BY dk, ts DESC, id DESC
),
hou_closed AS (
	SELECT DISTINCT r.dk
	FROM hou_raw r
	WHERE EXISTS (
		SELECT 1 FROM ops_event x
		WHERE x.event IN ('处置','恢复') AND x.ts > r.ts
		  AND x.ts > now()-interval '60 days'
		  AND x.note ~ ('候票#'||r.id::text||'([ ]{0,2}(销案|已销|销票|销[——：:，,+$]|销$|裁定落\+销)|[-—][0-9]+[ ]*销)')
		  AND x.note !~ ('候票#'||r.id::text||'[^—#]{0,20}(不销|勿销|暂销|缓销|误销)')
	)
),
hou AS (
	SELECT 'hou'::text AS source, hr.id AS target_id, hr.dk AS dedupe_key,
		hr.esc_class AS class, hr.esc_scope AS scope,
		NULL::int AS valence,
		ha.first_seen, ha.last_seen, ha.hits,
		hr.note, hr.ts,
		(hc.dk IS NOT NULL) AS src_closed,
		NULL::int AS dlevel
	FROM hou_rep hr
	JOIN hou_agg ha ON ha.dk = hr.dk
	LEFT JOIN hou_closed hc ON hc.dk = hr.dk
),
esc AS (
	SELECT 'esc'::text AS source, p.id AS target_id,
		'esc:'||COALESCE(p.cluster_sig, p.id::text) AS dedupe_key,
		p.esc_class AS class, p.esc_scope AS scope,
		p.valence,
		p.first_seen, p.last_seen, p.hits,
		p.note, p.ts,
		false AS src_closed,
		NULL::int AS dlevel
	FROM ops_esc_pending p
),
desk AS (
	SELECT 'desk'::text AS source, d.id AS target_id, 'desk:'||d.id AS dedupe_key,
		d.tier AS class,
		COALESCE(NULLIF(d.anchor_ref,''), d.ticket_no::text, 'id:'||d.id) AS scope,
		NULL::int AS valence,
		d.filed_ts AS first_seen, d.filed_ts AS last_seen, 1::bigint AS hits,
		d.note, d.filed_ts AS ts,
		COALESCE(dl.act,'') = 'receipt' AS src_closed,
		d.level AS dlevel
	FROM ops_ticket_desk d
	LEFT JOIN LATERAL (
		SELECT a.act FROM ops_event_act a
		WHERE a.rel = d.id AND a.act IS NOT NULL
		ORDER BY a.ts DESC, a.id DESC LIMIT 1
	) dl ON true
	WHERE d.closed IS NOT TRUE AND d.promoted IS NOT TRUE
),
all_lane AS (
	SELECT * FROM hou UNION ALL SELECT * FROM esc UNION ALL SELECT * FROM desk
),
fin AS (
	SELECT l.source, l.target_id, l.dedupe_key, l.class, l.scope, l.valence,
		l.first_seen, l.last_seen, l.hits,
		CASE
			WHEN l.src_closed THEN 'closed'
			WHEN t.sem IS NULL THEN 'open'
			WHEN NULLIF(t.sem->>'promoted_ticket','') IS NOT NULL THEN 'promoted'
			WHEN NULLIF(t.sem->>'blocked_reason','') IS NOT NULL THEN 'blocked'
			WHEN t.sem->>'triage'='noise_duplicate' THEN 'closed'
			WHEN t.sem->>'triage'='cto_auto' THEN 'triaged'
			WHEN t.sem->>'triage'='cos_decision' THEN 'waiting_cos'
			WHEN t.sem->>'triage'='owner_redline' THEN 'waiting_owner'
			ELSE 'open'
		END AS state,
		t.sem->>'triage' AS triage,
		CASE
			WHEN t.sem->>'level' ~ '^[0-9]+$' THEN (t.sem->>'level')::int
			WHEN l.source='desk' THEN COALESCE(l.dlevel, 2)
			WHEN l.source='esc' THEN CASE WHEN l.valence>=80 THEN 1 WHEN l.valence>=55 THEN 2 ELSE 3 END
			ELSE 2
		END AS prio,
		left(l.note, 120) AS title,
		t.sem->>'evidence' AS evidence,
		left(l.note, 200) AS note,
		EXTRACT(EPOCH FROM (now()-l.first_seen))::int AS age_s,
		CASE WHEN t.triage_id IS NOT NULL
			THEN 'triage:'||COALESCE(t.sem->>'triage','?')||'@'||to_char(t.triage_ts,'MM-DD HH24:MI')
			ELSE NULL END AS last_action,
		t.sem->>'next' AS next_step,
		CASE WHEN t.sem->>'timebox_s' ~ '^[0-9]+$'
			THEN t.triage_ts + ((t.sem->>'timebox_s')::int || ' seconds')::interval
			ELSE NULL END AS timeout_ts,
		t.sem->>'blocked_reason' AS blocked_reason,
		t.sem->>'escalate_to' AS escalate_to
	FROM all_lane l
	LEFT JOIN tri t ON t.dk = l.dedupe_key
)
SELECT source, target_id, dedupe_key, class, scope, valence,
	first_seen, last_seen, hits, state, triage, prio, title, evidence,
	note, age_s, last_action, next_step, timeout_ts, blocked_reason, escalate_to
FROM fin;

COMMENT ON VIEW ops_cto_intake IS 'CTO需求自取环只读投影(O-99540票A)——hou/esc/desk三lane合并自ops_event真源(候票/升件pending/票桌),dedupe_key服务端同源,first/last/hits簇内聚合,state/triage由最新CTO分诊sem派生不建平行账;观测机器桶不进默认intake';

-- 读面授权重申（OR REPLACE 保留既有 grant——重申幂等兜底，
-- fin_0385 同族口径）：
DO $$
BEGIN
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
		EXECUTE 'GRANT SELECT ON ops_cto_intake TO roster_rw';
	END IF;
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
		EXECUTE 'GRANT SELECT ON ops_cto_intake TO o_fin_ro';
	END IF;
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='review_rw') THEN
		EXECUTE 'GRANT SELECT ON ops_cto_intake TO review_rw';
	END IF;
END $$;
