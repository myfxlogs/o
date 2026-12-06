-- fin_0341 票生命周期闭环（工单O-70090——「票永不死」根修）：
-- ① ops_act_parse 增 'reopen' act——处置行「工单#N 复开」=误close
--   人工翻盘径；CASE 序置 close 之后（销案行内文载复开语例不误判）。
-- ② ops_ticket_desk.closed 改 latest-of{close,reopen} 语义——原
--   bool_or 恒真不可逆，reopen 落地须视图侧让位（列结构不动
--   CREATE OR REPLACE 安全）。
-- ③ ops_ticket_birth_gate_trg——工单落前同域未闭票查重：anchor
--   (anchor_type+anchor_ref 非空，与 desk_anchor_derive 同序派生)
--   ∨ 工单//方向/ slug 撞→行改写 seat=自我 处置「工单#<旧> 接续——
--   [出生闸]…」act=continue 追行非新立。触发器名序=ops_birth_gate_trg
--   先于 desk_anchor/chain/sem_gate（改写后各闸见终态行；自我×处置
--   矩阵空 like 全放行=零矩阵改动）。
-- ④ dm.hunger.desk_kill_p3_days=7 / desk_kill_p2_days=14——hunger
--   desklife 明杀阈值（fail-closed 键，dmwrite 可调不硬编）。
-- ⑤ ops_esc_valence desk_lifespan——P级超龄未领机杀候裁惧值。
-- ⑥ fin_surface_lifecycle ops_ticket_desk 终态径补 desklife 三新扫。

CREATE OR REPLACE FUNCTION ops_act_parse(p_event text, p_note text, p_ticket text, p_sem jsonb)
 RETURNS TABLE(rel bigint, act text, susp_cls text, susp_hours integer, level integer, tkind text)
 LANGUAGE sql
 IMMUTABLE
AS $function$
  SELECT r.rel,
    COALESCE(p_sem->>'act', CASE
      WHEN p_event='认领' AND r.rel IS NOT NULL THEN 'claim'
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
    (regexp_match(COALESCE(p_ticket,''),'^(?:工单#)?([0-9]+)$'))[1]::bigint) AS rel) r
$function$;

CREATE OR REPLACE FUNCTION ops_ticket_birth_gate() RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE
  v_slug text; v_type text; v_ref text; v_old bigint; v_seat text; v_onote text;
BEGIN
  v_slug := (regexp_match(NEW.note,'^(?:工单|方向)/([A-Za-z0-9][A-Za-z0-9._-]*)'))[1];
  v_type := COALESCE(NEW.sem->>'anchor_type','');
  v_ref  := COALESCE(NEW.sem->>'anchor_ref','');
  IF v_ref = '' THEN
    v_ref := (regexp_match(NEW.note,'venue=''?([a-zA-Z0-9_-]+)''?'))[1];
    IF v_ref IS NOT NULL THEN v_type:='premise'; v_ref:='venue:'||v_ref;
    ELSE
      v_ref := (regexp_match(NEW.note,'升件#([0-9]+)'))[1];
      IF v_ref IS NOT NULL THEN v_type:='escalation'; v_ref:='esc:'||v_ref;
      ELSE
        v_ref := (regexp_match(NEW.note,'(D-[0-9]{3,5})'))[1];
        IF v_ref IS NOT NULL THEN v_type:='design';
        ELSE v_type:=''; v_ref:=''; END IF;
      END IF;
    END IF;
  END IF;
  SELECT t.id INTO v_old FROM ops_event t
   WHERE t.event='工单' AND t.ts > now()-interval '30 days'
     AND COALESCE((SELECT a.act FROM ops_event_act a
        WHERE a.rel=t.id AND a.ts>t.ts AND a.act IN ('close','reopen')
        ORDER BY a.ts DESC LIMIT 1),'') <> 'close'
     AND (
       (v_ref<>'' AND t.sem->>'anchor_type'=v_type AND t.sem->>'anchor_ref'=v_ref)
       OR (v_slug IS NOT NULL AND t.note ~ ('^(工单|方向)/'||v_slug||'([^A-Za-z0-9._/-]|$)')))
   ORDER BY t.id LIMIT 1;
  IF v_old IS NULL THEN RETURN NEW; END IF;
  v_seat := NEW.seat; v_onote := left(NEW.note,300);
  NEW.seat := '自我'; NEW.event := '处置'; NEW.ticket := '工单';
  NEW.sem := jsonb_build_object('rel', v_old);
  NEW.note := '工单#'||v_old||' 接续——[出生闸]同域未闭票#'||v_old||'在案（'
    || COALESCE('slug='||v_slug, 'anchor='||v_type||':'||v_ref) ||'）——申报转追行非新立；原seat='||v_seat||' 原题：'||v_onote;
  RAISE WARNING 'ops_ticket_birth_gate: 工单申报撞同域未闭票#%——改写追行（原seat=%）', v_old, v_seat;
  RETURN NEW;
END;
$function$;

DROP TRIGGER IF EXISTS ops_birth_gate_trg ON ops_event;
CREATE TRIGGER ops_birth_gate_trg BEFORE INSERT ON ops_event
  FOR EACH ROW WHEN (NEW.event='工单') EXECUTE FUNCTION ops_ticket_birth_gate();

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
                 LIMIT 1), ''::text) <> 'receipt'::text) AND ((d_1.not_before IS NULL) OR (d_1.not_before <= to_char(now(), 'YYYY-MM-DD'::text))))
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


INSERT INTO app_config(key,value,updated_by) VALUES
  ('dm.hunger.desk_kill_p3_days','7','fin_0341'),
  ('dm.hunger.desk_kill_p2_days','14','fin_0341')
ON CONFLICT (key) DO NOTHING;

INSERT INTO ops_esc_valence(esc_key,weight,note) VALUES
  ('desk_lifespan',55,'票桌明杀——P级超龄未领机杀候裁/超期废案（工单O-70090）')
ON CONFLICT (esc_key) DO UPDATE SET weight=EXCLUDED.weight, note=EXCLUDED.note;

UPDATE fin_surface_lifecycle SET consumer_ref='CLOSESET+desklife',
  terminal_path='land_queue.sh 落成自动销+hunger.ProbeDeskLifecycle(交付实据/落定事实/非码回执/前提死亡销+明杀分级)'
WHERE surface='ops_ticket_desk';
