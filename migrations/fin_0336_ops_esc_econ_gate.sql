-- depends_on: fin_0334_esc_economics.sql
-- fin_0336_ops_esc_econ_gate.sql —— O-69200 升件经济闸·函件侧对拍
-- （escpost.EscGate Go 径同语义——两轨同闸防写径分叉；工单②「统一
--   探针升件写径入 escpost 面」的 .sh 半侧）：
--   ① 复火冷却——app_config esc.cooldown_seconds.<class> 存在(>0)且
--     同 class+scope 窗内已有「升件」行→RETURN NULL 不写（复火并观测
--     语义；对象指纹由 scope 内嵌承载）；
--   ② 日预算——app_config esc.budget.<class> 存在(>0)且今日(UTC 日)
--     同 class「升件」行数≥预算→RETURN NULL 不写（超支降观测）；
--   ③ 键缺席/读败/非正数=该闸不启用——fail-open（经济闸非安全闸，
--     配置缺失不挡升件；与既有 24h 前缀去重 fail-open 同判例）。
--   未配键的类（crit 信号族）不受闸——spec 非目标「不降 crit 火力」。
CREATE OR REPLACE FUNCTION ops_esc(
	seat text, ticket text, esc_class text, esc_scope text,
	prefix text, detail text
) RETURNS bigint
LANGUAGE plpgsql AS $fn$
DECLARE
	v_note text := prefix || '——' || detail;
	v_id   bigint;
	v_cd   float8;
	v_b    float8;
	v_n    int;
	v_cls  text := NULLIF(esc_class, '');
	v_scp  text := NULLIF(esc_scope, '');
BEGIN
	-- 同窗去重：note 前缀 24h 内已有升件行=本窗已报（同根因多面齐发
	-- 只报一行）。查败=fail-open 照常写（escalate.sh「去重查询自身
	-- 败=空答照常升」复刻——吞错只兜去重面不兜写面）。
	BEGIN
		IF EXISTS (SELECT 1 FROM ops_event
			WHERE event = '升件' AND note LIKE prefix || '%'
			  AND ts > now() - interval '24 hours') THEN
			RETURN NULL;
		END IF;
	EXCEPTION WHEN OTHERS THEN
		NULL;
	END;

	-- O-69200① 复火冷却（escpost.EscGate 同语义——读败=不启用；
	--   esc_scope='*'=类级聚合档约定，冷却闸不适用同 Go 侧；
	--   未销判据=升件#id 引证同 UndamagedExists——已销复发=新事证放行）。
	IF v_cls IS NOT NULL AND v_scp IS DISTINCT FROM '*' THEN
		BEGIN
			SELECT (value#>>'{}')::float8 INTO v_cd FROM app_config
				WHERE key = 'esc.cooldown_seconds.' || v_cls;
			IF v_cd > 0 AND v_scp IS NOT NULL AND EXISTS (
				SELECT 1 FROM ops_event e
				WHERE e.event='升件' AND e.esc_class=v_cls AND e.esc_scope=v_scp
				  AND e.ts > now() - make_interval(secs => v_cd)
				  AND NOT EXISTS (SELECT 1 FROM ops_event x2 WHERE x2.ts>e.ts
					AND x2.note LIKE '%升件#%'
					AND (x2.note ~ ('升件#'||e.id::text||'([^0-9]|$)')
						OR EXISTS (SELECT 1 FROM regexp_matches(x2.note,'升件#(\d+)-(\d+)','g') AS m(mm)
							WHERE e.id BETWEEN mm[1]::bigint AND mm[2]::bigint)))) THEN
				RETURN NULL;
			END IF;
		EXCEPTION WHEN OTHERS THEN
			NULL;
		END;
	END IF;

	-- O-69200② 日预算（escpost.EscGate 同语义——读败=不启用）。
	IF v_cls IS NOT NULL THEN
		BEGIN
			SELECT (value#>>'{}')::float8 INTO v_b FROM app_config
				WHERE key = 'esc.budget.' || v_cls;
			IF v_b > 0 THEN
				SELECT count(*) INTO v_n FROM ops_event
					WHERE event='升件' AND esc_class=v_cls
					  AND ts >= date_trunc('day', now());
				IF v_n >= v_b THEN
					RETURN NULL;
				END IF;
			END IF;
		EXCEPTION WHEN OTHERS THEN
			NULL;
		END;
	END IF;

	INSERT INTO ops_event(seat, event, ticket, note, esc_class, esc_scope)
	VALUES (seat, '升件', ticket, v_note, v_cls, v_scp)
	RETURNING id INTO v_id;
	RETURN v_id;
END;
$fn$;

COMMENT ON FUNCTION ops_esc(text,text,text,text,text,text) IS
	'升件写径归一函件（O-30514+O-69200）——note=prefix——detail、24h前缀同窗去重、class/scope空→NULL、O-69200经济闸(esc.cooldown_seconds./esc.budget. app_config键控fail-open)、成功返行id';
