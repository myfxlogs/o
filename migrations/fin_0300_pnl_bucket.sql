-- fin_0300: 净产口径减法漏项根修（工单 O-52775）——正向归因桶视图
--   fin_pnl_bucket + fin_pnl_net 收窄策略桶。
--
--   病灶：fin_pnl_net 减法定义（六损益 kind 全收再减已知例外）——每出
--   一种新的非策略活动其成本即漏进「策略净产」：演习费（#20797）→账外
--   资产转换费（TRX 清仓 -10.05/30d）→对冲腿费（clOrdId=hdge*）。该
--   视图是死刑梯度/年化/饿探/自观账/盈利报告共同输入——量尺被非
--   策略项左右。
--   根修=正向归因：行集判别式原样（fin_0236 谓词一字不改），加
--   `bucket text` 列按序证「属于谁」——证得出策略才计策略，证不出
--   落 unattributed 显形（禁再静默计入）。fin_pnl_net 保名列序不变
--   收窄策略桶——全部既有消费面（fin_0239/fin_0245 内嵌求和含）零改码。
--
--   bucket 判定序（先证后归）：
--     a. position_ref 非空→仓策略 template LIKE 'simdrill%' 则 drill 否则 strategy；
--     b. kind∈(spot_buy,spot_sell)∧position_ref NULL（只配对豁免腿能进行集）→ strategy；
--     c. 账单 raw.clOrdId 命中 fin_order_leg.cl_ord_id→经 fin_execution.strategy_ref 同 a 判；
--     d. raw.clOrdId LIKE 'hdge%'→hedge；funding_settle∧账单 inst_id=app_config hedge.inst_id→hedge；
--     e. raw.tag 命中 fin_bot_order.params.tag∧inst_id 同∧ts≥launched_at→bot；
--     f. 账单 inst_type='SPOT'→treasury（账外资产转换/残清费——与本金腿同口径不计业绩）；
--     g. 余→unattributed（新漏项族显形位——7d|Σ|>1USD 升件面在 pnl_attr beat）。
--
--   消费面：判据面（death_grad/annualized/hunger/自观/盈利报告/commercial_stall/
--   idle_opcost）吃 fin_pnl_net=策略桶；账房面对账/归因（books_beat 盈亏桶/
--   pnl_attr）吃 fin_pnl_bucket 全桶——双口径同源禁各抄 kind 集。
CREATE OR REPLACE VIEW fin_pnl_bucket AS
SELECT f.occurred_at, f.amount, f.kind, f.ccy, f.venue, f.position_ref,
  CASE
    WHEN f.position_ref IS NOT NULL THEN
      CASE WHEN (SELECT s.template_ref FROM fin_position p
          JOIN fin_strategy s ON s.id=p.strategy_ref
          WHERE p.id=f.position_ref) LIKE 'simdrill%'
        THEN 'drill' ELSE 'strategy' END
    WHEN f.kind IN ('spot_buy','spot_sell') THEN 'strategy'
    WHEN EXISTS (SELECT 1 FROM fin_order_leg ol
        WHERE ol.cl_ord_id=b.raw->>'clOrdId') THEN
      CASE WHEN (SELECT s.template_ref FROM fin_order_leg ol
          JOIN fin_execution e ON e.id=ol.execution_id
          JOIN fin_strategy s ON s.id=e.strategy_ref
          WHERE ol.cl_ord_id=b.raw->>'clOrdId' LIMIT 1) LIKE 'simdrill%'
        THEN 'drill' ELSE 'strategy' END
    WHEN b.raw->>'clOrdId' LIKE 'hdge%' THEN 'hedge'
    WHEN f.kind='funding_settle'
      AND b.inst_id=(SELECT value#>>'{}' FROM app_config WHERE key='hedge.inst_id')
      THEN 'hedge'
    WHEN EXISTS (SELECT 1 FROM fin_bot_order bo
        WHERE bo.params->>'tag'=b.raw->>'tag'
          AND bo.inst_id=b.inst_id AND b.ts>=bo.launched_at) THEN 'bot'
    WHEN b.inst_type='SPOT' THEN 'treasury'
    ELSE 'unattributed'
  END AS bucket
FROM fin_cashflow f
LEFT JOIN fin_venue_bill b
  ON f.source_table='fin_venue_bill' AND b.id=f.source_ref
WHERE f.venue<>'sim'
  AND f.kind IN ('fee','funding_settle','trade_pnl','rollback_cost','spot_buy','spot_sell')
  AND f.ccy IN ('USDT','USD')
  AND NOT (
    f.kind IN ('spot_buy','spot_sell') AND f.position_ref IS NULL
    AND NOT EXISTS (
      SELECT 1 FROM fin_cashflow m
      JOIN fin_order_leg ol
        ON m.source_table='fin_order_leg' AND ol.id=m.source_ref
      JOIN fin_risk_decision d
        ON f.source_table='fin_risk_decision' AND d.id=f.source_ref
      WHERE m.position_ref IS NOT NULL
        AND m.kind IN ('spot_buy','spot_sell')
        AND m.venue=f.venue AND m.ccy=f.ccy
        AND sign(m.amount)=-sign(f.amount)
        AND m.occurred_at BETWEEN f.occurred_at-interval '120 seconds'
                            AND f.occurred_at+interval '120 seconds'
        AND split_part(ol.inst_id,'-',1)=d.intent->>'ccy'));

COMMENT ON VIEW fin_pnl_bucket IS '净产口径正向归因桶（O-52775）：行集=fin_0236判别式原样+bucket列——position链→strategy/drill∧clOrdId回指→strategy/drill∧hdge腿+对冲funding→hedge∧bot tag→bot∧SPOT账单→treasury∧证不出→unattributed；账房对账/归因吃全桶，判据面吃fin_pnl_net=strategy桶';

-- fin_pnl_net 保名列序收窄策略桶——既有消费面零改码自动吃新口径。
CREATE OR REPLACE VIEW fin_pnl_net AS
SELECT occurred_at, amount, kind, ccy, venue, position_ref
FROM fin_pnl_bucket WHERE bucket='strategy';

COMMENT ON VIEW fin_pnl_net IS '净产出口径单源=策略桶（O-52775）：fin_pnl_bucket WHERE bucket=strategy——非策略活动（对冲/金库/bot/演习/未归因）不再计入，量尺只量策略；行集判别式同fin_0236不改';

-- 性能：arm c/d/e 每行按 raw.clOrdId/tag 反查——cl_ord_id 补索引
--   （无索引时 EXISTS=每行全表扫；fin_bot_order 表小+app_config 标量
--   子查不补）。补索引说明：clOrdId 归因是本视图唯一高频关联键。
CREATE INDEX IF NOT EXISTS fin_order_leg_clord ON fin_order_leg(cl_ord_id);

-- 授权：o_fin_ro 读权同 fin_0252 宣告面判例（角色存在才授；
-- GRANTCOV-DYN ①e 对拍钉绿链）。
DO $$
BEGIN
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
		EXECUTE 'GRANT SELECT ON fin_pnl_bucket TO o_fin_ro';
	END IF;
END $$;
