-- fin_0386 宏观精确时刻层 SG 镜像（O-99585——md_macro_event_ts 升 bridge
-- 域：md_1120 PG-md 正本 → 本表 SG 镜像，projector projectMacroTS 全表
-- diff 搬运；lifecycle macroEventGate 精确窗消费面唯一读径）。
-- DDL 与 md 链 md_1120 正本归一化同形（check_migrations 桥表断言钉——
-- 回滚径「SG 镜像表即正表」前提）；day| 种子行不落 fin 链——投影全表
-- 自带（照 fin_0067 md_macro_event 先例）。
CREATE TABLE IF NOT EXISTS md_macro_event_ts (
    event_key   text PRIMARY KEY,
    kind        text NOT NULL CHECK (kind IN ('fomc','cpi','nfp')),
    title       text NOT NULL,
    ccy         text NOT NULL DEFAULT '',
    impact      text NOT NULL DEFAULT '',
    src_date    text NOT NULL,
    src_time    text NOT NULL DEFAULT '',
    src_tz      text NOT NULL DEFAULT '',
    event_ts    timestamptz,
    source      text NOT NULL,
    received_ts timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE md_macro_event_ts IS
    '宏观高冲击事件精确时刻事实层 SG 镜像（O-99585——md_1120 正本桥接；'
    '无时刻=NULL 如实不伪造；消费面=lifecycle macroEventGate 精确窗±120min，'
    '桥断/源缺/NULL 时刻=退回 md_macro_event 日粒度全日 fail-closed）';
CREATE INDEX IF NOT EXISTS md_macro_event_ts_ts ON md_macro_event_ts(event_ts);

-- 保留账入册（T-0153 清道夫 fail-closed——新表不入账=报缺拒动；
-- event_key PK 事件级小表，received_ts 随源 upsert 刷新=state 不删行）。
INSERT INTO fin_data_retention(table_name,class,note)
VALUES ('md_macro_event_ts','state','事件级小表不删行——O-99585 第十桥表 SG 镜像（macroEventGate 精确窗读面）')
ON CONFLICT (table_name) DO NOTHING;

-- projector_rw 四权条件授（照 fin_0100/0124 先例——角色存在才授；
-- fresh 测试库无该角色零失败）。
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'projector_rw') THEN
    GRANT SELECT,INSERT,UPDATE,DELETE ON md_macro_event_ts TO projector_rw;
  END IF;
END $$;
