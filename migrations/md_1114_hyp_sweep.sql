-- md_1114 假想卡筛查臂 md 侧（工单O-49322——fin 侧对偶件=fin_0287
-- 同改：direction 词表两链同改防镜像 eval/proposal 携 hyp_screen 落
-- 对侧即 CHECK 拒=批毒丸重试环，0278/1112/0270 同型前案；两链 ALTER
-- 归一化全等断言在案）：
-- ① fin_opp_eval/fin_proposal direction 词表扩 'hyp_screen'
--   （=ossfam hypsweep 筛查行 direction——假想卡覆盖筛查专用词，
--   与真臂策略方向词域分离不混判；22→23 词，与 fin_0287 全等）。
-- ② 判据键真值种在 fin 链 app_config（fin_0287）——SG 侧 app_config
--   副本经 replica 径同步，本迁移不播种键（md_1112 同例）。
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
