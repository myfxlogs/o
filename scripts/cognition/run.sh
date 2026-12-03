#!/usr/bin/env bash
# run.sh —— 唤知会话壳（纪元3 D-0045：systemd-run o-cognition-<ts> unit
# 载本壳；脱自纪元2 dev_run.sh——票机件全剔,保留配额/心跳/usage三件）。
# 用法: run.sh ——runbook 固定取 scripts/cognition/runbook.md（版本化正本）。
set -u
MODEL=${COG_RUN_MODEL:-swe-2-1-max}
case "$MODEL" in swe-2-1-max|swe-2-1-xhigh|swe-2-1-high|swe-2-max|swe-2-high|swe-2-medium|swe-2-flash-high) ;; *) MODEL=swe-2-1-max;; esac

SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
source "${O_WORKER_RUNTIME_LIB:-$SCRIPT_DIR/worker_runtime.sh}"

# 唤起果/唤起败释锁 trap（跨机锁=ops_event 唤起行在案即占,早退不补果败迹=
# 占满 30min TTL 饿死他机——2026-11-10 四连败实证）。OK=会话完整跑完
# (RC=0∧transcript 非空——devin 瞬退零消息但 exit 0 的静默败也算败)。
# 唤起行必配果/败行（坑处置: 唤起断尾幻影根修——会话判词不落账=唤起
# 无产出=假死象,排查须跨机翻 transcript;壳兜底行=唤起存在性对账,
# 会话自写会话收口=判词语义层,两层不替）。残余黑洞=SIGKILL/宕机写不了行,
# 由锁 TTL 兜底（30min 一次非无限）。
# 工单#55378：trap 装位前移文件首——史前形三 pre-trap exit(runtime_dir/
# runbook缺/COG_ROLE非法)零释锁=锁尸占 30min+spawn_fail 探针失明,持续
# 故障形(runbook随坏部署丢失)下五道全环逐拍空唤饿死无痕。函数零依赖
# worker_runtime(仅 psql+FIN_DSN)故可装于 source 后立即位;set -u 下
# 全变量 ${VAR:-} 形硬化——pre-trap 期 SEAT/SEAT_MACHINE/COG_ROLE 或
# 未定妆,trap 内一处 unbound 即吞释锁(预付形=装而无效)。
COG_UNIT=${COG_UNIT:-manual}
HOST_TAG=$(hostname 2>/dev/null || echo '?')
T0=$(date +%s)
OK=0; RC=0; REASON=session_incomplete
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
FIN_DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
SEAT=施工席; SEAT_MACHINE=未定席机 # pre-trap 期占位——COG_ROLE 案分装后覆写
release_lock() {
	[ -n "${FIN_DSN:-}" ] || return 0
	local dur=$(( $(date +%s) - T0 )) ev=唤起果
	[ "$OK" = 1 ] || ev=唤起败
	psql "$FIN_DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('${SEAT_MACHINE:-未定席机}','$ev','','unit=$COG_UNIT host=$HOST_TAG rc=$RC reason=$REASON dur=${dur}s')" >/dev/null 2>&1 || true # tolerate: 果败写径本身是败迹——写败无二级上报径,锁由 30min TTL 兜底,不阻主径退出
}
# 工单#26306①：施工席收口契壳兜底——unit 亡前必落「会话收口」行
# （deploy_watch.sh trap hb_write EXIT 同款全出口覆形）。会话自写=判词
# 真源（认领/完工/挂起还票字段全）；本行=存在性簿记——主径断/超时/杀
# 致亡前未写时补「壳兜底收口」行,防收口配对账断尾。dedup=同 unit 名
# 收口行在案即不补;查败/空=按 0 计 fail-open 仍写（重复行无害于漏行）。
closeout_write() {
	[ "${COG_ROLE:-}" = worker ] || return 0 # 收口契=施工道专契（他席自管不写）
	[ "$COG_UNIT" != manual ] || return 0 # 手跑会话=人写收口非壳辖
	[ -n "${FIN_DSN:-}" ] || return 0
	local have
	have=$(psql "$FIN_DSN" -qAt -c "SELECT count(*) FROM ops_event
		WHERE event='会话收口' AND note ~ ('unit=$COG_UNIT' || '([^0-9A-Za-z_-]|\$)')" 2>/dev/null || echo 0)
	have=${have:-0}
	[ "$have" = "0" ] || return 0
	psql "$FIN_DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('${SEAT:-施工席}','会话收口','','unit=$COG_UNIT——壳兜底收口:unit亡前会话未自写收口行(主径断/超时/杀)——判词归唤起果败行+transcript')" >/dev/null 2>&1 || true # tolerate: 兜底写径=尽力件——写败无二级上报,唤起果败行仍在案
}
trap 'rm -f ${LOG_FILE:+"$LOG_FILE"}; closeout_write; release_lock' EXIT

o_worker_ensure_runtime_dir || { REASON=runtime_dir_fail; RC=1; exit 1; }
# devin 自寻路（主机无关）——写死 /home/mluser 实坑 2026-11-10：SG 第二
# dispatcher 临时 unit 不继承 drop-in env,硬路径缺席→discovery 败→瞬死
# 占跨机锁饿死好机×4。env 覆写在,PATH/$HOME 兜底在,猜径=fail-closed。
DEVIN_BIN=${O_WORKER_DEVIN_BIN:-$(command -v devin 2>/dev/null || echo "$HOME/.local/bin/devin")}
RUNBOOK=${COG_RUNBOOK:-$SCRIPT_DIR/runbook.md}
[ -s "$RUNBOOK" ] || { echo "[cognition] runbook 缺: $RUNBOOK" >&2; REASON=runbook_missing; RC=2; exit 2; }

# COG_ROLE 角色化（cognition 默认|audit 审计臂——同壳两席：会话目录
# 按角色隔离即隔离 devin list 续会话面,审计绝不 --continue 唤知会话;
# 心跳键前缀/败迹 seat 随角色分账）。
COG_ROLE=${COG_ROLE:-cognition}
case "$COG_ROLE" in
	cognition) SEAT=唤知席; SEAT_MACHINE=唤知机; HB_PREFIX=COG- ;;
	audit)     SEAT=审计席; SEAT_MACHINE=审计机; HB_PREFIX=AUD- ;;
	worker)    SEAT=施工席; SEAT_MACHINE=施工机; HB_PREFIX=WRK- ;;
	self)      SEAT=自我; SEAT_MACHINE=自我机; HB_PREFIX=SELF- ;;
	research)  SEAT=研究席; SEAT_MACHINE=研究机; HB_PREFIX=RES- ;;
	*) echo "[cognition] COG_ROLE 非法: $COG_ROLE（cognition|audit|worker|self|research）" >&2; REASON=cog_role_invalid; RC=2; exit 2 ;;
esac

export O_SEAT=$SEAT

hb() { # $1=state——心跳按日键（会话逐日新面,互不盖；前缀随角色）
  [ -n "$FIN_DSN" ] || return 0
  psql "$FIN_DSN" -qAt -c "INSERT INTO ops_headless(ticket,seat,state,last_activity)
    VALUES('${HB_PREFIX}$(date +%Y%m%d)','$SEAT','$1',now())
    ON CONFLICT (ticket) DO UPDATE SET seat=EXCLUDED.seat,
      state=EXCLUDED.state,last_activity=now(),updated_at=now()" >/dev/null 2>&1 || true # tolerate: 心跳=尽力径——hb写败不阻会话主径（dev_run.sh 先例同构）
}

# 在办脉冲（工单O-32268①）：会话存活期每 PULSE_TICKS 拍（60s×10=10min）
# 落 event='在办' 事实行——「21min在修吗」只能猜的实证根修：机械侧
# 钉死不靠会话自觉。seat=机器席（会话自写在办=判词层，本行=存在性
# 簿记层两层不替）；在办=事实账非信号不进 ops_esc_pending（不吵面）。
# 内容=unit+已耗时+LOG_FILE 尾行（在修什么的机械代理——会话真正在修
# 面归会话自写在办行，壳行只证活着+耗时）。阈值写死常量可调改此。
PULSE_TICKS=10 # 在办脉冲间隔=心跳拍(60s)×10=10min——写死常量（spec钉值，调整改此行）
pulse() {
  [ -n "$FIN_DSN" ] || return 0
  local dur=$(( $(date +%s) - T0 )) tail60 note
  tail60=$(tail -1 "$LOG_FILE" 2>/dev/null | tr '\n' ' ' | cut -c1-80) # tolerate: 尾行空=会话未产输出——在修面空合法
  note="unit=$COG_UNIT 已耗时=${dur}s 在修=${tail60}"
  # stdin 喂串+-v 参数化（escalate.sh 同型——LOG 尾行携任意引号，
  # :'var' 由 psql 字面量转义引号断径结构性绝根）
  printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
    VALUES(:'seat','在办','',:'note')" \
    | psql "$FIN_DSN" -qAt -v seat="$SEAT_MACHINE" -v note="$note" \
    >/dev/null 2>&1 || true # tolerate: 脉冲写败不阻会话主径——下拍补
}

SESSION_DIR="$(o_worker_runtime_dir)/sessions/$COG_ROLE"
mkdir -p "$SESSION_DIR" && chmod 700 "$SESSION_DIR" && cd "$SESSION_DIR" || exit 1

if quota_reset=$(o_worker_quota_until); then
	echo "[cognition] quota cooldown active until epoch $quota_reset"
	REASON=quota_cooldown; hb stalled; exit 0
else
	quota_rc=$?
	[ "$quota_rc" -ne 1 ] && { echo "[cognition] quota state unreadable; refusing" >&2; REASON=quota_unreadable; hb stalled; exit 1; }
fi

SESSION_STATE=$(o_worker_session_state "$DEVIN_BIN")
[ $? -ne 0 ] && { echo "[cognition] session discovery failed; refusing cold restart" >&2; REASON=session_discovery; hb stalled; exit 1; }
hb alive

LOG_FILE=$(mktemp "$(o_worker_runtime_dir)/cognition.XXXXXX")
chmod 600 "$LOG_FILE"
# O-59240 usage_unreadable 禁续标（design §2.2：export 坏/缺=下次不得继承
# 该 session——坏账会话上下文续烧=预算面失明;标在 SESSION_DIR 随角色隔离,
# 本拍成功解析后清标）。标在→resume 降级 new,零续传。
USAGE_MARKER="$SESSION_DIR/.usage-unreadable"
# O-60720 在飞硬帽禁续标（§2.4.3④）：上场帽停=烧穿场上下文不继承
# （继承=接着烧）。标在 SESSION_DIR 随角色隔离,下次 OK=1 完整场自清。
CAP_MARKER="$SESSION_DIR/.inflight-capped"
DEVIN_ARGS=()
RESUME_DENY=""
case "$SESSION_STATE" in
	resume)
		# O-59241 续会话有界（cognition-economics §4.1）：最近 usage
		# steps≥session_max_steps ∨ prompt_total≥session_max_prompt_tokens
		# → 禁 --continue 强制新会话（继承历史反复计费病灶根修）;
		# 阈键读败/usage 读败/零行同禁——fail-closed。
		if [ -f "$USAGE_MARKER" ]; then
			RESUME_DENY="usage_unreadable 标在案（上拍 export 解析败）"
		elif [ -f "$CAP_MARKER" ]; then
			RESUME_DENY="inflight_cap 标在案（上场帽停——禁盲续烧穿场）"
		elif [ -z "$FIN_DSN" ]; then
			RESUME_DENY="FIN_DSN 读败——阈面不可知"
		else
			LIM=$(psql "$FIN_DSN" -qAt -F'|' -c "SELECT key,value#>>'{}' FROM app_config
				WHERE key IN ('cognition.budget.session_max_steps','cognition.budget.session_max_prompt_tokens')" 2>/dev/null)
			MAX_STEPS=""; MAX_PROMPT=""
			while IFS='|' read -r k v; do
				case "$k" in
					cognition.budget.session_max_steps) MAX_STEPS=$v ;;
					cognition.budget.session_max_prompt_tokens) MAX_PROMPT=$v ;;
				esac
			done <<< "$LIM"
			read -r R_STEPS R_PROMPT < <(psql "$FIN_DSN" -qAt -v role="$COG_ROLE" <<'SQL' 2>/dev/null | tr '|' ' '
SELECT COALESCE(steps_total,-1),COALESCE(prompt_total,-1)
FROM fin_llm_usage WHERE role=:'role' ORDER BY ts DESC LIMIT 1;
SQL
)
			if ! [[ "$MAX_STEPS" =~ ^[0-9]+$ && "$MAX_PROMPT" =~ ^[0-9]+$ ]]; then
				RESUME_DENY="阈键读败(max_steps=$MAX_STEPS max_prompt=$MAX_PROMPT)"
			elif ! [[ "${R_STEPS:-}" =~ ^-?[0-9]+$ && "${R_PROMPT:-}" =~ ^-?[0-9]+$ ]]; then
				RESUME_DENY="最近 usage 读败/零行"
			elif [ "$R_STEPS" -ge "$MAX_STEPS" ] || [ "$R_PROMPT" -ge "$MAX_PROMPT" ]; then
				RESUME_DENY="steps=$R_STEPS/$MAX_STEPS prompt=$R_PROMPT/$MAX_PROMPT 达阈"
			fi
		fi
		[ -z "$RESUME_DENY" ] && DEVIN_ARGS+=(--continue) \
			|| echo "[cognition] resume deny: $RESUME_DENY——新会话走状态卡" >&2
		;;
	new) ;;
	*) echo "[cognition] session discovery failed; refusing" >&2; REASON=session_state_invalid; hb stalled; exit 1 ;;
esac

# KB 召回（T-0521：经验库只写不读根修）——recall.sh 按未决升件词面命中
# 条目挂 prompt 尾：每场会话起手头已带命中案卷。败=空串静默（fail-open
# 不阻主径）——会话见块照口径读件,无块=本拍零命中非库坏。
if [ "$COG_ROLE" = audit ] && [ -n "${COG_RECALL_WORDS:-}" ]; then
	RECALL=$("$SCRIPT_DIR/recall.sh" -w "$COG_RECALL_WORDS" 2>/dev/null || true) # tolerate: 同上
else
	RECALL=$("$SCRIPT_DIR/recall.sh" 2>/dev/null || true) # tolerate: 召回败=知识面缺非闸面——空串静默不阻会话主径（runbook ①½ 生成面兜底）
fi
PROMPT=""
# COG_SCOPE 审计域注入（dispatch 塞的域牌——非空即冠 prompt 首）。
[ -n "${COG_SCOPE:-}" ] && PROMPT="## 本场审计域（dispatch 注入）
scope=$COG_SCOPE

"
PROMPT="$PROMPT$(cat "$RUNBOOK")"
[ -n "$RECALL" ] && PROMPT="$PROMPT

## KB 召回案卷（自动注入——按本拍未决升件词面命中 TOP8）
先读命中条目再判案——案卷已按 scope/class/域词命中排在先；
条目是判例 canon,命中即照口径,不符再查库。件径=部署树正本。
$RECALL"

# O-59241 机械状态卡（§4.2）——新会话只注入状态卡不继承全量历史;
# SQL/脚本确定性生成零 LLM 摘要。败=空卡注入不阻主径。
CARD=$("$SCRIPT_DIR/statecard.sh" 2>/dev/null || true) # tolerate: 卡生成败=空卡注入——runbook/召回面仍完整,不阻会话主径
[ -n "$CARD" ] && PROMPT="$PROMPT

## 机械状态卡（唤起拍确定性生成——零 LLM 摘要）
$CARD"

# O-59241 干跑口（生产验收径）：打印 resume 判词+阈读数+卡全文,零 devin
# spawn——「上下文超限不续用∧状态卡完整」冻结期可验。FIN_DSN 先清防
# EXIT trap 果败/兜底行污染账（干跑非唤起,不留唤起侧痕）。
if [ "${COG_DRY:-}" = 1 ]; then
	echo "[run] dry: role=$COG_ROLE state=$SESSION_STATE resume_deny=${RESUME_DENY:-none} model=$MODEL card_bytes=${#CARD}"
	printf '%s\n' "$CARD"
	FIN_DSN=""; OK=1; exit 0
fi

TRANSCRIPT_FILE=$(mktemp "$SESSION_DIR/.devin-usage.XXXXXX.json")
chmod 600 "$TRANSCRIPT_FILE"

# O-60720 在飞硬帽（cognition-economics §2.4——三层帽第三层）：单场
# 运行中 prompt/steps/wallclock 三维实时帽,达阈即停——spawn 前日预算
# 闸+续会话准入帽管不到在飞新会话（ops_event#60774 单场 10.59M 烧穿
# 日额 8M 实证）。键缺/读败/类型坏=册定 fallback 仍武装——帽=止损件,
# 读败不禁帽（vs §2.1 续帽 fail-closed 禁续不同向）。
CAP_PROMPT_MAX=2000000; CAP_STEPS_MAX=60; CAP_WALL_S=1800
CAP_TICK_S=${COG_TICK_S:-60}; CAP_GRACE_S=${COG_CAP_GRACE_S:-15}
if [ -n "$FIN_DSN" ]; then
	CAPCFG=$(psql "$FIN_DSN" -qAt -F'|' -c "SELECT key,value#>>'{}' FROM app_config
		WHERE key IN ('cognition.budget.inflight_max_prompt_tokens',
		              'cognition.budget.inflight_max_steps',
		              'cognition.budget.inflight_max_wallclock_s')" 2>/dev/null || true) # tolerate: 读败=fallback 值武装（安全帽读败不禁帽——册定语义）
	while IFS='|' read -r k v; do
		case "$k" in
			cognition.budget.inflight_max_prompt_tokens) [[ "$v" =~ ^[0-9]+$ ]] && CAP_PROMPT_MAX=$v ;;
			cognition.budget.inflight_max_steps)        [[ "$v" =~ ^[0-9]+$ ]] && CAP_STEPS_MAX=$v ;;
			cognition.budget.inflight_max_wallclock_s)  [[ "$v" =~ ^[0-9]+$ ]] && CAP_WALL_S=$v ;;
		esac
	done <<< "$CAPCFG"
fi
CAP_FLAG=$(mktemp "$SESSION_DIR/.inflight-flag.XXXXXX"); rm -f "$CAP_FLAG"
DEVIN_PID_FILE="$SESSION_DIR/.inflight-pid"; rm -f "$DEVIN_PID_FILE" # 定名自清——$$ 形亡场留尸
cap_metrics() { # $1=export路径→"steps prompt"——steps 退 len(steps[]);prompt 两径:
	python3 - "$1" <<'PY' # final_metrics=完场才写（976实档3夭亡件在飞全程缺席实证——复审#60979)
import json,sys # 在飞径=Σ steps[].metrics.prompt_tokens 逐turn增量（81/81完场档Σ≡total_prompt_tokens r=1.000)
try: d=json.load(open(sys.argv[1])) # 仍不可量化=-1→token 帽本拍让位,wallclock 恒守（canon §2.4.2 精度限）
except Exception: sys.exit(1) # 全缺/撕裂→本拍跳过量化闸
fm=d.get('final_metrics') or {}
st=fm.get('total_steps'); pt=fm.get('total_prompt_tokens')
steps=d.get('steps') or []
if not isinstance(st,int) or st<0:
	st=len(steps)
if not isinstance(pt,int) or pt<0:
	vals=[(x.get('metrics') or {}).get('prompt_tokens') for x in steps if isinstance(x,dict)]
	vals=[v for v in vals if isinstance(v,int) and v>=0]
	pt=sum(vals) if vals else -1
print(st,pt)
PY
}
inflight_cap_stop() { # $1=cap名 $2=已耗时——单发:CAP_FLAG 锁+escalate 留账+SIGINT→宽限→SIGKILL
	[ -f "$CAP_FLAG" ] && return 0
	echo "$1" > "$CAP_FLAG"; touch "$CAP_MARKER"
	local st=-1 pt=-1 m
	m=$(cap_metrics "$TRANSCRIPT_FILE" 2>/dev/null) && read -r st pt <<< "$m"
	echo "[cognition] inflight_cap_$1: dur=${2}s steps=$st prompt=$pt——SIGINT→${CAP_GRACE_S}s→SIGKILL" >&2
	"$SCRIPT_DIR/escalate.sh" "$SEAT_MACHINE" '' '量表' "inflight_cap_$1" \
		"inflight_cap_$1" \
		"unit=$COG_UNIT outcome=blocked reason=inflight_cap_$1 dur=${2}s steps=$st prompt=$pt caps=tokens:$CAP_PROMPT_MAX/steps:$CAP_STEPS_MAX/wall:${CAP_WALL_S}s role=$COG_ROLE" \
		|| true # tolerate: 升件径败=CAP_FLAG 仍载停因（壳兜底行 reason= 同源读）
	local pid=""; [ -s "$DEVIN_PID_FILE" ] && read -r pid < "$DEVIN_PID_FILE"
	[ -n "$pid" ] || return 0
	kill -INT "$pid" 2>/dev/null || true # tolerate: pid 亡/僵尸=宽限环直通 KILL 段
	local w=0
	while [ "$w" -lt "$CAP_GRACE_S" ] && kill -0 "$pid" 2>/dev/null \
		&& [ "$(awk '{print $3}' "/proc/$pid/stat" 2>/dev/null)" != "Z" ]; do
		sleep 1; w=$((w+1))
	done
	kill -0 "$pid" 2>/dev/null && kill -KILL "$pid" 2>/dev/null || true # tolerate: 已死于宽限内=KILL 空发无害（Z 态空发同义）
	return 0
}
inflight_cap_check() {
	local pid=""; [ -s "$DEVIN_PID_FILE" ] && read -r pid < "$DEVIN_PID_FILE"
	[ -n "$pid" ] && kill -0 "$pid" 2>/dev/null || return 0
	# 僵尸态排除——devin 退出→父壳回收间 kill -0 仍真，末拍恰跨阈会
	# 录假帽停（会话自终被误记止损）;procfs Z 态判=零成本剔除。
	[ "$(awk '{print $3}' "/proc/$pid/stat" 2>/dev/null)" = "Z" ] && return 0
	local dur=$(( $(date +%s) - DEVIN_T0 )) cap=""
	[ "$dur" -ge "$CAP_WALL_S" ] && cap=wallclock
	if [ -z "$cap" ]; then
		local m
		m=$(cap_metrics "$TRANSCRIPT_FILE" 2>/dev/null) && {
			local mst mp; read -r mst mp <<< "$m"
			[ "$mp" -ge "$CAP_PROMPT_MAX" ] && cap=prompt
			[ -z "$cap" ] && [ "$mst" -ge "$CAP_STEPS_MAX" ] && cap=steps
		}
	fi
	[ -n "$cap" ] && inflight_cap_stop "$cap" "$dur"; return 0
}
# 活性心跳续命（坑处置: 跨机锁30min TTL<RuntimeMaxSec 2h——长会话唤起行
# 过期即失在飞保护,双机双会话实证 2026-11-12。60s 续期保
# last_activity 鲜活=dispatch 跨机在飞判据;devin 主径阻塞期后台跑,
# kill 于主径返回后——会话死透心跳即停,陈旧心跳≈死证自清）。
# 起跑锚先落（同步——秒级亡会话也留首行在办事实行，工单O-32268①；
# 异步环首拍与 kill 赛跑=锚行可能丢，实证桩测案④）；其后每
# PTICKS 拍（=600s 折合 tick 数）落在办脉冲；同拍挂 O-60720 在飞硬帽
# 检查（cap 检出最坏时延=一拍）。
pulse
DEVIN_T0=$(date +%s)
( i=1; PTICKS=$(( 600 / CAP_TICK_S )); [ "$PTICKS" -lt 1 ] && PTICKS=1
  while :; do sleep "$CAP_TICK_S"; hb alive; inflight_cap_check
    [ $((i % PTICKS)) -eq 0 ] && pulse; i=$((i+1)); done ) & HB_LOOP_PID=$!
set +e
# PID 包装 spawn——后台 watchdog 须 SIGINT 在飞 devin:BASHPID 先落盘再
# exec(同 pid 换映像)——父壳拍间经 PID_FILE 读真身;tee 管径不动。
( echo $BASHPID > "$DEVIN_PID_FILE"
  exec "$DEVIN_BIN" "${DEVIN_ARGS[@]}" --export "$TRANSCRIPT_FILE" -p --model "$MODEL" \
	--respect-workspace-trust false --permission-mode dangerous -- "$PROMPT"
) 2>&1 | tee "$LOG_FILE"
RC=${PIPESTATUS[0]}
kill "$HB_LOOP_PID" 2>/dev/null || true # tolerate: 心跳环随主径收——环死/已死不阻收口
rm -f "$DEVIN_PID_FILE"
set -e

# 帽停补等——SIGINT 宽限内 devin 或补写终态 export（协议无证不依赖其
# 写;有则短窗吃账,无=usage_unreadable 径照常接管）。
if [ -f "$CAP_FLAG" ] && [ ! -s "$TRANSCRIPT_FILE" ]; then
	_w=0
	while [ ! -s "$TRANSCRIPT_FILE" ] && [ "$_w" -lt "${COG_CAP_EXPORT_WAIT_S:-10}" ]; do
		sleep 1; _w=$((_w+1))
	done
fi

if o_worker_is_rate_limited "$LOG_FILE"; then
	quota_reset=$(o_worker_record_quota_reset "$LOG_FILE")
	echo "[cognition] rate limit; cooldown until epoch $quota_reset"
	REASON=rate_limited; RC=1
fi
# OK=完整跑完——devin exit 0 但 transcript 空=零消息静默败（占锁同害算败）。
# 工单#22868：--export 写盘异步迟至~5min（唤起败#22858 实证 exit 后
# mtime 滞后）——RC=0 时 poll 等待窗（COG_EXPORT_WAIT_S 默认 360s 覆
# 实测迟滞；见件即出早退，真静默败全窗后仍空=败判据不变）。
if [ $RC -eq 0 ]; then
	_w=0
	while [ ! -s "$TRANSCRIPT_FILE" ] && [ "$_w" -lt "${COG_EXPORT_WAIT_S:-360}" ]; do
		sleep 5; _w=$((_w+5))
	done
fi
[ $RC -eq 0 ] && [ -s "$TRANSCRIPT_FILE" ] && OK=1 || REASON=${REASON/session_incomplete/devin_rc_$RC}
# 帽停覆写判词——RC/transcript 形态不再定义败因（SIGKILL 后 export
# 残档可能凑巧非空）:CAP_FLAG 在场=帽停为唯一真因,reason 机读词
# 入唤起败行。export 可用性不归此判——usage 水印面照常走解析径。
[ -f "$CAP_FLAG" ] && { OK=0; REASON="inflight_cap_$(cat "$CAP_FLAG" 2>/dev/null || echo '?')"; } || true # tolerate: 判词覆写失败态不影响主径——REASON 保 devin_rc 原词仍如实

# O-59241 outcome 账（§3.1/§6；复审#59572①返修）：只认同 unit 显式
# 机读证据——同 unit 唤知收口行(runbook 契约必填 outcome=<词>)或同
# unit 其他行 outcome= 词面;无法归因=unknown 不虚构。
# 禁窗内全系统跨席计数——唤起窗 act 行生产实测 14-21/h,任何~10min
# 会话几乎必假 action=假账批准恢复烧钱;noop率/Phase2 noop<20% 恢复
# 判据真源不可全局借用。usage 行携 unit/outcome 列+session_outcome
# 量表行双落——noop率日报读源。
OUTCOME=unknown
if [ "$OK" = 1 ] && [ -n "$FIN_DSN" ]; then
	OC=$(psql "$FIN_DSN" -qAt -v t0="$T0" -v unit="$COG_UNIT" <<'SQL' 2>/dev/null
SELECT substring(e.note from 'outcome=(action|noop|blocked|unknown)')
FROM ops_event e
WHERE e.ts>=to_timestamp(:'t0'::float8)
  AND e.note ~ ('unit=' || :'unit' || '([^0-9A-Za-z_-]|$)') /* # tolerate: SQL || 拼接符非吞败兜底——lint 锚位(块注壳因行在 heredoc) */
  AND e.note ~ 'outcome=(action|noop|blocked|unknown)'
ORDER BY (e.event='会话收口') DESC, e.id DESC LIMIT 1
SQL
) || OC="" # tolerate: outcome读败=空回落 unknown（set -e 不杀——不可归因如实记不虚构）
	case "${OC:-}" in action|noop|blocked|unknown) OUTCOME=$OC;; esac
fi
# 帽停场 outcome 钦定 blocked——停因升件行 outcome=blocked 同源词面,
# usage 行/session_outcome 量表同词不两口径（帽停=系统止损非会话未产）。
[ -f "$CAP_FLAG" ] && OUTCOME=blocked || true # tolerate: set -e 下 && 短路 rc≠0 会误杀——覆写件须带兜底

# O-59240 用量账落账（cognition-economics §2.2 钦定）：export final_metrics
# →同 session_id 水印差分落 fin_llm_usage——delta=cur−last;cur<last=压缩
# 重置 delta=cur（禁负数）;重复 total=delta 0 不双计。export 坏/缺/字段
# 型坏=usage_unreadable 升件+禁续标（下拍不 resume,不虚构零成本——
# 用量不可知是事实账，LLM 摘要不许生成）。
USAGE_PARSED=0
if [ -s "$TRANSCRIPT_FILE" ] && [ -n "$FIN_DSN" ]; then
	UOUT=$(python3 - "$TRANSCRIPT_FILE" 2>/dev/null <<'PY'
import json,sys
try:
	d=json.load(open(sys.argv[1])); fm=d.get('final_metrics') or {}
	v=[fm[k] for k in ('total_steps','total_prompt_tokens','total_cached_tokens','total_completion_tokens')]
	if not all(isinstance(x,int) and x>=0 for x in v): sys.exit(2)
	sid=d.get('session_id') or ''
	if not sid or not all(c.isalnum() or c in '-_' for c in sid): sys.exit(2)
	print(sid); print(*v)
except SystemExit: raise
except Exception: sys.exit(2)
PY
) || UOUT="" # 解析败=空（set -e 不杀——坏 export 走禁续+升件径非静默死）
	if [ -n "$UOUT" ]; then
		USID=$(sed -n '1p' <<< "$UOUT"); read -r U_STEPS U_PROMPT U_CACHED U_COMP <<< "$(sed -n '2p' <<< "$UOUT")"
		# 复审#59866②水印读败硬界:stdin psql 无 ON_ERROR_STOP 时 SQL
		# 错 rc=0 假成功(生产实证)——读径 -v ON_ERROR_STOP=1 后 rc=3
		# 可判;读败≠合法零行——fail-closed 禁续+升件+禁 INSERT(零
		# 水印回落=虚构首拍/双计同病灶);仅查询成功零行=首拍零水印。
		WM_RC=0
		WM_OUT=$(psql "$FIN_DSN" -qAt -v ON_ERROR_STOP=1 -v sid="$USID" <<'SQL' 2>/dev/null
SELECT COALESCE(steps_total,0),COALESCE(prompt_total,0),
       COALESCE(cached_total,0),COALESCE(completion_total,0)
FROM fin_llm_usage WHERE session_id=:'sid' ORDER BY ts DESC LIMIT 1;
SQL
) || WM_RC=$? # 水印读败=rc非零捕——不得空回落 0 虚构首拍
		if [ "$WM_RC" -ne 0 ]; then
			USAGE_WFAIL=1; touch "$USAGE_MARKER"
			"$SCRIPT_DIR/escalate.sh" "$SEAT_MACHINE" '' '读败' "usage_watermark_failed_$COG_ROLE" \
				"usage_watermark_failed_$COG_ROLE" \
				"fin_llm_usage 水印 SELECT 读败——unit=$COG_UNIT role=$COG_ROLE sid=${USID:-?};fail-closed:禁续标落+本场禁INSERT(不虚构首拍零水印双计);下拍重唤自销" \
				|| true # tolerate: 升件径败=标文件兜底（禁续语义不依赖升件落账）
		else
		WATERMARK=$(printf '%s' "$WM_OUT" | tr '|' ' ')
		read -r L_STEPS L_PROMPT L_CACHED L_COMP <<< "$WATERMARK" || true # tolerate: 空行 read 退1 属合法读面（首拍零水印）——set -e 下须吞码不吞语义
		L_STEPS=${L_STEPS:-0}; L_PROMPT=${L_PROMPT:-0}; L_CACHED=${L_CACHED:-0}; L_COMP=${L_COMP:-0}
		d() { [ "$1" -ge "$2" ] && echo $(( $1 - $2 )) || echo "$1"; }
		# O-59664①写径闭环（复审#59655备修A）+复审#59866①真修：
		# stdin psql 无 ON_ERROR_STOP=1 时 SQL 错 rc=0 假成功——写径
		# -v ON_ERROR_STOP=1(SQL错 rc=3 可判)+RETURNING id 单行可读
		# 双验;写败/结果不可读≠解析成——不得 USAGE_PARSED=1 不得清标;
		# 禁续标落+usage_write_failed_<role> 升件;不同场盲目重试
		# （重插=双计险,下拍重唤 watermark delta 自销——幂等）。
		INS_RC=0
		INS_OUT=$(printf '%s\n' "INSERT INTO fin_llm_usage(role,session_id,unit,exported_at,
			steps_total,prompt_total,cached_total,completion_total,
			steps_delta,prompt_delta,cached_delta,completion_delta,outcome)
			VALUES(:'role',:'sid',:'unit',now(),$U_STEPS,$U_PROMPT,$U_CACHED,$U_COMP,
			$(d $U_STEPS $L_STEPS),$(d $U_PROMPT $L_PROMPT),$(d $U_CACHED $L_CACHED),$(d $U_COMP $L_COMP),:'outcome')
			RETURNING id" \
			| psql "$FIN_DSN" -qAt -v ON_ERROR_STOP=1 -v role="$COG_ROLE" -v sid="$USID" -v unit="$COG_UNIT" -v outcome="$OUTCOME" \
			2>/dev/null) || INS_RC=$? # 写败=rc非零捕——不得假成功置标
		if [ "$INS_RC" -eq 0 ] && [ "$(printf '%s\n' "$INS_OUT" | grep -cE '^[0-9]+$')" = 1 ]; then
			USAGE_PARSED=1; rm -f "$USAGE_MARKER"
		else
			USAGE_WFAIL=1; touch "$USAGE_MARKER"
			"$SCRIPT_DIR/escalate.sh" "$SEAT_MACHINE" '' '写败' "usage_write_failed_$COG_ROLE" \
				"usage_write_failed_$COG_ROLE" \
				"fin_llm_usage INSERT 写败/结果不可读——unit=$COG_UNIT role=$COG_ROLE sid=${USID:-?} rc=$INS_RC;预算账静默失明根修:禁续标落+下拍禁 resume;本场不盲重试（双计险）" \
				|| true # tolerate: 升件径败=标文件兜底（禁续语义不依赖升件落账）
		fi
		fi
	fi
fi
if [ "$USAGE_PARSED" = 0 ] && [ -z "${USAGE_WFAIL:-}" ] && [ -n "$FIN_DSN" ] && { [ $RC -eq 0 ] || [ -f "$CAP_FLAG" ]; }; then
	touch "$USAGE_MARKER"
	"$SCRIPT_DIR/escalate.sh" "$SEAT_MACHINE" '' '读败' "usage_unreadable_$COG_ROLE" \
		"usage_unreadable_$COG_ROLE" \
		"export 解析败/缺——unit=$COG_UNIT role=$COG_ROLE 本场用量账缺行（不虚构零成本）;下拍禁 resume——恢复需 export 可读" \
		|| true # tolerate: 升件径败=标文件兜底（禁续语义不依赖升件落账）
fi
# O-59241 outcome 量表行（noop率日报读源——usage 解析败场亦有账,
# sid 不可知如实 '?' 不虚构）。
if [ -n "$FIN_DSN" ]; then
	printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES(:'seat','量表','session_outcome',:'note')" \
		| psql "$FIN_DSN" -qAt -v seat="$SEAT_MACHINE" \
		-v note="unit=$COG_UNIT role=$COG_ROLE sid=${USID:-?} outcome=$OUTCOME dur=$(( $(date +%s) - T0 ))s" \
		>/dev/null 2>&1 || true # tolerate: outcome 账写败=日报读面缺角——不阻收口,usage 行仍携 outcome 字段
fi
[ -s "$TRANSCRIPT_FILE" ] || rm -f "$TRANSCRIPT_FILE"
[ "$OK" = 1 ] && rm -f "$CAP_MARKER" || true # tolerate: 完整场=禁续标自清（帽停标只在亡场续存）;rm 幂等败=标残留仅致下场保守禁续非失明
[ "$OK" = 1 ] && hb done || hb dead
exit 0
