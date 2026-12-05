-- depends_on: fin_0328_instcensus_valence.sql
-- fin_0330_fin_grid_snap.sql —— O-68900 网格bot读面快照表：
-- venue-native 网格 bot（fin_bot_order state='launched'）每拍
-- （okxgrid.snap_sec 实读）落一行全字段快照——业主「3张网格跌出
-- 区间怎么办」读面缺口根修：区间/投资/库存量/库存成本/标记价/
-- 浮亏/out_of_range 全列化+details 原行 jsonb 全载荷保留。
-- 口径注记：
--   run_px=venue 回报运行价（=Details.RunPx，skewobserve 库存估值同用）；
--   inv_cost=investment−cur_quote_sz（quote 计价库存成本，转基币段）；
--   out_of_range 仅判据齐（min_px>0∧max_px>min_px∧run_px>0）置位——
--   判据缺行 run_px/min_px/max_px 落 NULL 自知不可判（numOrNil 防 0.0
--   假值混淆）。
CREATE TABLE IF NOT EXISTS fin_grid_snap (
    id            bigserial PRIMARY KEY,
    ts            timestamptz NOT NULL DEFAULT now(),
    bot_id        bigint,
    algo_id       text NOT NULL,
    inst_id       text NOT NULL,
    state         text NOT NULL,
    min_px        numeric,
    max_px        numeric,
    run_px        numeric,
    investment    numeric,
    cur_base_sz   numeric,
    cur_quote_sz  numeric,
    inv_cost      numeric,
    grid_profit   numeric,
    float_profit  numeric,
    total_pnl     numeric,
    out_of_range  boolean NOT NULL DEFAULT false,
    details       jsonb
);
CREATE INDEX IF NOT EXISTS fin_grid_snap_algo ON fin_grid_snap(algo_id, ts DESC);

-- 积面册登记（surface-lifecycle 闸——consumer_ref+terminal_path 必填）。
INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_grid_snap', true,
   'okxgrid.Runner snapSync→gridSnap 写径+tools/gridread 直读+态变 escpost 观测',
   '只积不退役——网格快照审计面（量级≈bot数×288行/日可忽略；体积治理归 pg-capacity 三板斧备件非本票）')
ON CONFLICT (surface) DO NOTHING;

-- 读面授权（probe_info fin_0327 先例——快照表=探测产物读面全角色）：
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_grid_snap TO roster_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='research_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_grid_snap TO research_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='review_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_grid_snap TO review_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
        EXECUTE 'GRANT SELECT ON fin_grid_snap TO o_fin_ro';
    END IF;
END $$;

-- 回滚备案（手工——迁移链不自动倒带）：
--   DROP TABLE IF EXISTS fin_grid_snap;
