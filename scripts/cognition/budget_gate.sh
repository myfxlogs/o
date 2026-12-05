#!/usr/bin/env bash
# budget_gate.sh —— 自主 LLM 唤起统一预算闸（O-59240/cognition-economics.md §2.3 钦定）。
# 六类 dispatcher（cognition/worker/self/research/audit/dream）在跨机锁/systemd-run
# 前的唯一调用面——判径单点禁各写一份；机械件（探测/采集/部署/账）不经此闸。
# dream 角色附加专帽 cognition.budget.dream_daily_tokens（O-60770——做梦日耗
# ≤醒着日预算 5%，键缺/读败=fail-closed）。
# 用法: budget_gate.sh <role> <trigger-note>
#   rc0=放行且落 budget_admit 量表行（role/sessions/prompt/limits/trigger 机读）；
#   rc1=阻止——budget_block 量表行 10min 节流（量表非升件=不自喂唤）。
# 判据序（全 fail-closed）：
#   ① cognition.autonomy.enabled=true（owner——缺省 false 冻结位）
#   ② cognition.budget.tripped=false（dm——系统闸写，置位后只停不复）
#   ③ 当日 sessions+1 ≤ cognition.budget.daily_sessions（五座唤起行合计）
#   ④ 当日 Σ prompt_delta ≤ cognition.budget.daily_prompt_tokens
#   ③④破=机械置 tripped=true 并落 参数调整 行（证据=破项机读）；
#   DSN/键缺/型坏/计数读败=block（不猜默认不放行）。
set -u
ROLE=${1:?usage: budget_gate.sh <role> <trigger-note>}
TRIGGER=${2:-}
SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
[ -n "$DSN" ] || { echo "[budget-gate] FIN_PG_DSN 读不出($ENVF)——fail-closed block" >&2; exit 1; }

# 角色→机器席（admit/block 账行 seat——与唤起行分账面同源）。
case "$ROLE" in
	cognition) SEAT=唤知机 ;; worker) SEAT=施工机 ;; self) SEAT=自我机 ;;
	research) SEAT=研究机 ;; audit) SEAT=审计机 ;;
	dream) SEAT=做梦机 ;;
	*) echo "[budget-gate] role 非法: $ROLE" >&2; exit 1 ;;
esac

# 键读面（jsonb 标量 #>>'{}' 出裸文——bool/数直取,串去引号）。
KV=$(psql "$DSN" -qAt -F'|' -c "SELECT key, value#>>'{}' FROM app_config WHERE key IN
	('cognition.autonomy.enabled','cognition.budget.tripped',
	 'cognition.budget.daily_sessions','cognition.budget.daily_prompt_tokens')" 2>/dev/null)
AUTONOMY=""; TRIPPED=""; MAX_SESS=""; MAX_PROMPT=""
while IFS='|' read -r k v; do
	case "$k" in
		cognition.autonomy.enabled) AUTONOMY=$v ;;
		cognition.budget.tripped) TRIPPED=$v ;;
		cognition.budget.daily_sessions) MAX_SESS=$v ;;
		cognition.budget.daily_prompt_tokens) MAX_PROMPT=$v ;;
	esac
done <<< "$KV"

block() { # $1=reason——量表行 10min 节流（量表非升件不自喂唤;写败=本拍仅 stderr）
	local r=$1
	echo "[budget-gate] BLOCK role=$ROLE reason=$r" >&2
	printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
		SELECT :'seat','量表','budget_block',:'note'
		WHERE NOT EXISTS (SELECT 1 FROM ops_event
		  WHERE ticket='budget_block' AND ts>now()-interval '10 minutes')" \
		| psql "$DSN" -qAt -v seat="$SEAT" \
		-v note="role=$ROLE reason=$r trigger=$TRIGGER sessions=${SESS_USED:-?}/$MAX_SESS prompt_delta=${PROMPT_USED:-?}/$MAX_PROMPT" \
		>/dev/null 2>&1 || true # tolerate: 账行写败=stderr 留迹,阻止语义不受阻
	exit 1
}

# 键缺/型坏=block fail-closed（不猜默认不放行）。
case "$AUTONOMY" in true|false) ;; *) block "cfg_unreadable:autonomy=$AUTONOMY" ;; esac
case "$TRIPPED" in true|false) ;; *) block "cfg_unreadable:tripped=$TRIPPED" ;; esac
[[ "$MAX_SESS" =~ ^[0-9]+$ ]] || block "cfg_unreadable:daily_sessions=$MAX_SESS"
[[ "$MAX_PROMPT" =~ ^[0-9]+$ ]] || block "cfg_unreadable:daily_prompt=$MAX_PROMPT"

# ①②开关面
[ "$AUTONOMY" = "true" ] || block "autonomy_off"
[ "$TRIPPED" = "false" ] || block "tripped"

# ③④日用量计数（读败=block——计数不可知不放行）。
SESS_USED=$(psql "$DSN" -qAt -c "SELECT count(*) FROM ops_event
	WHERE event='唤起' AND ts>current_date
	AND seat IN ('唤知机','施工机','自我机','研究机','审计机','做梦机')" 2>/dev/null)
[[ "$SESS_USED" =~ ^[0-9]+$ ]] || block "count_unreadable:sessions"
PROMPT_USED=$(psql "$DSN" -qAt -c "SELECT COALESCE(sum(prompt_delta),0)::bigint
	FROM fin_llm_usage WHERE ts>current_date" 2>/dev/null)
[[ "$PROMPT_USED" =~ ^[0-9]+$ ]] || block "count_unreadable:prompt"

trip() { # $1=破因——机械置位+参数调整行（闸只能停不能复;复位=业主显式写径）
	local r=$1
	printf '%s\n' "UPDATE app_config SET value='true'::jsonb WHERE key='cognition.budget.tripped';
		INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('MECH','参数调整','',:'note')" \
		| psql "$DSN" -qAt \
		-v note="key=cognition.budget.tripped 旧=false 新=true 证据=budget_gate 破因=$r sessions=$SESS_USED/$MAX_SESS prompt_delta=$PROMPT_USED/$MAX_PROMPT——复机归业主显式复位(闸不自清)" \
		>/dev/null 2>&1 || true # tolerate: 置位写败=本拍仍 block,下拍重判
	block "breach:$r"
}

[ $((SESS_USED + 1)) -le "$MAX_SESS" ] || trip "daily_sessions"
[ "$PROMPT_USED" -le "$MAX_PROMPT" ] || trip "daily_prompt_tokens"

# O-60770 dream 角色专帽（dream-organ canonical §4 钦定——「做梦不能比
# 醒着还贵」机读钉死：dream 日耗 ≤醒着日预算 5%；键缺/读败=fail-closed
# block 不猜默认）。全局闸过后才查——dream 仍受日总帽/熔断同规约束。
if [ "$ROLE" = dream ]; then
	DMAX=$(psql "$DSN" -qAt -c "SELECT value#>>'{}' FROM app_config
		WHERE key='cognition.budget.dream_daily_tokens'" 2>/dev/null)
	[[ "$DMAX" =~ ^[0-9]+$ ]] || block "cfg_unreadable:dream_daily_tokens=$DMAX"
	DUSED=$(psql "$DSN" -qAt -c "SELECT COALESCE(sum(prompt_delta),0)::bigint
		FROM fin_llm_usage WHERE ts>current_date AND role='dream'" 2>/dev/null)
	[[ "$DUSED" =~ ^[0-9]+$ ]] || block "count_unreadable:dream_prompt"
	[ "$DUSED" -lt "$DMAX" ] || block "dream_daily_tokens:$DUSED/$DMAX"
fi

# 放行——admit 机读账行（读面=预算审计径）。
printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
	VALUES(:'seat','量表','budget_admit',:'note')" \
	| psql "$DSN" -qAt -v seat="$SEAT" \
	-v note="role=$ROLE sessions=$((SESS_USED + 1))/$MAX_SESS prompt_delta=$PROMPT_USED/$MAX_PROMPT trigger=$TRIGGER" \
	>/dev/null 2>&1 || true # tolerate: 账行写败不阻放行——判据已过,账失=审计面缺口非闸面
exit 0
