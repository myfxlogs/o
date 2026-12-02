-- fin_0310_cmc_write_intent.sql —— O-54612 cmcweb 写面台账两件：
--   写面执行件=业主自营 TRX 对冲工具（L3 半自动封顶——决策永归业主，
--   pnl 不进 O 策略账本；台账=幂等纪律+安全审计账非业绩账）。
--
-- fin_cmc_write_intent 逐笔 intent 状态机（§2.3 钦定）：
--   intended→submitted→confirmed|failed|retryable|ambiguous（歧态势终态,
--   唯一出路=人工对账后显式解锁——禁自动补单,okx-exec 母版 canon）；
--   intent_id 全局唯一（PG 唯一约束=跨重启存活 in-flight 锁——重启后
--   残留 submitted 行=未知结果单,WriteDesk 起时全转 ambiguous+全局面闭锁）；
--   pre_snap/post_snap=positions REST 快照三面证据之二（响应+快照+orders史）。
--
-- fin_cmc_write_state 单行全局态：lockdown=歧态势全局面闭锁
--   （唯一出路=人工 UPDATE 解锁——歧态势禁自动动）；last_write_at=
--   throttle 节奏闸跨重启真源（内存时钟重启清零,DB 行是持久面）。
CREATE TABLE IF NOT EXISTS fin_cmc_write_intent (
    id             bigserial PRIMARY KEY,
    intent_id      text         NOT NULL UNIQUE,
    direction      text         NOT NULL,
    quantity       double precision NOT NULL,
    mode           text         NOT NULL,
    close_order_id text,
    state          text         NOT NULL DEFAULT 'submitted',
    order_id       text,
    filled_vwap    double precision,
    pre_snap       jsonb,
    post_snap      jsonb,
    detail         text,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at     timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS fin_cmc_write_intent_state_idx
    ON fin_cmc_write_intent (state) WHERE state='submitted';

CREATE TABLE IF NOT EXISTS fin_cmc_write_state (
    id            smallint PRIMARY KEY CHECK (id=1),
    lockdown      boolean     NOT NULL DEFAULT false,
    lock_reason   text,
    last_write_at timestamptz,
    updated_at    timestamptz NOT NULL DEFAULT now()
);
INSERT INTO fin_cmc_write_state(id) VALUES (1) ON CONFLICT (id) DO NOTHING;

-- 单笔上限键（owner 域——写面爆炸半径帽归业主,与 risk.max_notional_usd 同类；
-- cmcweb 读径 cmd/cmcweb/main.go get() 缺省 5000 兜底）。
INSERT INTO app_config(key,value) VALUES ('cmc.write.max_units','"5000"')
ON CONFLICT(key) DO NOTHING;

-- 积面册登记（surface-lifecycle 闸——intent 行随每笔写操作积累,终态=
-- confirmed/failed/ambiguous 三翻位;state 单行表非积累面同样登记）。
INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_cmc_write_intent', true, 'cmcweb WriteDesk serveIntent',
   '三段式 diff 仲裁→confirmed|failed|ambiguous 终态（retryable 同键重试一次）'),
  ('fin_cmc_write_state', false, 'cmcweb WriteDesk 闸读',
   'lockdown 人工对账后 UPDATE 解锁——唯一出口径')
ON CONFLICT (surface) DO NOTHING;

-- 法证读面（审计回放/对拍可读——角色缺席测试库跳过不炸,fin_0306 同径）。
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
        EXECUTE 'GRANT SELECT ON fin_cmc_write_intent TO o_fin_ro';
        EXECUTE 'GRANT SELECT ON fin_cmc_write_state TO o_fin_ro';
    END IF;
END $$;
