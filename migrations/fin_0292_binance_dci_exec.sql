-- fin_0292_binance_dci_exec.sql —— O-50205 修法④ 自动申购执行件判据
-- 键+账户域：binance:earn 活期户入册（acct_transfer 赎回腿簿记对表
-- 账户——OKX earn↔trading 同形 venue=binance）；执行件热启判据键
-- （缺省消费侧回落同值——键在=可审计+热启径）。
-- exec_notional_pct=单卡申购占 avail 份额（0.5=半仓保守——多卡并发
-- 不互踩）；purchase_end_margin_min=申购截止前弃轮余量（30min——
-- 近截止申购 venue 侧易败/滑价，弃轮等下个产品）。
INSERT INTO fin_account(account_id,venue,alias,ccy,sub_type,state,declared_at)
VALUES('binance:earn','binance','Binance Earn活期','BTC','earn','active',now())
ON CONFLICT (account_id) DO NOTHING;

INSERT INTO app_config(key,value) VALUES
  ('research.binance_dci.exec_notional_pct','0.5'),
  ('research.binance_dci.purchase_end_margin_min','30')
ON CONFLICT (key) DO NOTHING;
