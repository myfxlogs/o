-- depends_on: fin_0350_claim_face_sync.sql
-- fin_0351_directive_gate.sql —— O-70310 业主指令→机械闸机嫁面：
--   病灶=业主红线指令（令/业主令/告知等 seat='业主' 指令行）落账=记忆
--   非控制——机械环只读 config 闸不读指令账（实证#76328「暂停开空单」
--   落账后 hedge 环靠会话手工翻 hedge.min_diff_btc=999999 硬扳才停，
--   手工翻译=延迟+歧义+无契）。
--   本迁移落两枚键：
--   ①hedge.paused——对冲环交易闸（true=跳过调仓腿，覆盖报表照走；
--     键缺=非paused fail-open 同 fin_0342 先例——指令闸收紧态由
--     directiveGateBeat 机嫁写径维护，人工径同权）。
--   ②directive.gate.scan_id——机嫁游标（指令行 id 水位；缺席=引导
--     态回扫 directive.boot_lookback_h 窗再前推——#76328 类存量指令
--     首拍自愈入闸）。游标=机器态非参数，经 cfg.Set 写径（updated_by
--     =directive-gate 留痕），非 DMSet 参数调整账（每拍写=噪账）。
--   directive.* 入 dm 写域册（dmwrite.go+config-write-domain.tsv 双注册
--   ——闸自身参数/游标归机器写径；业主令翻键径不受影响）。
INSERT INTO app_config(key,value,updated_by) VALUES
  ('hedge.paused','false','fin_0351'),
  ('directive.gate.beat_ivl_s','60','fin_0351'),
  ('directive.gate.boot_lookback_h','720','fin_0351'),
  ('directive.gate.verify_lookback_h','720','fin_0351')
ON CONFLICT (key) DO NOTHING;
