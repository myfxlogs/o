-- depends_on: fin_0387_ticketdesk_open_null.sql
-- fin_0400_ops_susp_iso_deadline.sql —— O-100013 裁③：挂起期限 ISO-8601
-- 绝对时点解析补位（CN-015 副产件实证：ops_act_parse 只认
-- 挂起期限=<N>h 数字形，ISO 时点写入 susp_hours=NULL→消费面按
-- 72h/24h 缺省兜底=挂起死线失真）。
-- susp_hours 语义=「suspend act ts 起算小时数」不动——ISO 绝对时点折算
-- (deadline-ts)/3600h 落同列，消费面（ops_ticket_desk susp_until、
-- expired-suspension-revalidation 断言、escpost/feed_esc 票期判据）零改。
BEGIN;

-- ①ISO 折算函数（单点）：挂起期限=<ISO-8601> → 距 p_ts 小时数（负值压0）
--   非法时点/无匹配=NULL 让位数字形缺省。IMMUTABLE+EXCEPTION 兜底——
--   解析败不翻写入径（触发器内炸=ops_event 插入被拒不可接受）。
CREATE OR REPLACE FUNCTION ops_susp_iso_hours(p_note text, p_ts timestamptz)
RETURNS int LANGUAGE plpgsql IMMUTABLE AS $fn$
DECLARE m text;
BEGIN
  m := (regexp_match(p_note,'挂起期限=[ ]*([0-9]{4}-[0-9]{2}-[0-9]{2}[T ][0-9]{2}:[0-9]{2}(:[0-9]{2})?(\.[0-9]+)?(Z|[+-][0-9]{2}:?[0-9]{2})?)'))[1];
  IF m IS NULL THEN RETURN NULL; END IF;
  RETURN GREATEST(0, round(EXTRACT(EPOCH FROM (m::timestamptz - p_ts))/3600.0))::int;
EXCEPTION WHEN OTHERS THEN RETURN NULL;
END $fn$;

-- ②触发器补 ISO 折算（fin_0315 版列清单+tkind 保形；仅 act='suspend'
--   行折算——非挂起 act 的 susp_hours 原样透传）
CREATE OR REPLACE FUNCTION ops_event_act_trg() RETURNS trigger LANGUAGE plpgsql AS $fn$
BEGIN
  PERFORM set_config('ops.act_proj','1',true); -- fin_0315 投影标——write_gate 闸凭此放行
  INSERT INTO ops_event_act(id,ts,seat,event,rel,act,susp_cls,susp_hours,level,tkind)
    SELECT NEW.id,NEW.ts,NEW.seat,NEW.event,p.rel,p.act,p.susp_cls,
      CASE WHEN p.act='suspend'
        THEN COALESCE(ops_susp_iso_hours(NEW.note,NEW.ts),p.susp_hours)
        ELSE p.susp_hours END,
      p.level,p.tkind
    FROM ops_act_parse(NEW.event,NEW.note,NEW.ticket,NEW.sem) p;
  RETURN NEW;
END $fn$;

-- ③历史回填：存量 suspend 行 susp_hours IS NULL 且 note 载 ISO 挂起期限
--   →折算补齐（数字形已解析行不动——双形并存取 ISO 优先仅当数字缺席）
UPDATE ops_event_act a SET susp_hours = ops_susp_iso_hours(e.note, a.ts)
FROM ops_event e
WHERE e.id=a.id AND a.act='suspend' AND a.susp_hours IS NULL;

COMMIT;
