-- fin_0335_grid_snap_markpx.sql —— O-69210 out_of_range 语义根修：
-- fin_grid_snap 增 mark_px（ticker last 活价）——runPx 系网格运行参考价
-- 非市价（协议面取证实证 2026-12-05：BTC 44.6k 击地板 53.3k 而 runPx
-- 躺 60.5k 假阴）；存量行 NULL=不可判不虚构同律。
ALTER TABLE fin_grid_snap ADD COLUMN IF NOT EXISTS mark_px double precision;
