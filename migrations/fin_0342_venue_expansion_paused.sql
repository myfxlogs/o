-- 0342 O-70070 venue扩面暂停键（业主令2026-12-06——venue扩面记入暂不扩,
-- 沿用业主令#37640(11-24)不再新增开户/KYC红线）。
-- paused=true=扩面类credential condreq零发起（hunger venue候选推进+
-- onboard stalltriage双发点同闸）——预期静默非故障,抑制说明行日限频
-- 落 ops_event(event='条件抑制')防「等业主」假账。键缺=非paused
-- (fail-open——键本身被误删不冻结业务)。
-- 反悔径=业主翻键false(owner域键——dmwrite机器写径fail-closed,
-- 人工SQL径同37640先例)。抑期非永禁:业主口径变即解。
INSERT INTO app_config(key,value,updated_by) VALUES
  ('venue.expansion.paused','true','fin_0342')
ON CONFLICT (key) DO NOTHING;

-- 条件抑制说明行 seat 入册（说明类事件词；入矩阵后 venue= 前缀钉形）。
INSERT INTO ops_event_sem_matrix(event,seat,note_like,basis) VALUES
('条件抑制','condreq','venue=%','O-70070 扩面请托抑制说明行——condreq 抑制层写者身份；24h同venue至多一行，屏面不再出等业主假账')
ON CONFLICT (event,seat) DO NOTHING;
