-- md_1120 宏观事件精确时刻事实层+影子窗审计表（O-99178——加法式影子层，
-- 现行 md_macro_event/宏观闸/桥镜像零改）：
--   病灶双料：①md_macro_event event_date PK 日粒度——同日起多场 High 事件
--   （FOMC=Rate/Projections/Statement/Press Conference 四行）互相覆写；
--   ②ffDate 按 ET 解 FF feed 时刻，而 feed 实测发 UTC（锚：CPI 1:30pm=
--   8:30am ET 发布、FOMC 7:00/7:30pm=14:00/14:30 ET、BOC 2:45pm=9:45am ET、
--   RBA 3:30am=2:30pm 悉尼 AEDT、JPY GDP 11:50pm=8:50am JST 次日——七锚
--   全一致 UTC、零一致 ET）——19:00 UTC 事件被误判 ET→+5h→落 UTC 次日
--   event_date=12-10 幻影行，真爆点日 12-09 反而只靠种子行在册。
--   本层如实记源：src_date/src_time 原文+src_tz（feed=UTC）+event_ts
--   UTC timestamptz；无时刻（All Day/Tentative/种子/解析败）event_ts=NULL
--   禁把 date 伪造成精确时刻。种子/存量日粒度行以 day|<event_date> 键
--   如实入层（event_ts=NULL），不被 ffcal 精确行覆盖——共存不互夺。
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
    '宏观高冲击事件精确时刻事实层（O-99178 影子层——FF 源原文+UTC event_ts；'
    '无时刻=NULL 如实不伪造；现行闸仍读 md_macro_event 日粒度，本层只读对照不切执行）';
CREATE INDEX IF NOT EXISTS md_macro_event_ts_ts ON md_macro_event_ts(event_ts);

-- 存量 md_macro_event 行如实入层（种子+ffcal 日粒度行——event_ts=NULL
-- 标「只有日期」不伪造时刻；day|<event_date> 键=该表 event_date PK 同一性）。
INSERT INTO md_macro_event_ts(event_key,kind,title,src_date,src_time,src_tz,event_ts,source)
SELECT 'day|'||event_date, kind, title, event_date::text, '', '', NULL, source
FROM md_macro_event
ON CONFLICT (event_key) DO NOTHING;

-- 影子窗审计表（O-99178 spec④）：精确事实层对现行全天窗只读对照——
-- 每 (event_key,buf_min) 一行 upsert 最新判定；day_blocked=现行闸当日
-- （legacy ffDate ET 口径 event_date）在 md_macro_event 实有行与否；
-- overlap/freed/spill=分钟级差异量化（候选窗=event_ts±buf_min）。
CREATE TABLE IF NOT EXISTS md_macro_window_audit (
    event_key     text NOT NULL,
    buf_min       int  NOT NULL CHECK (buf_min IN (30,60,120)),
    run_ts        timestamptz NOT NULL DEFAULT now(),
    kind          text NOT NULL DEFAULT '',
    title         text NOT NULL DEFAULT '',
    event_ts      timestamptz,
    src_tz        text NOT NULL DEFAULT '',
    legacy_date   date,
    day_blocked   boolean NOT NULL DEFAULT false,
    win_start     timestamptz,
    win_end       timestamptz,
    overlap_min   int NOT NULL DEFAULT 0,
    freed_min     int NOT NULL DEFAULT 0,
    spill_min     int NOT NULL DEFAULT 0,
    PRIMARY KEY (event_key, buf_min)
);
COMMENT ON TABLE md_macro_window_audit IS
    '宏观爆点影子窗对照账（O-99178——现行 event_date 全天延开 vs 候选精确窗'
    ' event_ts±{30,60,120}min 只读审计；upsert 最新判定非执行语义，闸未切）';

-- 回滚段（手工——迁移链不回滚惯例,此段=应急备案）：
--   DROP TABLE md_macro_window_audit; DROP TABLE md_macro_event_ts;
