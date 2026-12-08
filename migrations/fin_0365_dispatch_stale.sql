-- depends_on: fin_0363_mig_alloc.sql
-- fin_0365_dispatch_stale.sql —— O-70580 派发超龄守望配套（业主令
--   2026-12-08「超龄未领验收义务归机器」）：
--   ①app_config 种子 dispatch.stale_hours=4——探针阈热键（缺省径
--     同 research.stake.stale_hours 先例：键在案可调，缺/坏回缺省
--     4h 不 fail-closed——验收守望非钱径闸）；
--   ②ops_esc_valence 惧值登记「派发超龄/<scope>」三档——pending
--     视图 valence 只认 class/scope 权表，龄段三档（≥1T/≥3T/≥6T
--     阈倍数=缺省 4h 时 4h/12h/24h）权逐档登=「valence 随龄爬坡」
--     唯一机载载体：dispatch_stale=60（同 adj_overdue 级）/
--     dispatch_stale_aged=80/dispatch_stale_critical=92（近
--     cognition_dead=95——派发道断供=工单入口阻塞按急症位）。
--   零新表——INSERT-only 迁移，domain.tsv 无需登记。

INSERT INTO app_config(key,value) VALUES
 ('dispatch.stale_hours','4')
ON CONFLICT (key) DO NOTHING;

INSERT INTO ops_esc_valence(esc_key,weight,note) VALUES
 ('派发超龄/dispatch_stale',60,'O-70580 派发超龄初档（≥1×阈=4h缺省）——未领未销票龄初超，归唤知领走/核销/判废'),
 ('派发超龄/dispatch_stale_aged',80,'O-70580 派发超龄中档（≥3×阈=12h缺省）——持续未领加码'),
 ('派发超龄/dispatch_stale_critical',92,'O-70580 派发超龄告急档（≥6×阈=24h缺省）——派发道断供按急症位处置')
ON CONFLICT (esc_key) DO UPDATE SET weight=EXCLUDED.weight, note=EXCLUDED.note;
