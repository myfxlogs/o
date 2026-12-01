-- fin_0299: 时间锁票 not-before 语义（工单#52386——dispatch_starved 哨对
-- 有意等待票逐24h误报复火根修）：
--   ① 机读键 not-before=YYYY-MM-DD——票 note 自载∨后续 rel 绑行载
--   （补载径=处置/在办等绑票行注键，ops_event append-only 不改原文）；
--   生效值=最新绑行键优先，缺回退票自载键（绑行恒后于立案=时序即优先级）。
--   ② w 排位集加谓词：not_before 未到期（>今日）=不入排位——不占 wip
--   窗位不耗 rank，dispatchable=NULL（IS NOT TRUE——三面同愈：
--   拾桌/派遣哨 dispstarve/桌面同读视图单点，零消费面改造）。
--   ③ 尾加投影列 not_before（fin_0255 尾加列律——存量列序不动）。
--   比较径=字典序非 ::date cast：定宽零垫 YYYY-MM-DD 字典序=时序
--   （regex 已锁形）；cast 径遇畸形合法形日期（2026-13-45）全视图查询
--   报错=三面全瘫——字典序遇畸形=该票滞留 backlog 显形不瘫面。
--   机读键文化同 证=/级=P/期限=：note 载键即生效，spec 引用键面
--   慎写（工单#52386 自载 not-before=2026-12-04 实证——票销出
--   workable 即无害，存续期真实语义符票意）。
--   视图体以 fin_0255 正本逐字为基，唯三 delta=nbx LATERAL/w 谓词/
--   尾加列（上行①②③）；其余谓词（workable/rulable/claimed/证锚/
--   receipt 剔/anchor 投影）零触。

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
            COALESCE(t.sem->>'anchor_type','legacy') AS anchor_type,
            COALESCE(t.sem->>'anchor_ref','') AS anchor_ref,
            COALESCE(nbx.nb, (regexp_match(t.note, 'not-before=([0-9]{4}-[0-9]{2}-[0-9]{2})'::text))[1]) AS not_before
           FROM (((((((ops_event t
             LEFT JOIN LATERAL ( SELECT bool_or((a.act = 'close'::text)) AS closed
                   FROM ops_event_act a
                  WHERE ((a.rel = t.id) AND (a.ts > t.ts))) co ON (true))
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
                 LIMIT 1), ''::text) <> 'receipt'::text)
            AND ((d_1.not_before IS NULL) OR (d_1.not_before <= to_char(now(), 'YYYY-MM-DD'))))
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
