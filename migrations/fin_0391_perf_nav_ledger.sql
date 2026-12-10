-- fin_0391_perf_nav_ledger.sql —— O-99995 performance NAV ledger /
--   unitization 根修（业主 2026-12-10 确认业绩 epoch=2026-12-10 00:00Z；
--   参照 OKX/Binance 官方口径 nav_design_exchange_reference_v2——
--   账户权益点值/机器 ledger NAV ≠ 基金业绩，三分层禁止混用）。
--
--   病灶：现有面只有总资产点值（md_equity_curve/机器 ledger NAV），
--   无份额净值——owner 入金/出金直接污染收益率；日拍 now() 非
--   deterministic strike；资产/负债混腿（Binance partner payable
--   负归属腿实证污染）；scope 缺失（O-99980 SSOT 前置，本迁移只立
--   面——scope_state 以值域承载，消费接线等 SSOT）。
--
--   面结构（设计文档 §4 钉死列集+spec 验收扩展）：
--   ①fin_perf_nav_strike——每日 official NAV strike 一行
--     （PK nav_date 幂等；state=official|shadow|rejected_incomplete；
--     rejected_incomplete=缺 active 必需腿不写 official 值
--     ——value 列 NULL+missing_legs jsonb 审计，禁止半腿静默成账）；
--   ②fin_perf_nav_input——输入明细腿（asset/liability 分向量，
--     scope_state 四态值域，valuation_model/confidence/net_group
--     承载 DCD notional_shadow 与对冲组净额去重）；
--   ③fin_perf_nav_flow——资金流份额化（subscription/redemption/
--     owner_intervention_adjustment；dedupe_key 幂等，NULL 不撞）；
--   ④fin_perf_nav_attribution——每日归因八段（wealth_pnl/
--     price_effect/quantity_flow/realized_income/fees/funding/
--     unattributed_residual/owner_intervention——残差最后落）。
--
--   numeric(38,18) 全面——验收⑦ numeric/decimal 禁 float 权威入库。
--   三分层指标列（risk_adjusted_equity/deployed_capital/
--   unresolved_valuation）NULL=显式缺（占位必须显式缺——OKX adjEq
--   只属风险口径不得冒充 performance NAV）。
--
--   epoch 播种：业主口径 units=12354.28890000 / nav_per_unit=
--   1.00000000 / total=12354.2889 shadow（正式确认待 valuation
--   confidence——state='shadow' 非 official）；初始资金流记
--   subscription@1.0 份额发行留痕。

CREATE TABLE IF NOT EXISTS fin_perf_nav_strike (
	nav_date                 date PRIMARY KEY,
	strike_ts                timestamptz NOT NULL,
	scope_version            text NOT NULL DEFAULT '',
	enumeration_basis        text NOT NULL DEFAULT '',
	total_assets_usd         numeric(38,18),
	total_liabilities_usd    numeric(38,18),
	total_net_assets_usd     numeric(38,18),
	units_outstanding        numeric(38,18) NOT NULL,
	nav_per_unit             numeric(38,18),
	state                    text NOT NULL
		CHECK (state IN ('official','shadow','rejected_incomplete')),
	valuation_confidence     text NOT NULL DEFAULT '',
	unresolved_items         jsonb NOT NULL DEFAULT '[]'::jsonb,
	risk_adjusted_equity_usd numeric(38,18),
	deployed_capital_usd     numeric(38,18),
	owner_total_capital_base_usd       numeric(38,18),
	managed_deployable_capital_base_usd numeric(38,18),
	unresolved_valuation_usd numeric(38,18),
	missing_legs             jsonb NOT NULL DEFAULT '[]'::jsonb,
	input_snapshot_hash      text NOT NULL DEFAULT '',
	created_at               timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE fin_perf_nav_strike IS
	'O-99995 official performance NAV strike（每日 UTC 00:00 钉死 strike_ts；state=rejected_incomplete=缺active必需腿/枚举依据非venue_direct不写official值——value列NULL+missing_legs审计；intraday只写shadow面不得写official；enumeration_basis=输入枚举权威声明 venue_direct唯一合法official基——ledger盲区链双向失真实证禁复用；owner_total/managed_deployable_capital_base=资本口径分列——residual_nondeployable·illiquid_or_dust 腿计owner_total不进deployable，禁一数兼任冲突口径 COS#102063）';

CREATE TABLE IF NOT EXISTS fin_perf_nav_input (
	id                  bigserial PRIMARY KEY,
	nav_date            date NOT NULL,
	venue               text NOT NULL,
	account_id          text NOT NULL DEFAULT '',
	asset               text NOT NULL,
	asset_qty           numeric(38,18) NOT NULL DEFAULT 0,
	liability_qty       numeric(38,18) NOT NULL DEFAULT 0,
	price_usd           numeric(38,18),
	asset_value_usd     numeric(38,18) NOT NULL DEFAULT 0,
	liability_value_usd numeric(38,18) NOT NULL DEFAULT 0,
	source_type         text NOT NULL,
	source_ts           timestamptz,
	pre_epoch_exists    boolean,
	scope_state         text NOT NULL
		CHECK (scope_state IN ('active','retired','excluded','pending')),
	valuation_model     text NOT NULL DEFAULT '',
	confidence          text NOT NULL DEFAULT '',
	net_group           text NOT NULL DEFAULT '',
	net_role            text NOT NULL DEFAULT 'standalone'
		CHECK (net_role IN ('aggregate','component','standalone')),
	counted             boolean NOT NULL DEFAULT true,
	capital_class       text NOT NULL DEFAULT 'deployable'
		CHECK (capital_class IN ('deployable','residual_nondeployable','illiquid_or_dust')),
	evidence_ref        text NOT NULL DEFAULT '',
	created_at          timestamptz NOT NULL DEFAULT now(),
	UNIQUE (nav_date, venue, account_id, asset, source_type)
);
COMMENT ON TABLE fin_perf_nav_input IS
	'O-99995 NAV 输入明细腿——asset/liability 分向量（负债不伪装负资产）；scope_state=active计入/retired·excluded·pending只列示不计；net_group+net_role 承载 DCD 对冲组去重（aggregate 在则 component counted=false 明细留痕不计费）；pre_epoch_exists=epoch 前已存在三态声明（NULL=未知——residual bridge 判读锚，读时点不得反推）；capital_class=资本归属分类 deployable默认/residual_nondeployable·illiquid_or_dust 计owner_total不进managed_deployable（COS#102063 分列裁定）';
CREATE INDEX IF NOT EXISTS fin_perf_nav_input_date_i ON fin_perf_nav_input (nav_date);

CREATE TABLE IF NOT EXISTS fin_perf_nav_flow (
	id                     bigserial PRIMARY KEY,
	flow_ts                timestamptz NOT NULL,
	nav_date               date NOT NULL,
	flow_type              text NOT NULL
		CHECK (flow_type IN ('subscription','redemption','owner_intervention_adjustment')),
	amount_usd             numeric(38,18) NOT NULL,
	units_delta            numeric(38,18) NOT NULL,
	pre_flow_nav_per_unit  numeric(38,18) NOT NULL,
	nav_per_unit_used      numeric(38,18) NOT NULL,
	dedupe_key             text,
	evidence_ref           text NOT NULL DEFAULT '',
	created_at             timestamptz NOT NULL DEFAULT now(),
	UNIQUE (dedupe_key)
);
COMMENT ON TABLE fin_perf_nav_flow IS
	'O-99995 资金流份额化——subscription=amount/pre_flow_nav_per_unit 发份额、redemption=units×pre_flow_nav_per_unit 兑付；owner 入金/出金不直接污染收益率；owner_intervention_adjustment 另标供 machine edge 归因剔除；dedupe_key NULL 不撞唯一';
CREATE INDEX IF NOT EXISTS fin_perf_nav_flow_date_i ON fin_perf_nav_flow (nav_date);

CREATE TABLE IF NOT EXISTS fin_perf_nav_attribution (
	nav_date               date PRIMARY KEY,
	wealth_pnl             numeric(38,18),
	price_effect_estimate  numeric(38,18),
	quantity_flow_effect   numeric(38,18),
	realized_income        numeric(38,18),
	fees                   numeric(38,18),
	funding                numeric(38,18),
	unattributed_residual  numeric(38,18),
	owner_intervention     numeric(38,18),
	created_at             timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE fin_perf_nav_attribution IS
	'O-99995 每日业绩归因八段——残差最后落（unattributed_residual=wealth_pnl−已知分量合计）；owner_intervention 单列供 machine edge 归因剔除；SATS 对冲组按 net_group 聚合防双侧误判';

-- epoch 播种（业主 2026-12-10 口径——shadow 态待正式确认；幂等双插）。
INSERT INTO fin_perf_nav_strike
	(nav_date, strike_ts, scope_version,
	 total_assets_usd, total_liabilities_usd, total_net_assets_usd,
	 units_outstanding, nav_per_unit, state, valuation_confidence,
	 input_snapshot_hash)
VALUES
	('2026-12-10', '2026-12-10 00:00:00+00', 'epoch-seed-v1',
	 12354.2889, 0, 12354.2889,
	 12354.28890000, 1.00000000, 'shadow', 'shadow_pending_owner_confirm',
	 'epoch_seed_owner_directive_2026-12-10')
ON CONFLICT (nav_date) DO NOTHING;

INSERT INTO fin_perf_nav_flow
	(flow_ts, nav_date, flow_type, amount_usd, units_delta,
	 pre_flow_nav_per_unit, nav_per_unit_used, evidence_ref)
VALUES
	('2026-12-10 00:00:00+00', '2026-12-10', 'subscription',
	 12354.2889, 12354.2889, 1.00000000, 1.00000000,
	 'epoch_seed_owner_directive_2026-12-10')
ON CONFLICT DO NOTHING;

-- 授权：o_fin_ro 读权同 fin_0381/fin_0300 宣告面判例（角色存在才授；
-- 写面=o-core owner 径不另授）。
DO $$
BEGIN
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
		EXECUTE 'GRANT SELECT ON fin_perf_nav_strike TO o_fin_ro';
		EXECUTE 'GRANT SELECT ON fin_perf_nav_input TO o_fin_ro';
		EXECUTE 'GRANT SELECT ON fin_perf_nav_flow TO o_fin_ro';
		EXECUTE 'GRANT SELECT ON fin_perf_nav_attribution TO o_fin_ro';
	END IF;
END $$;
