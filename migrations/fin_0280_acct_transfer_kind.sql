-- fin_0280 acct_transfer kind 扩集（工单O-46391——funding 户 /asset/bills
-- 内部划转腿入 counted 域：earn 申购/赎回（type75/76）、trading↔funding
-- （type130/131）、DCD funding 侧现金腿（type160-163——dcdrecon 簿记面在
-- okx:dcd 户，本面补 okx:funding 户现金守恒腿，取证见 asset_bills.go）。
-- class=transfer 守恒域非 income（T-0185 分账律——移动不算盈利）；
-- counted=earn_in/out net 排除面外，账户粒度对拍照入。
ALTER TABLE fin_cashflow DROP CONSTRAINT IF EXISTS fin_cashflow_kind_check;
ALTER TABLE fin_cashflow ADD CONSTRAINT fin_cashflow_kind_check
	CHECK (kind = ANY (ARRAY['fee','funding_settle','trade_pnl','rollback_cost',
		'deposit','withdraw','earn_in','earn_out','interest','recon_adjust',
		'spot_buy','spot_sell','owner_in','owner_out',
		'dust_in','dust_out','supply_income','airdrop','unmapped_bill',
		'dcd_out','dcd_in','borrow_interest','acct_transfer'])) NOT VALID;
ALTER TABLE fin_cashflow VALIDATE CONSTRAINT fin_cashflow_kind_check;

INSERT INTO fin_cashflow_kind_class(kind,class,note) VALUES
	('acct_transfer','transfer','funding 户内部划转腿——earn 申购/赎回+trading↔funding+DCD funding 侧现金守恒（O-46391）')
ON CONFLICT (kind) DO NOTHING;
