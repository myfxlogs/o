-- depends_on: fin_0349_mech_threecol_gate.sql
-- fin_0350_claim_face_sync.sql —— 工单O-53498 票桌claim面外派径同步根修：
--   实证(#51896/#53017/#53018业主令P1)外派施工全程 claimed=f 而 closed——
--   消费方(自我席判晾/唤知排程/stuck_esc探)据 claim 面判在办=失真。
--   fin_0346 已修「接票→act=claim」解析盲区(97行/14d act=NULL)+认领死线化；
--   本迁移补残值三件：
--   a) ops_act_parse 增 event='施工收口'→act='receipt'（rel 取
--      [施工收口:O-N]∥[施工收口：O-N] note 锚——外派径完工回执契形；
--      ticket='O-N' 列形仍不解 rel 防爆半径同 fin_0346 律）。receipt act
--      喂 last_active 且令 w CTE「最新 act=receipt 不可派」对外派完工段生效
--      ——修「施工收口后票回 workable 被二次派发」洞。
--   b) ops_ticket_desk.claimed 增 arm2——「有主=claim活∥近期在办实绩」双态：
--      claim 死线内 act='claim'(原臂,会话收口配对原样) ∪
--      claim_ttl_hours 窗内 act∈{doing,receipt} 新鲜在办实绩——长会话
--      claim 过期/会话收口退位而工作仍在拍的票不再失明判「晾」。
--      doing=在办行(rel 可解者),receipt=处置回执∥施工收口投影。
--   c) 存量 施工收口 行 act 重投影（DELETE+投影径重插，同 fin_0346 径）。
--   对拍闸=scripts/check_claim_sync.sh（check_all 链）——外派票接票后
--   desk 未同步=闸红。

BEGIN;

CREATE OR REPLACE FUNCTION ops_act_parse(p_event text, p_note text, p_ticket text, p_sem jsonb)
 RETURNS TABLE(rel bigint, act text, susp_cls text, susp_hours integer, level integer, tkind text)
 LANGUAGE sql
 IMMUTABLE
AS $function$
  SELECT r.rel,
    COALESCE(p_sem->>'act', CASE
      WHEN p_event='认领' AND r.rel IS NOT NULL THEN 'claim'
      WHEN p_event='接票' AND r.rel IS NOT NULL THEN 'claim'
      WHEN p_event='在办' AND r.rel IS NOT NULL THEN 'doing'
      WHEN p_event='施工收口' AND r.rel IS NOT NULL THEN 'receipt'
      WHEN p_event='处置' AND r.rel IS NOT NULL AND p_note ~ '挂起条件=' THEN 'suspend'
      WHEN p_event='处置' AND r.rel IS NOT NULL AND p_note ~ '挂起解=' THEN 'resume'
      WHEN p_event='处置' AND r.rel IS NOT NULL
        AND p_note ~ ('工单#'||r.rel||' ?接续') THEN 'continue'
      WHEN p_event='处置' AND r.rel IS NOT NULL
        AND p_note ~ ('工单#'||r.rel||'([ ]{0,2}(销案|已销|销票|销[——：:，,+$]|销$|裁定落\+销)|[-—][0-9]+[ ]*销)')
        AND p_note !~ ('工单#'||r.rel||'[^—#]{0,20}(不销|勿销|暂销|缓销|误销)') THEN 'close'
      WHEN p_event='处置' AND r.rel IS NOT NULL
        AND p_note ~ ('工单#'||r.rel||'[ ]*复开') THEN 'reopen'
      WHEN p_event='处置' AND r.rel IS NOT NULL
        AND p_note ~ ('工单#'||r.rel||'[^—#]{0,20}(升格作业票|升格上桌|池升格)')
        AND p_note !~ ('工单#'||r.rel||'[^—#]{0,20}(不升格|勿升格|暂缓升格|缓升格)') THEN 'promote'
      WHEN p_event='处置' AND r.rel IS NOT NULL AND p_note ~ '回执' THEN 'receipt'
      WHEN p_event='处置' AND r.rel IS NOT NULL THEN 'note'
    END) AS act,
    CASE WHEN p_event='处置' AND p_note ~ '挂起条件=' THEN
      COALESCE(p_sem->>'cls', CASE
        WHEN substring(p_note from '挂起条件=([^—]*)') ~ '认领窗|施工窗|上下文|预算耗尽' THEN 'capacity'
        WHEN substring(p_note from '挂起条件=([^—]*)') ~ '裁定|细裁|DM|授权|口径|规格' THEN 'adjudication'
        ELSE 'other' END)
    END AS susp_cls,
    (regexp_match(p_note,'挂起期限=([0-9]+)h'))[1]::int AS susp_hours,
    COALESCE((p_sem->>'level')::int,
      (regexp_match(p_note,'工单#'||r.rel||'[^#]{0,30}级[ ]*[升降=]*[ ]*P([123])'))[1]::int) AS level,
    CASE WHEN p_event='工单' THEN substring(p_note from '^([^\s/]{1,12})/') END AS tkind
  FROM (SELECT COALESCE((p_sem->>'rel')::bigint,
    (regexp_match(p_note,'工单#([0-9]+)'))[1]::bigint,
    (regexp_match(p_note,'\[接票:O-([0-9]+)\]'))[1]::bigint,
    (regexp_match(p_note,'\[施工收口[:：]O-([0-9]+)\]'))[1]::bigint,
    (regexp_match(COALESCE(p_ticket,''),'^(?:工单#)?([0-9]+)$'))[1]::bigint) AS rel) r
$function$;

-- 存量 施工收口 行 act 重投影（盲区回填——DELETE+投影径重插；
-- ops.act_proj 会话内 GUC 标+父行在场双闸过 write_gate；幂等可重跑）。
DELETE FROM ops_event_act a USING ops_event e
 WHERE a.id=e.id AND e.event='施工收口';
SELECT set_config('ops.act_proj','1',true);
INSERT INTO ops_event_act(id,ts,seat,event,rel,act,susp_cls,susp_hours,level,tkind)
SELECT e.id,e.ts,e.seat,e.event,p.rel,p.act,p.susp_cls,p.susp_hours,p.level,p.tkind
  FROM ops_event e, ops_act_parse(e.event,e.note,e.ticket,e.sem) p
 WHERE e.event='施工收口';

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
