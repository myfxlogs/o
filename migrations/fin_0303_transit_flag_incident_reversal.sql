-- fin_0303_transit_flag_incident_reversal.sql —— 工单#53707 在途镜像重修两件：
--   ① fin_cashflow 加 transit 柱（簿记语义=在途证据覆盖镜腿——acct_transfer
--      守恒配对腿 false、在途预算核销腿 true；迁移时刻既存行全 false=历史
--      无在途镜腿语义，零回填歧义）。transit_stuck/预算核销消费面按
--      source_table='md_account_events' AND transit=true 精确取（spec③
--      禁混 fin_venue_bill 单边账——md_account_events 帧锚腿族钦定）。
--   ② O-53334 事故账矫正（append-only 反销）：2026-12-01 13:27-13:43Z
--      在途镜像设计缺陷（预算每拍重载+方向不匹）伪 acct_transfer 88 腿
--      okx:trading USDT net=+0.1099592154155290——recon_adjust 负腿反销
--      归零，source_ref=ops_event#53718（矫正证行在案，append-only 链完）。
ALTER TABLE fin_cashflow ADD COLUMN IF NOT EXISTS transit boolean NOT NULL DEFAULT false;

INSERT INTO fin_cashflow(kind,venue,ccy,amount,account_id,source_ref,source_table,occurred_at)
SELECT 'recon_adjust','okx','USDT',-0.1099592154155290,'okx:trading',53718,'ops_event',
       '2026-12-01 14:00:00+00'::timestamptz
WHERE NOT EXISTS (SELECT 1 FROM fin_cashflow
  WHERE kind='recon_adjust' AND source_table='ops_event' AND source_ref=53718)
  -- 事故现场钉：唯生产 ids 11686-11782 事故腿存在才反销——测试/新架
  -- 空库无该id段零插入（迁移幂等且环境定向，不污染隔离 schema 对拍）。
  AND EXISTS (SELECT 1 FROM fin_cashflow WHERE id=11782
    AND kind='acct_transfer' AND venue='okx' AND account_id='okx:trading');
