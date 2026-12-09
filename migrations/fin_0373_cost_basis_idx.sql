-- depends_on: fin_0371_transit_hold.sql
-- fin_0373_cost_basis_idx.sql —— O-70660 成本本位 proxy-dd（业主裁 Q1=B）
--   配套索引：spotCostBasis 判据引擎每次 dd equity 读面回放
--   fin_order_leg 现货腿（venue='okx' state='filled'，inst_id 正则
--   消歧在应用层）——谓词部分索引供 (ts,id) 序回放免全表扫+排序；
--   腿表 append-only 单调增，钱径每拍读面须有界。谓词全字面量=
--   IMMUTABLE 部分索引合法形（禁 now() 类谓词——fin_0371 教训在案）。
CREATE INDEX IF NOT EXISTS fin_order_leg_costbasis_idx
  ON fin_order_leg (ts, id)
  WHERE venue='okx' AND state='filled';
