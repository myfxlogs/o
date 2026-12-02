-- depends_on: fin_0312_cmc_write_intent.sql
-- fin_0314_hypothesis_lineage.sql —— O-54617 研究→paper 血缘桥三件（E4）：
--
--   ① fin_strategy.hypothesis_ref / fin_proposal.hypothesis_ref：假想卡→
--      提案→策略机读血缘锚。溯源锚非外键（史册行删除自由不连锁——ban 钦
--      定）；NULL=无血缘来源（史谱不 retrofit，旧行合法零值）。
--   ② fin_hypothesis_recall_mark：回访闸降回标记表——cmd/core 闸写 SG,
--      projector ghost 拍消费入 md 正本（SG 镜像态不被 md→SG 全量 upsert
--      踩回的关键=标记先于本拍 upsert 应用，降回语义 md 正本化）。
--   ③ fin_opp_hypothesis.evidence 钦定五键 canonical 登记（E2 前置机读
--      面——缺键机读标缺不拦，拦截闸归 E2 正票）：
--      ev_formula=收益公式 / cost_formula=成本公式 / data_needs=数据需求 /
--      falsify=证伪条件 / provenance=谱系。
ALTER TABLE fin_strategy ADD COLUMN IF NOT EXISTS hypothesis_ref bigint;
COMMENT ON COLUMN fin_strategy.hypothesis_ref IS
    'O-54617 假想卡血缘锚（fin_opp_hypothesis.id——溯源引用非外键，史册行删除不连锁；NULL=无血缘/史谱不补填）';
ALTER TABLE fin_proposal ADD COLUMN IF NOT EXISTS hypothesis_ref bigint;
COMMENT ON COLUMN fin_proposal.hypothesis_ref IS
    'O-54617 假想卡血缘锚（fin_opp_hypothesis.id——溯源引用非外键；提案源自 adopted 卡时携，余=NULL）';
CREATE INDEX IF NOT EXISTS fin_strategy_hypothesis_ref_idx
    ON fin_strategy (hypothesis_ref) WHERE hypothesis_ref IS NOT NULL;

CREATE TABLE IF NOT EXISTS fin_hypothesis_recall_mark (
    hypothesis_id bigint      PRIMARY KEY,
    recalled_at   timestamptz NOT NULL DEFAULT now(),
    reason        text        NOT NULL
);
COMMENT ON TABLE fin_hypothesis_recall_mark IS
    'O-54617 回访降回标记——cmd/core 闸写（SG 面即降+标记），projector ghost 拍消费写 md 正本；consumption 后行保留作审计痕（再 adopted 的卡由 md.ts>recalled_at 语义自然放行）';
COMMENT ON COLUMN fin_opp_hypothesis.evidence IS
    '假想卡证据包——O-54617 钦定五键 canonical：ev_formula(收益公式)/cost_formula(成本公式)/data_needs(数据需求)/falsify(证伪条件)/provenance(谱系)；缺键=回访量表行机读标缺不拦（拦截闸=E2 正票域）';

-- 回访恩期键（dm 域——卡 adopted 后须留消费窗，过窗无实例才降回；缺省/界外=7d）。
INSERT INTO app_config(key,value) VALUES ('research.hypothesis.recall_grace_d','"7"')
ON CONFLICT(key) DO NOTHING;

-- 积面册登记（surface-lifecycle 闸）。
INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_hypothesis_recall_mark', true, 'cmd/core hypothesisRecallBeat + projector ghost 拍消费',
   'hypothesis_id PK 幂等——行保留=审计痕非终态表（降回后 md 再 adopted 自然放行）')
ON CONFLICT (surface) DO NOTHING;

-- 法证读面（角色缺席测试库跳过不炸）。
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
        EXECUTE 'GRANT SELECT ON fin_hypothesis_recall_mark TO o_fin_ro';
    END IF;
END $$;

-- 回滚段（手工——迁移链不回滚惯例,此段=应急备案）：
--   DROP TABLE fin_hypothesis_recall_mark;
--   ALTER TABLE fin_proposal DROP COLUMN hypothesis_ref;
--   ALTER TABLE fin_strategy DROP COLUMN hypothesis_ref;
--   DELETE FROM app_config WHERE key='research.hypothesis.recall_grace_d';
--   DELETE FROM fin_surface_lifecycle WHERE surface='fin_hypothesis_recall_mark';
