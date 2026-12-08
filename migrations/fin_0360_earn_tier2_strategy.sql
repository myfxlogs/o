-- 0358 O-70470 tier2 备付分配伞策略行（复审驳回实证根修：risk.Gate.Check
-- 硬拒 StrategyRef==0=intent_incomplete，哨兵 0 径生产开仓恒拒；且敞口
-- 统计 JOIN fin_strategy——无行=仓位对 venue 集中度/总敞口隐身=风险洞）。
-- 独立迁移件=凡已施 fin_0357 的环境（测试 schema 旧版）本件仍补种。
-- state='retired' 使 lifecycle 环（openLive/paper/probe 迭代面）天然跳过
-- 不误管；template_ref='earn_tier2' 非 simdrill=ProdStratSQL 产线口径
-- 计入敞口。inst_id=伞域哨兵（仓位行自带 product inst_id 记账）；
-- notional_usd=0——实仓规模由 earn.tier2_* dm 键+dcdexec.Spec 逐笔裁。
INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue,direction,criteria,entered_at)
SELECT 'EARN-TIER2','earn_tier2','retired',0,'okx','dcd_put',
       '{"role":"earn_tier2_parking","cap_key":"earn.tier2_max_usd","ticket":"O-70470"}'::jsonb,
       '2020-01-01'::timestamptz  -- 伞件非「新开策略」——报表 opened 计数不吸入（O-70470 桩测实证）
WHERE NOT EXISTS (SELECT 1 FROM fin_strategy WHERE template_ref='earn_tier2');
