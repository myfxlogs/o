-- fin_0398_perf_nav_input_guard.sql —— O-100003 B5②：
--   fin_perf_nav_input 明细防改写库层闸。
--
--   病灶：strike/input 是「声明输入快照+落账明细」对——input 行
--   是 NAV 计费的逐腿证据，裸 SQL UPDATE/DELETE/TRUNCATE 可在
--   不动 strike.input_snapshot_hash 的情况下篡改计费明细
--   （hash 锚的是请求面不是库内行——库内行被改则证据失真）。
--
--   闸形：UPDATE/DELETE 行级 + TRUNCATE 语句级触发器，认写径
--   GUC `perfnav.input_write='on'`（WriteStrike 事务内
--   set_config is_local=true 放行 DELETE+INSERT 重写）；
--   裸 SQL 无 GUC=一律拒。INSERT 不设闸——append 证据面
--   （新增行不改写既有证据；伪造行与 strike hash 不符可
--   事后对拍检出，spec「改删」面即 UPDATE/DELETE/TRUNCATE）。
--
--   与 fin_0393 append-only 闸同构：行级管 UPDATE/DELETE、
--   语句级管 TRUNCATE（行级触发器对 TRUNCATE 不生效——O-99995
--   八轮实证补闸先例）。

CREATE OR REPLACE FUNCTION fin_perf_nav_input_write_guard()
RETURNS trigger AS $$
BEGIN
	IF current_setting('perfnav.input_write', true) IS DISTINCT FROM 'on' THEN
		RAISE EXCEPTION 'perf_nav_input: 禁裸 %——写径须 perfnav.WriteStrike（GUC perfnav.input_write）', TG_OP;
	END IF;
	IF TG_OP = 'DELETE' THEN
		RETURN OLD;
	END IF;
	IF TG_OP = 'UPDATE' THEN
		RETURN NEW;
	END IF;
	RETURN NULL; -- TRUNCATE 语句级——返回值忽略
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS fin_perf_nav_input_guard_trg ON fin_perf_nav_input;
CREATE TRIGGER fin_perf_nav_input_guard_trg
	BEFORE UPDATE OR DELETE ON fin_perf_nav_input
	FOR EACH ROW EXECUTE FUNCTION fin_perf_nav_input_write_guard();

DROP TRIGGER IF EXISTS fin_perf_nav_input_truncate_trg ON fin_perf_nav_input;
CREATE TRIGGER fin_perf_nav_input_truncate_trg
	BEFORE TRUNCATE ON fin_perf_nav_input
	FOR EACH STATEMENT EXECUTE FUNCTION fin_perf_nav_input_write_guard();
