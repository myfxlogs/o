-- depends_on: fin_0330_fin_grid_snap.sql
-- fin_0332_external_position.sql —— O-69300 册外仓位登记面：
-- venue 真实存在而执行面（fin_position exec 族）无记录的仓位
-- （对冲覆盖腿/早期会话/手动授权单）登记入合并仓位面——
-- fin_position_view 第三 UNION 支 kind='external_enrolled'。
-- 口径注记：
--   dedup_key=venue_pos_id（posId 仓位号）缺席兜底 inst_id|pos_side——
--     防双计机械闸：同 venue 同键重复登记=upsert 非新行；
--   state：open=venue 枚举在见 / stale=连续缺席≥2拍（~2min，瞬读
--     毛刺不翻） / closed=stale 持续≥24h（positions 全量枚举缺席
--     24h=venue 真平仓实结——快照面无部分枚举语义）；
--   fin_position_view 含 open+stale（stale=大概率仍在仓显形不藏，
--     closed_at 仅 closed 行落时刻）；
--   margin/imr/liq=登记拍 venue 实读快照随拍刷新（60s venue_pos_beat
--     同源 /account/positions——非估算非历史价）。
CREATE TABLE IF NOT EXISTS fin_external_position (
    id            bigserial PRIMARY KEY,
    account_id    text NOT NULL,
    venue         text NOT NULL,
    dedup_key     text NOT NULL,             -- posId；空兜底 inst_id|pos_side
    venue_pos_id  text,
    inst_id       text NOT NULL,
    inst_type     text NOT NULL DEFAULT '',  -- SWAP/FUTURES/OPTION/MARGIN
    pos_side      text NOT NULL,             -- venue 原值 long/short/net
    dir           text NOT NULL,             -- 归一 long/short（net 按 pos 符号）
    pos           numeric NOT NULL,          -- 合约张数（signed——net 负=空）
    ct_val        numeric,                   -- 面值 BTC/张（inst meta 实读；缺=NULL 不虚构）
    qty_base      numeric,                   -- pos×ct_val 折基币（ct_val 缺=NULL）
    notional_usd  numeric,
    avg_px        numeric,
    last_px       numeric,
    lever         numeric,
    imr_usd       numeric,                   -- venue 初始保证金要求（实读快照）
    liq_px        numeric,
    mgn_ratio     numeric,
    upl_usd       numeric,
    opened_at     timestamptz,               -- venue cTime 开仓时刻
    state         text NOT NULL DEFAULT 'open'
                  CHECK (state IN ('open','stale','closed')),
    miss_count    integer NOT NULL DEFAULT 0,
    enrolled_at   timestamptz NOT NULL DEFAULT now(),
    closed_at     timestamptz,
    last_seen     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (venue, dedup_key)
);
COMMENT ON TABLE fin_external_position IS '册外仓位登记面（O-69300）——venue 实仓而执行面无记录者入册进合并风险面；登记=纯簿记不动仓，venue 实拍为唯一真值源（60s venue_pos_beat 同径刷新）';
COMMENT ON COLUMN fin_external_position.dedup_key IS '防双计键=venue_pos_id（空=inst_id|pos_side 兜底）——重复登记 upsert 机械拒新行';
COMMENT ON COLUMN fin_external_position.state IS 'open=在见/stale=连续≥2拍缺席/closed=stale≥24h——positions 全量枚举语义下缺席=平仓实结';

CREATE INDEX IF NOT EXISTS fin_external_position_open_idx
    ON fin_external_position (venue, inst_id) WHERE state IN ('open','stale');

-- fin_position_view 第三支——册外仓入合并读面（kind=external_enrolled；
-- notional=venue notionalUsd 实读 USD 本位；venue/ccy 列=venue 实值/
-- NULL（USD 本位不入 ccy FX 径——dcd/valuation 消费面零扰）。
CREATE OR REPLACE VIEW fin_position_view AS
SELECT 'exec'::text    AS kind,
       p.id            AS position_id,
       p.execution_id  AS execution_id,
       p.strategy_ref  AS strategy_ref,
       p.inst_id       AS inst_id,
       p.notional_usd  AS notional,
       p.delta_neutral AS delta_neutral,
       p.opened_at     AS ts,
       p.closed_at     AS closed_at,
       NULL::text      AS venue,
       NULL::text      AS ccy
FROM fin_position p
UNION ALL
SELECT CASE WHEN d.dom IS NULL THEN 'dcd'::text
            ELSE 'dcd_'||d.dom END AS kind,
       NULL::bigint    AS position_id,
       NULL::bigint    AS execution_id,
       NULL::bigint    AS strategy_ref,
       NULL::text      AS inst_id,
       d.amt           AS notional,
       NULL::boolean   AS delta_neutral,
       d.last_ts       AS ts,
       NULL::timestamptz AS closed_at,
       d.venue         AS venue,
       d.ccy           AS ccy
FROM (
    SELECT r.intent->>'venue' AS venue, r.intent->>'ccy' AS ccy,
           sum((r.intent->>'amt')::numeric) AS amt, max(r.ts) AS last_ts,
           dom.domain AS dom
    FROM fin_risk_decision r
    LEFT JOIN fin_position_domain dom ON dom.decision_id=r.id
    WHERE r.intent->>'op'='dcd_baseline' AND r.decision='allow'
      AND NOT EXISTS (SELECT 1 FROM fin_risk_decision s
                      WHERE s.intent->>'op'='dcd_settle'
                        AND s.intent->>'ordId'=r.intent->>'ordId')
    GROUP BY 1, 2, dom.domain
) d
UNION ALL
SELECT 'external_enrolled'::text AS kind,
       e.id                     AS position_id,
       NULL::bigint             AS execution_id,
       NULL::bigint             AS strategy_ref,
       e.inst_id                AS inst_id,
       e.notional_usd           AS notional,   -- external 口径=venue notionalUsd 实读 USD
       NULL::boolean            AS delta_neutral,
       e.opened_at              AS ts,         -- external 口径=venue cTime 开仓 ts
       e.closed_at              AS closed_at,
       e.venue                  AS venue,
       NULL::text               AS ccy         -- USD 本位——不入 ccy FX 径
FROM fin_external_position e
WHERE e.state IN ('open','stale');

COMMENT ON VIEW fin_position_view IS '统一持仓读面（T-0351）——执行仓+产品仓+册外登记仓三账合一；kind=exec|dcd|dcd_owner|external_enrolled（O-69300），dcd 支已结算凭据退役（dcd_settle 同 ordId 排除，工单#22919）';
COMMENT ON COLUMN fin_position_view.kind IS 'exec=fin_position 对冲对/dcd*=产品仓凭据聚合/external_enrolled=册外 venue 实仓登记（O-69300）';
COMMENT ON COLUMN fin_position_view.notional IS '量纲随 kind：exec=对冲对名义 USD；dcd*=凭据 Σamt 原生币量；external_enrolled=venue notionalUsd 实读 USD';
COMMENT ON COLUMN fin_position_view.ts IS '量纲随 kind：exec=仓开 ts；dcd*=最近凭据 ts；external_enrolled=venue cTime 开仓 ts';
COMMENT ON COLUMN fin_position_view.venue IS 'venue 域（裸值禁冒号投影）；exec 行=NULL（对冲对跨腿 venue 见 fin_order_leg）；external_enrolled=venue 实值';
COMMENT ON COLUMN fin_position_view.ccy IS 'dcd* 行=凭据币种；exec/external_enrolled 行=NULL（external USD 本位不入 FX 径）';

-- 积面册登记（surface-lifecycle 闸——consumer_ref+terminal_path 必填）。
INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_external_position', true,
   'venue_pos_beat→enrollExternalPositions 写径+fin_position_view 第三支+riskaudit external 原子源+GetRiskAudit mining_exposure 对拍',
   '只积不退役——册外仓登记审计面（行数=venue 在仓数级可忽略；closed 行留痕不删）')
ON CONFLICT (surface) DO NOTHING;

-- 矿存敞口外生输入键面（O-69300 件③——config 键面裁定面维护非系统
-- 自估：owner 类写域=DM 自主径物理不可达，值由裁定/业主面维护）：
--   mining.est_btc=当前估计库存 BTC（种子= mined_inventory 账末值
--     0.0575——裁定面复核校准项）；
--   mining.daily_yield_btc=预计日产量（种子=2026-10~12 币安入账实测
--     22 笔 0.1317BTC/56d≈0.00235——裁定面复核校准项）；
--   mining.owner_share=业主个人份额比（业主令钉 1/3）。
INSERT INTO app_config(key,value) VALUES
 ('mining.est_btc','0.0575'),
 ('mining.daily_yield_btc','0.00235'),
 ('mining.owner_share','0.333333')
ON CONFLICT (key) DO NOTHING;

-- 读面授权（fin_0330 先例——四角色读）：
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_external_position TO roster_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='research_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_external_position TO research_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='review_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_external_position TO review_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
        EXECUTE 'GRANT SELECT ON fin_external_position TO o_fin_ro';
    END IF;
END $$;

-- 回滚备案（手工——迁移链不自动倒带）：
--   DROP VIEW IF EXISTS fin_position_view;  -- 需先重建 0112+0279 版
--   DROP TABLE IF EXISTS fin_external_position;
--   DELETE FROM app_config WHERE key LIKE 'mining.%';
