-- depends_on: fin_0258_account_dim.sql
-- fin_0391_capital_scope.sql —— O-99980 资本范围 canonical SSOT 根修。
-- 实证（2026-12-10 业主裁定+生产对拍）：fin_account 载 exness:3001157
-- state=active 而 fin_venue_roster 仅 exness login=3838298 disabled——
-- 资本范围无单一权威，NAV/业绩/对账各自隐式解释致 Exness 腿静默
-- 漏计+Binance 负归属腿（BTC=-0.0687154467）污染机器 NAV。修法=
-- fin_capital_scope 机读 SSOT：lifecycle_state/capital_role/
-- decision_role/include_in_* 钉死每 scope 资本语义，
-- fin_account/fin_venue_roster 降为 operational metadata。
-- 播种=业主 2026-12-10 口径（含 CTO 补正 Binance=excluded）：
--   OKX=o_capital active；XM(xmglobal)=o_capital active；
--   Exness=retired/excluded；TRON/CMC=owner_operated observe_only；
--   Binance=excluded（暂时不参与——纳入须业主书面通知）；
--   frozen legacy/sim 未归属残余=excluded/legacy（待业主归属裁定）。

CREATE TABLE IF NOT EXISTS fin_capital_scope (
    scope_id        text PRIMARY KEY,
    venue           text NOT NULL,
    account_id      text NOT NULL DEFAULT '',
    login           text NOT NULL DEFAULT '',
    lifecycle_state text NOT NULL CHECK (lifecycle_state IN ('active','retired','excluded','pending')),
    capital_role    text NOT NULL CHECK (capital_role IN ('o_capital','owner_operated','legacy','pending_decision')),
    decision_role   text NOT NULL CHECK (decision_role IN ('trade_allowed','observe_only','no_decision')),
    include_in_nav                boolean NOT NULL,
    include_in_performance        boolean NOT NULL,
    include_in_deployable_capital boolean NOT NULL,
    effective_from  timestamptz NOT NULL DEFAULT now(),
    effective_to    timestamptz,
    retired_at      timestamptz,
    source          text NOT NULL,
    evidence_ref    text NOT NULL DEFAULT '',
    note            text NOT NULL DEFAULT '',
    updated_by      text NOT NULL DEFAULT '',
    updated_at      timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE fin_capital_scope IS '资本范围 canonical SSOT（O-99980——venue/account 级生命周期+资本角色+计入面机读权威；fin_account/fin_venue_roster 降 operational metadata 不再作资本范围判据）';
COMMENT ON COLUMN fin_capital_scope.scope_id IS 'scope 键=fin_account.account_id（venue:account 粒度）或 venue:<v>（无账户行的场外 scope 如 tron/cmc 链上/托管面）';
COMMENT ON COLUMN fin_capital_scope.lifecycle_state IS 'active|retired|excluded|pending——退役是一等事件非字符串约定';
COMMENT ON COLUMN fin_capital_scope.capital_role IS 'o_capital|owner_operated|legacy|pending_decision——业主口径角色';
COMMENT ON COLUMN fin_capital_scope.decision_role IS 'trade_allowed|observe_only|no_decision——决策权属';
COMMENT ON COLUMN fin_capital_scope.include_in_deployable_capital IS 'scope 级资本资格开关（CTO 2026-12-10 接口裁定）——true 仅表本 scope 资产可进入可部署资本评估候选集，不得解释为 scope 内全资产 deployable；official managed deployable=本列 ∧ O-99995 asset 级 capital_class 相交后才成立';

CREATE INDEX IF NOT EXISTS fin_capital_scope_venue ON fin_capital_scope(venue, lifecycle_state);

INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_capital_scope', true, 'capscope.Load/Snapshot+moneyRows/cockpit/report消费+scopeAuditBeat探针+capscope.Retire退役径', 'lifecycle_state 翻 retired/excluded 终态——行不删只翻态（退役=一等事件,历史审计保留）')
ON CONFLICT (surface) DO NOTHING;

-- 播种：业主 2026-12-10 口径（source=owner_directive 一票钉死——
-- ON CONFLICT 不覆写既有行，重放幂等）。
INSERT INTO fin_capital_scope
    (scope_id, venue, account_id, login, lifecycle_state, capital_role, decision_role,
     include_in_nav, include_in_performance, include_in_deployable_capital,
     effective_to, retired_at, source, evidence_ref, note, updated_by)
VALUES
  -- OKX 四活跃子户=o_capital active
  ('okx:trading','okx','okx:trading','','active','o_capital','trade_allowed',true,true,true,NULL,NULL,'owner_directive','业主2026-12-10资本口径','OKX交易户=O资本','O-99980'),
  ('okx:funding','okx','okx:funding','','active','o_capital','trade_allowed',true,true,true,NULL,NULL,'owner_directive','业主2026-12-10资本口径','OKX资金户=O资本','O-99980'),
  ('okx:earn','okx','okx:earn','','active','o_capital','trade_allowed',true,true,true,NULL,NULL,'owner_directive','业主2026-12-10资本口径','OKX Earn理财=O资本','O-99980'),
  ('okx:dcd','okx','okx:dcd','','active','o_capital','trade_allowed',true,true,true,NULL,NULL,'owner_directive','业主2026-12-10资本口径','OKX DCD期权=O资本','O-99980'),
  -- XM=活跃 CFD o_capital
  ('xmglobal:110660304','xmglobal','xmglobal:110660304','110660304','active','o_capital','trade_allowed',true,true,true,NULL,NULL,'owner_directive','业主2026-12-10资本口径','XM活跃CFD户=O资本','O-99980'),
  -- Exness=业主裁定退役——资本面剔除（fin_account operational 保持
  -- active 不动：归户/活跃集语义不归本票，封户走 Retire 操作员径）
  ('exness:3001157','exness','exness:3001157','3001157','retired','o_capital','no_decision',false,false,false,now(),now(),'owner_directive','业主2026-12-10 Exness退役裁定','Exness已退役——历史审计保留,活资本剔除,残余权益待处理','O-99980'),
  -- Binance=excluded（暂时不参与——负归属腿不得进 capital/performance,纳入须书面通知）
  ('binance:main','binance','binance:main','','excluded','pending_decision','no_decision',false,false,false,NULL,NULL,'owner_directive','业主2026-12-10补正 Binance=excluded','Binance现货暂时不参与——负归属腿过滤验收锚','O-99980'),
  ('binance:earn','binance','binance:earn','','excluded','pending_decision','no_decision',false,false,false,NULL,NULL,'owner_directive','业主2026-12-10补正 Binance=excluded','Binance Earn活期同 excluded','O-99980'),
  -- TRON/CMC=owner_operated observe_only——只计账不进 O performance/可部署资本
  ('venue:tron','tron','','','active','owner_operated','observe_only',true,false,false,NULL,NULL,'owner_directive','业主2026-12-10资本口径','TRON=业主运营观察面——计账不进业绩','O-99980'),
  ('venue:cmc','cmc','','','active','owner_operated','observe_only',true,false,false,NULL,NULL,'owner_directive','业主2026-12-10资本口径','CMC=业主运营观察面——计账不进业绩','O-99980'),
  -- frozen legacy/sim 未归属残余=excluded/legacy（待业主归属裁定——不静默计入）
  ('okx:legacy','okx','okx:legacy','','excluded','legacy','no_decision',false,false,false,NULL,NULL,'owner_directive','O-99980 SSOT 播种','OKX未归属冻结残余——待归属裁定','O-99980'),
  ('exness:legacy','exness','exness:legacy','','excluded','legacy','no_decision',false,false,false,NULL,NULL,'owner_directive','O-99980 SSOT 播种','Exness未归属冻结残余——待归属裁定','O-99980'),
  ('xmglobal:legacy','xmglobal','xmglobal:legacy','','excluded','legacy','no_decision',false,false,false,NULL,NULL,'owner_directive','O-99980 SSOT 播种','XM未归属冻结残余——待归属裁定','O-99980'),
  ('binance:legacy','binance','binance:legacy','','excluded','legacy','no_decision',false,false,false,NULL,NULL,'owner_directive','O-99980 SSOT 播种','Binance未归属冻结残余——待归属裁定','O-99980'),
  ('sim:legacy','sim','sim:legacy','','excluded','legacy','no_decision',false,false,false,NULL,NULL,'owner_directive','O-99980 SSOT 播种','sim演习域残余——不进资本','O-99980'),
  ('tron:legacy','tron','tron:legacy','','excluded','legacy','no_decision',false,false,false,NULL,NULL,'owner_directive','O-99980 SSOT 播种','tron未归属冻结残余——待归属裁定','O-99980')
ON CONFLICT (scope_id) DO NOTHING;

-- operational metadata 不回写：fin_account.state 保持 operational
-- 真值（active/disabled=归户触发器+FundCcy/recon 活跃集判据）——
-- 资本退役≠账户归属改道；账户封闭走 capscope.Retire 操作员径
-- （零引用核+roster 联动+审计），禁迁移静默代办（landpipe verify
-- 实证：closed 使 exness 归户落 legacy+活跃集掉册=6 测红）。
