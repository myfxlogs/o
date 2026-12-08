-- depends_on: fin_0357_pipe_lifecycle.sql
-- fin_0358_position_reason.sql —— O-70530 订单归因落账+复盘消费环
--   （业主令2026-12-07设计洞察）：
--   病灶=开平仓决策点账面无逐字归因可考——fin_position.trigger_verdict
--   只有 confirmed/fast_close 哑码、ops_event 检索不到决策行、日志已轮替；
--   BEAT/PENDLE 两单「为何平」无凭据可查，O 复盘成长素材源断供，前端
--   消费面亦无机读归因。
--   修法=归因结构落账：fin_position 增 reason_code+reason_kv(jsonb)。
--   语义分治（与 trigger_verdict 哑码面两轴不混）：
--   · trigger_verdict=机械异常码面（confirmed/fast_close/orphaned 族——
--     postmortem 判词回写位，T-0428/T-0464 在案），本票不动；
--   · reason_code=业务归因码——state<>'closed' 时=开仓信号族码
--     （fin_strategy.template_ref 原词，execfam 册族码同源）；
--     state='closed' 时=平仓判据码（规范化词表：stop_loss/
--     take_profit/signal_flip/funding_flip/ttl_guard/breaker/
--     delta_drift/strategy_degraded/strategy_retired/dcd_settle/
--     margin_* 族——原始 trigger_kind 留 reason_kv.trigger_kind 审计轨）。
--   · reason_kv=机读结构化载荷 {"open":{...},"close":{...}}——开仓侧
--     载信号源+入场判据（template/direction/venue/proposal_ref/
--     decision_id=风闸令），平仓侧载判据码+关键数值（触发价/浮亏bps/
--     信号值/费率等 facts 平铺）+决策拍id（ops_decision.id 回补）。
--   两侧 jsonb 顶层键合并不互覆——开仓归因在平仓后仍可考（复盘
--   「为何开+为何平」双轴同仓对读）。存量行 NULL=归因面前史不追溯
--   （append-only 纪律——历史仓归因不可回填不虚构）。
ALTER TABLE fin_position ADD COLUMN IF NOT EXISTS reason_code text;
ALTER TABLE fin_position ADD COLUMN IF NOT EXISTS reason_kv jsonb;

COMMENT ON COLUMN fin_position.reason_code IS
  '业务归因码（O-70530——开仓=信号族码 template_ref 原词/unattributed；平仓=判据码规范化词表，原始 trigger_kind 见 reason_kv.trigger_kind；与 trigger_verdict 机械异常码面两轴分治）';
COMMENT ON COLUMN fin_position.reason_kv IS
  '机读归因载荷 jsonb（O-70530——{"open":{template/direction/venue/proposal_ref/decision_id/入场判据},"close":{code/trigger_kind/reason/facts平铺/decision_id=ops_decision.id/close_exec_id/actor}}；两侧顶层键合并共存）';
COMMENT ON COLUMN fin_position.trigger_verdict IS
  '触发判词回写位（T-0428——trigger_kind 原貌不动为审计链；confirmed=复核确认，异常=修正码集/裁定席语义修正可覆写；O-70530 分治：本列=机械异常码面，业务归因归 reason_code/reason_kv）';
