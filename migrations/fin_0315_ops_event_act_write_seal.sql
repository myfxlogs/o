-- depends_on: fin_0314_hypothesis_lineage.sql
-- fin_0315_ops_event_act_write_seal.sql —— 工单#53449 ops_event_act 直写径
-- 封死+孤儿清账：
--
--   病灶：act 表 id/ts 双无默认、零 FK、零写闸——孤儿 28 条实读在案
--   （seat 全唤知席 act=suspend/close、ts 多空、id 邻 rel+1——会话挂起/
--   销票行误写 act 表非 ops_event 的指纹；note 文本永失=簿记毒）。投影
--   径（ops_event_act_trg）同事务同 id 拷贝——无父行物理不可能出自投影。
--
--   ① 投影标：ops_event_act_trg 内 set_config('ops.act_proj','1',true)
--      ——事务本地 GUC，唯投影径携标；
--   ② 直写禁闸：BEFORE INSERT 触发器 ops_event_act_write_gate——
--      无投影标 OR 父行（ops_event.id）缺席=EXCEPTION 拒写（双闸深度
--      防御：GUC 标可理论伪携，父存证不可伪——投影径 AFTER INSERT 同
--      事务父行恒可见）；
--   ③ 存量孤儿清账：DELETE 无父行（28 条实读形——谓词自证幂等无行号
--      硬编）。语义冲击在案：孤儿 suspend/close 投影随删失效——
--      rel 票 50205 等 12 票中多有 legit 销/挂行在账者不受影响；
--      无 legit 行覆盖者（48982 形）复归 OPEN=簿记正形（挂/销意图
--      从未合法入账，票浮窗重审非失踪——唤知面接）。

CREATE OR REPLACE FUNCTION ops_event_act_trg()
 RETURNS trigger LANGUAGE plpgsql AS $function$
BEGIN
  PERFORM set_config('ops.act_proj','1',true);
  INSERT INTO ops_event_act(id,ts,seat,event,rel,act,susp_cls,susp_hours,level,tkind)
    SELECT NEW.id,NEW.ts,NEW.seat,NEW.event,p.rel,p.act,p.susp_cls,p.susp_hours,p.level,p.tkind
    FROM ops_act_parse(NEW.event,NEW.note,NEW.ticket,NEW.sem) p;
  RETURN NEW;
END
$function$;

CREATE OR REPLACE FUNCTION ops_event_act_write_gate()
 RETURNS trigger LANGUAGE plpgsql AS $function$
BEGIN
  IF coalesce(current_setting('ops.act_proj', true), '') <> '1' THEN
    RAISE EXCEPTION 'ops_event_act 直写禁——投影径唯一写径（工单#53449）：行应写 ops_event 由 ops_event_act_trg 投影';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM ops_event e WHERE e.id = NEW.id) THEN
    RAISE EXCEPTION 'ops_event_act 孤儿行拒——id=% 无父 ops_event 行（工单#53449 投影 purity 闸）', NEW.id;
  END IF;
  RETURN NEW;
END
$function$;

DROP TRIGGER IF EXISTS ops_event_act_write_gate_bi ON ops_event_act;
CREATE TRIGGER ops_event_act_write_gate_bi BEFORE INSERT ON ops_event_act
  FOR EACH ROW EXECUTE FUNCTION ops_event_act_write_gate();

-- 存量孤儿清账——无父行即直写遗迹（投影物理不可能产），谓词自证幂等。
DELETE FROM ops_event_act a
  WHERE NOT EXISTS (SELECT 1 FROM ops_event e WHERE e.id = a.id);
