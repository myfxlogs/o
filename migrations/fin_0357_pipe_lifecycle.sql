-- depends_on: fin_0356_review_machine_sem.sql
-- fin_0357_pipe_lifecycle.sql —— O-70490 pipe视窗语义单源化：
--   病灶=pipewatch.py 渲染层在 Python 内重算票生命周期语义——三副本
--   独立漂移（①ops_ticket_desk SQL投影正本 ②land_queue.sh 结案判
--   ③pipewatch.py 渲染梯），视窗系统性失真实证在案：
--   a) 票桌可拣只读 workable/claimed 不读 dispatchable——9张「待领」
--      实全 dispatchable=f 结构性死票，屏面「等人来领」真态「永不可领」；
--   b) 尸行 60940/70280/70310 内容全在 master 而屏呈「复审过 耗时20h56m」
--      ——pipewatch 自有配对逻辑不含 sha-ancestor/票号考古判径，
--      landq 修好不传导（O-70390/70460 只修②不修③=副本漂移定律实证）；
--   c) 双闸联死全桌 dispatchable=0——须先修语义单源再显真态。
--   修法=spec候选①：生命周期阶段/结案态/可派死因全收口 SQL 投影层，
--   pipewatch 只染格式不染语义；landq 判据仍属 git 侧（merge-base/
--   票号考古不可下沉 SQL）——其结案判成即写「落地/结案」事实行，
--   本视图同源消费=判据与视窗永续同源（landq与pipewatch同源消费）。
--   ①ops_ticket_desk 尾列 +mech_ok——dispatchable 判据件透出，
--     死因分解（缺证=/机制文档/排位超容…）须见原始闸件不不可重算；
--     尾列追加 OR REPLACE 兼容（存量列序不动，同 fin_0354 ticket_no 律）。
--   ②fin_ticket_lifecycle 新视图——票本位生命周期投影：
--     键=票号（desk.ticket_no→note内O号→行id兜底，三键序覆盖
--     O-NEXT 占位票/旧代 O号=行id 两代形）；
--     信号=ops_event_act act链（claim/doing/receipt/close/reopen）
--     ∪ 生命周期事件流（落地拒/落地族/复审过/候审/施工收口/完工回执/
--     销案族——销案族仅票号列精确锚，note内O号多为引用非指向）；
--     阶段=落成/结案事实吸收律：票级 landed_ts 在案且无 landed 后
--     work-act（claim/doing/receipt/reopen=新一轮作业实证）→'landed'
--     终态吸收一切后至簿记（stale 落地拒/复审过/列车入列皆同一交付的
--     尾账非新相——60940/70280/70310 尸行根修判据）；有 work-act→
--     新一轮作业→latest post-landed 信号定相（reject/train/reviewed
--     皆可复活——新交付被拒=真✗）；无 landed→latest stage-kind 定相；
--     desk.closed（act链正本）恒占首位终态；
--     block_cause=dispatchable=f 的首闸死因分解（已结/在办/挂起/tier/
--     不可拣/机制文档/已收口待审/缺证=/未到期/排位超容/其他）——
--     判据序=dispatchable 本体闸序同构，不新增语义只透出。

-- ── ①ops_ticket_desk：尾列 +mech_ok ─────────────────────────────────
-- fin_0354 全量重述+尾列追加（OR REPLACE 只允许尾列新增）。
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
    d3.ticket_no,
    d3.mech_ok
   FROM d3;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT ON ops_ticket_desk TO roster_rw';
    END IF;
END $$;

-- ── ②fin_ticket_lifecycle：票本位生命周期投影 ────────────────────────
-- 键序=ticket_no列→note内首个O-N→行id（覆盖 O-NEXT 占位票与旧代
-- O号=行id 两代形——63350 实证 ticket='O-NEXT' 真号只在 note）。
CREATE OR REPLACE VIEW fin_ticket_lifecycle AS
WITH dk_all AS (
  SELECT d.id, d.filed_ts, d.last_active, d.closed, d.claimed, d.workable,
         d.rulable, d.dispatchable, d.susp_until, d.susp_cls, d.tier,
         d.tkind, d.level, d.dispatch_rank, d.mech_ok, d.promoted,
         d.not_before, d.note,
         COALESCE(NULLIF(d.ticket_no,''),
                  (regexp_match(d.note,'O-([0-9]{5})([^0-9]|$)'))[1],
                  d.id::text) AS tn
    FROM ops_ticket_desk d
), desk1 AS (
  SELECT DISTINCT ON (tn) * FROM dk_all ORDER BY tn, id DESC
),
-- 信号流①act链（ops_event_act 正本投影——rel→desk行→tn；
-- suspend/resume/continue/promote/note=活动信号非定相信号，
-- 只进 sig_ts 不进 stage-kind 集）
sig_act AS (
  SELECT dk.tn, a.ts, a.id AS srcid, a.act AS kind, 'act'::text AS src,
         NULL::text AS detail
    FROM ops_event_act a JOIN dk_all dk ON dk.id = a.rel
   WHERE a.act IS NOT NULL
),
-- 信号流②生命周期事件（票号列→工单#锚→支名票号→交付族note内O号
-- 兜底；销案族仅票号列精确锚——note内O号多为引用非指向，
-- 76002「指向工单文档O-60940」实证）
ev AS (
  SELECT e.id, e.ts,
         CASE
           WHEN e.event='落地拒' OR (e.event='落地' AND e.note LIKE '落地败%') THEN 'reject'
           WHEN e.event='落地' AND e.note LIKE '列车入列%' THEN 'train'
           WHEN e.event='落地' AND e.note LIKE '落地暂缓%' THEN 'trainwait'
           WHEN e.event='落地' AND (e.note LIKE '落成%' OR e.note LIKE '结案%') THEN 'landed'
           WHEN e.event='复审过' THEN 'reviewed'
           WHEN e.event IN ('候审','施工收口') THEN 'receipt'
           WHEN e.event IN ('销案','销号','核销','废案') THEN 'close'
           WHEN e.seat NOT IN ('复审席','落地件')
                AND (e.event ~ '完工|候审|工单完工|回执'
                     OR e.note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)')
                AND e.note !~ '^复审过[[:space:]]*sha=' THEN 'receipt'
         END AS kind,
         left(regexp_replace(e.note,E'[\n\r]',' ','g'),160) AS detail,
         COALESCE(
           substring(e.ticket from '^(?:O-|工单#)?([0-9]{5})$'),
           (regexp_match(e.note,'工单#([0-9]{5})([^0-9]|$)'))[1],
           (regexp_match(substring(e.note from '支=(\S+)'),'(?:^|[^0-9])([0-9]{5})(?:[^0-9]|$)'))[1],
           CASE WHEN (e.event IN ('候审','施工收口')
                      OR (e.seat NOT IN ('复审席','落地件')
                          AND (e.event ~ '完工|候审|工单完工|回执'
                               OR e.note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)')
                          AND e.note !~ '^复审过'))
                THEN (regexp_match(e.note,'O-([0-9]{5})([^0-9]|$)'))[1]
           END
         ) AS tn
    FROM ops_event e
   WHERE e.ts > now() - interval '30 days'
     AND (e.event IN ('落地拒','复审过','候审','施工收口','销案','销号','核销','废案')
       OR (e.event='落地' AND e.note ~ '^(落成|列车入列|落地暂缓|落地败|结案)')
       OR (e.seat NOT IN ('复审席','落地件')
           AND (e.event ~ '完工|候审|工单完工|回执'
                OR e.note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)')
           AND e.note !~ '^复审过'))
), sig_ev AS (
  SELECT tn, ts, id AS srcid, kind, 'ev'::text AS src, detail FROM ev
   WHERE tn IS NOT NULL AND tn <> '' AND kind IS NOT NULL
), sigk AS (
  SELECT tn, ts, srcid, kind, src, detail FROM sig_act
  UNION ALL
  SELECT tn, ts, srcid, kind, src, detail FROM sig_ev
),
-- 活动窗=全 kind（含 note/suspend 等非定相 act——触票即活性证据）
se AS (
  SELECT tn, max(ts) AS sig_ts, min(ts) AS first_ts
    FROM sigk GROUP BY tn
),
la AS (  -- 票级落地事实（落成∪结案行——票号列/支名/工单#锚提取）
  SELECT tn, max(ts) AS landed_ts FROM sigk WHERE kind='landed' GROUP BY tn
),
nx AS (  -- 无 landed 时 latest stage-kind 定相源
  SELECT DISTINCT ON (tn) tn, kind, ts, detail FROM sigk
   WHERE kind IN ('claim','doing','receipt','close','reopen','reject','train','trainwait','reviewed')
   ORDER BY tn, ts DESC, srcid DESC
),
pw AS (  -- landed 后 work-act（claim/doing/receipt/reopen=新一轮作业实证；
        -- 只认 act 源——候审/完工回执等事件簿记 kind 同名 'receipt' 但
        -- 无 act 投影=旧交付尾账，非新作业实证——70310 实证病灶）
  SELECT DISTINCT ON (s.tn) s.tn FROM sigk s JOIN la ON la.tn=s.tn
   WHERE s.ts > la.landed_ts AND s.src='act'
     AND s.kind IN ('claim','doing','receipt','reopen')
   ORDER BY s.tn, s.ts DESC, s.srcid DESC
), pall AS (  -- landed 后最新 stage-kind（pw 存在时定相源——
              -- 新一轮作业里 reject/train/reviewed 皆可复活）
  SELECT DISTINCT ON (s.tn) s.tn, s.kind, s.ts, s.detail
    FROM sigk s JOIN la ON la.tn=s.tn
   WHERE s.ts > la.landed_ts
     AND s.kind IN ('claim','doing','receipt','close','reopen','reject','train','trainwait','reviewed')
   ORDER BY s.tn, s.ts DESC, s.srcid DESC
), base AS (
  SELECT tn FROM desk1 UNION SELECT tn FROM se
), joined AS (
  SELECT b.tn,
         d.id AS desk_id, d.filed_ts, d.last_active, d.closed, d.claimed,
         d.workable, d.rulable, d.dispatchable, d.susp_until, d.susp_cls,
         d.tier, d.tkind, d.level, d.dispatch_rank, d.mech_ok, d.promoted,
         d.not_before, d.note AS desk_note,
         la.landed_ts, nx.kind AS nx_kind, nx.ts AS nx_ts, nx.detail AS nx_detail,
         pw.tn AS pw_tn, pall.kind AS pall_kind, pall.ts AS pall_ts,
         pall.detail AS pall_detail,
         se.sig_ts, se.first_ts
    FROM base b
    LEFT JOIN desk1 d ON d.tn=b.tn
    LEFT JOIN la ON la.tn=b.tn
    LEFT JOIN nx ON nx.tn=b.tn
    LEFT JOIN pw ON pw.tn=b.tn
    LEFT JOIN pall ON pall.tn=b.tn
    LEFT JOIN se ON se.tn=b.tn
), staged AS (
  SELECT j.*,
    CASE
      WHEN COALESCE(j.closed,false) OR j.nx_kind='close' THEN 'closed'
      WHEN j.landed_ts IS NOT NULL AND j.pw_tn IS NULL THEN 'landed'
      WHEN j.landed_ts IS NOT NULL THEN
        CASE j.pall_kind
          WHEN 'claim' THEN 'doing' WHEN 'doing' THEN 'doing'
          WHEN 'receipt' THEN 'receipt' WHEN 'reopen' THEN 'open'
          WHEN 'reject' THEN 'reject' WHEN 'train' THEN 'train'
          WHEN 'trainwait' THEN 'train' WHEN 'reviewed' THEN 'reviewed'
          WHEN 'close' THEN 'closed' END
      WHEN j.nx_kind IS NOT NULL THEN
        CASE j.nx_kind
          WHEN 'claim' THEN 'doing' WHEN 'doing' THEN 'doing'
          WHEN 'receipt' THEN 'receipt' WHEN 'reopen' THEN 'open'
          WHEN 'reject' THEN 'reject' WHEN 'train' THEN 'train'
          WHEN 'trainwait' THEN 'train' WHEN 'reviewed' THEN 'reviewed'
          WHEN 'close' THEN 'closed' END
      ELSE NULL
    END AS stage,
    CASE WHEN j.landed_ts IS NOT NULL AND j.pw_tn IS NOT NULL THEN j.pall_detail
         ELSE j.nx_detail END AS sig_detail
    FROM joined j
)
SELECT tn,
       desk_id,
       stage,
       CASE WHEN stage='reject'
            THEN COALESCE(substring(sig_detail from '因=([A-Za-z_]+)'), left(sig_detail,40))
            ELSE left(COALESCE(sig_detail,''),60) END AS stage_detail,
       COALESCE(closed,false) AS closed,
       COALESCE(claimed,false) AS claimed,
       COALESCE(workable,false) AS workable,
       COALESCE(rulable,false) AS rulable,
       dispatchable,
       (susp_until IS NOT NULL AND susp_until > now()) AS susp_active,
       tier, tkind, level,
       extract(epoch from filed_ts)::bigint AS filed_epoch,
       extract(epoch from last_active)::bigint AS active_epoch,
       extract(epoch from landed_ts)::bigint AS landed_epoch,
       extract(epoch from sig_ts)::bigint AS sig_epoch,
       extract(epoch from first_ts)::bigint AS first_sig_epoch,
       CASE
         WHEN desk_id IS NULL THEN NULL
         WHEN dispatchable IS TRUE THEN NULL
         WHEN COALESCE(closed,false) THEN '已结'
         WHEN COALESCE(claimed,false) THEN '在办'
         WHEN susp_until IS NOT NULL AND susp_until > now()
              AND susp_cls IS DISTINCT FROM 'capacity' THEN '挂起:'||COALESCE(susp_cls,'?')
         WHEN tier IS NOT NULL AND tier <> 'desk' THEN '非desk:'||tier
         WHEN workable IS NOT TRUE THEN '不可拣'
         WHEN mech_ok IS NOT TRUE THEN '机制文档'
         WHEN stage = 'receipt' THEN '已收口待审'
         WHEN NOT (tkind='工单' AND desk_note ~ '证=') AND promoted IS NOT TRUE THEN '缺证='
         WHEN not_before IS NOT NULL AND not_before > to_char(now(),'YYYY-MM-DD') THEN '未到期'
         WHEN level IS DISTINCT FROM 1
              AND (dispatch_rank IS NULL
                   OR dispatch_rank > COALESCE((SELECT (value)::int FROM app_config
                         WHERE key='ticket_desk.capacity'),8)) THEN '排位超容'
         ELSE '其他'
       END AS block_cause
  FROM staged;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_ticket_lifecycle TO roster_rw';
    END IF;
END $$;
