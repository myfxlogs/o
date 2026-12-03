-- depends_on: fin_0319_statecard_armed_read.sql
-- fin_0321_riskaudit_keys.sql —— O-54618 仓位风险审计键种子
-- （docs/designs/position-risk-audit.md §六钦定——读面拍距/近帽阈
--   两键；写域册归 dm（系统自写面无 owner 语义——纯读面参数，业主
--   显式径可调））：
--     riskaudit.beat_minutes   量表帧拍距（缺省 30min）
--     riskaudit.near_cap_util  近帽阈 util≥值=near_cap（缺省 0.8）
INSERT INTO app_config(key,value) VALUES
    ('riskaudit.beat_minutes','30'),
    ('riskaudit.near_cap_util','0.8')
ON CONFLICT (key) DO NOTHING;

-- 回滚备案（手工——迁移链不自动倒带）：
--   DELETE FROM app_config WHERE key IN
--     ('riskaudit.beat_minutes','riskaudit.near_cap_util');
