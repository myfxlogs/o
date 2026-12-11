-- 1122 CN-005 T1 一周数据面（工单O-100007——1m/5m K线+OI/资金费历史回填）：
-- ①md_klines_1m/md_klines_5m=分钟级 K 线超表（md_klines bar 列扩面不改——
--   原表无压缩/retention 机制，分钟级体量必须超表三板斧）；
-- ②md_oi_hist=OI 5m 历史超表（md_open_interest 是最新态表不留史——
--   rubik open-interest-history 端点回填+周期补拍）；
-- ③md_t1_backfill=回填游标/重试/空洞状态册（inst×bar 一行——机器可读
--   覆盖率与断点续传凭据）；md_t1_gap=venue 侧真空洞清单（不得 forward-
--   fill 冒充——缺=缺，记档）；
-- ④资金费历史复用 md_funding 正表（bridge——UQ(venue,inst_id,ts) 在册，
--   realizedRate 权威覆写 predicted 同键值）。

CREATE TABLE IF NOT EXISTS md_klines_1m (
	venue    text        NOT NULL DEFAULT 'okx' CHECK (venue NOT LIKE '%:%'),
	inst_id  text        NOT NULL,
	ts       timestamptz NOT NULL,              -- K线开盘时刻（OKX 帧首元毫秒 UTC）
	o        float8      NOT NULL,
	h        float8      NOT NULL,
	l        float8      NOT NULL,
	c        float8      NOT NULL,
	vol      float8      NOT NULL,
	vol_ccy  float8      NOT NULL,
	confirm  boolean     NOT NULL DEFAULT false, -- false=未收线在形成（upsert 覆写至收线）
	recv_ts  timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (venue, inst_id, ts)
);
COMMENT ON TABLE md_klines_1m IS
	'O-100007 T1 1m K线（candle1m WS cohort 尾流+history-candles 分页回填；confirm=false 形成中帧随 tick 覆写）';
SELECT create_hypertable('md_klines_1m', 'ts', if_not_exists => TRUE);

CREATE TABLE IF NOT EXISTS md_klines_5m (
	venue    text        NOT NULL DEFAULT 'okx' CHECK (venue NOT LIKE '%:%'),
	inst_id  text        NOT NULL,
	ts       timestamptz NOT NULL,
	o        float8      NOT NULL,
	h        float8      NOT NULL,
	l        float8      NOT NULL,
	c        float8      NOT NULL,
	vol      float8      NOT NULL,
	vol_ccy  float8      NOT NULL,
	confirm  boolean     NOT NULL DEFAULT false,
	recv_ts  timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (venue, inst_id, ts)
);
COMMENT ON TABLE md_klines_5m IS
	'O-100007 T1 5m K线（candle5m WS cohort 尾流+history-candles 分页回填）';
SELECT create_hypertable('md_klines_5m', 'ts', if_not_exists => TRUE);

CREATE TABLE IF NOT EXISTS md_oi_hist (
	venue    text        NOT NULL DEFAULT 'okx' CHECK (venue NOT LIKE '%:%'),
	inst_id  text        NOT NULL,
	ts       timestamptz NOT NULL,              -- OI 5m 桶开盘时刻（rubik 帧首元毫秒 UTC）
	oi       float8,                             -- 持仓量（张/合约单位——venue 原生）
	oi_ccy   float8,                             -- 持仓量（币本位折算）
	oi_usd   float8,                             -- 持仓量（USD 折算）
	recv_ts  timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (venue, inst_id, ts)
);
COMMENT ON TABLE md_oi_hist IS
	'O-100007 T1 OI 5m 历史（rubik open-interest-history 回填+补拍；缺值 NULL 不落 0）';
SELECT create_hypertable('md_oi_hist', 'ts', if_not_exists => TRUE);

-- 回填状态册：inst×bar 一行（bar 词表='1m'|'5m'|'oi5m'|'fund'）——
-- cursor_ms=分页锚（before 翻页）、edge_ts=最老 confirm=1 边界（跨页
-- 空洞判据）、done=触底标记、pages/rows_written=进度实证、last_err=末败。
CREATE TABLE IF NOT EXISTS md_t1_backfill (
	venue         text        NOT NULL DEFAULT 'okx',
	inst_id       text        NOT NULL,
	bar           text        NOT NULL,
	cursor_ms     bigint,
	edge_ts       timestamptz,
	window_start  timestamptz,
	done          boolean     NOT NULL DEFAULT false,
	pages         integer     NOT NULL DEFAULT 0,
	rows_written  bigint      NOT NULL DEFAULT 0,
	last_err      text,
	updated_at    timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (venue, inst_id, bar)
);
COMMENT ON TABLE md_t1_backfill IS
	'O-100007 T1 回填游标册（机器可读覆盖率凭据——断点续传/进度/末败）';

-- venue 真空洞清单：回填扫描发现相邻 confirm=1 K线间隔>周期的缺段
-- （gap_start=较新行 ts，gap_end=较老行 ts，missing_bars=间内缺棒数）。
-- src='backfill_scan'；研究消费按空洞清单剔除/标注，禁 forward-fill。
CREATE TABLE IF NOT EXISTS md_t1_gap (
	venue        text        NOT NULL DEFAULT 'okx',
	inst_id      text        NOT NULL,
	bar          text        NOT NULL,
	gap_start    timestamptz NOT NULL,
	gap_end      timestamptz NOT NULL,
	missing_bars integer     NOT NULL,
	src          text        NOT NULL DEFAULT 'backfill_scan',
	recv_ts      timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (venue, inst_id, bar, gap_start)
);
COMMENT ON TABLE md_t1_gap IS
	'O-100007 T1 venue 空洞清单（机器可读——非零不得宣称回填完成）';

-- 压缩三板斧①：48h 后压缩（segmentby=inst_id 同键聚簇+ts DESC 序）。
ALTER TABLE md_klines_1m SET (timescaledb.compress, timescaledb.compress_segmentby = 'inst_id', timescaledb.compress_orderby = 'ts DESC');
ALTER TABLE md_klines_5m SET (timescaledb.compress, timescaledb.compress_segmentby = 'inst_id', timescaledb.compress_orderby = 'ts DESC');
ALTER TABLE md_oi_hist SET (timescaledb.compress, timescaledb.compress_segmentby = 'inst_id', timescaledb.compress_orderby = 'ts DESC');
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['md_klines_1m','md_klines_5m','md_oi_hist'] LOOP
    IF NOT EXISTS (SELECT 1 FROM timescaledb_information.jobs
                   WHERE hypertable_name = t AND hypertable_schema = current_schema()
                     AND proc_name = 'policy_compression') THEN
      PERFORM add_compression_policy(t, INTERVAL '48 hours');
    END IF;
  END LOOP;
END $$;

-- 保留三板斧②：1m 热保留 90d / 5m 1y / OI 史 1y（spec 钦定口径——
-- 预算失控即报不静默删：retention_policy 删数前压缩已兜底，
-- 实测体积见收口实证段）。
DO $$
DECLARE r record;
BEGIN
  FOR r IN SELECT * FROM (VALUES
    ('md_klines_1m', interval '90 days'),
    ('md_klines_5m', interval '1 year'),
    ('md_oi_hist',   interval '1 year')
  ) AS v(t, d) LOOP
    IF NOT EXISTS (SELECT 1 FROM timescaledb_information.jobs
                   WHERE hypertable_name = r.t AND hypertable_schema = current_schema()
                     AND proc_name = 'policy_retention') THEN
      PERFORM add_retention_policy(r.t, r.d);
    END IF;
  END LOOP;
END $$;

-- 保留账登记（md_1121 同径——state 类 retention 管删 keep_interval 记账）。
INSERT INTO fin_data_retention(table_name,class,keep_interval,note) VALUES
  ('md_klines_1m','state',interval '90 days','T1 1m K线超表——48h压缩+90d retention（O-100007）'),
  ('md_klines_5m','state',interval '1 year','T1 5m K线超表——48h压缩+1y retention（O-100007）'),
  ('md_oi_hist','state',interval '1 year','T1 OI 5m 历史超表——48h压缩+1y retention（O-100007）')
ON CONFLICT (table_name) DO NOTHING;

-- 研究消费覆盖视图：回填状态×空洞计数一册（cohort×bar 覆盖率出具面——
-- rows_written/pages/done 进度+gap_cnt 空洞数；明细空洞查 md_t1_gap）。
CREATE OR REPLACE VIEW md_t1_coverage AS
SELECT b.venue, b.inst_id, b.bar, b.window_start, b.done, b.pages,
       b.rows_written, b.last_err, b.updated_at,
       (SELECT count(*) FROM md_t1_gap g
         WHERE g.venue=b.venue AND g.inst_id=b.inst_id AND g.bar=b.bar) AS gap_cnt
FROM md_t1_backfill b;
COMMENT ON VIEW md_t1_coverage IS
	'O-100007 T1 回填覆盖视图（研究消费锚——inst×bar 进度+空洞计数）';

-- 回滚段（手工——迁移链不回滚惯例,此段=应急备案）：
--   SELECT remove_retention_policy('md_oi_hist'); SELECT remove_retention_policy('md_klines_5m'); SELECT remove_retention_policy('md_klines_1m');
--   SELECT remove_compression_policy('md_oi_hist'); SELECT remove_compression_policy('md_klines_5m'); SELECT remove_compression_policy('md_klines_1m');
--   DROP VIEW md_t1_coverage; DROP TABLE md_t1_gap, md_t1_backfill, md_oi_hist, md_klines_5m, md_klines_1m;
