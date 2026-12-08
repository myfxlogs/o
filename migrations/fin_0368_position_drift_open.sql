-- depends_on: fin_0366_posattr_watch.sql
-- fin_0368_position_drift_open.sql —— O-70650 delta_drift 腿量口径根修配套：
--   病灶=旧 imb=两腿 USD 名义现价差（notionalNow×tick 现价）——价格/基差
--   噪声直接入漂移量，OKB 收租仓出生即 21bps>band20bps=逻辑必杀（#293-295
--   三连 <15min 处决实证）；fin_order_leg 腿量本为静态记录，旧指标对
--   「成交/清扫/漏单」真漂移结构性失明。
--   新口径=腿量基量差分（venue 现读 vs 台账期望，价格零入量）——开仓基线
--   存 drift_open_bps（数量空间出生摩擦实测），band_eff=max(hedge_band,
--   mult×|drift_open|) 动态覆写。
--   列只增不改——旧 open_imbalance_bps 名义空间值留作历史判读面，新列
--   独立语义空间不混读（审计面两列分属两代判据）。

ALTER TABLE fin_position ADD COLUMN IF NOT EXISTS drift_open_bps numeric;

COMMENT ON COLUMN fin_position.drift_open_bps IS
  'O-70650 腿量漂移开仓基线（数量空间 bps——|relLossA−relLossB| 首拍实测落列；band_eff 动态下限=max(exec.hedge_band_bps, drift_band_mult×|本列|)；NULL=未播种首拍零杀）';
