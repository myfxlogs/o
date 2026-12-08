-- depends_on: fin_0360_earn_tier2_strategy.sql
-- fin_0361_ticket_filegate.sql —— O-70480 票桌派发闸契形漂移根修：
--   立案即验闸（spec修法②——反馈环前置，死票不再隐形繁殖）。
--   病灶=派发面双闸（fin_0212 证=锚 ∧ fin_0349 机制三件）只在
--   ops_ticket_desk w 窗投影端判——畸形票照常落账入池，dispatchable
--   永假成「结构性死票」：12-07 全解剖实证 9 票无一双合
--   （ws-reconnect 三件全齐独死缺证=；nav-stale 有证=独死无三件；
--   人产票双灭），机器自领环物理空转全靠人工外派输血；pipe 帧
--   「待领 N 张」把不可派票渲染成待领=假象（O-70490 投影单源化
--   已修帧面语义，本件修繁殖源）。
--   修法=契形前置物理化：ops_event BEFORE INSERT 立案即验闸——
--   前瞻 desk 派发票（event∈工单/立案 ∧ tkind派生='工单' ∧
--   tier='desk'）当场校验双闸，malformed RAISE EXCEPTION 拒收，
--   起草员（LLM会话 psq|直插）当场收反馈重立合形票；存量死票
--   由票面处置另账（销/升格），不在本件迁移内改写（append-only
--   投影面不动历史行）。
--   判据镜像=ops_ticket_desk w 窗谓词同构（fin_0354/0357 正本），
--   非新立语义：
--     tkind  = act_parse 同式 substring(note,'^([^\s/]{1,12})/')
--              ——'工单/'前缀票才入闸；'工单O-N:'人产形/O号票/
--              '求知:'票 tkind≠工单天然豁免（非 desk 派发类）；
--              event='立案'未归一形 act_parse tkind 兜底='工单'
--              同镜像。
--     tier   = 'pool'豁免（sem.pool∈true/1 ∨ note~'^池[/:：]'——
--              pool_gate 先于本闸点火，sem.pool 已定稿；
--              '方向/止血' tkind≠工单天然豁免=裁定道不入派发池）。
--     cert   = note ~ '证='（fin_0212——可核锚=文件:行/测试名/
--              SQL实读/sha，缺=rank NULL 永不入池的旧账前置）。
--     mech_ok= (note 无 修法/机制 词面) ∨ (修法候选∧被否∧取舍
--              三件齐——fin_0349 三栏契，缺栏=机制票裸奔）。
--   点火序=触发器名序字典序——'ops_ticketfile_gate_trg' 排
--   'ops_ticket_pool_gate_trg' 后=BEFORE INSERT 族末位，吃
--   ev_canonical(立案→工单归一)/birth_gate(同域撞票改追行)/
--   desk_anchor/sem_gate/pool_gate 全部归一终态再判；
--   AFTER INSERT 族（act投影等）天然吃闸后行零改动。
--   测试逃逸口=GUC ops.ticket_filegate：'off'/'0'/'false' 跳闸
--   （同 fin_0346 act_proj GUC 先例——夹具建「闸前存量行」语义
--   正当径；缺省/未设=闸活，生产会话零感知）。桩测反向用
--   SET LOCAL 'on' 在事务内验闸。
--   反馈语义=RAISE EXCEPTION 列全缺件（一条错载证=+三件全缺
--   情形）——起草员 psql 实见错文即契形教科书，重立零猜。
--   残余声明：w 窗投影端双闸谓判全部保留不删——闸前存量行/
--   promote 升格径（promoted=TRUE 绕证=锚仍须 mech_ok）/
--   契形漂移防再发 三面仍吃视图判据，本闸只管增量立案面。

CREATE OR REPLACE FUNCTION ops_ticket_filegate() RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE
  v_tkind text;
  v_miss text[] := '{}';
BEGIN
  -- 测试逃逸口（GUC 先例同 act_proj——夹具存量行语义正当径）
  IF COALESCE(current_setting('ops.ticket_filegate', true), 'on')
       IN ('off','0','false') THEN
    RETURN NEW;
  END IF;
  -- tkind 派生镜像 ops_act_parse（工单/立案事件才派生；其余事件
  -- 本函数 WHEN 子句已滤，此处双保险）
  v_tkind := CASE WHEN NEW.event IN ('工单','立案') THEN
    COALESCE(substring(NEW.note from '^([^\s/]{1,12})/'),
      CASE WHEN NEW.event='立案' THEN '工单' END)
  END;
  -- 非 desk 派发类豁免：tkind≠工单（方向/止血=裁定道、O号票/
  -- 求知票/无前缀票=非派发面）不入闸
  IF v_tkind IS DISTINCT FROM '工单' THEN RETURN NEW; END IF;
  -- 观察池豁免：pool_gate 已点火（名序在前）sem.pool 定稿，
  -- 镜像视图 tier='pool' 判据——池票不占派发位不入契
  IF COALESCE(NEW.sem->>'pool','') IN ('true','1')
     OR NEW.note ~ '^池[/:：]' THEN
    RETURN NEW;
  END IF;
  -- 双闸验：缺件全列一条错（起草员一次收全反馈）
  IF NEW.note !~ '证=' THEN
    v_miss := array_append(v_miss, '证=<可核锚>(文件:行/测试名/SQL实读/sha——fin_0212派发硬径)');
  END IF;
  IF NOT ((NEW.note NOT LIKE '%修法%' AND NEW.note NOT LIKE '%机制%')
       OR (NEW.note LIKE '%修法候选%' AND NEW.note LIKE '%被否%'
           AND NEW.note LIKE '%取舍%')) THEN
    v_miss := array_append(v_miss, '机制票三件(修法候选+被否+取舍——fin_0349三栏契)');
  END IF;
  IF array_length(v_miss, 1) IS NOT NULL THEN
    RAISE EXCEPTION 'ops_ticket_filegate: 工单立案契形拒——缺 %（fin_0361立案即验闸：派发双闸前置物理化，畸形票不再入池繁殖；合形重立照常）',
      array_to_string(v_miss, ' + ');
  END IF;
  RETURN NEW;
END;
$function$;

DROP TRIGGER IF EXISTS ops_ticketfile_gate_trg ON ops_event;
CREATE TRIGGER ops_ticketfile_gate_trg BEFORE INSERT ON ops_event
  FOR EACH ROW WHEN (NEW.event IN ('工单','立案'))
  EXECUTE FUNCTION ops_ticket_filegate();
