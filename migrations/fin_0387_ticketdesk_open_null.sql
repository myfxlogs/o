-- depends_on: fin_0386_macro_event_ts_mirror.sql
-- fin_0387_ticketdesk_open_null.sql —— O-99590 票桌 open=NULL 隐形+
-- 闭合一贯性+销判叙事误中根修（#97418 自我席实证：WHERE NOT closed
-- 返 0 行 vs closed IS NOT TRUE 返 20——latest-of{close,reopen} 无 act
-- 票 lateral 空集→NULL 非 false，裸 NOT closed 消费面结构性失明）。
-- ①ops_ticket_desk.closed COALESCE(…,false)——无 act 票 closed=false
--   非 NULL：NOT closed/IS NOT TRUE/IS FALSE 三形态语义归一，默认面
--   不再隐形（存量 16 张 NULL 票随视图重建即时现形）；列序/列名不动
--   （OR REPLACE 兼容律同 fin_0357）。
-- ②ops_act_parse 销/复开/升格判词界符守卫——「销案先例/销案路径/
--   销票率/已销工单/复开条件/升格上桌先例」名词叙事结构性出局
--   （实证：对照工单#111 销案先例复盘→act=close 误销；#12643/
--   #15636/#17112/#19499 四起引证误销案在案）；接续判词不动——
--   「工单#N接续」系跨票引证钦定锚定形（#19507 教训行原文），
--   接续 act 不闭票无误销面。
-- ③回归锚=desklife 案+act_parse 桩测同支（hunger 包实跑迁移面）。

CREATE OR REPLACE VIEW ops_ticket_desk AS
WITH d AS (
         SELECT t.id,
            t.ts AS filed_ts,
            t.note,
            t.seat AS filed_seat,
            substring(t.ticket from '^O-([0-9]+)$') AS ticket_no,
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
             LEFT JOIN LATERAL ( SELECT COALESCE(( SELECT a.act
                   FROM ops_event_act a
                  WHERE ((a.rel = t.id) AND (a.ts > t.ts) AND (a.act = ANY (ARRAY['close'::text, 'reopen'::text])))
                  ORDER BY a.ts DESC
                 LIMIT 1) = 'close'::text, false) AS closed) co ON (true))
             LEFT JOIN LATERAL ( SELECT (count(*) > 0) AS claimed
                   FROM ( SELECT a.ts
                            FROM (ops_event_act a
                              JOIN ops_event ce ON ((ce.id = a.id)))
                           WHERE ((a.rel = t.id) AND (a.ts > t.ts) AND (a.act = 'claim'::text)
                             AND (a.ts + (COALESCE(((regexp_match(ce.note, '认领期限=([0-9]+)h'::text))[1])::integer, ((regexp_match((ce.sem ->> 'claim_ttl_h'::text), '^([0-9]+)$'::text))[1])::integer, ( SELECT (app_config.value)::integer AS value
                                    FROM app_config
                                   WHERE (app_config.key = 'ticket_desk.claim_ttl_hours'::text)), 8))::double precision * '01:00:00'::interval > now())
                             AND (NOT (EXISTS ( SELECT 1
                                    FROM ops_event sc
                                   WHERE ((sc.event = '会话收口'::text) AND (sc.ts > a.ts) AND ("substring"(sc.note, 'unit=([A-Za-z0-9_-]+)'::text) = "substring"(ce.note, 'unit=([A-Za-z0-9_-]+)'::text)))))))
                          UNION ALL
                          SELECT a.ts
                            FROM ops_event_act a
                           WHERE ((a.rel = t.id) AND (a.ts > t.ts) AND (a.act = ANY (ARRAY['doing'::text, 'receipt'::text]))
                             AND (a.ts > (now() - ((COALESCE(( SELECT (app_config.value)::integer AS value
                                    FROM app_config
                                   WHERE (app_config.key = 'ticket_desk.claim_ttl_hours'::text)), 8))::double precision * '01:00:00'::interval))))) u) cl ON (true))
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
          WHERE ((t.event = ANY (ARRAY['工单'::text, '立案'::text])) AND (t.ts > (now() - '30 days'::interval)))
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
    ((NOT (d3.closed IS TRUE)) AND (((d3.tier = 'pool'::text) OR ((d3.workable IS TRUE) AND (d3.dispatchable IS NOT TRUE))))) AS in_pool,
    d3.ticket_no,
    d3.mech_ok
   FROM d3;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT ON ops_ticket_desk TO roster_rw';
    END IF;
END $$;

CREATE OR REPLACE FUNCTION ops_act_parse(p_event text, p_note text, p_ticket text, p_sem jsonb)
 RETURNS TABLE(rel bigint, act text, susp_cls text, susp_hours integer, level integer, tkind text)
 LANGUAGE sql STABLE
AS $function$
  SELECT CASE
      WHEN r.rel0 IS NULL THEN NULL
      WHEN r.rel_kind='o' THEN COALESCE(
        (SELECT f.id FROM ops_event f
          WHERE f.event IN ('工单','立案') AND f.ticket = 'O-' || r.rel0
          ORDER BY f.id LIMIT 1),
        r.rel0)
      WHEN r.rel_kind='tk' AND NOT EXISTS (SELECT 1 FROM ops_event f
                    WHERE f.id = r.rel0 AND f.event IN ('工单','立案')) THEN COALESCE(
        (SELECT f.id FROM ops_event f
          WHERE f.event IN ('工单','立案') AND f.ticket = 'O-' || r.rel0
          ORDER BY f.id LIMIT 1),
        r.rel0)
      ELSE r.rel0
    END AS rel,
    COALESCE(p_sem->>'act', CASE
      WHEN p_event='认领' AND r.rel0 IS NOT NULL THEN 'claim'
      WHEN p_event='接票' AND r.rel0 IS NOT NULL THEN 'claim'
      WHEN p_event='在办' AND r.rel0 IS NOT NULL THEN 'doing'
      WHEN p_event='施工收口' AND r.rel0 IS NOT NULL THEN 'receipt'
      WHEN p_event='处置' AND r.rel0 IS NOT NULL AND p_note ~ '挂起条件=' THEN 'suspend'
      WHEN p_event='处置' AND r.rel0 IS NOT NULL AND p_note ~ '挂起解=' THEN 'resume'
      WHEN p_event='处置' AND r.rel0 IS NOT NULL
        AND p_note ~ ('工单#'||r.rel0||' ?接续') THEN 'continue'
      WHEN p_event='处置' AND r.rel0 IS NOT NULL
        AND p_note ~ ('工单#'||r.rel0||'([ ]{0,2}(销案[——：:，,、。；;（(]|销案$|已销[——：:，,、。；;（(]|已销$|销票[——：:，,、。；;（(]|销票$|销[——：:，,+$]|销$|裁定落\+销([——：:，,、。；;（(]|$))|[-—][0-9]+[ ]*销)')
        AND p_note !~ ('工单#'||r.rel0||'[^—#]{0,20}(不销|勿销|暂销|缓销|误销)') THEN 'close'
      WHEN p_event='处置' AND r.rel0 IS NOT NULL
        AND p_note ~ ('工单#'||r.rel0||'[ ]*复开([——：:，,、。；;（(]|$)') THEN 'reopen'
      WHEN p_event='处置' AND r.rel0 IS NOT NULL
        AND p_note ~ ('工单#'||r.rel0||'[^—#]{0,20}(升格作业票|升格上桌|池升格)([——：:，,、。；;（(]|$)')
        AND p_note !~ ('工单#'||r.rel0||'[^—#]{0,20}(不升格|勿升格|暂缓升格|缓升格)') THEN 'promote'
      WHEN p_event='处置' AND r.rel0 IS NOT NULL AND p_note ~ '回执' THEN 'receipt'
      WHEN p_event='处置' AND r.rel0 IS NOT NULL THEN 'note'
    END) AS act,
    CASE WHEN p_event='处置' AND p_note ~ '挂起条件=' THEN
      COALESCE(p_sem->>'cls', CASE
        WHEN substring(p_note from '挂起条件=([^—]*)') ~ '认领窗|施工窗|上下文|预算耗尽' THEN 'capacity'
        WHEN substring(p_note from '挂起条件=([^—]*)') ~ '裁定|细裁|DM|授权|口径|规格' THEN 'adjudication'
        ELSE 'other' END)
    END AS susp_cls,
    (regexp_match(p_note,'挂起期限=([0-9]+)h'))[1]::int AS susp_hours,
    COALESCE((p_sem->>'level')::int,
      (regexp_match(p_note,'工单#'||r.rel0||'[^#]{0,30}级[ ]*[升降=]*[ ]*P([123])'))[1]::int) AS level,
    CASE WHEN p_event IN ('工单','立案') THEN
      COALESCE(substring(p_note from '^([^\s/]{1,12})/'),
        CASE WHEN p_event='立案' THEN '工单' END)
    END AS tkind
  FROM (SELECT COALESCE((p_sem->>'rel')::bigint,
    (regexp_match(p_note,'工单#([0-9]+)'))[1]::bigint,
    (regexp_match(p_note,'\[接票:O-([0-9]+)\]'))[1]::bigint,
    (regexp_match(p_note,'\[施工收口[:：]O-([0-9]+)\]'))[1]::bigint,
    CASE WHEN p_event NOT IN ('工单','立案') THEN
      COALESCE((regexp_match(COALESCE(p_ticket,''),'^O-([0-9]+)$'))[1]::bigint,
               (regexp_match(COALESCE(p_ticket,''),'^(?:工单#)?([0-9]+)$'))[1]::bigint)
    END) AS rel0,
    CASE
      WHEN (p_sem->>'rel') IS NOT NULL THEN 'rid'
      WHEN (regexp_match(p_note,'工单#([0-9]+)'))[1] IS NOT NULL THEN 'rid'
      WHEN (regexp_match(p_note,'\[接票:O-([0-9]+)\]'))[1] IS NOT NULL THEN 'o'
      WHEN (regexp_match(p_note,'\[施工收口[:：]O-([0-9]+)\]'))[1] IS NOT NULL THEN 'o'
      WHEN p_event NOT IN ('工单','立案')
           AND (regexp_match(COALESCE(p_ticket,''),'^O-([0-9]+)$'))[1] IS NOT NULL THEN 'o'
      WHEN p_event NOT IN ('工单','立案')
           AND (regexp_match(COALESCE(p_ticket,''),'^(?:工单#)?([0-9]+)$'))[1] IS NOT NULL THEN 'tk'
      ELSE 'rid'
    END AS rel_kind) r
$function$;
