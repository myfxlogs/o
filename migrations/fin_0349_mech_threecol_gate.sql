-- depends_on: fin_0348_dcd_account_cashleg.sql
-- fin_0349_mech_threecol_gate.sql —— 工单#53450 机制票三栏契立案闸机检：
--   runbook 契「修法/机制类票票面必填 修法候选≥2/被否方案/取舍理由」
--   长期靠软径，近7d八票破口实证（40291/40601/42130/43860/43862/
--   43890/47356/49322）。本迁移把破口票挡出施工派发池：
--   w 排位集加谓词——note 命中机制类词面（%修法%∨%机制%，与
--   scripts/audit/asserts/mech-ticket-three-col.sh/desklife_mechcol.go
--   同源判别）即须同载 修法候选/被否/取舍 三词，缺一=rank NULL、
--   dispatchable IS NOT TRUE；workable 照真不藏账（看得见派不出，
--   逼分诊退件/补栏/销票）。
--   非机制票零影响；not-before/证锚/receipt/claim/anchor 全谓词零触。
--   O-53450 语义适配：视图体以 master 版 fin_0346（三层分桌 25 列
--   claim_until/promoted/tier/adj_deadline/adj_owner/in_pool）为基，
--   唯一 delta=mech_ok 三栏谓词列（d2 CTE 单源计算）+w CTE 排位闸
--   +d3 dispatchable 级1旁路同闸（P1 机制票缺栏不得借 level=1 快道
--   绕过契闸——「看得见派不出」对全级别同真）。
--
-- 回滚备案（手工——迁移链不自动倒带）：按 fin_0346 视图体重建，
-- 剔除 mech_ok 列与两处谓词引用。

BEGIN;

CREATE OR REPLACE VIEW ops_ticket_desk AS
WITH d AS (
         SELECT t.id,
            t.ts AS filed_ts,
            t.note,
            t.seat AS filed_seat,
            co.closed,
            cl.claimed,
            clu.claim_until,
            sp.susp_until,
            sp.susp_cls,
            COALESCE(la.last_active, t.ts) AS last_active,
            COALESCE(lvl.level, ((regexp_match(t.note, '级[ ]*[升降=]*[ ]*P([123])'::text))[1])::integer) AS level,
            sp.susp_since,
            (t.ts + ((COALESCE(((regexp_match(t.note, '期限=([0-9]+)h'::text))[1])::integer, 24))::double precision * '01:00:00'::interval)) AS deadline,
            tk.tkind,
            COALESCE((t.sem ->> 'anchor_type'::text), 'legacy'::text) AS anchor_type,
            COALESCE((t.sem ->> 'anchor_ref'::text), ''::text) AS anchor_ref,
            COALESCE(nbx.nb, (regexp_match(t.note, 'not-before=([0-9]{4}-[0-9]{2}-[0-9]{2})'::text))[1]) AS not_before,
            pm.promoted,
            (CASE
               WHEN (tk.tkind = ANY (ARRAY['方向'::text, '止血'::text])) AND (pm.promoted IS NOT TRUE) THEN 'adjudication'::text
               WHEN ((COALESCE((t.sem ->> 'pool'::text), ''::text) = ANY (ARRAY['true'::text, '1'::text])) OR (t.note ~ '^池[/:：]'::text)) AND (pm.promoted IS NOT TRUE) THEN 'pool'::text
               ELSE 'desk'::text
             END) AS tier
           FROM (((((((((ops_event t
             LEFT JOIN LATERAL ( SELECT ( SELECT a.act
                   FROM ops_event_act a
                  WHERE ((a.rel = t.id) AND (a.ts > t.ts) AND (a.act = ANY (ARRAY['close'::text, 'reopen'::text])))
                  ORDER BY a.ts DESC
                 LIMIT 1) = 'close'::text AS closed) co ON (true))
             LEFT JOIN LATERAL ( SELECT (count(*) > 0) AS claimed
                   FROM (ops_event_act a
                     JOIN ops_event ce ON ((ce.id = a.id)))
                  WHERE ((a.rel = t.id) AND (a.ts > t.ts) AND (a.act = 'claim'::text)
                    AND (a.ts + (COALESCE(((regexp_match(ce.note, '认领期限=([0-9]+)h'::text))[1])::integer, ((regexp_match((ce.sem ->> 'claim_ttl_h'::text), '^([0-9]+)$'::text))[1])::integer, ( SELECT (app_config.value)::integer AS value
                           FROM app_config
                          WHERE (app_config.key = 'ticket_desk.claim_ttl_hours'::text)), 8))::double precision * '01:00:00'::interval > now())
                    AND (NOT (EXISTS ( SELECT 1
                           FROM ops_event sc
                          WHERE ((sc.event = '会话收口'::text) AND (sc.ts > a.ts) AND ("substring"(sc.note, 'unit=([A-Za-z0-9_-]+)'::text) = "substring"(ce.note, 'unit=([A-Za-z0-9_-]+)'::text)))))))) cl ON (true))
             LEFT JOIN LATERAL ( SELECT max(a.ts + (COALESCE(((regexp_match(ce.note, '认领期限=([0-9]+)h'::text))[1])::integer, ((regexp_match((ce.sem ->> 'claim_ttl_h'::text), '^([0-9]+)$'::text))[1])::integer, ( SELECT (app_config.value)::integer AS value
                           FROM app_config
                          WHERE (app_config.key = 'ticket_desk.claim_ttl_hours'::text)), 8))::double precision * '01:00:00'::interval) AS claim_until
                   FROM (ops_event_act a
                     JOIN ops_event ce ON ((ce.id = a.id)))
                  WHERE ((a.rel = t.id) AND (a.ts > t.ts) AND (a.act = 'claim'::text))) clu ON (true))
             LEFT JOIN LATERAL ( SELECT (s.ts + ((COALESCE(s.susp_hours, ((regexp_match(t.note, '期限=([0-9]+)h'::text))[1])::integer, 72))::double precision * '01:00:00'::interval)) AS susp_until,
                    s.susp_cls,
                    s.ts AS susp_since
                   FROM ops_event_act s
                  WHERE ((s.rel = t.id) AND (s.ts > t.ts) AND (s.act = 'suspend'::text) AND ((s.ts + ((COALESCE(s.susp_hours, ((regexp_match(t.note, '期限=([0-9]+)h'::text))[1])::integer, 72))::double precision * '01:00:00'::interval)) > now()) AND (NOT (EXISTS ( SELECT 1
                           FROM ops_event_act r
                          WHERE ((r.rel = t.id) AND (r.ts > s.ts) AND (r.act = ANY (ARRAY['resume'::text, 'close'::text])))))))
                  ORDER BY s.ts DESC
                 LIMIT 1) sp ON (true))
             LEFT JOIN LATERAL ( SELECT max(a.ts) AS last_active
                   FROM ops_event_act a
                  WHERE ((a.rel = t.id) AND (a.ts > t.ts) AND (a.act IS NOT NULL))) la ON (true))
             LEFT JOIN LATERAL ( SELECT a.level
                   FROM ops_event_act a
                  WHERE ((a.rel = t.id) AND (a.level IS NOT NULL))
                  ORDER BY a.ts DESC
                 LIMIT 1) lvl ON (true))
             LEFT JOIN LATERAL ( SELECT (regexp_match(ae.note, 'not-before=([0-9]{4}-[0-9]{2}-[0-9]{2})'::text))[1] AS nb
                   FROM (ops_event_act xa
                     JOIN ops_event ae ON ((ae.id = xa.id)))
                  WHERE ((xa.rel = t.id) AND (xa.ts > t.ts) AND (ae.note ~ 'not-before=[0-9]{4}-[0-9]{2}-[0-9]{2}'::text))
                  ORDER BY xa.ts DESC
                 LIMIT 1) nbx ON (true))
             LEFT JOIN LATERAL ( SELECT count(*) > 0 AS promoted
                   FROM ops_event_act a
                  WHERE ((a.rel = t.id) AND (a.ts > t.ts) AND (a.act = 'promote'::text))) pm ON (true))
             LEFT JOIN ops_event_act tk ON ((tk.id = t.id)))
          WHERE ((t.event = '工单'::text) AND (t.ts > (now() - '30 days'::interval)))
        ), d2 AS (
         SELECT d_1.*,
            (((d_1.note NOT LIKE '%修法%') AND (d_1.note NOT LIKE '%机制%'))
              OR ((d_1.note LIKE '%修法候选%') AND (d_1.note LIKE '%被否%') AND (d_1.note LIKE '%取舍%'))) AS mech_ok,
            (((d_1.closed IS NOT TRUE) AND (d_1.claimed IS NOT TRUE) AND ((d_1.susp_until IS NULL) OR (d_1.susp_cls = 'capacity'::text)) AND (d_1.tier = 'desk'::text))) AS workable,
            (((d_1.closed IS NOT TRUE) AND (((d_1.susp_until IS NOT NULL) AND (d_1.susp_cls = 'adjudication'::text)) OR (d_1.tier = 'adjudication'::text)))) AS rulable
           FROM d d_1
        ), w AS (
         SELECT d_1.id,
            rank() OVER (ORDER BY COALESCE(d_1.level, 2), d_1.deadline, d_1.id) AS dispatch_rank
           FROM d2 d_1
          WHERE (d_1.workable AND d_1.mech_ok AND (((d_1.tkind = '工单'::text) AND (d_1.note ~ '证='::text)) OR (d_1.promoted IS TRUE)) AND (COALESCE(( SELECT a.act
                   FROM ops_event_act a
                  WHERE ((a.rel = d_1.id) AND (a.act IS NOT NULL))
                  ORDER BY a.ts DESC
                 LIMIT 1), ''::text) <> 'receipt'::text) AND ((d_1.not_before IS NULL) OR (d_1.not_before <= to_char(now(), 'YYYY-MM-DD'::text))))
        ), d3 AS (
         SELECT d2_1.*,
            w.dispatch_rank,
            (d2_1.workable AND d2_1.mech_ok AND (((w.dispatch_rank <= COALESCE(( SELECT (app_config.value)::integer AS value
                   FROM app_config
                  WHERE (app_config.key = 'ticket_desk.capacity'::text)), 8))) OR (d2_1.level = 1))) AS dispatchable
           FROM d2 d2_1
             LEFT JOIN w ON ((w.id = d2_1.id))
        )
 SELECT d3.id,
    d3.filed_ts,
    d3.note,
    d3.closed,
    d3.claimed,
    d3.susp_until,
    d3.susp_cls,
    d3.workable,
    d3.rulable,
    d3.last_active,
    d3.level,
    d3.susp_since,
    d3.deadline,
    d3.tkind,
    d3.dispatch_rank,
    d3.dispatchable,
    d3.anchor_type,
    d3.anchor_ref,
    d3.not_before,
    d3.claim_until,
    d3.promoted,
    d3.tier,
    (CASE WHEN (d3.tier = 'adjudication'::text) THEN (d3.last_active + ((COALESCE(( SELECT (app_config.value)::integer AS value
           FROM app_config
          WHERE (app_config.key = 'ticket_desk.adj_ttl_days'::text)), 7))::double precision * '24:00:00'::interval)) ELSE NULL::timestamp with time zone END) AS adj_deadline,
    (CASE WHEN (d3.tier = 'adjudication'::text) THEN (CASE WHEN (d3.filed_seat = '业主'::text) THEN '业主会话'::text ELSE '目标发起器官'::text END) ELSE NULL::text END) AS adj_owner,
    ((NOT (d3.closed IS TRUE)) AND (((d3.tier = 'pool'::text) OR ((d3.workable IS TRUE) AND (d3.dispatchable IS NOT TRUE))))) AS in_pool
   FROM d3;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT ON ops_ticket_desk TO roster_rw';
    END IF;
END $$;

COMMIT;
