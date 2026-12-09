-- depends_on: fin_0375_earn_tier2_btc.sql
-- fin_0377_exec_reason.sql —— O-70600R 开平仓 order 归因写径补落：
--   fin_execution 原无归因列——开/平仓 order 层原因从未落账（业主三连问
--   实证：fin_position.reason_* 70530 已活而 order 面全盲）。
--   列形=position 同构双件：reason_code=业务归因码（开=信号族码
--   template_ref 原词经 posreason.OpenAttribution 单源；平=判据码
--   CloseCode 归一；emergency=emergency_unwind 显式族码），
--   reason_kv=判据载荷 jsonb（op/decision_id/inst_id/腿构等）。
--   NOT NULL DEFAULT 'unattributed'——「reason 不可空」钦定硬界：
--   写径漏接/读败=显式 unattributed 占位非空白（fail-visible 同
--   posreason 降级律），存量行回填 unattributed=前史不追溯钦定。
ALTER TABLE fin_execution
  ADD COLUMN IF NOT EXISTS reason_code text NOT NULL DEFAULT 'unattributed',
  ADD COLUMN IF NOT EXISTS reason_kv jsonb;
CREATE INDEX IF NOT EXISTS md_exec_reason_idx
  ON fin_execution(reason_code) WHERE reason_code <> 'unattributed';
