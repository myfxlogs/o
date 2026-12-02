-- md_1117: O-54600 GOLD# Donchian60/20 paper 探针族模板册——
--   fin_opp_template 登记 gold_donchian（venue='xmglobal' 显式绑——
--   admitProp join t.venue 提案 venue 解析源；O-41376 二期 venue
--   参数化先例同径）。判据键在 fin 链 fin_0307。
-- 影子语义：paper 域贯通（execfam 册在案）——eval→proposal→paper→
--   dirpaper MTM 链通；真单径未建（paper-only，Drillable=false 拦
--   probe→live）。legs cfd_long/cfd_short 与 mt5_dir_mom#2074 同构。

INSERT INTO fin_opp_template(template,venue,params,enabled,surface,state)
VALUES ('gold_donchian','xmglobal',
  '{"legs":["cfd_long","cfd_short"],"signal":"donchian_60_20","settle":"mtm","shadow":true}',
  true,'cfd_directional','enabled')
ON CONFLICT DO NOTHING;
