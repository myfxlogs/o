-- fin_0284 O-47514 binance venue 最小面——①fin_account 注册 binance:main
--   活跃户（账户粒度真源——fin_cashflow account_id 触发器/对拍/NAV 三面
--   同消费；venue='binance' 非 okx 域走注册表唯一活跃 main 径）。
--   ②fin_partner_payable 合伙人应付台账（业主钦定口径：f2pool 全额打款
--   落业主币安地址、业主私下分 2/3 给合伙人——应付=累计 2/3−已付，
--   accrue/settle 双向行可 reconcile；amount 有符号 BTC 本位）。
--   注记-only=spec 拒收——本表=可查记录本体非散文。
INSERT INTO fin_account(account_id,venue,account_no,alias,ccy,sub_type,state) VALUES
  ('binance:main',   'binance', '', 'Binance现货', 'BTC', 'main', 'active'),
  ('binance:legacy', 'binance', '', 'Binance未归属','BTC', 'main', 'frozen')
ON CONFLICT (account_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS fin_partner_payable (
    id           bigserial PRIMARY KEY,
    venue        text NOT NULL,
    ccy          text NOT NULL,
    kind         text NOT NULL CHECK (kind IN ('accrue','settle')),
    amount       numeric NOT NULL,          -- 有符号本位额：accrue=+2/3 份额, settle=−已付
    full_amount  numeric,                    -- accrue 行=入金全额（对账锚）
    share        text,                       -- 份额率注记 '1/3'（业主份额——2/3=应付）
    pool         text,                       -- 来源池 'f2pool'（业主钦定口径）
    ref          text NOT NULL,              -- 入账 txid/出金 id——幂等域 UNIQUE
    occurred_at  timestamptz NOT NULL,
    ts           timestamptz NOT NULL DEFAULT now(),
    UNIQUE (venue, ccy, kind, ref)
);
COMMENT ON TABLE fin_partner_payable IS '合伙人应付台账（O-47514——业主分成负债：应付=SUM(amount) 按 venue×ccy；accrue=入金 2/3 计提, settle=出金核销；NAV 归属=全额余额−应付）';
COMMENT ON COLUMN fin_partner_payable.ref IS '来源引用——deposit txid（空则 hisrec 行 id）/withdraw id；UNIQUE(venue,ccy,kind,ref) 幂等锚';

INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_partner_payable', true, 'money_tree+recon', '人工裁/迁移退役——应付余额=SUM(amount) 对拍面')
ON CONFLICT (surface) DO NOTHING;
