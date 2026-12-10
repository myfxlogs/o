-- md_1121 T0 易腐公开数据面三表（O-100006 CN-005——每晚一天永久损失一天，
-- 先存起来宁窄勿晚）：
--   md_books5_snap      1min 拍五档快照（books5 WS 最新帧蒸馏——bids/asks=jsonb
--                  五档 [px,sz,…] 原文数组；snap_minute=采集侧分钟桶，
--                  ts=venue 帧时戳——覆盖率判据按 snap_minute 分桶）
--   md_trades_raw  事件级原始成交（top 流动性集——trade_id+px+sz+side
--                  venue 原文；sz=venue 单位张数/基础币数按品种语义，
--                  base_sz=基础币折算（SWAP=sz×ctVal 实读，SPOT=sz））
--   md_trades_1m   1min OHLCV 聚合（全 cohort——bucket=采集侧墙钟分；
--                  volume=基础币量，quote_vol=USDT 计价量，vwap=Σpx·base_sz
--                  /Σbase_sz，buy_vol/sell_vol=taker 方向分解）
-- 保留账=pg-capacity 三板斧口径：48h 后压缩（compress_segmentby=inst_id
-- 行内同键聚簇）+retention——raw trades 热保留 7d、books5 30d、
-- 1min 聚合 90d。幂等：IF NOT EXISTS+jobs 在册闸。
CREATE EXTENSION IF NOT EXISTS timescaledb;

CREATE TABLE IF NOT EXISTS md_books5_snap (
    ts          timestamptz NOT NULL,
    venue       text NOT NULL DEFAULT 'okx' CHECK (venue NOT LIKE '%:%'),
    inst_id     text NOT NULL,
    bids        jsonb NOT NULL,
    asks        jsonb NOT NULL,
    snap_minute timestamptz NOT NULL,
    recv_ts     timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE md_books5_snap IS
    'OKX books5 1min 拍五档快照（O-100006 T0——snap_minute=采集分钟桶/ts=venue帧戳；bids/asks=五档原文数组）';
COMMENT ON COLUMN md_books5_snap.snap_minute IS '采集侧分钟桶（覆盖率判据分桶键——date_trunc 分钟对齐）';
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM timescaledb_information.hypertables WHERE hypertable_name='md_books5_snap') THEN PERFORM create_hypertable('md_books5_snap', 'ts', if_not_exists => TRUE); END IF; END $$;
CREATE INDEX IF NOT EXISTS md_books5_snap_snap_minute_idx ON md_books5_snap (snap_minute);

CREATE TABLE IF NOT EXISTS md_trades_raw (
    ts       timestamptz NOT NULL,
    venue    text NOT NULL DEFAULT 'okx' CHECK (venue NOT LIKE '%:%'),
    inst_id  text NOT NULL,
    trade_id text NOT NULL,
    px       numeric NOT NULL,
    sz       numeric NOT NULL,
    base_sz  numeric,
    side     text NOT NULL CHECK (side IN ('buy','sell')),
    recv_ts  timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE md_trades_raw IS
    'OKX trades 事件级原始成交（O-100006 T0 top 流动性集——trade_id=venue 幂等键成分；sz=venue 原文单位，base_sz=基础币折算）';
COMMENT ON COLUMN md_trades_raw.sz IS 'venue 原文数量（SWAP=张数/SPOT=基础币数——语义按 inst_id 品种族）';
COMMENT ON COLUMN md_trades_raw.base_sz IS '基础币折算量（SWAP=sz×ctVal 实读/SPOT=sz 同值；NULL=折算缺席如实）';
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM timescaledb_information.hypertables WHERE hypertable_name='md_trades_raw') THEN PERFORM create_hypertable('md_trades_raw', 'ts', if_not_exists => TRUE); END IF; END $$;
CREATE INDEX IF NOT EXISTS md_trades_raw_inst_ts_idx ON md_trades_raw (inst_id, ts DESC);

CREATE TABLE IF NOT EXISTS md_trades_1m (
    bucket      timestamptz NOT NULL,
    venue       text NOT NULL DEFAULT 'okx' CHECK (venue NOT LIKE '%:%'),
    inst_id     text NOT NULL,
    open        numeric NOT NULL,
    high        numeric NOT NULL,
    low         numeric NOT NULL,
    close       numeric NOT NULL,
    volume      numeric NOT NULL,
    quote_vol   numeric NOT NULL,
    trade_count integer NOT NULL,
    vwap        numeric NOT NULL,
    buy_vol     numeric NOT NULL,
    sell_vol    numeric NOT NULL,
    recv_ts     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (venue, inst_id, bucket)
);
COMMENT ON TABLE md_trades_1m IS
    'OKX trades 1min OHLCV 聚合（O-100006 T0 全 cohort——bucket=采集侧墙钟分对齐；upsert 同键覆写至拍内最新）';
COMMENT ON COLUMN md_trades_1m.bucket IS '墙钟分钟桶（采集侧 recv 对齐——venue ts 精度见 md_trades_raw）';
COMMENT ON COLUMN md_trades_1m.volume IS '基础币成交量（SWAP 已 ctVal 折算）';
COMMENT ON COLUMN md_trades_1m.quote_vol IS 'USDT 计价成交量=Σ(px×base_sz)';
DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM timescaledb_information.hypertables WHERE hypertable_name='md_trades_1m') THEN PERFORM create_hypertable('md_trades_1m', 'bucket', if_not_exists => TRUE); END IF; END $$;

-- 压缩三板斧①：48h 后压缩（segmentby=inst_id 同键聚簇+ts/bucket DESC 序）。
ALTER TABLE md_books5_snap SET (timescaledb.compress, timescaledb.compress_segmentby = 'inst_id', timescaledb.compress_orderby = 'ts DESC');
ALTER TABLE md_trades_raw SET (timescaledb.compress, timescaledb.compress_segmentby = 'inst_id', timescaledb.compress_orderby = 'ts DESC');
ALTER TABLE md_trades_1m SET (timescaledb.compress, timescaledb.compress_segmentby = 'inst_id', timescaledb.compress_orderby = 'bucket DESC');
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['md_books5_snap','md_trades_raw','md_trades_1m'] LOOP
    IF NOT EXISTS (SELECT 1 FROM timescaledb_information.jobs
                   WHERE hypertable_name = t AND proc_name = 'policy_compression') THEN
      PERFORM add_compression_policy(t, INTERVAL '48 hours');
    END IF;
  END LOOP;
END $$;

-- 保留三板斧②：raw trades 热保留 7d / books5 30d / 1min 聚合 90d。
DO $$
DECLARE r record;
BEGIN
  FOR r IN SELECT * FROM (VALUES
    ('md_trades_raw', interval '7 days'),
    ('md_books5_snap',     interval '30 days'),
    ('md_trades_1m',  interval '90 days')
  ) AS v(t, d) LOOP
    IF NOT EXISTS (SELECT 1 FROM timescaledb_information.jobs
                   WHERE hypertable_name = r.t AND proc_name = 'policy_retention') THEN
      PERFORM add_retention_policy(r.t, r.d);
    END IF;
  END LOOP;
END $$;

-- 保留账登记（清道夫同 md_funding/md_liquidation 口径——class='state'
-- 事件流水由 timescale retention 管删，keep_interval 记账面）。
INSERT INTO fin_data_retention(table_name,class,keep_interval,note) VALUES
  ('md_books5_snap','state',interval '30 days','books5 1min 快照超表——48h压缩+30d retention（O-100006 T0）'),
  ('md_trades_raw','state',interval '7 days','trades 事件级原始超表——48h压缩+7d 热保留（O-100006 T0）'),
  ('md_trades_1m','state',interval '90 days','trades 1min 聚合超表——48h压缩+90d retention（O-100006 T0）')
ON CONFLICT (table_name) DO NOTHING;

-- 回滚段（手工——迁移链不回滚惯例,此段=应急备案）：
--   SELECT remove_retention_policy('md_trades_1m'); SELECT remove_retention_policy('md_books5_snap'); SELECT remove_retention_policy('md_trades_raw');
--   SELECT remove_compression_policy('md_trades_1m'); SELECT remove_compression_policy('md_books5_snap'); SELECT remove_compression_policy('md_trades_raw');
--   DROP TABLE md_trades_1m; DROP TABLE md_trades_raw; DROP TABLE md_books5_snap;
