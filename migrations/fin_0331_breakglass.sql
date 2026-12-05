-- depends_on: fin_0328_instcensus_valence.sql
-- fin_0331_breakglass.sql（原0330与68900撞号改号——pre-commit闸判同号silent-skip） —— O-69090 急诊 break-glass 通道两锚
-- （业主令 2026-12-05「这斧头是我指定给待审席处理。如果在执行中,
--   发现了重大漏洞,没有急诊,是不对的」；spec=prompts/
--   O-69090-breakglass-emergency-lane.md 三问裁案钉死）：
-- ① ops_event_sem_matrix 钉死破门行 seat 专属——「急诊破门」event
--    仅待审席可写（非该席 INSERT=loud 拒=伪造破门行闸拒的库内层；
--    脚本层 scripts/breakglass_lib.sh bg_row_state seat 核验双闸）。
--    急诊族余事件（急诊验证/急诊追验/急诊回滚包/急诊执行/急诊回滚）
--    矩阵外直通——追验/回滚须异席可写，闸死=急诊瘫痪。
-- ② ops_esc_valence 惧值种键（fin_0177 机制——esc_key=class∨
--    class/scope，未登记=基线50）：
--      急诊     95——破门族升件统一档（超时未追验/席位伪造/滥用裁决
--                ——spec③「最高规格被审计对象」valence≥90 钉死件）
--      急诊频率 70——使用频率探针阈值升件（30d破门>3=滥用升温，
--                spec③「频率本身成探针」；低于死邻件档=慢性警报非急症）
INSERT INTO ops_event_sem_matrix(event,seat,note_like,basis) VALUES
('急诊破门','待审席','','O-69090 业主令斧头钦定归属=待审席——破门行 seat 专属机读闸（spec①非该席行=闸拒；急诊族余事件矩阵外=追验回滚异席可写）'),
('急诊破门','唤知','','O-69090 机器发现型临时斧——反射烙痕唤起会话起步即倒计时行使临时斧（spec②）：库内 bg_row_state 判临时破门=起步+2h 窗∧须待审席「急诊追认」追认转正，窗过未追认=自动失效+valence95升件')
ON CONFLICT (event,seat) DO NOTHING;

INSERT INTO ops_esc_valence(esc_key,weight,note) VALUES
  ('急诊',95,'急诊破门族升件——超时未追验/席位伪造/临时斧未追认/滥用裁决=最高规格被审计对象（O-69090 spec③）'),
  ('急诊频率',70,'急诊门使用频率探针——30d破门>3滥用升温阈值升件（O-69090 spec③频率成探针）')
ON CONFLICT (esc_key) DO NOTHING;

-- ── 第一层 机器反射弧枚举表（spec①核心交付——失血型×停件钉死册）──
-- 判据四列钉死：bleed=失血型 / trigger_desc+trigger_sql=探针触发条件
-- （标量布尔表达式——hunger ProbeReflexArc 每拍求值，读败/表达式含
-- 分号=fail-closed 不发）/ stop_kind+stop_key+stop_value=停件靶
-- （v1 词表仅 config_bool——app_config 写 stop_value 单向向安全，
-- 反射永不写反向值=复活必经第二层会话判复）/ revive_path=反向复活径
-- （第二层会话判复程序指针——烙痕行随行携带）。
-- 新增枚举=业主令级变更（spec 非目标——枚举表外不存机器裁量）。
CREATE TABLE IF NOT EXISTS fin_reflex_arc (
    bleed        text PRIMARY KEY,
    trigger_desc text NOT NULL,
    trigger_sql  text NOT NULL,
    stop_kind    text NOT NULL CHECK (stop_kind IN ('config_bool')),
    stop_key     text NOT NULL,
    stop_value   text NOT NULL CHECK (stop_value IN ('true','false')),
    revive_path  text NOT NULL,
    enabled      boolean NOT NULL DEFAULT true,
    note         text
);
COMMENT ON TABLE fin_reflex_arc IS 'O-69090 第一层机器反射弧枚举表——失血型×停件钉死册（探针=portfolio/hunger ProbeReflexArc 同拍槽；反射只许单向向安全，复活=第二层会话判复非本表径）';

-- 初始枚举四型（≤5 钉死——全为 burst/越限形触发防慢性病灶锁死舰队；
-- 停件全收敛向安全向：kill_switch/gate.kill/exec_enabled 只停不放）。
INSERT INTO fin_reflex_arc(bleed,trigger_desc,trigger_sql,stop_kind,stop_key,stop_value,revive_path,note) VALUES
('错单撒',
 '执行腿 failed/ambiguous 15min≥5=下单径失控撒单',
 '(SELECT count(*) FROM fin_order_leg WHERE state IN (''failed'',''ambiguous'') AND ts>now()-interval ''15 minutes'') >= 5',
 'config_bool','risk.kill_switch','true',
 '复审席判复——确认下单径已稳后显式 UPDATE app_config SET value=''false'' WHERE key=''risk.kill_switch''（close 径免检不受影响）；复活必落 ops_event「急诊反射复活」行载判词',
 'O-69090 spec①——错单撒→停执行环下单径（open 径全封 close 保留）'),
('敞口越限',
 'open 持仓名义和>risk.max_exposure_usd×1.5=风控帽失效在演（帽键缺席=不判 fail-safe）',
 'EXISTS(SELECT 1 FROM app_config WHERE key=''risk.max_exposure_usd'') AND (SELECT COALESCE(sum(notional_usd),0)::float8 FROM fin_position WHERE state<>''closed'') > (SELECT (value#>>''{}'')::float8*1.5 FROM app_config WHERE key=''risk.max_exposure_usd'')',
 'config_bool','risk.kill_switch','true',
 '复审席判复——核仓位/帽键口径后显式翻回 risk.kill_switch=false；复活必落「急诊反射复活」行',
 'O-69090 spec①——风控帽失效=账面敞口失控在演'),
('密钥泄',
 '凭据泄面升件 30min≥2（note 载凭据词族）=泄面信号爆发',
 '(SELECT count(*) FROM ops_event WHERE event=''升件'' AND ts>now()-interval ''30 minutes'' AND note ~* ''(api[_-]?key|secret|passphrase|private[_-]?key|凭据|密钥|私钥)'') >= 2',
 'config_bool','risk.kill_switch','true',
 '复审席判复+业主面轮换——凭据泄露根治=venue 侧吊销换钥（业主面物理前提）；本键复位须待轮换完成证据，复活必落「急诊反射复活」行',
 'O-69090 spec①——密钥泄→冻钱径（停机待轮换；venue 吊销归业主面）'),
('网格bot失控',
 'grid 族升件 30min≥3=venue 原生 bot 判官/止损失控在演',
 '(SELECT count(*) FROM ops_event WHERE event=''升件'' AND ts>now()-interval ''30 minutes'' AND esc_scope ~* ''grid'') >= 3',
 'config_bool','gate.kill.okx_grid','true',
 '复审席判复——确认 bot 族已稳/人工处置后显式 UPDATE app_config SET value=''false'' WHERE key=''gate.kill.okx_grid''；复活必落「急诊反射复活」行',
 'O-69090 spec①——采集/执行面失控族级停件（killWatch 消费=全 launched bot 显式停）'),
('保证金失控',
 'margin 族升件 30min≥3=margin-short 借币/抵押面失控在演',
 '(SELECT count(*) FROM ops_event WHERE event=''升件'' AND ts>now()-interval ''30 minutes'' AND esc_scope ~* ''margin'') >= 3',
 'config_bool','margin.exec_enabled','false',
 '复审席判复——确认 margin 面已稳后显式 UPDATE app_config SET value=''true'' WHERE key=''margin.exec_enabled''（前提=业主已放行该面）；复活必落「急诊反射复活」行',
 'O-69090 spec①——margin-short 执行径总闸压回（只停新开不动存量）')
ON CONFLICT (bleed) DO NOTHING;

-- 回滚备案（手工——迁移链不自动倒带）：
--   DELETE FROM ops_event_sem_matrix WHERE event='急诊破门';
--   DELETE FROM ops_esc_valence WHERE esc_key IN ('急诊','急诊频率');
--   DROP TABLE IF EXISTS fin_reflex_arc;
