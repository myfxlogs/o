-- depends_on: fin_0328_instcensus_valence.sql
-- fin_0329_dcd_funding_backfill.sql —— 工单O-68301 DCD 账实差根修：
--   okx:funding BTC 补记 2026-10-21 手工购仓的 funding→产品扣款腿。
--
--   取证链（2026-12-05 SG venue 实拍+账档对拍，tools/dcdprobe）：
--   ① 升件前提证伪——「12-04 平 DCD 回款 0.02BTC」venue 侧不存在：
--     /finance/sfp/dcd/order-history 全谱 3 行，ordId=11448262
--     (BTC-USDT-261225-95000-C, notionalCcy=BTC 0.0207) state=LIVE
--     （12-25 到期未结）；12-04 实结单=ordId=11594773
--     (BTC-USDT-261204-66000-P, USDT 计价 50) settleCcy=BTC
--     settleSz=0.00076249——回款已全径消化（dcd_settle 凭据 id=35926
--     +dcd_in/interest counted 腿+asset/bills type161/162→acct_transfer
--     funding 侧腿三件齐，本票候选②③证伪）。
--   ② 真根因=史窗外存量缺腿——fin_venue_bill 采集起点~10-24、
--     /account/bills-archive 留存下限=2026-10-24（实测 1158 行
--     min ts）、/asset/bills 仅留存近期——10-21 业主手工购仓的
--     funding 户 BTC 扣款（T-0462 钦定 sfp/dcd 扣款源=funding 户）
--     venue bill 三面全不可考，账簿仅有对侧 okx:dcd dcd_out -0.0207
--     腿（source_ref=165 基线凭据）与 funding 侧 deposit +0.02
--     （dep-439722036）——funding 出账腿缺位→okx:funding BTC
--     账本净 0.02076249 vs venue funding_avail 0.00076249，
--     账实差恰=deposit 全额 0.02（升件#63955/#68443/#68492/#68541
--     同根复读）。
--   ③ 金额钉死=守恒闭合值 -0.02——venue 方程 B0+0.02−X+0.00076249
--     =0.00076249 且残差恒=0.02 ⇒ 净出账=0.02（notionalSz=0.0207
--     为产品名义量口径，bill 史窗外不可考之差按 venue 守恒差额入账，
--     禁推断记账律下以实读闭合值为准）；occurred_at 对齐 dcd_out
--     腿 occurred_at=2026-10-21 12:21:46（同一购仓事件双侧镜像）。
--   ④ kind 取 acct_transfer——与 asset_bills.go type160-163→
--     acct_transfer 映射同型（DCD funding 侧现金守恒腿设计位，
--     fin_0280 kind 闭集在册 class=transfer）；account_id 显式
--     'okx:funding'（触发器 CASE 不识 acct_transfer 兜底 okx:trading
--     必须显式直通——asset_bills.go post() 同律）；source_ref=基线
--     凭据行 id（decision_id 软锚无 FK 同 fin_0115 惯例——购仓归因
--     凭据行不可变）。
--   ⑤ 幂等+域界双守卫——①NOT EXISTS 全键谓词（account_id+ccy+kind+
--     source 对——重放/半截续跑零双补）；②生产域谓词双件在场才补
--     （dcd_baseline×ordId=11448262 凭据 + okx:funding BTC deposit
--     +0.02 腿——fin_0043 种子凭据在测试 schema 亦在场，deposit 腿
--     系 11-24 生产回填非迁移种子=真生产域判据；缺一=该缺口不在
--     本系统簿记史，补腿=无源推断禁，测试/演练 schema 零写）。
--   ⑥ 结算日自洽——12-25 ordId=11448262 自然结算时 venue 回款
--     经 bills 自动入账 acct_transfer(+dcd_in okx:dcd 侧)，funding
--     净额随真实回流归零，本腿不需再动（qty 豁免 fin_known_residual
--     #39 账期至 12-26 同窗）。
--   ⑦ 同类事件自动消化实证——11-09 USDT 计价 DCD 购仓（ordId=
--     11594773）funding 扣款/回补双腿已由 /asset/bills
--     type160-163→acct_transfer 自动落账（fin_cashflow
--     acct_transfer ±50 USDT@2026-11-09 07:50:18 在案）——采集面
--     对未来同型事件零缺口，本迁移只补唯一史窗缺口不加投机代码径。
INSERT INTO fin_cashflow(kind,venue,ccy,amount,account_id,class,
	source_ref,source_table,occurred_at)
SELECT 'acct_transfer','okx','BTC',-0.02,'okx:funding','transfer',
	b.id,'fin_risk_decision','2026-10-21 12:21:46+00'::timestamptz
FROM (SELECT min(id) AS id FROM fin_risk_decision
	WHERE intent->>'op'='dcd_baseline' AND intent->>'venue'='okx'
	  AND intent->>'ordId'='11448262' AND intent->>'ccy'='BTC') b
WHERE b.id IS NOT NULL
  AND EXISTS (SELECT 1 FROM fin_cashflow dep
    WHERE dep.kind='deposit' AND dep.account_id='okx:funding'
      AND dep.ccy='BTC' AND dep.amount=0.02)
  AND NOT EXISTS (SELECT 1 FROM fin_cashflow f
    WHERE f.account_id='okx:funding' AND f.ccy='BTC'
      AND f.kind='acct_transfer' AND f.source_table='fin_risk_decision'
      AND f.source_ref=b.id);
