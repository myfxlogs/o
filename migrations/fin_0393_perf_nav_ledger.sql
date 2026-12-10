-- fin_0393_perf_nav_ledger.sql —— O-99995 performance NAV ledger /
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
--     owner_intervention_adjustment；dedupe_key NOT NULL 非空
--     稳定唯一幂等——UNIQUE(NULL) 不冲突防重放双发）；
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
--   confidence——state='shadow' 非 official）。
--
--   ⑤fin_perf_nav_baseline——epoch/restatement 基准本金 append-
--   only 面（CTO 裁定：baseline 与 post-epoch flow 分模型——
--   12354.2889/12354.2889@1.0 是 shadow baseline 不是资金流，
--   不得写 fin_perf_nav_flow 冒充真实 subscription；shadow 不
--   得 UPDATE 成 official，正式确认/重述=插新行，当前 official
--   =最新 official 行；strike 显式引用 baseline_id，official
--   strike 不得引用 shadow baseline）。

CREATE TABLE IF NOT EXISTS fin_perf_nav_baseline (
	baseline_id          text PRIMARY KEY,
	nav_date             date NOT NULL,
	kind                 text NOT NULL
		CHECK (kind IN ('epoch','restatement')),
	status               text NOT NULL
		CHECK (status IN ('shadow','official')),
	capital_base_usd     numeric(38,18) NOT NULL,
	units_outstanding    numeric(38,18) NOT NULL,
	nav_per_unit         numeric(38,18) NOT NULL,
	restates_baseline_id text NOT NULL DEFAULT '',
	evidence             text NOT NULL DEFAULT '',
	created_at           timestamptz NOT NULL DEFAULT now(),
	-- A2（CTO ADDENDUM 裁定）库层闸：restatement 链必带回指
	-- （kind=restatement⇒restates_baseline_id 非空——重述无链
	-- =孤儿不可追）；official 必带 evidence（正式基准无证据
	-- 锚=不得落 official 态）。
	CONSTRAINT fin_perf_nav_baseline_chain_chk CHECK (
		kind <> 'restatement' OR btrim(restates_baseline_id) <> ''),
	CONSTRAINT fin_perf_nav_baseline_official_evidence_chk CHECK (
		status <> 'official' OR btrim(evidence) <> '')
);
COMMENT ON TABLE fin_perf_nav_baseline IS
	'O-99995 epoch/restatement 基准本金 append-only 面（CTO 裁定——capital_base=基准本金语义合法，区别于当期 owner_total_assets current 语义；baseline 与 post-epoch flow 分模型：发行/赎回只进 fin_perf_nav_flow 真流，baseline 行只在 epoch 确立或 restatement 重述时插入新行；shadow→official 禁 UPDATE 翻态=插新 official 行，当前 official=最新 official 行）';
CREATE INDEX IF NOT EXISTS fin_perf_nav_baseline_status_i
	ON fin_perf_nav_baseline (status, created_at DESC);

-- A2 append-only 触发器（CTO ADDENDUM 裁定——baseline/flow 库层
-- fail-closed：UPDATE/DELETE 一律拒；状态推进/重述=插新行，
-- 历史行永久留痕不可改写不可删）。
CREATE OR REPLACE FUNCTION fin_perf_nav_append_only_guard() RETURNS trigger AS $$
BEGIN
	RAISE EXCEPTION 'perf_nav %: append-only——% 禁 (key=%)',
		TG_TABLE_NAME, TG_OP,
		COALESCE(to_jsonb(OLD)->>'baseline_id', to_jsonb(OLD)->>'dedupe_key',
			to_jsonb(NEW)->>'baseline_id', to_jsonb(NEW)->>'dedupe_key', '?');
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS fin_perf_nav_baseline_append_only_trg ON fin_perf_nav_baseline;
CREATE TRIGGER fin_perf_nav_baseline_append_only_trg
	BEFORE UPDATE OR DELETE ON fin_perf_nav_baseline
	FOR EACH ROW EXECUTE FUNCTION fin_perf_nav_append_only_guard();
-- TRUNCATE=语句级不触发行级触发器——append-only 必须独立
-- 语句级闸（CTO 预审——TRUNCATE 可整表绕过 UPDATE/DELETE 闸）。
CREATE OR REPLACE FUNCTION fin_perf_nav_append_only_truncate_guard() RETURNS trigger AS $$
BEGIN
	RAISE EXCEPTION 'perf_nav %: append-only——TRUNCATE 禁', TG_TABLE_NAME;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS fin_perf_nav_baseline_truncate_trg ON fin_perf_nav_baseline;
CREATE TRIGGER fin_perf_nav_baseline_truncate_trg
	BEFORE TRUNCATE ON fin_perf_nav_baseline
	FOR EACH STATEMENT EXECUTE FUNCTION fin_perf_nav_append_only_truncate_guard();

CREATE TABLE IF NOT EXISTS fin_perf_nav_strike (
	nav_date                 date PRIMARY KEY,
	strike_ts                timestamptz NOT NULL,
	scope_version            text NOT NULL DEFAULT '',
	enumeration_basis        text NOT NULL DEFAULT '',
	baseline_id              text NOT NULL DEFAULT '',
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
	owner_total_assets_usd       numeric(38,18),
	managed_deployable_capital_usd numeric(38,18),
	unresolved_valuation_usd numeric(38,18),
	unresolved_accrued_income_usd numeric(38,18),
	unresolved_accrued_items  jsonb NOT NULL DEFAULT '[]'::jsonb,
	phantom_writeoffs         jsonb NOT NULL DEFAULT '[]'::jsonb,
	missing_legs             jsonb NOT NULL DEFAULT '[]'::jsonb,
	input_snapshot_hash      text NOT NULL DEFAULT '',
	-- official→official 重述证据锚（CTO 裁定②——重述行留痕；
	-- 空=首次写/非重述）。态机守卫见 fin_perf_nav_strike_guard。
	restrike_evidence        text NOT NULL DEFAULT '',
	created_at               timestamptz NOT NULL DEFAULT now()
);
-- strike 态机守卫（CTO 裁定②——schema 层 fail-closed 兜底，
-- writepath 事务内先判态再写为第一层）：
--   · OLD.state='official' 且 NEW.state<>'official' → 拒
--     （shadow/rejected_incomplete 禁覆写 official——strike+
--     input 原样不动）；
--   · OLD.state='official' 且 NEW.state='official' 且
--     NEW.restrike_evidence='' → 拒（official 重述须显式
--     restrike evidence）；
--   · 旧态非 official→任意态放行（正常推进）。
-- 幂等重放（同 input_snapshot_hash）由 writepath 在 UPDATE 前
-- 短路返回，不触发本守卫。
CREATE OR REPLACE FUNCTION fin_perf_nav_strike_guard() RETURNS trigger AS $$
BEGIN
	IF OLD.state = 'official' AND NEW.state <> 'official' THEN
		RAISE EXCEPTION 'perf_nav_strike: official 禁降级覆写为 % (nav_date=%)',
			NEW.state, OLD.nav_date;
	END IF;
	IF OLD.state = 'official' AND NEW.state = 'official'
		AND NEW.restrike_evidence = '' THEN
		RAISE EXCEPTION 'perf_nav_strike: official 重述须 restrike_evidence (nav_date=%)',
			OLD.nav_date;
	END IF;
	RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS fin_perf_nav_strike_guard_trg ON fin_perf_nav_strike;
CREATE TRIGGER fin_perf_nav_strike_guard_trg
	BEFORE UPDATE ON fin_perf_nav_strike
	FOR EACH ROW EXECUTE FUNCTION fin_perf_nav_strike_guard();

-- A2 strike DELETE 闸（CTO ADDENDUM 裁定——official strike 行
-- 禁删：official=已确认资本真值，删除=事实抹除；纠错径=
-- official→official 重述（restrike_evidence）非 DELETE。
-- shadow/rejected 行可删（未确认态清理合法）。
CREATE OR REPLACE FUNCTION fin_perf_nav_strike_no_delete() RETURNS trigger AS $$
BEGIN
	IF OLD.state = 'official' THEN
		RAISE EXCEPTION 'perf_nav_strike: official strike 禁 DELETE (nav_date=%)',
			OLD.nav_date;
	END IF;
	RETURN OLD;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS fin_perf_nav_strike_no_delete_trg ON fin_perf_nav_strike;
CREATE TRIGGER fin_perf_nav_strike_no_delete_trg
	BEFORE DELETE ON fin_perf_nav_strike
	FOR EACH ROW EXECUTE FUNCTION fin_perf_nav_strike_no_delete();

-- 八轮 FIX2③ strike TRUNCATE 闸——TRUNCATE=语句级不触发行级
-- 触发器，UPDATE/DELETE 行级闸管不到整表清空；strike=资本真值
-- 账 append-only 同律，BEFORE TRUNCATE FOR EACH STATEMENT 全态
-- 禁截（shadow/rejected 清理仍走 DELETE 行级闸——official 禁删
-- 已在上闸）。
DROP TRIGGER IF EXISTS fin_perf_nav_strike_truncate_trg ON fin_perf_nav_strike;
CREATE TRIGGER fin_perf_nav_strike_truncate_trg
	BEFORE TRUNCATE ON fin_perf_nav_strike
	FOR EACH STATEMENT EXECUTE FUNCTION fin_perf_nav_append_only_truncate_guard();
COMMENT ON TABLE fin_perf_nav_strike IS
	'O-99995 official performance NAV strike（每日 UTC 00:00 钉死 strike_ts；state=rejected_incomplete=缺active必需腿/枚举依据非venue_direct不写official值——value列NULL+missing_legs审计；intraday只写shadow面不得写official；enumeration_basis=输入枚举权威声明 venue_direct唯一合法official基——ledger盲区链双向失真实证禁复用；owner_total_assets_usd/managed_deployable_capital_usd=当期资本分层current语义分列（CTO术语红线：base词位钉死归epoch/restatement基准本金，禁当期净资产冒充_base）——residual_nondeployable·illiquid_or_dust 腿计owner_total不进deployable，managed=active∧scope开∧class=deployable三重相交，禁一数兼任冲突口径 COS#102063；unresolved_accrued_income=Earn应计重建失败额显式列（earnings=lifetime累计字段非未兑付余额，raw禁直加 COS#102094）；phantom_writeoffs=账本残差修账声明面（COS#102123定案 BTT/SHIB型：ledger残差精确等于2025 withdrawal raw fee同额=未簿费用缺腿非资产——修账=费用补簿+归零+bill证据链；FeeQty同额+FeeBillRef在案才成立否则rejected_incomplete；不列unresolved asset不虚增base不作资产核销）；restrike_evidence=official重述证据锚（CTO裁定②——同日official存在后shadow/rejected禁覆写，official→official重述须显式证据；schema触发器fin_perf_nav_strike_guard+writepath双层fail-closed，幂等重放同hash原样不动）';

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
	leg_key             text NOT NULL DEFAULT '',
	-- net_group 去重计数标志（非最终计入——CTO 裁定③：
	-- 最终计入=net_counted∧scope_state='active'，消费者
	-- 禁单凭本列误判 excluded/retired 腿计入 NAV）。
	net_counted         boolean NOT NULL DEFAULT true,
	capital_class       text NOT NULL DEFAULT 'deployable'
		CHECK (capital_class IN ('deployable','residual_nondeployable','illiquid_or_dust')),
	scope_deployable    boolean NOT NULL DEFAULT false,
	price_source        text NOT NULL DEFAULT '',
	post_epoch_flow     boolean,
	recon_note          text NOT NULL DEFAULT '',
	shadow_base_proven  boolean,
	earn_recon          jsonb,
	evidence_ref        text NOT NULL DEFAULT '',
	created_at          timestamptz NOT NULL DEFAULT now(),
	UNIQUE (nav_date, venue, account_id, asset, source_type, leg_key)
);
COMMENT ON TABLE fin_perf_nav_input IS
	'O-99995 NAV 输入明细腿——asset/liability 分向量（负债不伪装负资产）；scope_state=active计入/retired·excluded·pending只列示不计；net_group+net_role 承载 DCD 对冲组去重（aggregate 在则 component net_counted=false（dedup 落选）明细留痕不计费；最终计入=net_counted∧scope_state=''active''——net_counted 仅 dedup 标志非最终计入，消费者禁单凭本列误判 excluded/retired 腿计入 NAV）；leg_key=稳定可重放腿身份入唯一键（CTO 裁定——同 venue/account/asset/source_type 多腿仅靠本键区分：position_ref/ordId/product_id 源生键优先，无源生键用 cash/earn_principal/earn_accrual 语义键，禁随机值/evidence冒充，component/aggregate必填）；pre_epoch_exists=epoch 前已存在三态声明（NULL=未知——residual bridge 判读锚，读时点不得反推）；capital_class=资本归属分类 deployable默认/residual_nondeployable·illiquid_or_dust 计owner_total不进managed_deployable（COS#102063 分列裁定）；scope_deployable=fin_capital_scope.include_in_deployable_capital 解析值——managed_deployable=active∧scope开∧class=deployable 三重相交（CTO 裁定：scope 开关仅 scope 级资格非全资产可部署，零值=false fail-closed）；price_source/post_epoch_flow/recon_note=spec bridge 钉死逐行要素（估值源标识/epoch后流量三态 NULL=未核/ledger-native-rebase对拍结论——O-33206 rebase负腿=会计抹除非出金证据不得反证排除）；shadow_base_proven=腿级 shadow base 覆盖证据三态（NULL=未证明——CTO 裁定 asset 符号集仅粗筛不得作 InShadowBase 权威，无腿级证据 fail-closed，reason 分 asset_symbol_coarse_hit_leg_unproven vs 纯 residual absent）；earn_recon=Earn epoch 数量重建证据 jsonb（CN-014——lending-history 逐小时行推断：纯本金=inventory−Σ全部post-epoch行earnings含首行，首行应计单列accrued计一次走earn_accrual腿防双计，恒等式inventory=principal+accrued+post-first interest；结算周期语义非文档明文按行证据承载，禁 raw 累计 earnings 直加）';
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
	dedupe_key             text NOT NULL
		CHECK (btrim(dedupe_key) <> ''),
	evidence_ref           text NOT NULL DEFAULT '',
	created_at             timestamptz NOT NULL DEFAULT now(),
	UNIQUE (dedupe_key)
);
COMMENT ON TABLE fin_perf_nav_flow IS
	'O-99995 资金流份额化——subscription=amount/pre_flow_nav_per_unit 发份额、redemption=units×pre_flow_nav_per_unit 兑付；owner 入金/出金不直接污染收益率；owner_intervention_adjustment 另标供 machine edge 归因剔除；dedupe_key NOT NULL 非空稳定唯一（CTO 裁定——UNIQUE(NULL) 不冲突，同 subscription/redemption 重放可双发份额；owner_adjust 特殊路同不得留 NULL 后门，空白键 CHECK 拒）';
CREATE INDEX IF NOT EXISTS fin_perf_nav_flow_date_i ON fin_perf_nav_flow (nav_date);

-- A2 flow append-only（同 baseline 闸——资金流历史行永久留痕，
-- UPDATE/DELETE 一律拒；重放幂等走 dedupe_key ON CONFLICT）。
DROP TRIGGER IF EXISTS fin_perf_nav_flow_append_only_trg ON fin_perf_nav_flow;
CREATE TRIGGER fin_perf_nav_flow_append_only_trg
	BEFORE UPDATE OR DELETE ON fin_perf_nav_flow
	FOR EACH ROW EXECUTE FUNCTION fin_perf_nav_append_only_guard();
DROP TRIGGER IF EXISTS fin_perf_nav_flow_truncate_trg ON fin_perf_nav_flow;
CREATE TRIGGER fin_perf_nav_flow_truncate_trg
	BEFORE TRUNCATE ON fin_perf_nav_flow
	FOR EACH STATEMENT EXECUTE FUNCTION fin_perf_nav_append_only_truncate_guard();

CREATE TABLE IF NOT EXISTS fin_perf_nav_attribution (
	nav_date               date NOT NULL,
	dim_type               text NOT NULL DEFAULT 'portfolio',
	dim_key                text NOT NULL DEFAULT '',
	wealth_pnl             numeric(38,18),
	price_effect_estimate  numeric(38,18),
	quantity_flow_effect   numeric(38,18),
	realized_income        numeric(38,18),
	fees                   numeric(38,18),
	funding                numeric(38,18),
	unattributed_residual  numeric(38,18),
	owner_intervention     numeric(38,18),
	created_at             timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (nav_date, dim_type, dim_key),
	CONSTRAINT fin_perf_nav_attr_dim_chk CHECK (
		dim_type IN ('portfolio','strategy','risk_unit','net_group')
		AND (dim_type = 'portfolio' OR btrim(dim_key) <> ''))
);
COMMENT ON TABLE fin_perf_nav_attribution IS
	'O-99995 每日业绩归因八段——残差最后落（unattributed_residual=wealth_pnl−已知分量合计）；owner_intervention 单列供 machine edge 归因剔除；(nav_date,dim_type,dim_key) 维度键——portfolio/strategy/risk_unit/net_group，SATS 对冲组按 net_group 聚合防双侧误判';

-- epoch 播种（业主 2026-12-10 口径——baseline shadow 态待正式
-- 确认；幂等：baseline/strike ON CONFLICT DO NOTHING 重放不重复
-- 发行；无 flow 种子——baseline≠资金流 CTO 裁定）。
INSERT INTO fin_perf_nav_baseline
	(baseline_id, nav_date, kind, status, capital_base_usd,
	 units_outstanding, nav_per_unit, evidence)
VALUES
	('epoch:2026-12-10', '2026-12-10', 'epoch', 'shadow',
	 12354.2889, 12354.28890000, 1.00000000,
	 'owner_directive_2026-12-10')
ON CONFLICT (baseline_id) DO NOTHING;

INSERT INTO fin_perf_nav_strike
	(nav_date, strike_ts, scope_version, enumeration_basis, baseline_id,
	 total_assets_usd, total_liabilities_usd, total_net_assets_usd,
	 units_outstanding, nav_per_unit, state, valuation_confidence,
	 input_snapshot_hash)
VALUES
	('2026-12-10', '2026-12-10 00:00:00+00', 'epoch-seed-v1',
	 'owner_directive', 'epoch:2026-12-10',
	 12354.2889, 0, 12354.2889,
	 12354.28890000, 1.00000000, 'shadow', 'shadow_pending_owner_confirm',
	 'epoch_seed_owner_directive_2026-12-10')
ON CONFLICT (nav_date) DO NOTHING;

-- 授权：o_fin_ro 读权同 fin_0381/fin_0300 宣告面判例（角色存在才授；
-- 写面=o-core owner 径不另授）。
DO $$
BEGIN
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
		EXECUTE 'GRANT SELECT ON fin_perf_nav_baseline TO o_fin_ro';
		EXECUTE 'GRANT SELECT ON fin_perf_nav_strike TO o_fin_ro';
		EXECUTE 'GRANT SELECT ON fin_perf_nav_input TO o_fin_ro';
		EXECUTE 'GRANT SELECT ON fin_perf_nav_flow TO o_fin_ro';
		EXECUTE 'GRANT SELECT ON fin_perf_nav_attribution TO o_fin_ro';
	END IF;
END $$;

INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_perf_nav_baseline', true,
   'internal/ledger/perfnav baseline 写读；official NAV 消费面待 O-99980 scope SSOT 接线',
   'append-only——epoch/restatement 各插新行；shadow→official 禁 UPDATE 翻态；退役=基金纪元终结 DROP'),
  ('fin_perf_nav_strike', true,
   'internal/ledger/perfnav strike 日结写读；official NAV 消费面待 O-99980 scope SSOT 接线',
   'nav_date 主键 upsert+态机守卫——同hash幂等重放原样不动；official后shadow/rejected禁覆写、official重述须restrike_evidence（触发器+writepath双层）；退役=基金纪元终结 DROP'),
  ('fin_perf_nav_input', true,
   'strike 同迁移明细腿留痕；复盘/对账直读',
   '随 strike upsert 重写（nav_date+venue+account+asset 键集整删重插）；退役随 strike'),
  ('fin_perf_nav_flow', true,
   '资金流定价后落账；归因/份额 carry-forward 消费',
   'dedupe_key NOT NULL ON CONFLICT DO NOTHING——同流不双计、空键 CHECK 拒；历史流 append-only 永久留痕'),
  ('fin_perf_nav_attribution', true,
   '收益归因日结写读；复盘直读',
   'nav_date 主键 upsert——每日归因原地重算覆盖；退役随 strike')
ON CONFLICT (surface) DO NOTHING;
