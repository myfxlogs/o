-- md_1119_hypothesis_lineage.sql —— O-54617 血缘列 md 正本侧同列（SG 链
-- fin_0314 镜像对件）：
--   fin_proposal/fin_strategy 均桥表——正副本同构列齐（uProposal 正向携
--   /uStrategyMirror 反向携）；fin_opp_hypothesis 正本在 md——evidence
--   钦定五键 canonical 登记落正本侧。
ALTER TABLE fin_proposal ADD COLUMN IF NOT EXISTS hypothesis_ref bigint;
COMMENT ON COLUMN fin_proposal.hypothesis_ref IS
    'O-54617 假想卡血缘锚（fin_opp_hypothesis.id——溯源引用非外键；提案源自 adopted 卡时携，余=NULL）';
ALTER TABLE fin_strategy ADD COLUMN IF NOT EXISTS hypothesis_ref bigint;
CREATE INDEX IF NOT EXISTS fin_strategy_hypothesis_ref_idx
    ON fin_strategy (hypothesis_ref) WHERE hypothesis_ref IS NOT NULL;
COMMENT ON COLUMN fin_strategy.hypothesis_ref IS
    'O-54617 假想卡血缘锚（fin_opp_hypothesis.id——溯源引用非外键，史册行删除不连锁；NULL=无血缘/史谱不补填）';
COMMENT ON COLUMN fin_opp_hypothesis.evidence IS
    '假想卡证据包——O-54617 钦定五键 canonical：ev_formula(收益公式)/cost_formula(成本公式)/data_needs(数据需求)/falsify(证伪条件)/provenance(谱系)；缺键=回访量表行机读标缺不拦（拦截闸=E2 正票域）';

-- 回滚段（手工——迁移链不回滚惯例,此段=应急备案）：
--   ALTER TABLE fin_proposal DROP COLUMN hypothesis_ref;
--   ALTER TABLE fin_strategy DROP COLUMN hypothesis_ref;
