-- depends_on: fin_0323_mktstruct_valence.sql
-- fin_0324_dream_organ_keys.sql —— O-60770 做梦器官施工一期键种子
-- （canonical=docs/designs/dream-organ.md §4/§3 钦定——复审过 #62003：
--   ① cognition.budget.dream_daily_tokens=做梦日 prompt 帽（缺省 400K=
--     醒着日预算 8M×5%——「做梦不能比醒着还贵」机读钉死）；budget_gate
--     role=dream 同径过闸，键缺/读败=fail-closed 阻止（预算键不猜默认）。
--   ② cognition.prompt.mode=冷启注入模式（full=影子期默认——runbook
--     全文 45KB 现状；card=迁移后「runbook_card+检索指令」目标 ≤15KB）。
--     影子期对拍锚=canonical §3：注入面切换归业主显式写径非机械自翻，
--     故归 owner 域——DM 写径不可达防自翻）。
INSERT INTO app_config(key,value) VALUES
    ('cognition.budget.dream_daily_tokens','400000'),
    ('cognition.prompt.mode','"full"')
ON CONFLICT (key) DO NOTHING;

-- 回滚备案（手工——迁移链不自动倒带）：
--   DELETE FROM app_config WHERE key IN
--     ('cognition.budget.dream_daily_tokens','cognition.prompt.mode');
