-- 0288 假想卡筛查臂 fin 侧（工单O-49322——md 侧对偶件=md_1114 同改：
-- direction 词表两链同改防镜像 eval/proposal 携 hyp_screen 落对侧即
-- CHECK 拒=批毒丸重试环，0278/1112/0270 同型前案；两链 ALTER 归一化
-- 全等断言在案）：
-- ① fin_opp_eval/fin_proposal direction 词表扩 'hyp_screen'
--   （=ossfam hypsweep 筛查行 direction——假想卡覆盖筛查专用词，
--   与真臂策略方向词域分离不混判；22→23 词）；
-- ② 评估臂判据键播种——research.hyp_sweep.scan_interval_min=360/
--   coverage_fresh_d=7（卡新增/覆盖流失事件非轮询，6h 拍距足；
--   覆盖鲜度窗 7d=真臂静默超窗视同无覆盖落筛行，stake_carry 实测
--   3d 内有产/stale 族 13-33d 无产的分界实证）。md 侧 app_config
--   副本经 replica 径同步，本迁移=真值种子面（md_1112 同例不播种）。
--   两段式（#25799⑩）：DROP→ADD NOT VALID→VALIDATE 分离扫。

ALTER TABLE fin_opp_eval DROP CONSTRAINT IF EXISTS fin_opp_eval_direction_check;
ALTER TABLE fin_opp_eval ADD CONSTRAINT fin_opp_eval_direction_check
  CHECK (direction IN ('short_perp_long_spot','long_perp_short_spot','dcd_call','dcd_put',
                       'gap_carry','gap_hedge',
                       'basis_quarter','basis_quarter_short','lending_spread',
                       'earn_term_spread','vol_sell',
                       'long_perp_short_cfd','short_perp_long_cfd',
                       'perp_quarter_spread','stake_carry',
                       'long_perp','short_perp','grid_spot','perp_trend','grid_cfd',
                       'perp_fade','xsec_mom_basket','hyp_screen')) NOT VALID;
ALTER TABLE fin_proposal DROP CONSTRAINT IF EXISTS fin_proposal_direction_check;
ALTER TABLE fin_proposal ADD CONSTRAINT fin_proposal_direction_check
  CHECK (direction IN ('short_perp_long_spot','long_perp_short_spot','dcd_call','dcd_put',
                       'gap_carry','gap_hedge',
                       'basis_quarter','basis_quarter_short','lending_spread',
                       'earn_term_spread','vol_sell',
                       'long_perp_short_cfd','short_perp_long_cfd',
                       'perp_quarter_spread','stake_carry',
                       'long_perp','short_perp','grid_spot','perp_trend','grid_cfd',
                       'perp_fade','xsec_mom_basket','hyp_screen')) NOT VALID;

ALTER TABLE fin_opp_eval VALIDATE CONSTRAINT fin_opp_eval_direction_check;
ALTER TABLE fin_proposal VALIDATE CONSTRAINT fin_proposal_direction_check;

INSERT INTO app_config(key,value) VALUES
  ('research.hyp_sweep.scan_interval_min','360'),
  ('research.hyp_sweep.coverage_fresh_d','7')
ON CONFLICT (key) DO NOTHING;
