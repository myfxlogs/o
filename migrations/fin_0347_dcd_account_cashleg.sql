-- depends_on: fin_0346_ticketdesk_balance.sql
-- fin_0347_dcd_account_cashleg.sql —— 工单#68901 DCD 账户级簿记语义根修：
--
-- ①写入归户根修：okx dcd_out/dcd_in=申购扣款/结算回款本金现金腿，真实
--   落账户=资金来源/回款户 okx:funding；okx:dcd 户只持 dcd_baseline
--   锁仓资产分量（台账凭据，非现金腿）。触发器 CASE 改为同语义兜底；
--   生产写径 cmd/core dcdCashPost 另显式 account_id 直通（interest 与
--   Earn 利息同 kind 异户，触发器无法按订单归因分流，显式写径是正本）。
-- ②asset/bills type160-163 入账面退役：同笔 DCD 现金移动若 bill 侧再
--   产 acct_transfer 即双计。源行仍留 fin_venue_bill 作 venue 证据；
--   现金腿唯一产生径=dcdrecon 订单凭据配对（dcdBaselineWrite/
--   dcdSettleWrite，金额/币种/订单号可归因）。
-- ③史账 append-only 校正：ord11594773 12-04 结算时旧机制已把同一现金
--   移动双写——fin_cashflow#13422/#13423 错落 okx:dcd/okx:earn，
--   而 type161/162 bill 侧 #13425/#13424 已正确落 okx:funding。本迁移
--   只为两条错户腿插反向 acct_transfer（source_table='fin_cashflow'、
--   source_ref=被校正现金行 id——真实源行自指链，禁推断记账律满足），
--   不改写历史、不用 recon_adjust/豁免。校正后：funding 持回款现金、
--   dcd 只剩 ord11448262 锁仓基线、earn BTC 归零。
--   指纹闸=id+kind+account+amount+配对 funding bill 腿全等，测试库无
--   生产错户行=零写；NOT EXISTS 反向腿幂等。
--
-- 不反向 ord11448262 旧 dcd_out#1807/rebase#2442：二者在 11-25 重锚史
--   中已互抵（Σ=0），再加成对反向腿只增噪声不改净额；金源户现金缺口
--   已由 fin_0329 以 venue 守恒闭合值 acct_transfer -0.02 补齐。

CREATE OR REPLACE FUNCTION fin_cashflow_account_default() RETURNS trigger AS $$
BEGIN
  IF NEW.account_id IS NULL THEN
    NEW.account_id := CASE
      WHEN NEW.venue='okx' AND NEW.kind IN ('deposit','withdraw','owner_in','owner_out') THEN 'okx:funding'
      WHEN NEW.venue='okx' AND NEW.kind IN ('earn_in','earn_out','interest') THEN 'okx:earn'
      WHEN NEW.venue='okx' AND NEW.kind IN ('dcd_out','dcd_in') THEN 'okx:funding'
      WHEN NEW.venue='okx' AND NEW.kind='dcd_owner' THEN 'okx:dcd'
      WHEN NEW.venue='okx' AND NEW.kind IN ('recon_adjust','unmapped_bill') THEN 'okx:legacy'
      WHEN NEW.venue='okx' THEN 'okx:trading'
      ELSE COALESCE(
        (SELECT min(a.account_id) FROM fin_account a WHERE a.venue=NEW.venue
          AND a.sub_type='main' AND a.state='active' HAVING count(*)=1),
        (SELECT min(a.account_id) FROM fin_account a WHERE a.venue=NEW.venue
          AND a.sub_type='main' AND a.state='disabled' HAVING count(*)=1),
        NEW.venue||':legacy')
    END;
    IF NEW.account_id LIKE '%:legacy' THEN
      INSERT INTO fin_account(account_id,venue,ccy,sub_type,state,alias)
      SELECT NEW.account_id, NEW.venue, '', 'main', 'frozen', '未归属'
      WHERE NOT EXISTS (SELECT 1 FROM fin_account WHERE account_id=NEW.account_id)
      ON CONFLICT (account_id) DO NOTHING;
    END IF;
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

INSERT INTO fin_cashflow(kind,venue,ccy,amount,account_id,
	source_ref,source_table,occurred_at)
SELECT 'acct_transfer',f.venue,f.ccy,-f.amount,f.account_id,
	f.id,'fin_cashflow',now()
FROM fin_cashflow f
WHERE (
    (f.id=13422 AND f.kind='dcd_in' AND f.account_id='okx:dcd'
      AND f.ccy='BTC' AND f.amount=0.00075758)
 OR (f.id=13423 AND f.kind='interest' AND f.account_id='okx:earn'
      AND f.ccy='BTC' AND f.amount=0.00000491))
  AND f.venue='okx' AND f.source_table='fin_risk_decision' AND f.source_ref=35926
  AND EXISTS (SELECT 1 FROM fin_cashflow ab
    WHERE ab.kind='acct_transfer' AND ab.account_id='okx:funding'
      AND ab.ccy=f.ccy AND ab.amount=f.amount AND ab.source_table='fin_venue_bill')
  AND NOT EXISTS (SELECT 1 FROM fin_cashflow rev
    WHERE rev.kind='acct_transfer' AND rev.venue=f.venue AND rev.ccy=f.ccy
      AND rev.account_id=f.account_id AND rev.amount=-f.amount
      AND rev.source_table='fin_cashflow' AND rev.source_ref=f.id);
