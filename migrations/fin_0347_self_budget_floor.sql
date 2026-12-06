-- depends_on: fin_0346_ticketdesk_balance.sql
-- fin_0347_self_budget_floor.sql —— O-73678 自我意识最低连续性预算层：
--   cognition.budget.self_floor_* = role=self 专属保底底（floor）——
--   共享日帽/跳闸被占满时自我席仍保底薄拍（budget_gate floor 径），
--   autonomy_off=业主冻结绝对面不绕。键缺/型坏=0=无底回落共享判据
--   fail-closed（新键未注册=行为同修复前，不静默放宽）。
--   取值理由：self 判词拍=6h 慢拍+早唤事由——6 会话/日≈1拍/4h 全覆盖
--   保底拍+事由唤；30M prompt/日≈5-6 场 triage 档薄拍（swe-2-1-high
--   降级径）——自我薄判成本低且止血/认错/方向器官不可缺（工单钦定
--   「自我薄拍降级模型/缩上下文保底」）。

INSERT INTO app_config(key,value,updated_by) VALUES
  ('cognition.budget.self_floor_sessions', '6', 'fin_0347'),
  ('cognition.budget.self_floor_prompt_tokens', '30000000', 'fin_0347')
ON CONFLICT (key) DO NOTHING;
