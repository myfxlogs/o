-- depends_on: fin_0351_directive_gate.sql
-- fin_0352_manual_recon.sql —— O-70340 外部手动操作自动 reconcile 环：
--   病灶=业主 venue 侧手动操作（红线区操作权在业主）是常态一等输入——
--   venue 流水有一等记录（OKX /account/bills→fin_venue_bill、MT5
--   OrderHistory deal→fin_cashflow mt5_deal、OKX 册外仓→
--   fin_external_position、MT5 手动仓→fin_venue_position）但系统对
--   「账实差=外部手动操作」无消化环：ledger_diff 正确报差后升件挂账
--   等外席人肉归因（实证#75723 $758.13——bills ingest 19s 后已自动
--   簿记 trade_pnl+fee，差额数值早闭合，信号却挂 17h+ 无人销案）。
--   internal/ledger manualReconSweep 归因判定账——每次评估一行
--   append-only（pending→attributed/escalated 推进留痕不改写）：
--   ①attributed=高置信唯一映射（单账户单类流和≈符号差）→同拍落
--     ops_event 记事行引「升件#id」销案（deskOrphanResolve 先例形——
--     处置为 sem_matrix 闸事件探测席不在白名单，记事=合法自账形）；
--   ②escalated=歧义/额不配/非本位键/超时——禁强行归因（假账比不补
--     更糟=fail-safe 方向），升件留外席/唤知审；
--   ③pending=证据未至（bills ingest 滞后域内）——候下拍重评。
--   evidence=机读归因素材 {flows[],positions[],unbooked[]}——bill_id/
--   deal 票/仓 id 全量可溯（spec③簿记契形：归因证据随行不丢）。
CREATE TABLE IF NOT EXISTS fin_manual_recon (
    id          bigserial PRIMARY KEY,
    esc_id      bigint      NOT NULL,          -- ops_event.id 升件锚（销案引证对象）
    venue       text        NOT NULL,
    ccy         text        NOT NULL,
    account_id  text,                          -- 归因命中账户（attributed 必填；余=NULL）
    diff_usd    numeric,                       -- 升件机读差额 USD（无价/非本位=NULL）
    diff_qty    numeric,                       -- 非本位键币量差（本位键 NULL）
    signed_diff numeric,                       -- venue−ledger 符号差（归因方向判据）
    kind        text        NOT NULL           -- manual_close|manual_open|transfer|mixed|unknown
        CHECK (kind IN ('manual_close','manual_open','transfer','mixed','unknown')),
    verdict     text        NOT NULL           -- pending|attributed|escalated
        CHECK (verdict IN ('pending','attributed','escalated')),
    evidence    jsonb       NOT NULL DEFAULT '[]'::jsonb, -- {flows,positions,unbooked} 归因素材
    sig         text        NOT NULL DEFAULT '',         -- 证据签名（flows/positions id 集——同签不重复落行）
    note        text,
    created_at  timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE fin_manual_recon IS
 'O-70340 外部手动操作归因判定账——ledger_diff 升件→venue 流水归因'
 '（手动平仓/开仓/出入金/未知）→置信分级→attributed 自动销案/'
 'escalated 留审；append-only 每评估一行，evidence 载 bill_id/deal'
 '票/仓 id 全链可溯。';
COMMENT ON COLUMN fin_manual_recon.signed_diff IS
 'venue−ledger 符号差（升件 note 机读段解析）——流和符号匹配判据，'
 '方向错配=不归因（fail-safe）。';
CREATE INDEX IF NOT EXISTS fin_manual_recon_esc_idx
    ON fin_manual_recon(esc_id, id DESC);
CREATE INDEX IF NOT EXISTS fin_manual_recon_acct_ts
    ON fin_manual_recon(account_id, created_at DESC) WHERE account_id IS NOT NULL;

INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_manual_recon', true,
   'internal/ledger manualReconSweep scan 尾段归因评估写径；唤知/审计 SELECT 直查（归因判定史）',
   'append-only 判定账——行率=未销对账升件×评估拍（低频）；esc 销案后行留痕不删=归因审计面')
ON CONFLICT (surface) DO NOTHING;
