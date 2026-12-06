-- depends_on: fin_0340_budget_tripped_valence.sql
-- fin_0343_verify_test_slots.sql —— O-70110 验证车道数热键种子：
--   check_all go test N 槽信号量车道数（scripts/checktest_slot.sh
--   三级解析 env>app_config>缺省——「车道数入config可dmwrite调」
--   钦定落地）。值域钳[1,5]=testdb 池宽在件内；缺省 2=O-69600
--   实测上限（12 核 IO 主导谱 24 测试二进制可承受，N=3+ 须 IO
--   余量实证——env-contention .mode 标判为超载实证闸）。热改走
--   app_config UPDATE/dmwrite，无部署窗。
INSERT INTO app_config(key,value) VALUES
 ('verify.test_slots','2')
ON CONFLICT (key) DO NOTHING;

-- 回滚备案（手工——迁移链不自动倒带）：
--   DELETE FROM app_config WHERE key = 'verify.test_slots';
