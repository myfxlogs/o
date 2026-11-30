-- md_1115_binance_dci.sql —— O-49818 binance DCI 面注册（md 链正本——
-- fin_capability_surface/fin_opp_template 册在 md，surfaces() 枚举面
-- 唯一真源；模板态=candidate 影子册——目录+评估卡产出、提案闸在
-- 模板态（enabled=f），业主域 BTC-C 分流 condreq 不受模板态阻）。

-- ① 能力面注册：venue='binance' surface='dci'（endpoint_family=签名
--    SAPI 根族——feed 闭包按 venue 分派不消费此串，登记=能力账投影
--    +扩张自证面）。
INSERT INTO fin_capability_surface(venue,surface,endpoint_family,product_family,rw_class,cost_attrs,enabled)
VALUES ('binance','dci','/sapi/v1/dci','dual-investment','read',
        '{"fee":"premium_only","settle":"expiry","auth":"signed_ip_whitelist"}',true)
ON CONFLICT (venue,surface) DO NOTHING;

-- ② 模板册：dcd_call/dcd_put 复用模板名（uq(template,venue,surface)
--    三键天然分域——okx/dcd 与 binance/dci 不撞）；candidate 影子态
--    同 ossfam 骨架先例——评估卡 proposed 落证据面，fin_proposal 起
--    不提案（名册复核翻启用才放行；业主域分流在提案闸前不受影响）。
INSERT INTO fin_opp_template(template,venue,surface,params,enabled,state,
  disabled_reason,ban_premise_kind) VALUES
  ('dcd_call','binance','dci',
   '{"legs":["locked_ccy_sell_call"],"settle":"expiry","venue":"binance","product_family":"dci"}',
   false,'candidate','binance DCI 面影子册——名册复核翻启用才放行提案','none'),
  ('dcd_put','binance','dci',
   '{"legs":["locked_usdt_sell_put"],"settle":"expiry","venue":"binance","product_family":"dci"}',
   false,'candidate','binance DCI 面影子册——名册复核翻启用才放行提案','none')
ON CONFLICT DO NOTHING;
