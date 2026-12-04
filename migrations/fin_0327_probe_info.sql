-- depends_on: fin_0326_ds_fresh_valence.sql
-- fin_0327_probe_info.sql —— O-60840 容量裁定落地：探针信息档专用表。
--
--   病灶（工单O-60840 bug 段）：新闻/事件历感知细胞信息档若逐条写
--   ops_event 理论可达数千行/日（newsguard infoCap30×144拍=4320 硬顶），
--   PG 体积与事实账噪音成本未估量——裁定=信息档改专用表（修法候选①），
--   ops_event 只收升件/处置等事件帧。
--
--   形态：同键幂等（PK(src,skey) 首写赢 DO NOTHING——调用方 Seen 批查
--   窗内已见键，PK 兜底并发/重启零内存依赖）；60d 保留窗>各探 dedup 窗
--   （newsguard 30d/eventcal 40d——删早于对账窗=复写洞，60d 留余量）；
--   保留窗由写径件 probeinfo.Prune 每拍顺手删（DELETE ts<now()-60d）。
--
--   列：src=细胞源（新闻/事件历）；skey=幂等键（原 ops_event.esc_scope
--   同值——事件历/<kind>/<slug>/<pre|post>、新闻/<feed>/<sha1[:16]>）；
--   note=事实要素全载；ts=首见时（upsert DO NOTHING 不刷新——保留窗
--   自首见起算）。
CREATE TABLE IF NOT EXISTS probe_info (
    src  text NOT NULL,
    skey text NOT NULL,
    note text NOT NULL,
    ts   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (src, skey)
);
CREATE INDEX IF NOT EXISTS probe_info_ts ON probe_info(ts);
COMMENT ON TABLE probe_info IS
    '探针信息档专用表（O-60840 容量裁定）——src=细胞源/skey=幂等键首写赢upsert/60d保留窗由probeinfo.Prune每拍清；消费面=SELECT直查；永不入ops_esc_pending';

-- 积面册登记（surface-lifecycle 闸——consumer_ref+terminal_path 必填）。
INSERT INTO fin_surface_lifecycle(surface,accumulates,consumer_ref,terminal_path) VALUES
  ('probe_info', true, 'internal/research/{newsguard,eventcal} Scan 信息档写径（probeinfo.Record）',
   '终态=60d 保留窗——probeinfo.Prune 每拍 DELETE ts<now()-60d（调用方拍距内自清，无外部消费终端）')
ON CONFLICT (surface) DO NOTHING;

-- 法证/唤知读面补授（ops_event 同读面惯例——角色缺席测试库跳过不炸）。
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
        EXECUTE 'GRANT SELECT ON probe_info TO roster_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='research_rw') THEN
        EXECUTE 'GRANT SELECT ON probe_info TO research_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='review_rw') THEN
        EXECUTE 'GRANT SELECT ON probe_info TO review_rw';
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
        EXECUTE 'GRANT SELECT ON probe_info TO o_fin_ro';
    END IF;
END $$;

-- 回滚段（手工——迁移链不回滚惯例,此段=应急备案）：
--   DROP TABLE probe_info;
--   DELETE FROM fin_surface_lifecycle WHERE surface='probe_info';
