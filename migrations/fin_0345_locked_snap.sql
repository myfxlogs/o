-- depends_on: fin_0344_nerve_registry_fix.sql
-- fin_0345_locked_snap.sql —— O-60940 对账口径根修·锁仓面两表：
--   ① fin_locked_snap=锁仓部位快照账（慢拍幂等——venue finance 锁仓面
--     dcd 在持单+earn 持仓小时级 upsert 现状表，first/last_seen 载
--     生命周期；对账 venue 侧分母=活钱+finance 锁仓的「锁仓计入」
--     成分账本体——ordId11448262 类 LIVE 双币锁仓不再隐形于活钱读面）。
--   ② fin_recon_component=对拍差额成分行（over 闸触发才落——每键
--     venue/ledger 活钱+锁仓四分量+豁免+差额+dominant 定性，
--     活钱差/锁仓漏计/真差三分可机读分解，非升件轮回的口径账）。

CREATE TABLE IF NOT EXISTS fin_locked_snap(
    venue      text        NOT NULL,
    scope      text        NOT NULL,           -- 账户域键（okx:dcd/okx:earn…）
    ccy        text        NOT NULL,
    source     text        NOT NULL,           -- dcd_order/earn_savings 成分源
    ref_id     text        NOT NULL DEFAULT '',-- ordId 等 venue 单号（无单聚合行=''）
    amt        numeric     NOT NULL,
    detail     jsonb       NOT NULL DEFAULT '{}',
    first_seen timestamptz NOT NULL DEFAULT now(),
    last_seen  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (venue, scope, ccy, source, ref_id)
);
COMMENT ON TABLE fin_locked_snap IS
 'O-60940 锁仓面快照账——finance 锁仓部位（dcd 在持单名义+earn 持仓）'
 '小时级幂等 upsert 现状表；消费侧按 last_seen 新鲜窗判在持'
 '（快照间隔内结算/赎回行自然老化出窗）。';

CREATE TABLE IF NOT EXISTS fin_recon_component(
    id           bigserial   PRIMARY KEY,
    ts           timestamptz NOT NULL DEFAULT now(),
    account_id   text        NOT NULL,
    venue        text        NOT NULL,
    ccy          text        NOT NULL,
    venue_total  numeric     NOT NULL,          -- venue 实读合计（活钱+锁仓）
    venue_locked numeric     NOT NULL,          -- venue 侧锁仓分量（dcd 在持名义等）
    ledger_total numeric     NOT NULL,          -- 账本净额合计（现金流+组件归户）
    ledger_locked numeric    NOT NULL,          -- 账本侧锁仓分量（dcd 基线等）
    cash_diff    numeric     NOT NULL,          -- 活钱差=(eq-vLocked)-(net-lLocked)
    locked_diff  numeric     NOT NULL,          -- 锁仓差=vLocked-lLocked
    exempt       numeric     NOT NULL,
    diff_qty     numeric,                       -- 非本位键币量差（本位键 NULL）
    diff_usd     numeric     NOT NULL,
    dominant     text        NOT NULL          -- cash|locked|balanced 主导分量
        CHECK (dominant IN ('cash','locked','balanced'))
);
COMMENT ON TABLE fin_recon_component IS
 'O-60940 对拍差额成分行——over 闸触发落账：活钱差/锁仓漏计/真差'
 '三分可机读分解（cash_diff+locked_diff=总差恒等）；dominant=|分量|'
 '大者定性，balanced=两侧均衡（真差/复合嫌疑归唤知分诊）。';
CREATE INDEX IF NOT EXISTS fin_recon_component_acct_ts
    ON fin_recon_component(account_id, ccy, ts DESC);

INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_locked_snap', false,
   'cmd/core fundsave.go snapLockedPositions 小时级快照写径；唤知/审计 SELECT 直查（锁仓口径证据底座）',
   '终态=现状表——PK upsert 覆写行集有界（venue×scope×ccy×source×ref_id 锁仓部位枚举）；单号结算/赎回后行龄=last_seen 陈旧出新鲜窗'),
  ('fin_recon_component', true,
   'internal/ledger alertLedgerDiff over 闸落账；唤知/审计 SELECT 直查（canonical伴生量表 dominant 分布读径）',
   'append-only 快照——行率=对拍 over 频次（告警驱动低频）；成分分解证据留存，量面由 retention 域同拍治理')
ON CONFLICT (surface) DO NOTHING;
