-- fin_0380_esc_triage.sql —— 告警分诊三桶发出径闸（工单O-70750 spec
-- /opt/o-research/prompts/O-70750-alert-triage.md——COS三裁钦定：
-- 桶按承办手三分/落点在发出径非显示层/未匹配默认工程桶）。
--
-- 病灶实证：业主面板「N件等你办」把机器内循环噪音全算成业主待办
-- （venue_inst_new 独占84+新闻黑天鹅+eval脉搏+工程件混流）——
-- 真业主件≈0-2件被狼来了淹没。
--
-- 分诊语义（class/scope/note 内容语义——seat列=发出席非承办席不可用，
-- spec裁②实证 venue_inst_new 独占84即噪声源）：
--   业主桶→event='升件'（照现径入 ops_esc_pending→业主面板）
--     判据=必须业主物理动作：condreq/凭据/出资/红线/本金/KYC/业主
--   机器桶→event='观测'（机器经济域内循环静默记录不入任何待办）
--     判据=新闻黑天鹅/eval_pulse/venue_inst_new/hunger·演习族
--   工程桶→event='候票'（工程缺陷候选票——ops_event可查不失联，
--     不入业主待办计数；默认桶——宁可错烦工程席不可错烦业主）
--
-- 落点=发出径：ops_esc()函件（.sh 全径）+escpost.Insert（Go 正径）
-- 同消费本函数单源规则。直写 '升件' 字面量的存量探针面（hunger/*
-- 等）暂留原径——量测显示头部噪声源（venue_inst_new/新闻黑天鹅/
-- eval_pulse）全走 escpost.Insert/ops_esc() 两正径已全覆盖；直写
-- 面迁移列后续票（触发器全局改写案评估过：76 测试档+92 读面断言
-- 同步面过大，本票收窄正径先落——残余噪声可量后再决）。

-- ① 分诊函数（单源规则——SQL/Go 双径同消费，禁第二副本漂移）
CREATE OR REPLACE FUNCTION ops_triage_event(cls text, scp text, note text)
RETURNS text LANGUAGE sql IMMUTABLE AS $fn$
	SELECT CASE
		WHEN COALESCE(cls,'')||'/'||COALESCE(scp,'')||'/'||COALESCE(note,'')
		     ~* '(condreq|凭据|出资|红线|本金|KYC|业主)'
		THEN '升件'
		WHEN COALESCE(cls,'') ~* '(新闻黑天鹅|eval_pulse|venue_inst_new|hunger|饥饿)'
		  OR COALESCE(scp,'') ~* '(LIFECYCLE-HUNGER|simdrill|演习|hunger)'
		THEN '观测'
		ELSE '候票'
	END
$fn$;

COMMENT ON FUNCTION ops_triage_event(text,text,text) IS
	'告警分诊三桶(O-70750)——业主桶=升件(物理动作词)/机器桶=观测(经济循环族)/工程桶=候票(默认)——发出径单源分类';

-- ② ops_esc() 改路由：event=ops_triage_event(...)；去重窗从
-- event='升件' 放宽到三事件族（note 前缀=告警指纹——降级行同样
-- 「本窗已报」，否则机器桶每拍重复落观测行刷屏）。
CREATE OR REPLACE FUNCTION ops_esc(
	seat text, ticket text, esc_class text, esc_scope text,
	prefix text, detail text
) RETURNS bigint
LANGUAGE plpgsql AS $fn$
DECLARE
	v_note text := prefix || '——' || detail;
	v_id   bigint;
	v_evt  text;
BEGIN
	v_evt := ops_triage_event(esc_class, esc_scope, v_note);
	BEGIN
		IF EXISTS (SELECT 1 FROM ops_event
			WHERE event IN ('升件','候票','观测') AND note LIKE prefix || '%'
			  AND ts > now() - interval '24 hours') THEN
			RETURN NULL;
		END IF;
	EXCEPTION WHEN OTHERS THEN
		NULL;
	END;

	INSERT INTO ops_event(seat, event, ticket, note, esc_class, esc_scope)
	VALUES (seat, v_evt, ticket, v_note,
		NULLIF(esc_class, ''), NULLIF(esc_scope, ''))
	RETURNING id INTO v_id;
	RETURN v_id;
END;
$fn$;

COMMENT ON FUNCTION ops_esc(text,text,text,text,text,text) IS
	'升件写径归一函件（O-30514）+分诊路由（O-70750）：note=prefix——detail、24h 前缀同窗去重(三事件族)、class/scope空→NULL、event=ops_triage_event 三桶分诊、成功返行id';
