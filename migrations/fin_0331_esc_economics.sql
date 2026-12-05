-- depends_on: fin_0329_dcd_funding_backfill.sql
-- fin_0331_esc_economics.sql —— 工单O-69200 升件经济学根修·件①解剖账+预算种子：
--   24h 升件 N=2955、复火率 98%、自处置率 1%（公地悲剧）——本迁移落：
--   ① fin_esc_anatomy 解剖快照表（类×源 7d 拆解：量/复火/未决/滞留龄，
--     预算初值的事实底座——tools/escanatomy 每日拍写）；
--   ② esc.budget.<class> 每日升件配额种子（超支=escpost 自动降观测）；
--   ③ esc.cooldown_seconds.<class> 复火冷却种子（同 class+scope 窗内
--     复火=escpost 自动并观测——复火率归零的机闸）；
--   ④ ops_esc_valence 再锚定：venue_inst_newclass 80→55——O-60810 设 80
--     本意=研究席直送，但实径=dispatch_research.sh vcenclass 日闸按
--     esc_class 在场聚合唤起（不读 valence）；valence 80 的真实效果=
--     ops_esc_pending MAXV 恒≥80→dispatch.sh 直唤不等龄每拍必醒——
--     280 帧/7d 的名册事实帧把唤知打成复读机。55=噪底50之上 MID60
--     之下：pending 序仍可见、直送径不受影响、直唤带退出。

-- ── ① 解剖快照表 ─────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS fin_esc_anatomy (
    anatomy_date   date        NOT NULL,
    esc_class      text        NOT NULL,
    producer       text        NOT NULL,
    n_24h          integer     NOT NULL DEFAULT 0,
    n_7d           integer     NOT NULL DEFAULT 0,
    scopes_7d      integer     NOT NULL DEFAULT 0,
    pending_n      integer     NOT NULL DEFAULT 0,
    pend_age_med_h numeric     NOT NULL DEFAULT 0,
    budget_daily   integer,
    ts             timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (anatomy_date, esc_class, producer)
);
COMMENT ON TABLE fin_esc_anatomy IS
    '升件解剖快照（O-69200）——类×源日粒度：量/复火近似(scopes)/未决/滞留龄中位；'
    'producer=note 首词机读簇（mktstruct/instcensus/diff_brief/deploy_watch/'
    'land_queue/dispatch/newsguard/other）；消费面=tools/escanatomy 写+SELECT 直查';
CREATE INDEX IF NOT EXISTS fin_esc_anatomy_class ON fin_esc_anatomy(esc_class, anatomy_date);

INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_esc_anatomy', false, 'tools/escanatomy 日拍写径；唤知/审计 SELECT 直查（预算调参证据底座）',
   '终态=快照语义——同 (anatomy_date,class,producer) upsert 覆写，行数=类×源有界')
ON CONFLICT (surface) DO NOTHING;

-- ── ② 预算种子（7d 实测日均÷目标收敛——预算=熔断上限非目标值）──
--   值口径（app_config 无 note 列——取证注记在本迁移头注+fin_esc_anatomy）：
--   7d 实测：market_structure 432/日（esccompact 已兜 pending 但行量仍爆）、
--   venue_inst_newclass 40/日、market_structure_pos 10/日、对账 5/日、
--   断流 6/日。预算取「聚合后合理上界×2」余量，超支降观测不丢信息。
INSERT INTO app_config(key,value) VALUES
  ('esc.budget.market_structure',        '80'),
  ('esc.budget.venue_inst_newclass',     '12'),
  ('esc.budget.market_structure_pos',    '8'),
  ('esc.budget.对账',                    '12'),
  ('esc.budget.断流',                    '12'),
  ('esc.cooldown_seconds.market_structure',      '21600'),
  ('esc.cooldown_seconds.断流',                 '7200'),
  ('esc.cooldown_seconds.票桌孤儿',             '21600'),
  ('esc.cooldown_seconds.派发',                 '7200')
ON CONFLICT (key) DO NOTHING;

--   注：market_structure_pos 不配冷却键——持仓面 valence 85 离钱近，
--   同 inst 异 kind 复发是不同条件，冷却合并会降 crit 火力（spec 非
--   目标钦定）；其日预算 8 仍在=量级熔断保留。
--   注：对账不配冷却键——diff_brief 调用面 dedupWindow=24h 已覆盖
--   未销同 scope 抑幅，4h 冷却纯冗余；其日预算 12 仍在。
-- ── ③ valence 再锚定（见头注④）──────────────────────────────
UPDATE ops_esc_valence SET weight=55,
  note='venue 新品·新资产类——O-69200 再锚 80→55：直送径=dispatch_research vcenclass 日闸（按 esc_class 在场不读 valence），80 的真实效果=pending MAXV 恒≥80 直唤不等龄复读机'
WHERE esc_key='venue_inst_newclass';

-- 回滚备案（手工——迁移链不自动倒带）：
--   UPDATE ops_esc_valence SET weight=80 WHERE esc_key='venue_inst_newclass';
--   DELETE FROM app_config WHERE key LIKE 'esc.budget.%' OR key LIKE 'esc.cooldown_seconds.%';
--   DROP TABLE fin_esc_anatomy;
