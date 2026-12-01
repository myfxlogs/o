-- fin_0304_evwork_rework_route.sql —— 工单#53862 wakebus 打回路由缺口根修：
-- 复审打回行（event='处置' note 携「打回复修/复审拒」词面）原不在
-- ev_work_trg WHEN 收窄集——行落库零 NOTIFY，wakebus 不醒=票回
-- dispatchable 而 worker 永无唤起（实证 2026-12-01 14:45Z #53816 后
-- 零施工机唤起行 vs 14:54 升件#53845 一分钟内唤 cognition）。
-- 词面双写一致件：本 WHEN 新增析取与 tools/wakebus/batch.go pending()/
-- notePat/matchRow 三处同文（改须同改——fin_0231 头注律）。
-- 洪泛界：「打回复修|复审拒」词面稀发（复审席打回专用——普通处置行
-- 无此词），收窄语义不破。
CREATE OR REPLACE TRIGGER ev_work_trg
  AFTER INSERT ON ops_event
  FOR EACH ROW
  WHEN (NEW.event IN ('工单','升件','完工回执','候审回执','复审过')
        OR NEW.note ~ '完工回执|完工推支候审|候审回执|复审过[[:space:]]+sha='
        OR NEW.note ~ '打回复修|复审拒')
  EXECUTE FUNCTION ev_notify('ev_work');

COMMENT ON TRIGGER ev_work_trg ON ops_event IS
  '工作面唤醒脊→ev_work一跳(工单/升件/候审链关键行+复审打回行——行级WHEN收窄防洪泛)';
