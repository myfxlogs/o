-- depends_on: fin_0368_position_drift_open.sql
-- fin_0371_transit_hold.sql —— O-70660 币量本位 NAV+权益瞬盲根修配套：
--   病灶=权益三分量（交易户/funding/earn）非原子现读——tier2 摆渡在途
--   $450 瞬间三分量同缺=单柱假回撤 dd=5.27%≥3% 硬线处决 5 仓+kill_switch
--   锁死 35min（2026-12-08 07:25 实证；ddline 设计注释预言划转瞬间低
--   11~81% 但中位数+稀柱门槛未吃住——在途窗长于半柱即穿透）。
--   币量本位业主令（2026-12-08）：NAV 判决面=各币数量不折 USD——
--   稳定币量回撤=硬线输入，币本位资产量不变=零回撤贡献（BTC±5% 价
--   噪结构性出局）；USD 折算仅留展示面。
--   本表=在途划转挂账：写入方（dcdexec 摆渡/earn mover）划转受理后
--   INSERT(ccy,amt,until=now()+TTL)，权益币量读面把 until>now() 未到期
--   额回加=在途钱仍属己=瞬盲结构性归零；TTL 自过期=漏挂行不永占
--   （漏判向非误杀向——与 O-70650 现货腿 venue 读同哲学）。

CREATE TABLE IF NOT EXISTS fin_transit_hold(
  id         bigserial PRIMARY KEY,
  ccy        text        NOT NULL,
  amt        double precision NOT NULL,
  until      timestamptz NOT NULL,
  note       text        NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS fin_transit_hold_until_idx
  ON fin_transit_hold (until);

COMMENT ON TABLE fin_transit_hold IS
  'O-70660 在途划转挂账——权益币量 NAV 读面回加源；TTL 自过期（写入方不落 delete 径），只增不改 append 语义';

INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_transit_hold', true,
   'cmd/core venue_qty.go okxStableQtyNAV 读面 until>now() 未到期额回加（dd 硬线+riskGate 判据源）；写入方=dcdexec 摆渡/earn mover transfer',
   'TTL 自过期（until=now()+120s）——过期行由写入方 holdTransit 顺带 DELETE（until<now()-1d，低频划转摊销清场）；活窗行率=并发在途划转数≈0-个位')
ON CONFLICT (surface) DO NOTHING;

-- 币量判据柱索引：src='guard_dd_qty' 新判决序列（旧 guard_dd_bar=USD
-- 折算展示序列退役判读面——历史行保留不删，峰值查询只认新 src）。
CREATE INDEX IF NOT EXISTS md_equity_curve_ddqty_idx
  ON md_equity_curve (ts DESC) WHERE src='guard_dd_qty';
