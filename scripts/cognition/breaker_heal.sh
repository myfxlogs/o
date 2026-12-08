#!/usr/bin/env bash
# breaker_heal.sh —— 预算闸日界自愈+事故型升件+cognition_daily 帽制量表
# （工单O-70020「跳了闸没人知道」病根拔除——12-05 实证：daily_sessions
# 24/24 撞顶→tripped sticky 置位后只停不复=「日配额的帽,无期的刑」→
# 20h 脑死亡业主人肉点破才案发；跳闸只落 10min 节流量表行无升件）。
# 挂 dispatch.sh 唤知拍（15min）——拍内细胞层同 sessionpulse/
# closeoutcert 先例不立登记。三件：
#   ① 日界自愈：tripped=true ∧ 当日 sessions+1≤额 ∧ prompt≤额
#     （sessions 席集必须与 budget_gate.sh 同七席口径含复审机——
#     O-80159 实证漏计复审机致 28/36 假额内自愈后 34s 复跳）
#     （计数器回额内=物理事实,不猜不宽免)→机械复位 false+参数调整行
#     载证据（破因回查+当日计数）。事故型（单日 token>80%额∨单场
#     weighted 巨烧>5M∨破因未载）仍自愈但 ops_esc 升件「请业主审」
#     ——活着候审非脑死亡候审;复位权不剥夺（业主判异常可再手动置回,
#     自愈只不剥夺「不死」不剥夺「不审」）。
#   ② 跳闸即升件在 budget_gate.sh trip() 同写径（本件不重复——
#     scope=budget_tripped class=资金闸 valence90 档）。
#   ③ cognition_daily 量表：昨日 sessions/prompt 用额、inflight 帽杀
#     三维（唤起败 reason=inflight_cap_*——帽杀逐场账非升件去重账）、
#     果败比、跳闸/自愈计数、帽值快照——每日一行当日零行才写
#     （帽制重校效果数据说话后评,不靠猜）。
# 读败面：键缺/型坏/计数读败=本拍跳过自愈不猜（fail-closed 不复位
# ——复位须物理事实同闸判例）；量表行照写不虚构（读败段 SQL COALESCE
# 兜底显原值）。细胞件语义：任何败=本拍静默,主触发面不受阻。
set -u
SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
[ -n "$DSN" ] || exit 0 # tolerate: 细胞件——DSN 读不出=本拍静默

# ── ③ cognition_daily 帽制量表（昨日整日口径=重校效果后评单元;
#    库内单语句取全——帽值/计数同库自洽,当日零行才写幂等）──────────
psql "$DSN" -qAt <<'SQL' >/dev/null 2>&1 || true # tolerate: 量表写败=下拍补(当日幂等)
INSERT INTO ops_event(seat,event,ticket,note)
SELECT '探测席','量表','cognition_daily',
 '日='||to_char(current_date-1,'YYYY-MM-DD')
 ||' sessions='||a.sess||'/'||a.sess_cap
 ||' prompt='||a.prompt||'/'||a.prompt_cap
 ||' 帽杀[s='||a.kill_steps||' w='||a.kill_wall||' p='||a.kill_prompt||']'
 ||' 果='||a.ok||' 败='||a.bad
 ||' 帽值[i='||a.ic_steps||'/'||a.ic_wall||'/'||a.ic_prompt
 ||' sess='||a.sm_steps||'/'||a.sm_prompt||']'
 ||' 跳='||a.trips||' 愈='||a.heals||' tripped='||a.flag
FROM (
 SELECT
  (SELECT count(*) FROM ops_event WHERE event='唤起'
    AND ts>=current_date-1 AND ts<current_date
    AND seat IN ('唤知机','施工机','自我机','研究机','审计机','做梦机','复审机')) AS sess,
  (SELECT COALESCE(value#>>'{}','?') FROM app_config
    WHERE key='cognition.budget.daily_sessions') AS sess_cap,
  (SELECT COALESCE(sum(prompt_delta),0)::bigint FROM fin_llm_usage
    WHERE ts>=current_date-1 AND ts<current_date) AS prompt,
  (SELECT COALESCE(value#>>'{}','?') FROM app_config
    WHERE key='cognition.budget.daily_prompt_tokens') AS prompt_cap,
  (SELECT count(*) FROM ops_event WHERE event='唤起败'
    AND ts>=current_date-1 AND ts<current_date
    AND note ~ 'reason=inflight_cap_steps([^0-9A-Za-z_-]|$)') AS kill_steps,
  (SELECT count(*) FROM ops_event WHERE event='唤起败'
    AND ts>=current_date-1 AND ts<current_date
    AND note ~ 'reason=inflight_cap_wallclock([^0-9A-Za-z_-]|$)') AS kill_wall,
  (SELECT count(*) FROM ops_event WHERE event='唤起败'
    AND ts>=current_date-1 AND ts<current_date
    AND note ~ 'reason=inflight_cap_prompt([^0-9A-Za-z_-]|$)') AS kill_prompt,
  (SELECT count(*) FROM ops_event WHERE event='唤起果'
    AND ts>=current_date-1 AND ts<current_date) AS ok,
  (SELECT count(*) FROM ops_event WHERE event='唤起败'
    AND ts>=current_date-1 AND ts<current_date) AS bad,
  (SELECT COALESCE(value#>>'{}','?') FROM app_config
    WHERE key='cognition.budget.inflight_max_steps') AS ic_steps,
  (SELECT COALESCE(value#>>'{}','?') FROM app_config
    WHERE key='cognition.budget.inflight_max_wallclock_s') AS ic_wall,
  (SELECT COALESCE(value#>>'{}','?') FROM app_config
    WHERE key='cognition.budget.inflight_max_prompt_tokens') AS ic_prompt,
  (SELECT COALESCE(value#>>'{}','?') FROM app_config
    WHERE key='cognition.budget.session_max_steps') AS sm_steps,
  (SELECT COALESCE(value#>>'{}','?') FROM app_config
    WHERE key='cognition.budget.session_max_prompt_tokens') AS sm_prompt,
  (SELECT count(*) FROM ops_event WHERE event='参数调整'
    AND ts>=current_date-1 AND ts<current_date
    AND note LIKE 'key=cognition.budget.tripped%新=true%') AS trips,
  (SELECT count(*) FROM ops_event WHERE event='参数调整'
    AND ts>=current_date-1 AND ts<current_date
    AND note LIKE '%breaker_heal%') AS heals,
  (SELECT COALESCE(value#>>'{}','?') FROM app_config
    WHERE key='cognition.budget.tripped') AS flag
) a
WHERE NOT EXISTS (SELECT 1 FROM ops_event x WHERE x.event='量表'
  AND x.ticket='cognition_daily' AND x.ts>current_date)
SQL

# ── ① 日界自愈 ────────────────────────────────────────────────────
# 键读面（tripped/双帽/巨烧折扣——缺键型坏=不自愈不猜）。
KV=$(psql "$DSN" -qAt -F'|' -c "SELECT key, value#>>'{}' FROM app_config WHERE key IN
	('cognition.budget.tripped','cognition.budget.daily_sessions',
	 'cognition.budget.daily_prompt_tokens','cognition.inflight.cache_discount')" 2>/dev/null)
TRIPPED=""; MAX_SESS=""; MAX_PROMPT=""; DISC_RAW=""
while IFS='|' read -r k v; do
	case "$k" in
		cognition.budget.tripped) TRIPPED=$v ;;
		cognition.budget.daily_sessions) MAX_SESS=$v ;;
		cognition.budget.daily_prompt_tokens) MAX_PROMPT=$v ;;
		cognition.inflight.cache_discount) DISC_RAW=$v ;;
	esac
done <<< "$KV"
[ "$TRIPPED" = "true" ] || exit 0
[[ "$MAX_SESS" =~ ^[0-9]+$ && "$MAX_PROMPT" =~ ^[0-9]+$ ]] || exit 0

# 当日计数（budget_gate 同口径同席表——读败=不复位 fail-closed）。
SESS_USED=$(psql "$DSN" -qAt -c "SELECT count(*) FROM ops_event
	WHERE event='唤起' AND ts>current_date
	AND seat IN ('唤知机','施工机','自我机','研究机','审计机','做梦机','复审机')" 2>/dev/null)
PROMPT_USED=$(psql "$DSN" -qAt -c "SELECT COALESCE(sum(prompt_delta),0)::bigint
	FROM fin_llm_usage WHERE ts>current_date" 2>/dev/null)
[[ "$SESS_USED" =~ ^[0-9]+$ && "$PROMPT_USED" =~ ^[0-9]+$ ]] || exit 0

# 在额内=物理事实（sessions 用 gate 同式 +1 留槽防愈后即再跳振荡;
# prompt 同式）。超额=今日配额真耗——维持 tripped 等明日界。
{ [ $((SESS_USED + 1)) -le "$MAX_SESS" ] && [ "$PROMPT_USED" -le "$MAX_PROMPT" ]; } || exit 0

# 破因回查——最新一行参数调整（方向+证据一体）：新=true=闸置位证据行;
# 新=false 在先=当前 true 系复位后人工再置/无闸证据=破因未载保守判事故型。
TRIP_LINE=$(psql "$DSN" -qAt -c "SELECT ts::date, note FROM ops_event
	WHERE event='参数调整' AND note LIKE 'key=cognition.budget.tripped%'
	ORDER BY id DESC LIMIT 1" 2>/dev/null)
TRIP_DAY=""; TRIP_NOTE=""
case "$TRIP_LINE" in *'|'*) TRIP_DAY=${TRIP_LINE%%|*}; TRIP_NOTE=${TRIP_LINE#*|} ;; esac

BROKEN=""; ACC=0; ACC_WHY=""
case "$TRIP_NOTE" in
	*新=true*证据=budget_gate*破因=*)
		BROKEN=$(printf '%s' "$TRIP_NOTE" | grep -oE '破因=[^ ]+' | head -1 | cut -d= -f2)
		PTP=$(printf '%s' "$TRIP_NOTE" | grep -oE 'prompt_delta=[0-9]+/[0-9]+' | head -1 | cut -d= -f2-)
		TU=${PTP%/*}; TC=${PTP#*/}
		# 事故型①单日token破80%额——闸记 prompt_delta 用/额 复算
		# （整数交叉乘防浮点；读不出=该判据不适用非判事故）。
		if [ -n "$TU" ] && [ -n "$TC" ] && [ "$TC" -gt 0 ] \
			&& [ $((TU * 5)) -gt $((TC * 4)) ]; then
			ACC=1; ACC_WHY="单日token破80%额(${TU}/${TC})"
		fi
		# 事故型②单场巨烧——置位日 session_id 维 weighted
		# （fresh+cached×discount 同 run.sh 帽口径 L1 成本加权钦定;
		#  raw 口径 cache-read 冤案已裁——raw>5M 常态误报实证 12-05
		#  全员 7-9.6M raw/fresh 仅 0.1-0.5M）。折扣键缺/坏=1.0 全价
		#  维现状（run.sh 同判例——事故判宁严勿宽）。
		if [ "$ACC" = 0 ] && [ -n "$TRIP_DAY" ]; then
			DISC=0.1 # 键缺=业主钉值(run.sh 同钉)
			if [ -n "$DISC_RAW" ]; then
				[[ "$DISC_RAW" =~ ^(0(\.[0-9]+)?|1(\.0+)?)$ ]] && DISC=$DISC_RAW || DISC=1.0
			fi # 键坏/越域=1.0 全价维现状(run.sh 同判例——事故判宁严勿宽)
			MAXW=$(printf '%s\n' "SELECT COALESCE(max(w),0)::bigint FROM (
	SELECT session_id, sum(
		GREATEST(COALESCE(prompt_delta,0)-LEAST(COALESCE(cached_delta,0),COALESCE(prompt_delta,0)),0)
		+ LEAST(COALESCE(cached_delta,0),COALESCE(prompt_delta,0)) * :disc) AS w
	FROM fin_llm_usage
	WHERE ts>=:'tripday'::date AND ts<:'tripday'::date+interval '1 day'
	GROUP BY session_id) s" \
				| psql "$DSN" -qAt -v tripday="$TRIP_DAY" -v disc="$DISC" 2>/dev/null)
			if [[ "$MAXW" =~ ^[0-9]+$ ]] && [ "$MAXW" -gt 5000000 ]; then
				ACC=1; ACC_WHY="单场巨烧>${MAXW}tok(weighted>5M)"
			fi
		fi
		;;
	*) ACC=1; ACC_WHY="破因未载(复位后再置/无闸证据行——保守请业主审)" ;;
esac

# 复位——value='true' 守护谓词防覆写竞态（读-写窗内人工再置不误销
# 新跳闸；0 行命中=期间已被翻动,不落审计行不重复写）。
HEALED=$(printf '%s\n' "UPDATE app_config SET value='false'::jsonb WHERE key='cognition.budget.tripped' AND value='true'::jsonb RETURNING key" \
	| psql "$DSN" -qAt 2>/dev/null)
[ -n "$HEALED" ] || exit 0

# 参数调整审计行——破因回查+当日计数+事故判据全载（量表非升件,
# 常规型不骚扰业主;事故型升件在下）。
printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
	VALUES('MECH','参数调整','',:'note')" \
	| psql "$DSN" -qAt -v note="key=cognition.budget.tripped 旧=true 新=false 证据=breaker_heal 日界自愈(O-70020)——破因=${BROKEN:-unrecorded} 当日 sessions=${SESS_USED}/${MAX_SESS} prompt=${PROMPT_USED}/${MAX_PROMPT}${ACC:+ 事故型=$ACC_WHY}——计数器回额内物理复位;复位权仍归业主显式写径" \
	>/dev/null 2>&1 || true # tolerate: 审计行写败=复位已成,下拍 tripped=false 不再入此径

# 事故型升件——活着候审:自愈保证不死,升件保证人看见;业主判异常
# 可再手动置回(复位权不剥夺)。prefix 日界=当日去重键。
if [ "$ACC" = 1 ]; then
	"$SCRIPT_DIR/escalate.sh" 'MECH' '' '资金闸' 'budget_tripped' \
		"budget_tripped_selfheal_$(date +%F)" \
		"日界自愈已复位事故型跳闸——请业主审:破因=${BROKEN:-unrecorded} 判据=$ACC_WHY 当日 sessions=${SESS_USED}/${MAX_SESS} prompt=${PROMPT_USED}/${MAX_PROMPT};复位=计数器回额内物理事实非免审;判异常可再手动置回 cognition.budget.tripped=true" \
		|| true # tolerate: 升件径败=参数调整行已载事故判据,末环静默退
fi
exit 0
