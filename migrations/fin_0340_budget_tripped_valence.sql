-- depends_on: fin_0339_sem_claim_retreat.sql
-- fin_0340_budget_tripped_valence.sql —— O-70020 跳闸升件惧值种键：
--   预算闸跳闸升件（budget_gate.sh trip() 同写径 + breaker_heal.sh
--   事故型自愈升件——scope=budget_tripped class=资金闸）valence=90
--   ——惧值序顶段（票面钦定≥85：业主账页直见不再靠人肉发现脑死亡；
--   资金闸类同在 dispatch crit 册=直唤不等龄双径）。未登记=基线50
--   落不了顶段——种键是升件可见性的机读前提。
INSERT INTO ops_esc_valence(esc_key,weight,note) VALUES
  ('资金闸/budget_tripped',90,'预算闸跳闸——LLM日预算帽到顶；日界自愈在案(O-70020)计数器回额内自动复位,事故型(单日token>80%额∨单场weighted>5M∨破因未载)自愈仍升件请业主审')
ON CONFLICT (esc_key) DO NOTHING;

-- 回滚备案（手工——迁移链不自动倒带）：
--   DELETE FROM ops_esc_valence WHERE esc_key='资金闸/budget_tripped';
