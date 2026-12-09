-- depends_on: fin_0380_esc_triage.sql, fin_0336_ops_esc_econ_gate.sql, fin_0307_escpending_recovery_close.sql, fin_0357_pipe_lifecycle.sql, fin_0341_ticket_lifecycle.sql
-- fin_0385_cto_intake.sql —— 工单O-99540 CTO需求自取环·PG语义层（设计票A
-- /opt/o-research/share/cto_intake_design_20261209.md）：
--
-- ① ops_esc() 重写：保留 fin_0380 三桶路由（ops_triage_event 升件/候票/
--   观测 + 三族24h前缀去重），恢复 fin_0336 cooldown/budget 经济闸——
--   fin_0380 重写时丢失（实证 prod 函件无 budget/cooldown 判据）。
--   判据面与 Go escpost.EscGate 对齐：event IN ('升件','候票') 计数
--   （观测机器桶不入账）、app_config esc.cooldown_seconds.<class> /
--   esc.budget.<class>、缺键/读败/非正数=该闸不启用 fail-open、
--   scope='*' 类级聚合档冷却豁免、crit 未配键不降火力。
--   SQL/Go 差异载明（最小兼容不扩大）：Go 径闸降=落「观测」行不丢
--   信息；SQL 径闸降=RETURN NULL 不落行（fin_0336 原语义——.sh 径
--   历来闸降静默，观测落账归调用方径，不擅自扩面）。
-- ② ops_esc_pending 尾列追加 cluster_sig,first_seen,last_seen,hits——
--   现有8列序/销判/簇折/valence/age_s 语义零改；聚合=当前 pending
--   簇内（未销成员）min(ts)/max(ts)/count——供 intake dedupe/账龄。
-- ③ ops_cto_triage() 唯一推荐分诊写径：闭集校验/advisory lock 串行/
--   同键幂等/服务端 dedupe_key/禁误销（note 禁 #数字 引证形——
--   sigrefs/idrefs 销判消费处置行 note，裸 '#<digits>' 与三前缀同害，
--   判据从 spec 三前缀升级为全形）。
-- ④ ops_event_sem_matrix +('处置','CTO','分诊%')——只放开 CTO 分诊
--   写径，generic 处置权不授。
-- ⑤ ops_cto_intake 只读 view：hou/esc/desk 三 lane 合并，state/triage
--   由最新 CTO 分诊 sem 派生——不建平行账。

-- ══ ① ops_esc() 三桶路由 + 经济闸恢复（Go 对齐判据面） ══
CREATE OR REPLACE FUNCTION ops_esc(
	seat text, ticket text, esc_class text, esc_scope text,
	prefix text, detail text
) RETURNS bigint
LANGUAGE plpgsql AS $fn$
DECLARE
	v_note text := prefix || '——' || detail;
	v_id   bigint;
	v_evt  text;
	v_cd   float8;
	v_b    float8;
	v_n    int;
	v_cls  text := NULLIF(esc_class, '');
	v_scp  text := NULLIF(esc_scope, '');
BEGIN
	v_evt := ops_triage_event(esc_class, esc_scope, v_note);
	-- 同窗去重：note 前缀 24h 内三事件族已有行=本窗已报（fin_0380
	-- 口径保留——升件/候票/观测同窗去重，机器桶周期信号不刷屏）。
	-- 查败=fail-open 照常写（去重面吞错不兜写面，同 fin_0336 判例）。
	BEGIN
		IF EXISTS (SELECT 1 FROM ops_event
			WHERE event IN ('升件','候票','观测') AND note LIKE prefix || '%'
			  AND ts > now() - interval '24 hours') THEN
			RETURN NULL;
		END IF;
	EXCEPTION WHEN OTHERS THEN
		NULL;
	END;

	-- O-69200① 复火冷却（fin_0336 恢复 + O-99540 Go 对齐：
	--   escpost.EscGate 计数面=event IN('升件','候票')——fin_0336 旧
	--   版只数 '升件'，三桶后候票行同样占冷却/预算账（与 Go 同判）；
	--   esc_scope='*'=类级聚合档冷却不适用（digest 聚合行不锁窗）；
	--   未销判据=升件#id 引证同式——已销复发=新事证放行。
	--   读败=不启用 fail-open（经济闸非安全闸，同 fin_0336 判例）。
	IF v_cls IS NOT NULL AND v_scp IS DISTINCT FROM '*' THEN
		BEGIN
			SELECT (value#>>'{}')::float8 INTO v_cd FROM app_config
				WHERE key = 'esc.cooldown_seconds.' || v_cls;
			IF v_cd > 0 AND v_scp IS NOT NULL AND EXISTS (
				SELECT 1 FROM ops_event e
				WHERE e.event IN ('升件','候票') AND e.esc_class=v_cls AND e.esc_scope=v_scp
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

	-- O-69200② 日预算（同上 event IN('升件','候票') 对齐 Go——
	--   观测桶不占预算账；UTC 日界同式）。列名必须表别名限定——
	--   esc_class 同名函数参，裸写=ambiguous 静默 fail-open
	--   （fin_0336 原生同病灶——生产预算闸从未生效，本票根修）。
	IF v_cls IS NOT NULL THEN
		BEGIN
			SELECT (value#>>'{}')::float8 INTO v_b FROM app_config
				WHERE key = 'esc.budget.' || v_cls;
			IF v_b > 0 THEN
				SELECT count(*) INTO v_n FROM ops_event e
					WHERE e.event IN ('升件','候票') AND e.esc_class=v_cls
					  AND e.ts >= date_trunc('day', now());
				IF v_n >= v_b THEN
					RETURN NULL;
				END IF;
			END IF;
		EXCEPTION WHEN OTHERS THEN
			NULL;
		END;
	END IF;

	INSERT INTO ops_event(seat, event, ticket, note, esc_class, esc_scope)
	VALUES (seat, v_evt, ticket, v_note,
		NULLIF(esc_class, ''), NULLIF(esc_scope, ''))
	RETURNING id INTO v_id;
	RETURN v_id;
END;
$fn$;

COMMENT ON FUNCTION ops_esc(text,text,text,text,text,text) IS
	'升件写径归一函件（O-30514+O-69200+O-70750+O-99540）——note=prefix——detail、24h前缀同窗去重(三事件族)、class/scope空→NULL、event=ops_triage_event三桶分诊、O-69200经济闸恢复(event IN升件/候票对齐escpost.EscGate;闸降SQL径RETURN NULL不落观测行=与Go径差异载明最小兼容)、成功返行id';

-- ══ ② ops_esc_pending 尾列 cluster_sig/first_seen/last_seen/hits ══
-- 现有列序/销判/簇折/valence/age_s 语义零改（fin_0307 版全量重述+
-- 尾列追加——OR REPLACE 只允许尾列新增）。聚合域=pend（未销成员）
-- 簇内：first_seen=min(ts) last_seen=max(ts) hits=count(*)；
-- cluster_sig=簇签原值（无签簇=NULL——dedepe 侧按 id 兜底）。
CREATE OR REPLACE VIEW ops_esc_pending AS
WITH esc AS MATERIALIZED (
	SELECT e.id, e.ts, e.seat, e.esc_class, e.esc_scope, e.note,
		COALESCE(vs.weight, vc.weight, 50) AS valence,
		EXTRACT(EPOCH FROM (now()-e.ts))::int AS age_s,
		COALESCE(
			(regexp_match(e.note, '#([0-9]+)'))[1],
			CASE WHEN e.ticket ~ '[0-9]{4,}'
				THEN (regexp_match(e.ticket, '([0-9]{4,})'))[1] END
		) AS cluster_sig
	FROM ops_event e
	LEFT JOIN ops_esc_valence vs ON vs.esc_key = e.esc_class||'/'||e.esc_scope
	LEFT JOIN ops_esc_valence vc ON vc.esc_key = e.esc_class
	WHERE e.event='升件' AND e.ts > now()-interval '7 days'
),
min_ts AS MATERIALIZED (SELECT min(ts) AS t FROM esc),
idrefs AS MATERIALIZED (
	SELECT x.ts AS xts, m.mm[1] AS ref_id
	FROM ops_event x
	CROSS JOIN LATERAL regexp_matches(x.note, '升件#([0-9]+)', 'g') AS m(mm)
	WHERE x.event IN ('处置','恢复') AND x.note LIKE '%升件#%' AND x.ts > (SELECT t FROM min_ts)
),
rangerefs AS MATERIALIZED (
	SELECT x.ts AS xts, (m.mm[1])::bigint AS lo, (m.mm[2])::bigint AS hi
	FROM ops_event x
	CROSS JOIN LATERAL regexp_matches(x.note, '升件#([0-9]+)-([0-9]+)', 'g') AS m(mm)
	WHERE x.event IN ('处置','恢复') AND x.note LIKE '%升件#%' AND x.ts > (SELECT t FROM min_ts)
),
sigrefs AS MATERIALIZED (
	SELECT x.ts AS xts, (m.mm[1]) AS sig
	FROM ops_event x
	CROSS JOIN LATERAL regexp_matches(x.note, '#([0-9]+)', 'g') AS m(mm)
	WHERE x.event='处置' AND x.note LIKE '%#%' AND x.ts > (SELECT t FROM min_ts)
	UNION
	SELECT x.ts, (regexp_match(x.ticket, '([0-9]{4,})'))[1]
	FROM ops_event x
	WHERE x.event='处置' AND x.ticket ~ '[0-9]{4,}' AND x.ts > (SELECT t FROM min_ts)
),
base AS (
	SELECT e.* FROM esc e
	WHERE NOT EXISTS (SELECT 1 FROM idrefs r WHERE r.xts > e.ts AND r.ref_id = e.id::text)
	  AND NOT EXISTS (SELECT 1 FROM rangerefs r WHERE r.xts > e.ts AND e.id BETWEEN r.lo AND r.hi)
),
pend AS (
	SELECT b.* FROM base b
	WHERE b.cluster_sig IS NULL OR NOT EXISTS (
		SELECT 1 FROM sigrefs r WHERE r.xts > b.ts AND r.sig = b.cluster_sig
	)
),
folded AS (
	SELECT p.*,
		MAX(p.valence) OVER (
			PARTITION BY COALESCE(p.cluster_sig, 'id:'||p.id::text)
		) AS cval
	FROM pend p
),
clu AS (
	SELECT COALESCE(p.cluster_sig, 'id:'||p.id::text) AS ckey,
		min(p.ts) AS first_seen, max(p.ts) AS last_seen, count(*) AS hits,
		max(p.cluster_sig) AS cluster_sig
	FROM pend p
	GROUP BY 1
),
latest AS (
	SELECT DISTINCT ON (COALESCE(cluster_sig, 'id:'||id::text))
		id, ts, seat, esc_class, esc_scope, note, age_s, cval, cluster_sig
	FROM folded
	ORDER BY COALESCE(cluster_sig, 'id:'||id::text), ts DESC, id DESC
)
SELECT l.id, l.ts, l.seat, l.esc_class, l.esc_scope, l.note,
	l.cval AS valence, l.age_s,
	l.cluster_sig, c.first_seen, c.last_seen, c.hits
FROM latest l
JOIN clu c ON c.ckey = COALESCE(l.cluster_sig, 'id:'||l.id::text);

COMMENT ON VIEW ops_esc_pending IS '未决升件+惧值+同根簇折叠(fin_0230 O-27914簇折语义;fin_0285 #49000读径提速40s→<1s;fin_0305 #54032销判限处置行——叙事行引id不销;fin_0307 #54285恢复行白名单回归修——探测席机器恢复行(event=恢复)复归销判闭集,工单/在办/收口叙事仍不销;fin_0385 O-99540尾列cluster_sig/first_seen/last_seen/hits=未销簇内聚合供CTO intake)——议程排序真源(valence DESC,age DESC;dispatch/会话/自态帧三面同读)';

-- ══ ③ ops_cto_triage() —— CTO 分诊唯一推荐写径 ══
-- 语义钉（设计§3.1）：
--   · target_type 闭集 hou/esc/desk；triage 闭集
--     cto_auto/cos_decision/owner_redline/noise_duplicate——非法 loud 拒；
--   · 目标必须真实存在：hou=ops_event event='候票' id；
--     esc=ops_event event='升件' id（在册与否不挡——已销升件仍可补分诊，
--     dedupe_key 按簇签派生与 pending 在册与否无关）；
--     desk=ops_ticket_desk id；
--   · dedupe_key 服务端计算调用方不得伪造：
--     hou 有 class+scope→hou:<class>:<scope> 否则 hou:<id>；
--     esc 簇签（派生式与 ops_esc_pending.cluster_sig 同源——成员行
--     自签即簇键，代表/成员行同键）→esc:<sig> 否则 esc:<id>；
--     desk→desk:<id>；
--   · pg_advisory_xact_lock(hashtext(dedupe_key)) 串行同键写；
--     同键最新分诊 sem 全字段同→返既有 id 幂等不重复插；
--   · 写 event='处置' seat='CTO' ticket='ctointake' note='分诊…'，
--     sem={rel,act='triage',triage,target_type,dedupe_key}+payload
--     关键字段（level/next/timebox_s/evidence/promoted_ticket/
--     blocked_reason/escalate_to/reopen/reopen_reason）——
--     act='triage' 经 ops_act_parse sem.act 覆盖入 ops_event_act
--     投影（不直写 act 表）；
--   · 误销防线：note 生成文本禁 '#<digits>' 全形（spec 三前缀
--     升件#/候票#/工单# 是子集——ops_esc_pending sigrefs 销判吃
--     处置行 note 任意 '#数字'，裸引用与三前缀同害故闸升级全形）；
--     payload 自由文本字段分层禁：入 note 字段（reason/next/
--     reopen_reason）禁 '#<digits>'；sem-only 字段（evidence/
--     blocked_reason/escalate_to/promoted_ticket）禁 spec 三前缀
--     形（evidence 引「ops_event#123」类裸引不害销判、留 sem 不
--     落 note——判据按实际消费面分层不一刀切误伤取证引证）；
--   · evidence 必填；cos_decision/owner_redline 必 escalate_to；
--     owner_redline 禁 promoted_ticket（红线件禁自动激活语义）；
--   · desk 目标已 closed∨最新 act='receipt' 缺省拒——防 triage 行
--     意外复活已收口票（latest-act 解读被改）；显式 reopen=true
--     且 reopen_reason 非空净方放行；
--   · noise_duplicate 只关 intake 投影项不自动销源——结构保证：
--     分诊行不产生任何销判引证形。
CREATE OR REPLACE FUNCTION ops_cto_triage(
	p_target_type text, p_target_id bigint, p_triage text,
	p_payload jsonb DEFAULT '{}'::jsonb
) RETURNS bigint
LANGUAGE plpgsql AS $fn$
DECLARE
	v_cls text; v_scp text; v_sig text;
	v_key text; v_id bigint; v_dup bigint; v_old_sem jsonb; v_sem jsonb;
	v_note text;
	v_evidence text; v_next text; v_reason text; v_blocked text;
	v_esc_to text; v_promo text; v_rreason text;
	v_level int; v_tb int; v_reopen boolean := false;
	v_desk_closed boolean; v_desk_latest text;
	c_forbid3 text := '(升件|候票|工单)#[0-9]';
BEGIN
	-- 闭集校验（loud 拒——非法词不落行）
	IF p_target_type NOT IN ('hou','esc','desk') THEN
		RAISE EXCEPTION 'ops_cto_triage: target_type=% 非法——闭集=hou/esc/desk', p_target_type;
	END IF;
	IF p_triage NOT IN ('cto_auto','cos_decision','owner_redline','noise_duplicate') THEN
		RAISE EXCEPTION 'ops_cto_triage: triage=% 非法——闭集=cto_auto/cos_decision/owner_redline/noise_duplicate', p_triage;
	END IF;
	IF p_target_id IS NULL THEN
		RAISE EXCEPTION 'ops_cto_triage: target_id 必填';
	END IF;

	-- 目标存在性 + 服务端 dedupe_key
	IF p_target_type = 'hou' THEN
		SELECT e.esc_class, e.esc_scope INTO v_cls, v_scp
		  FROM ops_event e WHERE e.id = p_target_id AND e.event = '候票';
		IF NOT FOUND THEN
			RAISE EXCEPTION 'ops_cto_triage: hou 目标 id=% 不存在或非候票行', p_target_id;
		END IF;
		IF NULLIF(v_cls,'') IS NOT NULL AND NULLIF(v_scp,'') IS NOT NULL THEN
			v_key := 'hou:'||v_cls||':'||v_scp;
		ELSE
			v_key := 'hou:'||p_target_id;
		END IF;
	ELSIF p_target_type = 'esc' THEN
		SELECT e.esc_class, e.esc_scope INTO v_cls, v_scp
		  FROM ops_event e WHERE e.id = p_target_id AND e.event = '升件';
		IF NOT FOUND THEN
			RAISE EXCEPTION 'ops_cto_triage: esc 目标 id=% 不存在或非升件行', p_target_id;
		END IF;
		-- 簇签与 ops_esc_pending.cluster_sig 同派生式（fin_0307 esc CTE
		-- 逐字）——成员行自签即簇键，代表/成员同键幂等不漂。
		SELECT COALESCE(
				(regexp_match(e.note, '#([0-9]+)'))[1],
				CASE WHEN e.ticket ~ '[0-9]{4,}'
					THEN (regexp_match(e.ticket, '([0-9]{4,})'))[1] END
			) INTO v_sig
		  FROM ops_event e WHERE e.id = p_target_id;
		v_key := CASE WHEN v_sig IS NOT NULL THEN 'esc:'||v_sig ELSE 'esc:'||p_target_id END;
	ELSE -- desk
		SELECT d.closed INTO v_desk_closed FROM ops_ticket_desk d WHERE d.id = p_target_id;
		IF NOT FOUND THEN
			RAISE EXCEPTION 'ops_cto_triage: desk 目标 id=% 不在票桌', p_target_id;
		END IF;
		v_key := 'desk:'||p_target_id;
	END IF;

	-- payload 提取+分层禁则校验
	v_evidence := NULLIF(btrim(COALESCE(p_payload->>'evidence','')),'');
	IF v_evidence IS NULL THEN
		RAISE EXCEPTION 'ops_cto_triage: evidence 必填——无证据分诊拒写';
	END IF;
	IF v_evidence ~ c_forbid3 THEN
		RAISE EXCEPTION 'ops_cto_triage: evidence 禁含 升件#/候票#/工单# 引证形（误销防线）';
	END IF;
	v_next := NULLIF(btrim(COALESCE(p_payload->>'next','')),'');
	IF v_next ~ '#[0-9]' THEN
		RAISE EXCEPTION 'ops_cto_triage: next 入 note——禁 #<digits> 引证形（sigrefs 销判消费面）';
	END IF;
	v_reason := NULLIF(btrim(COALESCE(p_payload->>'reason','')),'');
	IF v_reason ~ '#[0-9]' THEN
		RAISE EXCEPTION 'ops_cto_triage: reason 入 note——禁 #<digits> 引证形（sigrefs 销判消费面）';
	END IF;
	v_blocked := NULLIF(btrim(COALESCE(p_payload->>'blocked_reason','')),'');
	IF v_blocked ~ c_forbid3 THEN
		RAISE EXCEPTION 'ops_cto_triage: blocked_reason 禁含 升件#/候票#/工单# 引证形';
	END IF;
	v_esc_to := NULLIF(btrim(COALESCE(p_payload->>'escalate_to','')),'');
	IF v_esc_to ~ c_forbid3 THEN
		RAISE EXCEPTION 'ops_cto_triage: escalate_to 禁含 升件#/候票#/工单# 引证形';
	END IF;
	v_promo := NULLIF(btrim(COALESCE(p_payload->>'promoted_ticket','')),'');
	IF v_promo ~ c_forbid3 THEN
		RAISE EXCEPTION 'ops_cto_triage: promoted_ticket 禁含 升件#/候票#/工单# 引证形';
	END IF;
	v_level := NULLIF(p_payload->>'level','')::int;
	v_tb := NULLIF(p_payload->>'timebox_s','')::int;

	-- 分诊闭集语义闸
	IF p_triage IN ('cos_decision','owner_redline') AND v_esc_to IS NULL THEN
		RAISE EXCEPTION 'ops_cto_triage: % 必须 escalate_to——只写事实包不自动激活', p_triage;
	END IF;
	IF p_triage = 'owner_redline' AND v_promo IS NOT NULL THEN
		RAISE EXCEPTION 'ops_cto_triage: owner_redline 禁 promoted_ticket——红线件禁自动激活语义';
	END IF;

	-- desk 目标复活闸：closed∨有效 receipt 缺省拒；reopen=true+理由放行
	IF p_target_type = 'desk' THEN
		SELECT a.act INTO v_desk_latest
		  FROM ops_event_act a
		 WHERE a.rel = p_target_id AND a.act IS NOT NULL
		 ORDER BY a.ts DESC, a.id DESC LIMIT 1;
		IF COALESCE(v_desk_closed,false) OR v_desk_latest = 'receipt' THEN
			v_reopen := COALESCE((p_payload->>'reopen')::boolean, false);
			IF NOT v_reopen THEN
				RAISE EXCEPTION 'ops_cto_triage: desk#% 已closed/有效receipt——缺省拒绝防复活已收口票（reopen=true+reopen_reason 除外）', p_target_id;
			END IF;
			v_rreason := NULLIF(btrim(COALESCE(p_payload->>'reopen_reason','')),'');
			IF v_rreason IS NULL OR v_rreason ~ '#[0-9]' THEN
				RAISE EXCEPTION 'ops_cto_triage: reopen=true 须 reopen_reason 非空且净（入 note 禁 #<digits>）';
			END IF;
		END IF;
	END IF;

	-- 同键串行 + 幂等（同键最新分诊 sem 全同→返既有 id）
	PERFORM pg_advisory_xact_lock(hashtext(v_key));
	SELECT e.id, e.sem INTO v_dup, v_old_sem
	  FROM ops_event e
	 WHERE e.seat='CTO' AND e.event='处置' AND e.ticket='ctointake'
	   AND e.sem->>'act'='triage' AND e.sem->>'dedupe_key' = v_key
	 ORDER BY e.id DESC LIMIT 1;

	-- 生成 note（分诊前缀=矩阵 note_like 闸钥；全形禁 #<digits>——
	--   sigrefs/idrefs 销判消费处置行 note，三前缀只是子集）
	v_note := '分诊 '||p_target_type||':'||p_target_id||' '||p_triage
		|| COALESCE(' — '||v_reason,'')
		|| COALESCE('; next='||v_next,'')
		|| COALESCE('; timebox='||v_tb||'s','')
		|| COALESCE('; reopen='||v_rreason,'');
	IF v_note ~ '#[0-9]' THEN
		RAISE EXCEPTION 'ops_cto_triage: 生成 note 含 #<digits> 引证形——误销防线拒写';
	END IF;

	v_sem := jsonb_build_object(
		'rel', p_target_id,
		'act', 'triage',
		'triage', p_triage,
		'target_type', p_target_type,
		'dedupe_key', v_key,
		'level', v_level,
		'next', v_next,
		'timebox_s', v_tb,
		'evidence', v_evidence,
		'promoted_ticket', v_promo,
		'blocked_reason', v_blocked,
		'escalate_to', v_esc_to,
		'reopen', v_reopen,
		'reopen_reason', v_rreason
	);

	IF v_dup IS NOT NULL AND v_old_sem = v_sem THEN
		RETURN v_dup; -- 幂等：同键同参不重复插行
	END IF;

	INSERT INTO ops_event(seat, event, ticket, note, sem)
	VALUES ('CTO','处置','ctointake', v_note, v_sem)
	RETURNING id INTO v_id;
	RETURN v_id;
END;
$fn$;

COMMENT ON FUNCTION ops_cto_triage(text,bigint,text,jsonb) IS
	'CTO分诊唯一推荐写径(O-99540设计票A)——闭集hou/esc/desk+四态triage、服务端dedupe_key、advisory锁同键串行、sem全同幂等、evidence必填、cos/owner必escalate_to、owner禁promoted、desk closed/receipt缺省拒(reopen+理由放行)、note禁#数字误销防线';

-- ══ ④ sem_matrix 放行 CTO 分诊写径（只分诊前缀——generic处置权不授） ══
INSERT INTO ops_event_sem_matrix(event,seat,note_like,basis) VALUES
	('处置','CTO','分诊%','O-99540 CTO分诊写径——仅放开分诊前缀处置行,CTO generic处置权不授')
ON CONFLICT (event,seat) DO NOTHING;

-- ══ ⑤ ops_cto_intake 只读 view —— hou/esc/desk 三 lane ══
-- lane 源：hou=ops_event event='候票'(30d窗,fin_0380工程桶主进水口)
--   聚合 hou:<class>:<scope>∣hou:<id>;源关闭=既有「候票#<id> 销」
--   处置/恢复行（playbook-esc口径——销判正则族同工单#/升件#判例
--   含不销/勿销/暂销/缓销/误销豁免，只读不新造）。
--   esc=ops_esc_pending 未决升件（尾列簇聚合）；desk=ops_ticket_desk
--   未closed未promoted（观测机器桶不进默认intake）。
-- state/triage=同 dedupe_key 最新 CTO 分诊 sem 派生（tri CTE 取
--   sem 真源不建平行账）：无分诊=open；cto_auto=triaged；
--   cos_decision=waiting_cos；owner_redline=waiting_owner；
--   promoted_ticket=promoted；blocked_reason=blocked；
--   noise_duplicate∨源已关=closed。
CREATE OR REPLACE VIEW ops_cto_intake AS
WITH tri AS (
	SELECT DISTINCT ON (e.sem->>'dedupe_key')
		e.sem->>'dedupe_key' AS dk, e.id AS triage_id, e.ts AS triage_ts, e.sem
	FROM ops_event e
	WHERE e.seat='CTO' AND e.event='处置' AND e.ticket='ctointake'
	  AND e.sem->>'act'='triage' AND NULLIF(e.sem->>'dedupe_key','') IS NOT NULL
	ORDER BY e.sem->>'dedupe_key', e.id DESC
),
hou_raw AS (
	SELECT e.id, e.ts, e.esc_class, e.esc_scope, e.note,
		CASE WHEN NULLIF(e.esc_class,'') IS NOT NULL AND NULLIF(e.esc_scope,'') IS NOT NULL
		     THEN 'hou:'||e.esc_class||':'||e.esc_scope
		     ELSE 'hou:'||e.id END AS dk
	FROM ops_event e
	WHERE e.event='候票' AND e.ts > now()-interval '30 days'
),
hou_agg AS (
	SELECT dk, min(ts) AS first_seen, max(ts) AS last_seen, count(*) AS hits
	FROM hou_raw GROUP BY dk
),
hou_rep AS (
	SELECT DISTINCT ON (dk) dk, id, ts, esc_class, esc_scope, note
	FROM hou_raw ORDER BY dk, ts DESC, id DESC
),
hou_closed AS (
	SELECT DISTINCT r.dk
	FROM hou_raw r
	WHERE EXISTS (
		SELECT 1 FROM ops_event x
		WHERE x.event IN ('处置','恢复') AND x.ts > r.ts
		  AND x.ts > now()-interval '60 days'
		  AND x.note ~ ('候票#'||r.id::text||'([ ]{0,2}(销案|已销|销票|销[——：:，,+$]|销$|裁定落\+销)|[-—][0-9]+[ ]*销)')
		  AND x.note !~ ('候票#'||r.id::text||'[^—#]{0,20}(不销|勿销|暂销|缓销|误销)')
	)
),
hou AS (
	SELECT 'hou'::text AS source, hr.id AS target_id, hr.dk AS dedupe_key,
		hr.esc_class AS class, hr.esc_scope AS scope,
		NULL::int AS valence,
		ha.first_seen, ha.last_seen, ha.hits,
		hr.note, hr.ts,
		(hc.dk IS NOT NULL) AS src_closed,
		NULL::int AS dlevel
	FROM hou_rep hr
	JOIN hou_agg ha ON ha.dk = hr.dk
	LEFT JOIN hou_closed hc ON hc.dk = hr.dk
),
esc AS (
	SELECT 'esc'::text AS source, p.id AS target_id,
		'esc:'||COALESCE(p.cluster_sig, p.id::text) AS dedupe_key,
		p.esc_class AS class, p.esc_scope AS scope,
		p.valence,
		p.first_seen, p.last_seen, p.hits,
		p.note, p.ts,
		false AS src_closed,
		NULL::int AS dlevel
	FROM ops_esc_pending p
),
desk AS (
	SELECT 'desk'::text AS source, d.id AS target_id, 'desk:'||d.id AS dedupe_key,
		d.tier AS class,
		COALESCE(NULLIF(d.anchor_ref,''), d.ticket_no::text, 'id:'||d.id) AS scope,
		NULL::int AS valence,
		d.filed_ts AS first_seen, d.filed_ts AS last_seen, 1::bigint AS hits,
		d.note, d.filed_ts AS ts,
		false AS src_closed,
		d.level AS dlevel
	FROM ops_ticket_desk d
	WHERE d.closed IS NOT TRUE AND d.promoted IS NOT TRUE
),
all_lane AS (
	SELECT * FROM hou UNION ALL SELECT * FROM esc UNION ALL SELECT * FROM desk
),
fin AS (
	SELECT l.source, l.target_id, l.dedupe_key, l.class, l.scope, l.valence,
		l.first_seen, l.last_seen, l.hits,
		CASE
			WHEN l.src_closed THEN 'closed'
			WHEN t.sem IS NULL THEN 'open'
			WHEN NULLIF(t.sem->>'promoted_ticket','') IS NOT NULL THEN 'promoted'
			WHEN NULLIF(t.sem->>'blocked_reason','') IS NOT NULL THEN 'blocked'
			WHEN t.sem->>'triage'='noise_duplicate' THEN 'closed'
			WHEN t.sem->>'triage'='cto_auto' THEN 'triaged'
			WHEN t.sem->>'triage'='cos_decision' THEN 'waiting_cos'
			WHEN t.sem->>'triage'='owner_redline' THEN 'waiting_owner'
			ELSE 'open'
		END AS state,
		t.sem->>'triage' AS triage,
		CASE
			WHEN t.sem->>'level' ~ '^[0-9]+$' THEN (t.sem->>'level')::int
			WHEN l.source='desk' THEN COALESCE(l.dlevel, 2)
			WHEN l.source='esc' THEN CASE WHEN l.valence>=80 THEN 1 WHEN l.valence>=55 THEN 2 ELSE 3 END
			ELSE 2
		END AS prio,
		left(l.note, 120) AS title,
		t.sem->>'evidence' AS evidence,
		left(l.note, 200) AS note,
		EXTRACT(EPOCH FROM (now()-l.first_seen))::int AS age_s,
		CASE WHEN t.triage_id IS NOT NULL
			THEN 'triage:'||COALESCE(t.sem->>'triage','?')||'@'||to_char(t.triage_ts,'MM-DD HH24:MI')
			ELSE NULL END AS last_action,
		t.sem->>'next' AS next_step,
		CASE WHEN t.sem->>'timebox_s' ~ '^[0-9]+$'
			THEN t.triage_ts + ((t.sem->>'timebox_s')::int || ' seconds')::interval
			ELSE NULL END AS timeout_ts,
		t.sem->>'blocked_reason' AS blocked_reason,
		t.sem->>'escalate_to' AS escalate_to
	FROM all_lane l
	LEFT JOIN tri t ON t.dk = l.dedupe_key
)
SELECT source, target_id, dedupe_key, class, scope, valence,
	first_seen, last_seen, hits, state, triage, prio, title, evidence,
	note, age_s, last_action, next_step, timeout_ts, blocked_reason, escalate_to
FROM fin;

COMMENT ON VIEW ops_cto_intake IS 'CTO需求自取环只读投影(O-99540票A)——hou/esc/desk三lane合并自ops_event真源(候票/升件pending/票桌),dedupe_key服务端同源,first/last/hits簇内聚合,state/triage由最新CTO分诊sem派生不建平行账;观测机器桶不进默认intake';

-- 读面授权（fin_0182/fin_0154 同族口径——闸判据/派生面读角色）：
DO $$
BEGIN
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='roster_rw') THEN
		EXECUTE 'GRANT SELECT ON ops_cto_intake TO roster_rw';
	END IF;
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='o_fin_ro') THEN
		EXECUTE 'GRANT SELECT ON ops_cto_intake TO o_fin_ro';
	END IF;
	IF EXISTS (SELECT FROM pg_roles WHERE rolname='review_rw') THEN
		EXECUTE 'GRANT SELECT ON ops_cto_intake TO review_rw';
	END IF;
END $$;
