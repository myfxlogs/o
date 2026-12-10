-- depends_on: fin_0345_locked_snap.sql
-- fin_0390_nerve_registry_retire_dispatch.sql —— O-99790 派发/会话/常驻
-- 活性链根修：神经登记册与单元登记册漂移致 nerve_dead_crit 假火循环。
-- 实证（2026-12-12 复核）：o-cognition-dispatch/o-worker-dispatch 两
-- dispatch 单元已除编——宿主 unit 文件 not-found（o-cognition.timer
-- not-found、o-worker.timer disabled/inactive），ops.unit_registry
-- 期望面已钉 not-found=有意退役（O-99304 半尸态立案在案、
-- seat-routing-worker-paused 业主令停编 KB）；但 ops.nerve_registry
-- 仍以 crit:true+beat_src=headless:COGDSP/WRKDSP 登记——headless
-- beat 永不再产（COGDSP 末搏 12-08 13:27、WRKDSP 12-08 11:44），
-- census 判 stale→nervepulse 每 ~2h 升 nerve_dead_crit 假件
-- （#100043/#100618 连发在案）。cognition.autonomy.enabled=true
-- 使 freeze_gate 不豁免——冻结语义救不了结构性退役。
-- 修法=登记册对齐退役事实：两神经 beat_src→none（vital=na 剔出死判
-- 保在册透明——fin_0344「剔出判据保在册透明」同例），desc 钉退役
-- 归属与继任活性链（seatmail/CTO intake）；jsonb_array_elements
-- WITH ORDINALITY 按 id 定位改两字段——不重写全数组防抄写漂移，
-- 其余 21 神经原样保留。派发职能继任链不变：票据派发=seatmail
-- CTO→席位+tickets.db 原子领；升件分诊=ops_cto_intake(fin_0385)。
UPDATE app_config a SET value = jsonb_set(a.value, '{nerves}', (
	SELECT jsonb_agg(
		CASE WHEN n->>'id' IN ('o-cognition-dispatch','o-worker-dispatch')
			THEN n || '{"beat_src":"none","desc":"退役——dispatch单元除编(unit_registry钉not-found);派发职能继任=seatmail CTO派单+tickets.db原子领,活性不再由本神经判读(O-99790)"}'::jsonb
			ELSE n END
		ORDER BY ord)
	FROM jsonb_array_elements(a.value->'nerves') WITH ORDINALITY AS t(n,ord)
))
WHERE a.key = 'ops.nerve_registry';
