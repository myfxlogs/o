-- depends_on: fin_0323_mktstruct_valence.sql
-- fin_0325_inflight_burn_key.sql —— O-60780 在飞帽量测信道根修过渡闸键种子
-- （canonical=/opt/o-research/designs/cognition-economics.md §2.4.2 钦定
--   再修——export --export 异步写盘实证在飞全程空档（工单#22868
--   exit 后 mtime 滞后~5min+首场受帽会话在飞 4min export 仍 0 字节），
--   量测信道改 devin sessions.db message_nodes 流径；信道未解出
--   （degraded）期墙钟帽当量独守，须使单场 token 期望≤prompt 帽——
--   equiv=prompt帽÷burn_p90。本键=burn_p90 换算率，实测首场受帽
--   会话 6,999,813 prompt_delta/1460s≈4.8K tok/s，owner 可覆写）：
--     cognition.budget.inflight_burn_p90_tok_s  量测缺席期墙钟当量换算率 tok/s（初值 4800）
INSERT INTO app_config(key,value) VALUES
    ('cognition.budget.inflight_burn_p90_tok_s','4800')
ON CONFLICT (key) DO NOTHING;

-- 回滚备案（手工——迁移链不自动倒带）：
--   DELETE FROM app_config WHERE key = 'cognition.budget.inflight_burn_p90_tok_s';
