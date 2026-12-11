-- fin_0403：O-100024 convert 型 unmapped_bill 既有行归户更正——
-- /account/bills(type27/28 convert)物理户=okx:trading，投影曾落
-- okx:legacy（unmapped_bill 触发器兜底）→trading USDT 账实差
-- +50.2814176781 持续非零（fin_recon_component 每拍实证）。
-- 维度更正非金额修正：行集/amount/occurred_at 原样，仅 account_id
-- legacy→trading 重归——venue 级净额不变（同 venue 同额异户）。
-- 范围钉死：kind='unmapped_bill' ∧ source=fin_venue_bill ∧
--   bill_id 非 ab- 前缀（/asset/bills funding 户账单——对家方向
--   不可推断 legacy 隔离区语义维持）∧ vb.type IN ('27','28')。
UPDATE fin_cashflow cf
SET account_id='okx:trading'
FROM fin_venue_bill vb
WHERE cf.source_table='fin_venue_bill'
  AND cf.source_ref=vb.id
  AND cf.kind='unmapped_bill'
  AND cf.account_id='okx:legacy'
  AND vb.bill_id NOT LIKE 'ab-%'
  AND vb.type IN ('27','28');
