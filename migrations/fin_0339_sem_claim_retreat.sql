-- fin_0339 接票退事件入册——ops_event_sem_matrix 补「接票退×施工席/
-- 施工/外席」（工单O-69800 双轨撞票防护——接票互斥三序机械闸
-- scripts/claim_ticket.sh 的败退痕迹行）：
--   序1已有接票行即退(already_claimed)/序2自写接票行后re-query
--   存在id小者=撞票败方(retreated)——两径皆落 event='接票退'
--   note=[接票退:O-票] seat=<己> 对手=<对手seat> wt=<树>。
--   event 非白名单=gate loud 拒写，须先入册方生效（fin_0262 接票
--   同批先例）；seat 面同接票三席（机/席两写面+外派径）。
INSERT INTO ops_event_sem_matrix(event,seat,note_like,basis) VALUES
('接票退','施工席','[接票退:O-%','工单O-69800接票互斥三序——撞票/已占败退痕迹行(先写者胜单判决据)'),
('接票退','施工','[接票退:O-%','同上——机/席两写面在案'),
('接票退','外席','[接票退:O-%','同上——外派工单接票退面')
ON CONFLICT (event,seat) DO NOTHING;
