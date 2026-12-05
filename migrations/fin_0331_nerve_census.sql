-- depends_on: fin_0329_dcd_funding_backfill.sql
-- fin_0331_nerve_census.sql —— O-69100 本体觉根修·普查账+登记册:
-- 业主令「这么多接口/神经/臂什么时候断了无人知道」——全神经枚举
-- 落 fin_nerve_census 快照行（末搏/拍距/沉默/死因A-E/crit/功能
-- 不变量三型模板），登记册=app_config ops.nerve_registry 机读
-- 期望（resident_units.txt 人读册的机读孪生——双向diff:登记而
-- 静默=病;搏动而未登记=黑户神经也是病,兼治结构盲区病种D）。
-- 死因分类:A数据陈腐/B心跳缺席/C状态机卡死/D结构盲区/E能力缺失。

CREATE TABLE IF NOT EXISTS fin_nerve_census (
    id           bigserial PRIMARY KEY,
    ts           timestamptz NOT NULL DEFAULT now(),
    census_run   bigint NOT NULL,             -- 同拍批号（census 内 max+1）
    nerve_id     text NOT NULL,               -- 件名/席位/表名/unreg:*黑户签名
    kind         text NOT NULL,               -- unit|organ|producer|feed|unreg
    descr        text NOT NULL DEFAULT '',
    expected_s   integer,                     -- 期望拍距秒（NULL=非常驻/不期)
    last_beat_at timestamptz,                 -- 末搏时刻（NULL=从未搏/不可派生）
    silence_s    double precision,            -- now()-last_beat（NULL=无搏）
    vital        text NOT NULL,               -- alive|stale|dead|nobeat|unreg|na
    cause_class  text NOT NULL DEFAULT '',    -- A-E 死因分类（vital!=alive 时填）
    crit         boolean NOT NULL DEFAULT false,
    beat_src     text NOT NULL DEFAULT '',    -- 末搏派生源（roster:/ops_seat:/ops_sig:/table:）
    invariant    text NOT NULL DEFAULT '',    -- 功能不变量一句成功定义（定律一核心列）
    detail       text NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS fin_nerve_census_nerve ON fin_nerve_census(nerve_id, ts DESC);
CREATE INDEX IF NOT EXISTS fin_nerve_census_run ON fin_nerve_census(census_run);

-- 积面册登记（surface-lifecycle 闸）。
INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_nerve_census', true,
   'hunger.ProbeNerveCensus 写+ProbeNervePulse 读+tools 直读普查账',
   '只积不退役——本体觉普查审计面（行量=神经数×拍数可忽略；降采样归 pg-capacity 备件）')
ON CONFLICT (surface) DO NOTHING;

-- 神经登记册（机读期望——resident_units.txt 41 件人读册的拍距/crit/
-- 不变量机读孪生；organ/producer 族由 census 动态派生不入册）。
-- beat_src 方言:roster:<registry名>|ops_sig:<seat>:<event>|ops_seat:<seat>
--   |table:<表>:<ts列>|none=无搏可派生（件③ retrofit 候选）。
INSERT INTO app_config(key,value,updated_by) VALUES ('ops.nerve_registry', '{
  "note": "O-69100 本体觉登记册——期望拍距秒/crit/不变量/末搏派生源；census 双向diff用",
  "nerves": [
    {"id":"o-core","kind":"organ","period_s":30,"crit":true,"beat_src":"roster:o-core","invariant":"时序因果型——会话唤起后须落接票/收口行,进程活≠会话产"},
    {"id":"网格bot官","kind":"organ","period_s":300,"crit":true,"beat_src":"roster:网格bot官","invariant":"结果存在型——fin_grid_snap 每 snap_sec 有新行且 out_of_range 态变有观测"},
    {"id":"o-deploy-watch","kind":"unit","period_s":900,"crit":true,"beat_src":"ops_sig:DEPLOY:心跳","invariant":"时序因果型——master 滞差→部署动作或心跳行,静默=部署链断"},
    {"id":"o-land-queue","kind":"unit","period_s":900,"crit":true,"beat_src":"ops_seat:landq","invariant":"结果存在型——复审过支须机械合,滞留支龄超阈可见"},
    {"id":"o-cognition-dispatch","kind":"unit","period_s":900,"crit":true,"beat_src":"ops_seat:cognition","invariant":"时序因果型——信号达阈→会话出生落接票行"},
    {"id":"o-worker-dispatch","kind":"unit","period_s":900,"crit":true,"beat_src":"ops_seat:施工席","invariant":"时序因果型——OPEN工单→施工会话接票行"},
    {"id":"o-research-dispatch","kind":"unit","period_s":900,"crit":false,"beat_src":"ops_seat:研究席","invariant":"时序因果型——五触发达阈→研究会话产出"},
    {"id":"o-audit-dispatch","kind":"unit","period_s":21600,"crit":false,"beat_src":"ops_seat:审计席","invariant":"结果存在型——域册轮换审计行按期产出"},
    {"id":"o-ops-relay","kind":"unit","period_s":0,"crit":false,"beat_src":"none","invariant":"时序因果型——收口/审计行→业主屏摆渡,静默=账页断粮"},
    {"id":"o-ops-relay-urgent","kind":"unit","period_s":0,"crit":true,"beat_src":"none","invariant":"时序因果型——P1/环死/部署升件即发不丢急件"},
    {"id":"o-mirror-push","kind":"unit","period_s":0,"crit":true,"beat_src":"none","invariant":"时序因果型——绿戳sha须推镜像,断=异地备份断"},
    {"id":"o-unit-watch","kind":"unit","period_s":300,"crit":true,"beat_src":"ops_sig:建制机:单态","invariant":"交叉验证型——systemctl 实查×注册表期望差分,本身死=全盲"},
    {"id":"o-overwatch","kind":"unit","period_s":21600,"crit":false,"beat_src":"ops_sig:监工:监账","invariant":"结果存在型——外监工哨账扫按期产出"},
    {"id":"o-wakebus","kind":"unit","period_s":0,"crit":false,"beat_src":"roster:wakebus","invariant":"时序因果型——ev_work 事件→对应 dispatch 单元被踹"},
    {"id":"o-mech","kind":"unit","period_s":0,"crit":false,"beat_src":"roster:mech","invariant":"时序因果型——dm/mech 事件→unit 触发唤醒"},
    {"id":"o-eventbus","kind":"unit","period_s":0,"crit":true,"beat_src":"roster:eventbus","invariant":"结果存在型——LISTEN/NOTIFY 总线在,断=全事件面瘫"},
    {"id":"o-projector","kind":"unit","period_s":0,"crit":true,"beat_src":"roster:projector","invariant":"结果存在型——fin→md 投影行持续产出,断=读面陈"},
    {"id":"o-research","kind":"unit","period_s":0,"crit":false,"beat_src":"roster:o-research","invariant":"结果存在型——研究域节点常驻活"},
    {"id":"feed:okx-market","kind":"feed","period_s":0,"crit":true,"beat_src":"none","invariant":"交叉验证型——行情价新鲜且与指数对拍一致","desc":"覆盖在案=ProbeLegCoverage md_ticks鲜度闸——本行na非重复计病"},
    {"id":"feed:okx-private","kind":"feed","period_s":0,"crit":true,"beat_src":"none","invariant":"结果存在型——私有WS仓位/余额快照按期刷新","desc":"私有面产出表跨库不可派生——活性归okxpriv自检面"},
    {"id":"feed:cmc","kind":"feed","period_s":300,"crit":false,"beat_src":"ops_sig:cmc:量表","invariant":"结果存在型——CMC 报价按期落行"},
    {"id":"feed:trx","kind":"feed","period_s":0,"crit":false,"beat_src":"none","invariant":"结果存在型——TRX 链上数据按期落行","desc":"trx产出跨库不可派生——活性归采集器自检面"}
  ]
}'::jsonb,'fin_0331') ON CONFLICT (key) DO NOTHING;

-- 升件惧值（crit 神经坏死=即吃档——观测起步后 crit 直升件位）。
INSERT INTO ops_esc_valence(esc_key,weight,note) VALUES
  ('神经坏死', 80, 'crit 级神经坏死——钱径/部署/事件总线命门断供,O-69100 本体觉根修')
ON CONFLICT (esc_key) DO NOTHING;

-- 读面授权（probe_info fin_0327 先例）。
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_nerve_census TO roster_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='research_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_nerve_census TO research_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='review_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_nerve_census TO review_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
        EXECUTE 'GRANT SELECT ON fin_nerve_census TO o_fin_ro';
    END IF;
END $$;

-- 回滚备案（手工）：
--   DROP TABLE IF EXISTS fin_nerve_census;
--   DELETE FROM app_config WHERE key='ops.nerve_registry';
--   DELETE FROM ops_esc_valence WHERE esc_key='神经坏死';
--   DELETE FROM fin_surface_lifecycle WHERE surface='fin_nerve_census';
