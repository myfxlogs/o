-- depends_on: fin_0353_manual_recon.sql
-- fin_0354_desk_lan_case.sql —— O-70400 desk投影对新立案失明根修：
--   病灶=70270三层分桌后立案票(event='立案')全不进ops_ticket_desk——
--   视图WHERE只认event='工单'，工单面/值守席立案形（O-70260起19行
--   实证）屏外隐形；dispatch量表/面清单/pipewatch全经视图=pipe帧
--   失真账页说谎。深层同族二病灶同根修：
--   a) act rel=O号非行id——ops_act_parse 把[接票:O-N]/[施工收口:O-N]
--      note锚直取N为rel，但rel契形=ops_event行id（view/Go/desklife/
--      claim_sync全join a.rel=t.id）；O号≠行id代（票号序列与行id序列
--      70260代分岔）→claim/receipt/close act全悬空，票永开僵尸。
--      fin_0350为claim面修加的O锚在「O号=行id」旧世正确、新代失效。
--   b) 立案端契形漂移——立案=工单同义异名（零消费方专属语义，
--      runbook钉死event='工单'），且票号契形=工单行id（规约C/D节）
--      被自取O号序列破——双词表漂移不归一=每个'工单'字面量读面
--      (~20处Go/sh+触发器族)永久双税。
--   修法=投影端对齐+立案端归一双管（spec候选①的工程展开）：
--   ①ops_act_parse rel解析归一——O号引用经ticket列反解立案行id
--     （工单#/sem/bare号行id义不动，O号→行id只在「非行id∧O票在案」
--     时改写，dangling原样保形fail-visible）；tkind补立案（无前缀
--     立案形兜底'工单'——立案本体=常规作业票）。
--   ②ev_canonical_trg出生归一——event='立案'∧票形守卫
--     (ticket~O-N∥note^工单|方向|止血|立案[/：:])→event='工单'，
--     原形留sem.filed_event审计轨，note前缀立案[:：/]→工单/保
--     tkind/slug派生。触发器名序ev_*<ops_*先于birth/pool/anchor/
--     sem/chain全闸——下游全件零改动吃到归一形；非票形立案不碰。
--   ③ops_ticket_desk WHERE扩event IN('工单','立案')——19行历史立案
--     入视图（append-only不可改写，投影兼容径）；新增尾列ticket_no
--     (ticket列O号抽取)供desklife支名对拍（支名载O号非行id——
--     desk.id∪note号集对O代票恒失配=落定销永不触发同族病灶）。
--   ④存量act重投影——O号rel源行+立案自载tkind，DELETE+投影径重插
--     （ops.act_proj GUC+父行在场双闸同fin_0346/0350律；判据与①
--     同源动态取，不预写死行数/事件清单）。
--   残余声明：20处直读event='工单'探针/自态面对历史立案行仍盲——
--   30d窗自然老化+新立案归一后不再新增，投影VIEW=唯一全量真相面；
--   desklife_dangleclose票籍event='工单'同理（历史立案豁免dangling
--   闸——窗内件已了结，增量归一后全覆盖）。

-- ── ①ops_act_parse：rel 源感知归一 + tkind立案 ──────────────────────
-- rel出口=行id契形（view/Go/desklife/claim_sync全join a.rel=t.id）。
-- rel0=原始抽取序不动（sem.rel→工单#N→[接票:O-N]→[施工收口:O-N]→
-- ticket列——ticket列源限非票事件：工单/立案行ticket=自票身份非
-- 引用，抽出会把立案行act挂到自身；act判词'工单#'||rel0匹配note
-- 字面量须用原始形不动）。
-- rel_kind=来源词表：'o'=O号记号语义（[接票:O-N]/[施工收口:O-N]/
-- ticket='O-N'）→ticket列反解行id优先于行id直取——O号与行id两序列
-- 已分岔且将持续分岔，未来O号N撞历史工单行id=N是时间问题不是
-- 「会不会」问题（O-46777案发前rowid46777非票侥幸）；'rid'=行id
-- 记号语义（sem.rel/工单#N——birth_gate sem.rel=v_old行id钉死）→
-- 原样直取，行id非票=真悬空保形fail-visible（'工单#60094'探针行
-- 引用案：O-60094票在案亦不得错接）；'tk'=ticket裸号歧义形→
-- 行id在案优先、悬空再O号反解（处置行ticket='46777'实证=O-46777
-- 意图——裸号旧世=行id新世=O号，两读并存取「能解到真票」优先）。
-- 皆无→原样。IMMUTABLE→STABLE（rel解析须读ops_event表）。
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
        AND p_note ~ ('工单#'||r.rel0||'([ ]{0,2}(销案|已销|销票|销[——：:，,+$]|销$|裁定落\+销)|[-—][0-9]+[ ]*销)')
        AND p_note !~ ('工单#'||r.rel0||'[^—#]{0,20}(不销|勿销|暂销|缓销|误销)') THEN 'close'
      WHEN p_event='处置' AND r.rel0 IS NOT NULL
        AND p_note ~ ('工单#'||r.rel0||'[ ]*复开') THEN 'reopen'
      WHEN p_event='处置' AND r.rel0 IS NOT NULL
        AND p_note ~ ('工单#'||r.rel0||'[^—#]{0,20}(升格作业票|升格上桌|池升格)')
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

-- ── ②立案端归一：event='立案'票形→'工单'出生闸前归一 ──────────────
-- 触发器名序：BEFORE INSERT 族按名序点火——ev_canonical_trg 字母序
-- 先于 ops_birth_gate/ops_desk_anchor/ops_event_chain/ops_event_sem_
-- gate/ops_ticket_pool_gate 全闸（ops_* 族 ev_*<ops_*；ev_doing/
-- ev_feed/ev_work/ev_pipeline/ops_event_act_ai 皆 AFTER INSERT 看终态
-- 行天然吃到归一形）。归一后下游 birth_gate/pool_gate/desk_anchor/
-- act投影/sem_gate/chain/work_notify 全吃 '工单' 形零改动。
-- 守形双键=票号O-N列∥note工单面前缀——非票形立案（无O号无前缀）不碰，
-- 由③视图兼容径照见。原形审计轨=sem.filed_event='立案'。
CREATE OR REPLACE FUNCTION ops_event_canonicalize() RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
  IF NEW.event='立案'
     AND (NEW.ticket ~ '^O-[0-9]+$'
          OR NEW.note ~ '^(工单|方向|止血|立案)[/：:]') THEN
    NEW.sem := COALESCE(NEW.sem,'{}'::jsonb)
      || jsonb_build_object('filed_event','立案');
    NEW.event := '工单';
    NEW.note := regexp_replace(NEW.note, '^立案(重写)?[/：:]', '工单/', '');
  END IF;
  RETURN NEW;
END;
$function$;

DROP TRIGGER IF EXISTS ev_canonical_trg ON ops_event;
CREATE TRIGGER ev_canonical_trg BEFORE INSERT ON ops_event
  FOR EACH ROW EXECUTE FUNCTION ops_event_canonicalize();

-- ── ③ops_ticket_desk：event扩'立案'+尾列ticket_no ─────────────────
-- 兼容径=历史19行立案入视图（新立案归一后不再新增——双写防再发散）。
-- ticket_no=O号票面（支名/回执/收口全载O号——desklife支名对拍号集
-- 原只取desk.id∪note内号，O代票支名恒失配）。尾列追加OR REPLACE
-- 兼容（存量列序不动）。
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
    d3.ticket_no
   FROM d3;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT ON ops_ticket_desk TO roster_rw';
    END IF;
END $$;

-- ── ④ticket列索引：rel O号→行id 反解+claim_ticket e.ticket= 查面 ──
-- ops_act_parse 每 INSERT 一行解析——rel0非行id时走本索引，76k行
-- seq扫/次不可留。部分索引只覆非空ticket（票号列绝大多数行为NULL）。
CREATE INDEX IF NOT EXISTS ops_event_ticket_num ON ops_event(ticket)
  WHERE ticket IS NOT NULL AND ticket <> '';

-- ── ⑤存量act重投影（DELETE+投影径重插——ops.act_proj GUC+父行在场
--    双闸过write_gate，同fin_0346/0350律；幂等可重跑）──────────────
-- ⑤a 立案行自载act——tkind补齐（19行）。
DELETE FROM ops_event_act a USING ops_event e
 WHERE a.id=e.id AND e.event='立案';
SELECT set_config('ops.act_proj','1',true);
INSERT INTO ops_event_act(id,ts,seat,event,rel,act,susp_cls,susp_hours,level,tkind)
SELECT e.id,e.ts,e.seat,e.event,p.rel,p.act,p.susp_cls,p.susp_hours,p.level,p.tkind
  FROM ops_event e, ops_act_parse(e.event,e.note,e.ticket,e.sem) p
 WHERE e.event='立案';

-- ⑤b O号rel源行——act表存量 rel=O号∧可解票在案∧非行id 的源事件
--    重投影（27行：施工收口16/接票10/处置1——判据与①归一同源，
--    不预写死事件清单防漏形）。源id先落临时表再删再插——DELETE后
--    act行已无，判据不可重引。
CREATE TEMP TABLE _o70400_relfix ON COMMIT DROP AS
SELECT a.id FROM ops_event_act a
 WHERE a.rel IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM ops_event f WHERE f.id=a.rel AND f.event IN ('工单','立案'))
   AND EXISTS (SELECT 1 FROM ops_event f WHERE f.event IN ('工单','立案') AND f.ticket='O-'||a.rel);

DELETE FROM ops_event_act a USING _o70400_relfix t WHERE a.id=t.id;
SELECT set_config('ops.act_proj','1',true);
INSERT INTO ops_event_act(id,ts,seat,event,rel,act,susp_cls,susp_hours,level,tkind)
SELECT e.id,e.ts,e.seat,e.event,p.rel,p.act,p.susp_cls,p.susp_hours,p.level,p.tkind
  FROM ops_event e JOIN _o70400_relfix t ON t.id=e.id,
       ops_act_parse(e.event,e.note,e.ticket,e.sem) p;
DROP TABLE _o70400_relfix;
