-- depends_on: fin_0337_nerve_func.sql
-- fin_0344_nerve_registry_fix.sql —— O-70210 神经坏死判据根修·登记册核正：
-- #74178「神经坏死5件」实态对拍全数失真根因三类逐件归属：
--   ①映射错（beat_src 指向不存在/不产搏的源——ops_seat:landq/cognition/
--     施工席/研究席/审计席 席位名与实际产出席不符；ops_sig:建制机:单态
--     是差分信号非拍心跳；roster:eventbus/projector/wakebus/mech/o-research
--     名册无此器官）→ 全部改挂真实拍源或剔出；
--   ②冻结误报（cognition.autonomy.enabled=false 期唤知层被 budget-gate
--     合法拦截不产 beat=冻结非死）→ dispatch 四神经补 freeze_gate 字段
--     （census 读活配置判 vital=frozen，pulse 不判死，闸开自动恢复）；
--   ③龄bug（nobeat 行 silence=NULL 经 orF→-1 显示成「静默-1s」病态数据；
--     另有 4 行 PG/app 钟差微负 silence_s）→ census 钳零+pulse 显示改「无搏」。
-- 拍源核正（心跳生产径补实——beat_src 新增 headless:T 方言）：
--   land_queue/dispatch×4 每拍 ops_headless upsert（timer 起跑=活证，
--   与 unit_watch UNITW 同构有界覆写零增长）；o-unit-watch 改挂既有
--   UNITW beat（原 ops_sig:建制机:单态=差分信号非常态心跳——单元活
--   着不写行是设计非死亡）。
--   o-eventbus/o-projector=OCI侧常驻数据连接面——本机 PG 无可观测
--   搏源，beat_src=none→vital=na 剔出判据保在册透明（活性盲区如实
--   在案不假装有护——OCI面监控缺位列遗留风险）；o-wakebus/o-mech/
--   o-research 同法剔出（o-mech.service 在 unit_registry 建制面另有覆）。

UPDATE app_config SET value = jsonb_set(value, '{nerves}', '[
  {"id":"o-core","kind":"organ","period_s":30,"crit":true,"beat_src":"roster:o-core",
   "invariant":"时序因果型——会话唤起后须落接票/收口行,进程活≠会话产"},
  {"id":"网格bot官","kind":"organ","period_s":300,"crit":true,"beat_src":"roster:网格bot官",
   "invariant":"结果存在型——fin_grid_snap 每 snap_sec 有新行且 out_of_range 态变有观测"},
  {"id":"o-deploy-watch","kind":"unit","period_s":900,"crit":true,"beat_src":"ops_sig:DEPLOY:心跳",
   "invariant":"时序因果型——master 滞差→部署动作或心跳行,静默=部署链断"},
  {"id":"o-land-queue","kind":"unit","period_s":900,"crit":true,"beat_src":"headless:LANDQ",
   "invariant":"结果存在型——复审过支须机械合,滞留支龄超阈可见"},
  {"id":"o-cognition-dispatch","kind":"unit","period_s":900,"crit":true,"beat_src":"headless:COGDSP",
   "freeze_gate":"cognition.autonomy.enabled",
   "invariant":"时序因果型——信号达阈→会话出生落接票行"},
  {"id":"o-worker-dispatch","kind":"unit","period_s":900,"crit":true,"beat_src":"headless:WRKDSP",
   "freeze_gate":"cognition.autonomy.enabled",
   "invariant":"时序因果型——OPEN工单→施工会话接票行"},
  {"id":"o-research-dispatch","kind":"unit","period_s":900,"crit":false,"beat_src":"headless:RESDSP",
   "freeze_gate":"cognition.autonomy.enabled",
   "invariant":"时序因果型——五触发达阈→研究会话产出"},
  {"id":"o-audit-dispatch","kind":"unit","period_s":21600,"crit":false,"beat_src":"headless:AUDDSP",
   "freeze_gate":"cognition.autonomy.enabled",
   "invariant":"结果存在型——域册轮换审计行按期产出"},
  {"id":"o-ops-relay","kind":"unit","period_s":0,"crit":false,"beat_src":"none",
   "invariant":"时序因果型——收口/审计行→业主屏摆渡,静默=账页断粮"},
  {"id":"o-ops-relay-urgent","kind":"unit","period_s":0,"crit":true,"beat_src":"none",
   "invariant":"时序因果型——P1/环死/部署升件即发不丢急件"},
  {"id":"o-mirror-push","kind":"unit","period_s":0,"crit":true,"beat_src":"none",
   "invariant":"时序因果型——绿戳sha须推镜像,断=异地备份断"},
  {"id":"o-unit-watch","kind":"unit","period_s":300,"crit":true,"beat_src":"headless:UNITW",
   "invariant":"交叉验证型——systemctl 实查×注册表期望差分,本身死=全盲"},
  {"id":"o-overwatch","kind":"unit","period_s":21600,"crit":false,"beat_src":"ops_sig:监工:监账",
   "invariant":"结果存在型——外监工哨账扫按期产出"},
  {"id":"o-wakebus","kind":"unit","period_s":0,"crit":false,"beat_src":"none",
   "desc":"常驻事件总线——本机活性暂无建制面覆（unit_registry未列）,剔出判据保在册透明",
   "invariant":"时序因果型——ev_work 事件→对应 dispatch 单元被踹"},
  {"id":"o-mech","kind":"unit","period_s":0,"crit":false,"beat_src":"none",
   "desc":"常驻服务——活性归unit_registry建制面（o-mech.service在册差分）",
   "invariant":"时序因果型——dm/mech 事件→unit 触发唤醒"},
  {"id":"o-eventbus","kind":"unit","period_s":0,"crit":true,"beat_src":"none",
   "desc":"OCI侧常驻数据连接面——本机PG无可观测搏源（roster名册无此器官系映射错）,剔出判据保在册透明;活性盲区如实在案",
   "invariant":"结果存在型——LISTEN/NOTIFY 总线在,断=全事件面瘫"},
  {"id":"o-projector","kind":"unit","period_s":0,"crit":true,"beat_src":"none",
   "desc":"OCI侧常驻投影臂——本机PG无可观测搏源（roster名册无此器官系映射错）,剔出判据保在册透明;活性盲区如实在案",
   "invariant":"结果存在型——fin→md 投影行持续产出,断=读面陈"},
  {"id":"o-research","kind":"unit","period_s":0,"crit":false,"beat_src":"none",
   "desc":"研究域节点常驻——本机活性暂无建制面覆,剔出判据保在册透明",
   "invariant":"结果存在型——研究域节点常驻活"},
  {"id":"feed:okx-market","kind":"feed","period_s":0,"crit":true,"beat_src":"none",
   "desc":"覆盖在案=ProbeLegCoverage md_ticks鲜度闸——本行na非重复计病",
   "invariant":"交叉验证型——行情价新鲜且与指数对拍一致"},
  {"id":"feed:okx-private","kind":"feed","period_s":0,"crit":true,"beat_src":"none",
   "desc":"私有面产出表跨库不可派生——活性归okxpriv自检面",
   "invariant":"结果存在型——私有WS仓位/余额快照按期刷新"},
  {"id":"feed:cmc","kind":"feed","period_s":300,"crit":false,"beat_src":"ops_sig:cmc:量表",
   "invariant":"结果存在型——CMC 报价按期落行"},
  {"id":"feed:trx","kind":"feed","period_s":0,"crit":false,"beat_src":"none",
   "desc":"trx产出跨库不可派生——活性归采集器自检面",
   "invariant":"结果存在型——TRX 链上数据按期落行"},
  {"id":"配管","kind":"organ","period_s":30,"crit":true,"beat_src":"roster:配管","func_ticket":"earn_sweep",
   "desc":"earn停泊环——闲资扫货/赎回摆渡/残币处置+现率采集(O-69400 功能神经族首刀;机械活性=roster心跳,功能活性=digest判词链)",
   "invariant":"功能活性型——搏动在∧(行动在∨有据饥饿在):digest verdict∈{action,action_fail,warrant}为活;starved/断供/契约破=功能死"}
]'::jsonb)
WHERE key = 'ops.nerve_registry';
