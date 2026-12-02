-- fin_0306_transit_intent.sql —— 工单#53707-R4 在途逐笔 intent 闭环表：
--   验收打回 sha=4dbf4869b（审计席 2026-12-02——正侧预算覆盖=bounded
--   corruption：trading 噪声 +3 被 earn 负侧消耗开正侧预算误盖成账）。
--   R4 根修形态=源侧临时抑制投影（不改 fin_cashflow）+逐笔 intent 态机：
--   fin_risk_decision.id 为键的在途划转证据——登记→源侧负差抑制→
--   目的侧守恒配对/完成证据结清→到期未结清升件。acct_transfer 永不
--   复用作状态机（spec 钦定）。
--
-- 列语义：
--   decision_id  fin_risk_decision.id（Earn 链逐笔键——DCD ordId 链
--               缺 src/dst 字段 fail-closed 不登记=证不明不启用覆盖）；
--   src_acct/dst_acct  账户粒度 account_id（fin_account 注册表解析——
--               源=负差户/目的=正差户，登记时物化防读面漂移）；
--   initiated_at=decision 业务时（非入库 ts——业务龄口径）；
--   deadline=initiated_at+op 窗（earn 族 15min=redeemInFlightWin 同语义）；
--   src_settled/dst_settled  已结清额（守恒配对腿/完成证据腿按笔归因
--               累计——两侧各 ≥amt−tol=closed；禁止跨 intent 互借）；
--   state  open→closed|stuck（stuck=到期未结清已升件终态留痕）；
--   escalated  stuck 升件已发标记（防重升——escpost dedup 之外的硬闸）。
CREATE TABLE IF NOT EXISTS fin_transit_intent (
    id             bigserial PRIMARY KEY,
    decision_id    bigint       NOT NULL UNIQUE,
    op             text         NOT NULL,
    venue          text         NOT NULL,
    ccy            text         NOT NULL,
    amt            double precision NOT NULL,
    src_acct       text         NOT NULL,
    dst_acct       text         NOT NULL,
    initiated_at   timestamptz  NOT NULL,
    deadline       timestamptz  NOT NULL,
    src_settled    double precision NOT NULL DEFAULT 0,
    dst_settled    double precision NOT NULL DEFAULT 0,
    state          text         NOT NULL DEFAULT 'open',
    completion_ref text,
    escalated      boolean      NOT NULL DEFAULT false,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at     timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS fin_transit_intent_open_idx
    ON fin_transit_intent (state, deadline) WHERE state='open';

-- 积面册登记（surface-lifecycle 闸——行随每笔 transfer intent 积累，
-- 终态=closed/stuck 双翻位径）。
INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_transit_intent', true, 'ledger mirrorBucketTransfers/transitIntentBeat',
   '双侧结清→state=closed；到期未结清→state=stuck+escalated 升件留痕')
ON CONFLICT (surface) DO NOTHING;

-- 法证读面（o_fin_ro 对拍/审计回放可读——写权归迁移属主=o-core DB_DSN
-- 同角色，角色缺席测试库跳过不炸 fin_0173/fin_0256 同径先例）。
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
        EXECUTE 'GRANT SELECT ON fin_transit_intent TO o_fin_ro';
    END IF;
END $$;
