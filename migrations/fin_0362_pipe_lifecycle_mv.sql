-- depends_on: fin_0361_ticket_filegate.sql
-- 0361 O-70560 pipe 投影物化根修（坑处置: fin_0357 投影视图生产规模评估 36.9s，
-- pipewatch psql timeout=8s 每帧必超时静默吞错→lifecycle()恒空→closed滤闸失效
-- →全部票按分支物理证据裸奔渲染「待并」永生——pipe 自 70490 落地起实际无投影运行）。
-- 设计: ①基视图改名 fin_ticket_lifecycle_base 保持查询单源不复制（禁 MV 自引用循环:
-- MV 若建于 fin_ticket_lifecycle 而视图再指回 MV，REFRESH 重评估即自吞尾）；
-- ②MV 快照+tn 唯一索引支撑 REFRESH CONCURRENTLY 读不阻塞（764/764 零空实证）；
-- ③fin_ticket_lifecycle 薄壳指 MV——消费方(pipewatch/land_queue/cognition)零改动透明提速；
-- ④fin_pipe_mv_state 单行状态表=刷新器水位+pipewatch  staleness 诚实渲染数据源。

ALTER VIEW fin_ticket_lifecycle RENAME TO fin_ticket_lifecycle_base;

CREATE MATERIALIZED VIEW fin_ticket_lifecycle_mv AS
SELECT * FROM fin_ticket_lifecycle_base;

-- mig-rehearsal-ok: tn 唯一性非存量侥幸是结构保证——基视图 desk1=DISTINCT ON(tn)
-- 每 tn 恒一行(生产实测764行/764distinct/零null),索引构建不可能遇违例;
-- 且 MV 与本索引同迁移诞生,无历史数据窗口。
CREATE UNIQUE INDEX fin_ticket_lifecycle_mv_tn ON fin_ticket_lifecycle_mv(tn);

CREATE VIEW fin_ticket_lifecycle AS
SELECT * FROM fin_ticket_lifecycle_mv;

CREATE TABLE IF NOT EXISTS fin_pipe_mv_state(
  id smallint PRIMARY KEY DEFAULT 1,
  probe bigint NOT NULL DEFAULT 0,
  refreshed_at timestamptz NOT NULL DEFAULT now(),
  refresh_ms int NOT NULL DEFAULT 0,
  CONSTRAINT fin_pipe_mv_state_singleton CHECK (id=1)
);
INSERT INTO fin_pipe_mv_state(id,probe,refreshed_at,refresh_ms) VALUES (1,0,now(),0)
ON CONFLICT (id) DO NOTHING;

INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('fin_ticket_lifecycle_mv', false,
   'fin_ticket_lifecycle 薄壳视图透读；pipewatch/land_queue/cognition 经薄壳消费（票态投影快照）',
   'MV 刷新周期覆盖——REFRESH CONCURRENTLY 整页重写无积存；退役=投影语义迁代时 DROP 连同薄壳重建'),
  ('fin_pipe_mv_state', false,
   'scripts/pipe_mv_refresh.sh 刷新器水位读写；pipewatch L2 staleness 诚实渲染 SELECT 直查',
   '单行原地 UPDATE 无积存——id=1 .singleton 约束；退役=MV 机制废时连同 DROP')
ON CONFLICT (surface) DO NOTHING;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT ON fin_ticket_lifecycle TO roster_rw';
        EXECUTE 'GRANT SELECT ON fin_pipe_mv_state TO roster_rw';
    END IF;
END $$;
