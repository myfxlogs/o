-- 0355 O-70410 grid_spot paper 撮合记账——fin_paper_fill kind 词表扩 'trade'
-- （成交事实行：side/px/qty/fee/slippage 全量 detail 留痕；金额面损益归
-- 同棒 kind='pnl' 权益增量笔，trade.amount_usd=0 防本金流与损益流混记）。
ALTER TABLE fin_paper_fill DROP CONSTRAINT IF EXISTS fin_paper_fill_kind_check;
ALTER TABLE fin_paper_fill ADD CONSTRAINT fin_paper_fill_kind_check
  CHECK (kind IN ('open','funding','fee','close','swap_snapshot','swap','pnl','trade')) NOT VALID;
ALTER TABLE fin_paper_fill VALIDATE CONSTRAINT fin_paper_fill_kind_check;
