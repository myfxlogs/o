-- depends_on: fin_0393_perf_nav_ledger.sql
-- fin_0396_perf_nav_attribution_scope_transfer.sql —— O-100003
--   增补②：归因面补 scope_transfer 分量列。
--
--   病灶（CTO 18:15Z spec增补②+18:32Z 双裁）：+63.12 USDT 尘埃
--   回收=业主资本形态迁移（nondeployable 托管尘→deployable
--   USDT，含 type75 savings 自扫 44.60）——计 machine edge 则
--   official strike 业绩虚增 ~63。归因面须有 scope-transfer
--   标记径：核销/回收类 bill（type27/28 对价+75/76 申赎+
--   131/1 划转+75 自扫）由 collector 标 scope_transfer 喂入
--   本列——存量重分类非业绩分量，单列剔除与
--   owner_intervention 同型（known 分量解释 wealth_pnl、
--   下游 edge/业绩口径排除）。
--
--   形态：nullable numeric(38,18)——NULL=未声明（collector
--   未产 scope-transfer 分量）；0=显式零迁移。列加不改既有
--   行语义（历史归因行 scope_transfer 未声明=NULL 不猜）。

ALTER TABLE fin_perf_nav_attribution
	ADD COLUMN IF NOT EXISTS scope_transfer numeric(38,18);

COMMENT ON COLUMN fin_perf_nav_attribution.scope_transfer IS
	'O-100003 增补② scope-transfer 归因分量——资本形态迁移 USD 额（核销/回收类 bill：nondeployable→deployable 重分类）；计入 known 分量解释 wealth_pnl 但禁计 machine edge/业绩（+63.12 尘埃回收实证——虚增=归因污染）；NULL=未声明不猜';
