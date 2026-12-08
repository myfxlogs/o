-- fin_0367_transit_intent_evidence.sql —— 工单O-81783：Earn 赎回异步部分到账
-- intent 闭环证据列。fin_venue_bill 的 type75/76/130/131 是 venue 原生
-- 凭据；净持仓镜像在 earn→funding→trading→funding 循环链中会互抵成双零，
-- 不能作为唯一结清证据。evidence 记已归因 bill id，last_evidence_at 记
-- 部分到账推进时点，partial 态按 venue 凭据追余量而非 15min 一刀切。
ALTER TABLE fin_transit_intent
    ADD COLUMN IF NOT EXISTS evidence jsonb NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS last_evidence_at timestamptz;

CREATE INDEX IF NOT EXISTS fin_transit_intent_partial_idx
    ON fin_transit_intent (state, deadline) WHERE state IN ('open','partial');

UPDATE fin_surface_lifecycle
SET terminal_path='双侧结清→state=closed；零证据到期或 partial 证据停滞→state=stuck+escalated 升件留痕'
WHERE surface='fin_transit_intent';
