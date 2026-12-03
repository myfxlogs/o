-- depends_on: fin_0315_ops_event_act_write_seal.sql
-- fin_0316_llm_usage.sql —— O-59240 认知经济性 P0（cognition-economics.md §2 钦定）：
--
--   ① fin_llm_usage：自主 LLM 会话用量账——run.sh export 后逐场落行，
--      total=export 累计口径,delta=同 session_id 水印差分（压缩重置=delta
--      取 current 禁负数,重复 total=delta 0 不双计）。prompt_delta 是预算闸
--      日计数源（非 ACU 账单口径）。
--   ② cognition.* 键种子（写域册分：autonomy/limits 归 owner 业主复位面,
--      tripped=系统闸写 dm 域——闸只能停不能复,LLM 会话自复位结构性绝根）：
--        cognition.autonomy.enabled      owner 缺省 false（冻结期保持）
--        cognition.budget.tripped        dm    缺省 false（预算闸置位,业主复位）
--        cognition.budget.daily_prompt_tokens owner 候选 8,000,000
--        cognition.budget.daily_sessions      owner 候选 12（五类会话合计）
--        cognition.budget.session_max_steps   owner 候选 80（续会话步阈）
CREATE TABLE IF NOT EXISTS fin_llm_usage (
    id bigserial PRIMARY KEY,
    ts timestamptz NOT NULL DEFAULT now(),
    role text NOT NULL,
    session_id text NOT NULL,
    exported_at timestamptz,
    steps_total bigint,
    prompt_total bigint,
    cached_total bigint,
    completion_total bigint,
    steps_delta bigint,
    prompt_delta bigint,
    cached_delta bigint,
    completion_delta bigint
);
COMMENT ON TABLE fin_llm_usage IS
    'O-59240 自主LLM用量账（export累计+水印delta——预算闸日prompt计数源,cached计费用不当零）';
CREATE INDEX IF NOT EXISTS fin_llm_usage_ts ON fin_llm_usage(ts);
CREATE INDEX IF NOT EXISTS fin_llm_usage_session_ts ON fin_llm_usage(session_id, ts);

-- 键种子（app_config jsonb 形——bool/数裸字面,串引号包）。
INSERT INTO app_config(key,value) VALUES
    ('cognition.autonomy.enabled','false'),
    ('cognition.budget.tripped','false'),
    ('cognition.budget.daily_prompt_tokens','8000000'),
    ('cognition.budget.daily_sessions','12'),
    ('cognition.budget.session_max_steps','80')
ON CONFLICT(key) DO NOTHING;

-- 积面册登记（surface-lifecycle 闸）。
INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_llm_usage', true, 'run.sh export 解析写+budget_gate.sh 日计数读',
   '用量账只积不退役——保留=预算审计面（汇总归 ops_event 量表行）')
ON CONFLICT (surface) DO NOTHING;

-- 法证读面（角色缺席测试库跳过不炸）。
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
        EXECUTE 'GRANT SELECT ON fin_llm_usage TO o_fin_ro';
    END IF;
END $$;

-- 回滚段（手工——迁移链不回滚惯例,此段=应急备案）：
--   DROP TABLE fin_llm_usage;
--   DELETE FROM app_config WHERE key IN ('cognition.autonomy.enabled','cognition.budget.tripped',
--     'cognition.budget.daily_prompt_tokens','cognition.budget.daily_sessions','cognition.budget.session_max_steps');
--   DELETE FROM fin_surface_lifecycle WHERE surface='fin_llm_usage';
