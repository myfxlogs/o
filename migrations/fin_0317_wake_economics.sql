-- depends_on: fin_0316_llm_usage.sql
-- fin_0317_wake_economics.sql —— O-59241 认知经济性 P1（cognition-economics.md §3-§4 钦定）：
--
--   ① fin_llm_usage +unit/outcome：每场会话收口机读 outcome∈{action,noop,
--      blocked,unknown}（无法判=unknown 不虚构 noop）与 usage 同行关联——
--      noop 率日报读源；unit 关联唤起行（session_id 跨 --continue 复用，
--      unit=唤知粒度）。CHECK 词表物理收口，域外词拒写。
--   ② cognition.* 键种子三面（写域册全归 owner——业主复位面）：
--        cognition.model.triage   owner 候选 'swe-2-1-high'（常规扫描/await 批量）
--        cognition.model.deep     owner 候选 'swe-2-1-max'（钱径类 crit/业主显式域才升）
--        cognition.budget.session_max_prompt_tokens owner 候选 8000000
--          （续会话 prompt_total 阈——达阈禁 --continue 走状态卡新会话）
ALTER TABLE fin_llm_usage ADD COLUMN IF NOT EXISTS unit text;
ALTER TABLE fin_llm_usage ADD COLUMN IF NOT EXISTS outcome text NOT NULL DEFAULT 'unknown';
ALTER TABLE fin_llm_usage DROP CONSTRAINT IF EXISTS fin_llm_usage_outcome_chk;
ALTER TABLE fin_llm_usage ADD CONSTRAINT fin_llm_usage_outcome_chk
    CHECK (outcome IN ('action','noop','blocked','unknown')) NOT VALID;
ALTER TABLE fin_llm_usage VALIDATE CONSTRAINT fin_llm_usage_outcome_chk;
COMMENT ON COLUMN fin_llm_usage.unit IS
    'O-59241 唤起 unit 关联键（o-cognition-|o-worker-|<epoch>——session_id 跨 --continue 复用,unit=唤知粒度）';
COMMENT ON COLUMN fin_llm_usage.outcome IS
    'O-59241 收口 outcome∈{action,noop,blocked,unknown}——窗内 act 行计数机械判,无法判=unknown 不虚构';
CREATE INDEX IF NOT EXISTS fin_llm_usage_unit_ts ON fin_llm_usage(unit, ts);

-- 键种子（app_config jsonb 形——串引号包,数裸字面）。
INSERT INTO app_config(key,value) VALUES
    ('cognition.model.triage','"swe-2-1-high"'),
    ('cognition.model.deep','"swe-2-1-max"'),
    ('cognition.budget.session_max_prompt_tokens','8000000')
ON CONFLICT (key) DO NOTHING;

-- 回滚备案（施件径——回退逐段执行非整文件跑）：
--   ALTER TABLE fin_llm_usage DROP CONSTRAINT IF EXISTS fin_llm_usage_outcome_chk;
--   ALTER TABLE fin_llm_usage DROP COLUMN IF EXISTS outcome, DROP COLUMN IF EXISTS unit;
--   DELETE FROM app_config WHERE key IN
--     ('cognition.model.triage','cognition.model.deep','cognition.budget.session_max_prompt_tokens');
