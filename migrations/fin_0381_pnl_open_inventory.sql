-- fin_0381: 开仓资产转换腿根修（工单O-87089）——持仓期现货腿
--   「开仓买入被当即时亏损」幻影根除：fin_pnl_bucket 增
--   open_inventory 桶 + 仓腿 realized_at=closed_at 归窗。
--
--   病灶实证（2026-12-08 15:28 funding-hedge #316/#317）：开仓
--   spot_buy USDT 腿 -49.8279（position_ref 在册=策略桶）入账即损，
--   而币本位资产腿（SATS/OKB ccy）被 USDT/USD 域滤掉——资产转换
--   单边计负，profit_daily 24h 由≈-5.8 跌至 -55.69（venue 实持
--   SATS/OKB≈$49.79 在账）。fin_0236 只豁 position_ref NULL 账外腿，
--   在册仓腿无「持仓期非实现」语义——Go 侧 realizedSQL 本就按
--   closed_at 归窗（caliber.go「开仓腿不入——置换流量非亏」），
--   PG 视图面缺同口径=两实现径漂移。
--
--   根修（视图/算式径——历史 cashflow 零改写）：
--     a. spot_buy/spot_sell 腿凡能解到仓位（position_ref 直挂∨
--        fin_0236 配对豁免腿）→ 桶判定先看仓态：closed_at IS NULL
--        =open_inventory（持仓期置换流量——资产仍持 NAV 已计值，
--        非实现损益；判据面显名禁消费，账房面全桶仍见=对账不缺腿）；
--     b. 仓已平（closed_at 非空）→ occurred_at 重写为 closed_at——
--        实现时点=平仓日（买卖腿差同日归窗=价差即实现损，
--        与 Go realizedSQL「腿差按 closed_at 归属」逐语义对齐）；
--     c. 配对豁免腿（position_ref NULL 但 ±120s 同币种反向在册腿
--        命中）同规则——解到的仓开= open_inventory，仓平=
--        closed_at 归窗；解不到=照旧行集外（fin_0236 判别式不动）。
--   对齐注：配对腿归桶改走 eff_pos=COALESCE(position_ref,pair) 仓链
--   ——simdrill 模板仓的配对腿由原平桶 'strategy' 归 'drill'（与
--   Go realizedSQL p2.strategy 模板拒收逐语义对齐，顺带根修存量
--   漏口）；非 simdrill 仓桶值不变。
--   残尘边界（如实声明）：bare_bag_usd 是 fin_position 列非 cashflow
--   行——视图面不合成袋腿，仓平腿差只含已售部分价差；袋冲回仍归
--   Go realizedSQL 第四并集腿独有。视图净产对「平仓带残袋仓」
--   系统性少计 bag 估值（方向=保守少计非虚增；袋阈 guard.bare_bag_
--   min_usd=1 罕见面）。合成袋腿=kind 新值风险>收益，本票不扩。
--
--   性能注：配对解析收敛为内层 SELECT 标量子查询+CASE 守卫——
--   仅 spot NULL-ref 行付 ±120s 窗扫（fin_cashflow.occurred_at
--   无索引，全行 LATERAL=O(n²) 禁形）；非 spot 行 CASE 短路零成本，
--   与 fin_0236 EXISTS 原成本面同阶。
--
--   消费面零改码：fin_pnl_net=fin_pnl_bucket WHERE bucket='strategy'
--   ——open_inventory 天然出判据面（death_grad/annualized/hunger/
--   自观/盈利报告/commercial_stall/idle_opcost 同吃单源视图自动
--   吃新口径）；books_beat/pnl_attr 吃全桶——新桶显形为独立归因行
--   （spec 钦定「显名 excluded/open_inventory」形态）。
CREATE OR REPLACE VIEW fin_pnl_bucket AS
SELECT
  CASE WHEN x.kind IN ('spot_buy','spot_sell') AND lp.closed_at IS NOT NULL
       THEN lp.closed_at ELSE x.occurred_at END AS occurred_at,
  x.amount, x.kind, x.ccy, x.venue, x.position_ref,
  CASE
    WHEN x.kind IN ('spot_buy','spot_sell')
         AND lp.id IS NOT NULL AND lp.closed_at IS NULL
      THEN 'open_inventory'
    WHEN x.eff_pos IS NOT NULL THEN
      CASE WHEN (SELECT s.template_ref FROM fin_position p
          JOIN fin_strategy s ON s.id=p.strategy_ref
          WHERE p.id=x.eff_pos) LIKE 'simdrill%'
        THEN 'drill' ELSE 'strategy' END
    WHEN EXISTS (SELECT 1 FROM fin_order_leg ol
        WHERE ol.cl_ord_id=x.raw->>'clOrdId') THEN
      CASE WHEN (SELECT s.template_ref FROM fin_order_leg ol
          JOIN fin_execution e ON e.id=ol.execution_id
          JOIN fin_strategy s ON s.id=e.strategy_ref
          WHERE ol.cl_ord_id=x.raw->>'clOrdId' LIMIT 1) LIKE 'simdrill%'
        THEN 'drill' ELSE 'strategy' END
    WHEN x.raw->>'clOrdId' LIKE 'hdge%' THEN 'hedge'
    WHEN x.kind='funding_settle'
      AND x.bill_inst=(SELECT value#>>'{}' FROM app_config WHERE key='hedge.inst_id')
      THEN 'hedge'
    WHEN EXISTS (SELECT 1 FROM fin_bot_order bo
        WHERE bo.params->>'tag'=x.raw->>'tag'
          AND bo.inst_id=x.bill_inst AND x.bill_ts>=bo.launched_at) THEN 'bot'
    WHEN x.inst_type='SPOT' THEN 'treasury'
    ELSE 'unattributed'
  END AS bucket
FROM (
  SELECT f.occurred_at, f.amount, f.kind, f.ccy, f.venue,
         f.position_ref,
    CASE WHEN f.kind IN ('spot_buy','spot_sell') AND f.position_ref IS NULL
      THEN (SELECT m.position_ref FROM fin_cashflow m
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
            AND split_part(ol.inst_id,'-',1)=d.intent->>'ccy'
          LIMIT 1)
      ELSE f.position_ref
    END AS eff_pos,
    b.raw, b.inst_id AS bill_inst, b.inst_type, b.ts AS bill_ts
  FROM fin_cashflow f
  LEFT JOIN fin_venue_bill b
    ON f.source_table='fin_venue_bill' AND b.id=f.source_ref
  WHERE f.venue<>'sim'
    AND f.kind IN ('fee','funding_settle','trade_pnl','rollback_cost','spot_buy','spot_sell')
    AND f.ccy IN ('USDT','USD')
) x
LEFT JOIN fin_position lp
  ON x.kind IN ('spot_buy','spot_sell') AND lp.id = x.eff_pos
WHERE NOT (x.kind IN ('spot_buy','spot_sell') AND x.eff_pos IS NULL);

COMMENT ON VIEW fin_pnl_bucket IS '净产口径正向归因桶（O-52775+O-87089）：行集=fin_0236判别式+bucket列——position链→strategy/drill∧clOrdId回指→strategy/drill∧hdge腿+对冲funding→hedge∧bot tag→bot∧SPOT账单→treasury∧证不出→unattributed；O-87089新增open_inventory桶=持仓期现货置换腿(closed_at NULL)显名出判据面，仓平腿occurred_at归closed_at=实现时点；账房对账/归因吃全桶，判据面吃fin_pnl_net=strategy桶';

CREATE OR REPLACE VIEW fin_pnl_net AS
SELECT occurred_at, amount, kind, ccy, venue, position_ref
FROM fin_pnl_bucket WHERE bucket='strategy';

COMMENT ON VIEW fin_pnl_net IS '净产出口径单源=策略桶（O-52775+O-87089）：fin_pnl_bucket WHERE bucket=strategy——非策略活动（对冲/金库/bot/演习/未归因/open_inventory持仓置换腿）不再计入，量尺只量策略；仓平现货腿按closed_at归窗=实现时点；行集判别式同fin_0236不改';

-- 授权：o_fin_ro 读权同 fin_0252/fin_0300 宣告面判例（角色存在才授；
-- CREATE OR REPLACE 保留既有 grant，本块幂等兜底）。
DO $$
BEGIN
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
		EXECUTE 'GRANT SELECT ON fin_pnl_bucket TO o_fin_ro';
		EXECUTE 'GRANT SELECT ON fin_pnl_net TO o_fin_ro';
	END IF;
END $$;
