-- depends_on: fin_0321_riskaudit_keys.sql
-- fin_0322_cognition_inflight_cap.sql —— O-60720 cognition 在飞硬帽键种子
-- （canonical=/opt/o-research/designs/cognition-economics.md §2.4 钦定——
--   三层帽第三层：spawn 前日预算闸（fin_0316 已有）/续会话准入帽
--   （session_max_* 已有）只管门外与下场准入，对在飞新会话零约束；
--   本层=单场运行中 prompt/steps/wallclock 三维实时帽，达阈即停。
--   生产实证 ops_event#60774：单场 41min/126 步/10.59M prompt_delta
--   烧穿日预算 8M 才事后 trip。写域册归 owner——帽阈=业主面参数，
--   键缺/读败时 run.sh 按册定 fallback 值仍武装（安全帽读败不禁帽））：
--     cognition.budget.inflight_max_prompt_tokens  单场 prompt 硬帽（初值 2,000,000=日额 25%）
--     cognition.budget.inflight_max_steps        单场 steps 硬帽（初值 60）
--     cognition.budget.inflight_max_wallclock_s  单场墙钟硬帽（初值 1800s）
INSERT INTO app_config(key,value) VALUES
    ('cognition.budget.inflight_max_prompt_tokens','2000000'),
    ('cognition.budget.inflight_max_steps','60'),
    ('cognition.budget.inflight_max_wallclock_s','1800')
ON CONFLICT (key) DO NOTHING;

-- 回滚备案（手工——迁移链不自动倒带）：
--   DELETE FROM app_config WHERE key IN
--     ('cognition.budget.inflight_max_prompt_tokens',
--      'cognition.budget.inflight_max_steps',
--      'cognition.budget.inflight_max_wallclock_s');
