-- depends_on: fin_0346_ticketdesk_balance.sql
-- fin_0345_mech_threecol_gate.sql —— 工单#53450 机制票三栏契立案闸机检：
--   runbook 契「修法/机制类票票面必填 修法候选≥2/被否方案/取舍理由」
--   长期靠软径，近7d八票破口实证（40291/40601/42130/43860/43862/
--   43890/47356/49322）。本迁移把破口票挡出施工派发池：
--   w 排位集加谓词——note 命中机制类词面（%修法%∨%机制%，与
--   scripts/audit/asserts/mech-ticket-three-col.sh/desklife_mechcol.go
--   同源判别）即须同载 修法候选/被否/取舍 三词，缺一=rank NULL、
--   dispatchable IS NOT TRUE；workable 照真不藏账（看得见派不出，
--   逼分诊退件/补栏/销票）。
--   非机制票零影响；not-before/证锚/receipt/claim/anchor 全谓词零触。
--   视图体以 fin_0341_ticket_lifecycle 正本（latest-of{close,reopen}
--   语义）为基，唯一 delta=w CTE 三栏谓词——重编号自 fin_0341 撞号
--   （master 已占 fin_0341~0344 链位，merge 时迁 fin_0345）。
--
-- 回滚备案（手工——迁移链不自动倒带）：按 fin_0341 视图体重建，
-- 剔除本件三栏谓词。

BEGIN;

CREATE OR REPLACE VIEW ops_ticket_desk AS
 WITH d AS (
         SELECT t.id,
            t.ts AS filed_ts,
            t.note,
            co.closed,
            cl.claimed,
            sp.susp_until,
            sp.susp_cls,
            ((co.closed IS NOT TRUE) AND (cl.claimed IS NOT TRUE) AND ((sp.susp_until IS NULL) OR (sp.susp_cls = 'capacity'::text))) AS workable,
            ((co.closed IS NOT TRUE) AND (sp.susp_until IS NOT NULL) AND (sp.susp_cls = 'adjudication'::text)) AS rulable,
            COALESCE(la.last_active, t.ts) AS last_active,
            COALESCE(lvl.level, ((regexp_match(t.note, '级[ ]*[升降=]*[ ]*P([123])'::text))[1])::integer) AS level,
            sp.susp_since,
            (t.ts + ((COALESCE(((regexp_match(t.note, '期限=([0-9]+)h'::text))[1])::integer, 24))::double precision * '01:00:00'::interval)) AS deadline,
            tk.tkind,
            COALESCE((t.sem ->> 'anchor_type'::text), 'legacy'::text) AS anchor_type,
            COALESCE((t.sem ->> 'anchor_ref'::text), ''::text) AS anchor_ref,
            COALESCE(nbx.nb, (regexp_match(t.note, 'not-before=([0-9]{4}-[0-9]{2}-[0-9]{2})'::text))[1]) AS not_before
           FROM (((((((ops_event t
             LEFT JOIN LATERAL ( SELECT ( SELECT a.act
                   FROM ops_event_act a
                  WHERE ((a.rel = t.id) AND (a.ts > t.ts) AND (a.act = ANY (ARRAY['close'::text, 'reopen'::text])))
                  ORDER BY a.ts DESC
                 LIMIT 1) = 'close'::text AS closed) co ON (true))
             LEFT JOIN LATERAL ( SELECT (count(*) > 0) AS claimed
                   FROM (ops_event_act a
                     JOIN ops_event ce ON ((ce.id = a.id)))
                  WHERE ((a.rel = t.id) AND (a.ts > t.ts) AND (a.act = 'claim'::text) AND (a.ts > (now() - '02:00:00'::interval)) AND (NOT (EXISTS ( SELECT 1
                           FROM ops_event sc
                          WHERE ((sc.event = '会话收口'::text) AND (sc.ts > a.ts) AND ("substring"(sc.note, 'unit=([A-Za-z0-9_-]+)'::text) = "substring"(ce.note, 'unit=([A-Za-z0-9_-]+)'::text)))))))) cl ON (true))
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
             LEFT JOIN ops_event_act tk ON ((tk.id = t.id)))
          WHERE ((t.event = '工单'::text) AND (t.ts > (now() - '30 days'::interval)))
        ), w AS (
         SELECT d_1.id,
            rank() OVER (ORDER BY COALESCE(d_1.level, 2), d_1.deadline, d_1.id) AS dispatch_rank
           FROM d d_1
          WHERE (d_1.workable AND (d_1.tkind = '工单'::text) AND (d_1.note ~ '证='::text) AND (COALESCE(( SELECT a.act
                   FROM ops_event_act a
                  WHERE ((a.rel = d_1.id) AND (a.act IS NOT NULL))
                  ORDER BY a.ts DESC
                 LIMIT 1), ''::text) <> 'receipt'::text) AND ((d_1.not_before IS NULL) OR (d_1.not_before <= to_char(now(), 'YYYY-MM-DD'::text)))
            AND (((d_1.note NOT LIKE '%修法%') AND (d_1.note NOT LIKE '%机制%'))
              OR ((d_1.note LIKE '%修法候选%') AND (d_1.note LIKE '%被否%') AND (d_1.note LIKE '%取舍%'))))
        )
 SELECT d.id,
    d.filed_ts,
    d.note,
    d.closed,
    d.claimed,
    d.susp_until,
    d.susp_cls,
    d.workable,
    d.rulable,
    d.last_active,
    d.level,
    d.susp_since,
    d.deadline,
    d.tkind,
    w.dispatch_rank,
    (d.workable AND (w.dispatch_rank <= COALESCE(( SELECT (app_config.value)::integer AS value
           FROM app_config
          WHERE (app_config.key = 'dm.cog.wip_limit'::text)), 20))) AS dispatchable,
    d.anchor_type,
    d.anchor_ref,
    d.not_before
   FROM (d
     LEFT JOIN w ON ((w.id = d.id)));

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT ON ops_ticket_desk TO roster_rw';
    END IF;
END $$;

COMMIT;
