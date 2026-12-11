-- depends_on: fin_0393_perf_nav_ledger.sql, fin_0009_execution.sql
-- fin_0401_asset_book.sql —— O-100015 资产处置章法机制面(a)：三分册机读家。
-- 法源=D-0050 资产处置章法v1（业主令2026-12-11，ops_event#104538）+
-- CTO路由三裁（册家=fin表非config；策略册派生优先于登记；处置册=默认兜底）。
--
--   ①fin_asset_book——人工登记册（strategic 业主声明式/strategy override/
--     disposal 显式登记）。strategic 必填 owner_order_ref（业主令锚）。
--   ②fin_asset_book_derived——策略仓册派生面 VIEW：live 策略持仓腿
--     （fin_position.closed_at IS NULL）自动入册，防手登漂移。
--   ③fin_asset_book_effective——消费面统一视图：人工行优先（override
--     语义），派生行仅在同 (venue,asset) 无人工行时补位。
--   处置册不落行——凡非USDT资产不在册=处置册（消费侧默认兜底）。

CREATE TABLE IF NOT EXISTS fin_asset_book (
    venue           text NOT NULL,
    account         text NOT NULL DEFAULT '',
    asset           text NOT NULL,
    book            text NOT NULL CHECK (book IN ('strategic','strategy','disposal')),
    declared_by     text NOT NULL,
    owner_order_ref text NOT NULL DEFAULT '',
    ts              timestamptz NOT NULL DEFAULT now(),
    evidence_ref    text NOT NULL DEFAULT '',
    note            text NOT NULL DEFAULT '',
    PRIMARY KEY (venue, account, asset),
    CHECK (book <> 'strategic' OR owner_order_ref <> '')
);
COMMENT ON TABLE fin_asset_book IS 'O-100015 资产三分册机读家·人工登记面——strategic=业主钦定永禁动（owner_order_ref必填）/strategy=人工override（常态走派生view）/disposal=显式处置登记；处置册默认兜底不落行。消费面=assetbook.Load/Resolve+fin_asset_book_effective view';
COMMENT ON COLUMN fin_asset_book.account IS '账户粒度（okx:trading/okx:funding 等 fin_capital_scope.account_id 形）；空串=venue级通配——解析时 (venue,account,asset) 精确命中优先于 venue 级行';
COMMENT ON COLUMN fin_asset_book.owner_order_ref IS 'strategic 册业主令锚（必填CHECK）——T-0080/PENGU 先例形；strategy/disposal 可空';

-- 策略仓册派生面：live 仓位腿→(venue,asset) 自动入册。
-- inst_id 解析：'<BASE>-<QUOTE>[-SWAP]' 首段=基资产（SATS-USDT-SWAP→SATS，
-- SATS-USDT→SATS 同形）；venue 取仓位腿 venue（fin_order_leg 无 account
-- 列——account 粒度派生面给 ''=venue级，人工行可再细分 override）。
CREATE OR REPLACE VIEW fin_asset_book_derived AS
SELECT DISTINCT l.venue, ''::text AS account,
       split_part(p.inst_id, '-', 1) AS asset,
       'strategy'::text AS book
FROM fin_position p
JOIN fin_execution e ON e.id = p.execution_id
JOIN fin_order_leg l ON l.execution_id = e.id
WHERE p.closed_at IS NULL
  AND p.inst_id <> ''
  AND split_part(p.inst_id, '-', 1) <> 'USDT';
COMMENT ON VIEW fin_asset_book_derived IS 'O-100015 策略仓册派生面——live fin_position 腿自动入册（防手登漂移，spec裁「派生优先于登记」）；venue 取腿 venue，account='' venue级';

-- 消费面统一视图：人工行全量 + 派生行（同 venue+asset 无人工行时补位）。
CREATE OR REPLACE VIEW fin_asset_book_effective AS
SELECT venue, account, asset, book, declared_by, owner_order_ref, ts, evidence_ref, note,
       'manual'::text AS src
FROM fin_asset_book
UNION ALL
SELECT d.venue, d.account, d.asset, d.book, 'derived', '', now(), '', '', 'derived'
FROM fin_asset_book_derived d
WHERE NOT EXISTS (
    SELECT 1 FROM fin_asset_book m
    WHERE m.venue = d.venue AND m.asset = d.asset
      AND (m.account = '' OR m.account = d.account));
COMMENT ON VIEW fin_asset_book_effective IS 'O-100015 三分册消费面——人工行(src=manual)优先，派生策略腿(src=derived)仅在无人工行时补位；查无此行=处置册兜底（默认，不落行）';

INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_asset_book', true, 'assetbook.Load/Resolve+disposal闸+disposalbeat简报+perfnav归因join', 'book 翻册=人工 UPDATE/新行覆盖（PK 同 venue+account+asset）——历史审计靠 ts+evidence_ref 留痕；strategic 永禁动由闸层执行非本表')
ON CONFLICT (surface) DO NOTHING;

-- 首批在册例（spec钦定）：PENGU/T-0080=战略册——业主豁免先例
-- （O-100010③尘埃核销案 PENGU funding 微尘业主明示不处置）。
-- venue 级行（account=''通配）——战略持仓按资产宣告不绑账户粒度。
INSERT INTO fin_asset_book
    (venue, account, asset, book, declared_by, owner_order_ref, evidence_ref, note)
VALUES
  ('okx', '', 'PENGU', 'strategic', 'owner_directive', 'T-0080',
   'ops_event#104538/D-0050', 'PENGU=业主钦定战略持仓——永禁动+打理义务（earn/yield 增强方向）；O-100010③核销豁免先例')
ON CONFLICT (venue, account, asset) DO NOTHING;
