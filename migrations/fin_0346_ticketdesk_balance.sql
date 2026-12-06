-- fin_0346 票桌产销平衡根修（工单O-70270——业主令2026-12-06②钦定
-- 「少而精」竞价上桌制；真因=产出外部性+混居+施工悬空态+无「不做」
-- 智慧，非 regime 病）：
--
-- ①ops_act_parse 三件：
--   a) event='接票'→act='claim'——claim_ticket.sh 机械闸（工单规约D0
--     唯一接票径）97 行/14d 全产 act=NULL=O-53498 claim 面失明实证
--     根修；rel 补「[接票:O-N]」note 锚提取（ticket='O-N' 列形不动
--     ——O- 前缀 ticket 列不解 rel 防部署/收口行爆半径）。
--   b) 处置行「工单#N 升格作业票|升格上桌|池升格」→act='promote'——
--     观察池/裁决队列→作业桌的升格契（升格=承诺=竞价上桌；不升格/
--     勿升格反向护栏同 close 先例）。sem.act='promote' 显式覆盖原已通。
--   c) 存量接票行 act 重解析回填（投影径 GUC 标+父行在场双闸过）。
--
-- ②ops_ticket_pool_gate BEFORE INSERT——普查类升件引用票落前改判
--   观察池：note 引「升件#N」且该升件 esc_class∈app_config
--   ticket_desk.pool_esc_classes（缺省 venue_inst_new,
--   venue_inst_newclass——84 件洪峰实证类）→sem 合并
--   pool=true/pool_src=esc:N。触发器序=ops_birth_gate_trg 先判重
--   （撞同域票先追行），本闸只标不拦——升格径=promote act 翻回；
--   sem 显式携 pool 键=写者意图优先（含 pool=false 强制上桌豁免）。
--
-- ③ops_ticket_desk 视图重构=三层分桌（新列全列尾——存量 19 列序
--   不动 CREATE OR REPLACE 安全）：
--   tier='adjudication'（tkind∈{方向,止血}∧未升格——件4 方向票裁决归位，
--     不再混居作业桌）；tier='pool'（sem.pool∈{true,1}∪note 前缀
--     池/∧未升格——件2 观察池，池无承诺语义不产生积压）；
--   tier='desk'（余=作业票候选）。
--   workable 收窄 tier='desk'——池/裁决票结构性不进派发/积压/明杀
--   面（混居同死法根修）；rulable 扩 tier='adjudication'——方向票
--   入裁定队列（ops_esc_pending→dispatch 唤知拍消费+自我席
--   adjudication 处置径，adj_overdue 升件 24h 窗=裁决节拍；
--   adj_deadline=last_active+ticket_desk.adj_ttl_days 缺省7d
--   死线，adj_owner=业主会话|目标发起器官 明载裁决者）。
--   claimed 死线化（件3）——固定 2h 租约改「认领期限=Nh note∥
--     sem.claim_ttl_h∥app_config ticket_desk.claim_ttl_hours∥8h」
--     逐claim死线+会话收口配对原样；claim_until 列暴露绑定死线。
--   dispatchable 硬容量（件1）——wip_limit 软窗改
--     ticket_desk.capacity 缺省8 硬顶；dispatch_rank 序不变（级/期限/
--     id），级=1（P1=堵钱径/凭据断供钦定级=钱径出血/安全面）豁免
--     竞价恒上桌仍占容量位。w CTE 准入放宽「∥promoted」——升格票
--     免证=门槛（升格本身=认知层已核的承诺凭据）。
--   in_pool 列=观察池机读面（tier='pool'∪workable∧¬dispatchable
--     竞价落选候位——认知层消费池子单一谓词）。
--
-- ④app_config 种子+ops_esc_valence adj_overdue 惧值登记。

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
    (regexp_match(COALESCE(p_ticket,''),'^(?:工单#)?([0-9]+)$'))[1]::bigint) AS rel) r
$function$;

-- 存量接票行 act 重解析（盲区回填——DELETE+投影径重插；
-- ops.act_proj 会话内 GUC 标+父行在场双闸过 write_gate）。
DELETE FROM ops_event_act a USING ops_event e
 WHERE a.id=e.id AND e.event='接票';
SELECT set_config('ops.act_proj','1',true);
INSERT INTO ops_event_act(id,ts,seat,event,rel,act,susp_cls,susp_hours,level,tkind)
SELECT e.id,e.ts,e.seat,e.event,p.rel,p.act,p.susp_cls,p.susp_hours,p.level,p.tkind
  FROM ops_event e, ops_act_parse(e.event,e.note,e.ticket,e.sem) p
 WHERE e.event='接票';

-- ②观察池落前闸——普查类升件引用票改判 sem.pool（标不拦，升格翻回；
-- sem 显式携 pool 键=写者意图优先不覆写）。
CREATE OR REPLACE FUNCTION ops_ticket_pool_gate() RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE
  v_classes text[];
  v_refs text[];
  v_ref text;
  v_hit text[];
BEGIN
  IF NEW.sem ? 'pool' THEN RETURN NEW; END IF;
  SELECT COALESCE((SELECT array_agg(x) FROM app_config a,
      jsonb_array_elements_text(a.value) x
     WHERE a.key='ticket_desk.pool_esc_classes'
       AND jsonb_typeof(a.value)='array'),
    ARRAY['venue_inst_new','venue_inst_newclass']) INTO v_classes;
  SELECT array_agg(m[1]) INTO v_refs
    FROM regexp_matches(NEW.note,'升件#([0-9]+)','g') m;
  IF v_refs IS NULL THEN RETURN NEW; END IF;
  FOREACH v_ref IN ARRAY v_refs LOOP
    IF EXISTS (SELECT 1 FROM ops_event e
        WHERE e.id=v_ref::bigint AND e.event='升件'
          AND e.esc_class = ANY(v_classes)) THEN
      v_hit := v_hit || v_ref;
    END IF;
  END LOOP;
  IF v_hit IS NOT NULL THEN
    NEW.sem := COALESCE(NEW.sem,'{}'::jsonb)
      || jsonb_build_object('pool','true','pool_src','esc:'||array_to_string(v_hit,','));
    RAISE WARNING 'ops_ticket_pool_gate: 工单引普查升件%——改判观察池（ticket_desk.pool_esc_classes）',
      array_to_string(v_hit,',');
  END IF;
  RETURN NEW;
END;
$function$;

DROP TRIGGER IF EXISTS ops_ticket_pool_gate_trg ON ops_event;
CREATE TRIGGER ops_ticket_pool_gate_trg BEFORE INSERT ON ops_event
  FOR EACH ROW WHEN (NEW.event='工单') EXECUTE FUNCTION ops_ticket_pool_gate();

-- ③ops_ticket_desk 三层分桌重构——存量 19 列序不动，新 6 列列尾
-- （claim_until/promoted/tier/adj_deadline/adj_owner/in_pool）。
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
            (((d_1.closed IS NOT TRUE) AND (d_1.claimed IS NOT TRUE) AND ((d_1.susp_until IS NULL) OR (d_1.susp_cls = 'capacity'::text)) AND (d_1.tier = 'desk'::text))) AS workable,
            (((d_1.closed IS NOT TRUE) AND (((d_1.susp_until IS NOT NULL) AND (d_1.susp_cls = 'adjudication'::text)) OR (d_1.tier = 'adjudication'::text)))) AS rulable
           FROM d d_1
        ), w AS (
         SELECT d_1.id,
            rank() OVER (ORDER BY COALESCE(d_1.level, 2), d_1.deadline, d_1.id) AS dispatch_rank
           FROM d2 d_1
          WHERE (d_1.workable AND (((d_1.tkind = '工单'::text) AND (d_1.note ~ '证='::text)) OR (d_1.promoted IS TRUE)) AND (COALESCE(( SELECT a.act
                   FROM ops_event_act a
                  WHERE ((a.rel = d_1.id) AND (a.act IS NOT NULL))
                  ORDER BY a.ts DESC
                 LIMIT 1), ''::text) <> 'receipt'::text) AND ((d_1.not_before IS NULL) OR (d_1.not_before <= to_char(now(), 'YYYY-MM-DD'::text))))
        ), d3 AS (
         SELECT d2_1.*,
            w.dispatch_rank,
            (d2_1.workable AND (((w.dispatch_rank <= COALESCE(( SELECT (app_config.value)::integer AS value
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

INSERT INTO app_config(key,value,updated_by) VALUES
  ('ticket_desk.capacity','8','fin_0346'),
  ('ticket_desk.claim_ttl_hours','8','fin_0346'),
  ('ticket_desk.adj_ttl_days','7','fin_0346'),
  ('ticket_desk.pool_esc_classes','["venue_inst_new","venue_inst_newclass"]','fin_0346')
ON CONFLICT (key) DO NOTHING;

INSERT INTO ops_esc_valence(esc_key,weight,note) VALUES
  ('adj_overdue',60,'方向票裁决死线逾期——裁决队列滞留催办（工单O-70270 件4）')
ON CONFLICT (esc_key) DO UPDATE SET weight=EXCLUDED.weight, note=EXCLUDED.note;

UPDATE fin_surface_lifecycle SET consumer_ref='CLOSESET+desklife+dispatch(desk/pool/adjudication 三层消费)',
  terminal_path='land_queue.sh 落成自动销+hunger.ProbeDeskLifecycle(交付实据/落定事实/非码回执/前提死亡销+明杀分级+认领死线回收簿记+裁决逾期升件)'
WHERE surface='ops_ticket_desk';
