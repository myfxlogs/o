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
# O-60770 冷启注入模式（dream-organ canonical §3 迁移径）：full=runbook
# 全文影子期默认；card=runbook_card 压缩卡态（目标冷启 ≤15KB）。owner 键
# cognition.prompt.mode——翻切归业主显式写径非机械自翻;键缺/读败=full
# 向后兼容（影子期零动是钦定默认）。dream 角色不走此径——runbook 由
# dream.sh 显式 COG_RUNBOOK 钉死（巩固器不吃唤知卡态）。
PMODE=full
if [ -n "${FIN_DSN:-}" ]; then
	_pv=$(psql "$FIN_DSN" -qAt -c "SELECT value#>>'{}' FROM app_config
		WHERE key='cognition.prompt.mode'" 2>/dev/null || true) # tolerate: 读败=full 默认（键缺=影子期未部署=full 同义）
	[ "$_pv" = "card" ] && PMODE=card
fi
if [ -z "${COG_RUNBOOK:-}" ]; then
	RUNBOOK="$SCRIPT_DIR/runbook.md"; [ "$PMODE" = card ] && RUNBOOK="$SCRIPT_DIR/runbook_card.md"
else
	RUNBOOK=$COG_RUNBOOK
fi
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
	dream)     SEAT=做梦席; SEAT_MACHINE=做梦机; HB_PREFIX=DRM- ;;
	review)    SEAT=复审席; SEAT_MACHINE=复审机; HB_PREFIX=REV- ;;
	verdict)   SEAT=裁定席; SEAT_MACHINE=裁定机; HB_PREFIX=VRT- ;;
	*) echo "[cognition] COG_ROLE 非法: $COG_ROLE（cognition|audit|worker|self|research|dream|review|verdict）" >&2; REASON=cog_role_invalid; RC=2; exit 2 ;;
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

if [ "$COG_ROLE" = dream ]; then
	# 巩固会话=逐场独立新会话（canonical §1——巩固原料=增量快照非会话
	# 历史,--continue 续烧=失明重灌违经济面;发现径整段跳过）。
	SESSION_STATE=new
else
	SESSION_STATE=$(o_worker_session_state "$DEVIN_BIN")
	[ $? -ne 0 ] && { echo "[cognition] session discovery failed; refusing cold restart" >&2; REASON=session_discovery; hb stalled; exit 1; }
fi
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
if [ "$COG_ROLE" = dream ]; then
	# 巩固器注入面=dream_runbook+原料档（canonical §1——不吃 KB 召回/
	# 唤知状态卡：巩固对象=ops_event 增量非未决信号面）。
	RECALL=""; CARD=""
	PROMPT="$(cat "$RUNBOOK")"
	if [ -n "${COG_DREAM_INPUT:-}" ] && [ -f "$COG_DREAM_INPUT" ]; then
		PROMPT="$PROMPT

## 巩固原料（dream.sh 机械组装——ops_event 非量表增量+现卡快照）
$(cat "$COG_DREAM_INPUT")"
	fi
else
	if [ "$COG_ROLE" = audit ] && [ -n "${COG_RECALL_WORDS:-}" ]; then
		RECALL=$(COG_SEAT_MACHINE="$SEAT_MACHINE" "$SCRIPT_DIR/recall.sh" -w "$COG_RECALL_WORDS" 2>/dev/null || true) # tolerate: 同上
	else
		RECALL=$(COG_SEAT_MACHINE="$SEAT_MACHINE" "$SCRIPT_DIR/recall.sh" 2>/dev/null || true) # tolerate: 召回败=知识面缺非闸面——空串静默不阻会话主径（runbook ①½ 生成面兜底）
	fi
	PROMPT=""
	# COG_SCOPE 审计域注入（dispatch 塞的域牌——非空即冠 prompt 首）。
	[ -n "${COG_SCOPE:-}" ] && PROMPT="## 本场审计域（dispatch 注入）
scope=$COG_SCOPE

"
	# COG_REVIEW_DEMAND 复审需求集注入（dispatch_review 塞的
	# br=<支名>@<尖12> 集——非空即冠 prompt 首；会话仍以唤起行
	# trigger= 为账面真源，本注入=冷启定向省一查）。
	[ -n "${COG_REVIEW_DEMAND:-}" ] && PROMPT="${PROMPT}## 本场复审需求集（dispatch 注入）
demand=$COG_REVIEW_DEMAND

"
	PROMPT="$PROMPT$(cat "$RUNBOOK")"
	# O-73678 自我连续性预算底——COG_FLOOR=1 场（dispatch_self 底内
	# 降级放行：共享日帽/跳闸被占仍唤）注入薄拍契：判词先行+最小探查
	# +收口即死。缩上下文/缩工作形=薄拍本体——降级模型(swe-2-1-high)
	# 由 dispatcher 落,本块钉行为面：先落判词再谈深扫,帽停不再无判词死。
	if [ "$COG_ROLE" = self ] && [ "${COG_FLOOR:-}" = 1 ]; then
		PROMPT="$PROMPT

## 本拍=自我连续性保底薄拍（O-73678 floor——共享预算帽被占的降级唤）
判词先行：读上拍判词+止血面后**先落一条判词行**（seat='自我' event='判词'，
格式照 runbook 第N拍契），再做最小补充探查；薄拍不深扫全场、不施工、不领
新票——收口即死。帽停风险下判词必须在会话前段落账，绝不留到末段。"
	fi
	[ -n "$RECALL" ] && PROMPT="$PROMPT

## KB 召回案卷（自动注入——按本拍未决升件词面命中 TOP8）
先读命中条目再判案——案卷已按 scope/class/域词命中排在先；
条目是判例 canon,命中即照口径,不符再查库。件径=部署树正本。
$RECALL"

	# O-68533 L3 工作形切片——唤知领办制（valence 顶1-3件显式切片，
	# id+class/scope+v+note≤200字符/件）：领办件=本场任务面，处置
	# 落账完即收口死不继续扫场——「一醒扫全场」无界工作形=连环撞帽
	# 结构病根之二（L1 治帽冤案本件治工作形，业主令#68596 分工钦定）。
	# 切片=领办子集非唯一信号面（卡面 pending_esc 六行仍在）；valence
	# ≥80 直唤急件优先序不动——切片只圈「领几件」不改「先做什么」。
	# 读败=空切片不阻主径。
	SLICE=""
	if [ "$COG_ROLE" = cognition ] && [ -n "$FIN_DSN" ]; then
		# eng饥饿分流(CTO interim 2026-12-11——COS加速裁 owner_dispatch#104640侧件):
		# esc恒非空结构致eng领办永饿(实证48h+/11件)——饥饿条件(pending>=5∧最老>24h)
		# 成且urgent急件(valence>=80)空时,半数场次(epoch mod 2)切片改领eng;
		# 条件自限:eng排空即自动复esc,urgent优先序不动。
		ENG_STARVE=$(psql "$FIN_DSN" -qAt -c "SELECT count(*)>=5 AND min(ts)<now()-interval '24 hours' FROM fin_eng_lesson WHERE status='pending' AND verify_state='ai_evaluated'" 2>/dev/null)
		ESC_CRIT=$(psql "$FIN_DSN" -qAt -c "SELECT count(*)>0 FROM ops_esc_pending WHERE valence>=80" 2>/dev/null)
		EPOCH_MOD=$(( $(date +%s) % 2 ))
		if [ "$ENG_STARVE" = t ] && [ "$ESC_CRIT" != t ] && [ "$EPOCH_MOD" = 0 ]; then
			SLICE=$(psql "$FIN_DSN" -qAt -c "SELECT '#eng-'||id||' '||COALESCE(signature,'?')||' cln'||COALESCE(cluster_n,0)||' '||left(replace(COALESCE(numbers::text,'?'),E'\n',' '),200) FROM fin_eng_lesson WHERE status='pending' AND verify_state='ai_evaluated' ORDER BY id LIMIT 3" 2>/dev/null) # tolerate: 同esc切片读败径
		fi
		[ -n "$SLICE" ] || SLICE=$(psql "$FIN_DSN" -qAt -c "SELECT '#'||id||' '||COALESCE(esc_class,'?')||'/'||COALESCE(esc_scope,'?')||' v'||COALESCE(valence,0)||' '||left(replace(note,E'\n',' '),200) FROM ops_esc_pending ORDER BY valence DESC, id LIMIT 3" 2>/dev/null) # tolerate: 切片读败=空注入——卡面 pending_esc 兜底不阻主径
	fi
	[ -n "$SLICE" ] && PROMPT="$PROMPT

## 本场领办切片（O-68533 L3——valence 顶1-3件惧值序）
领办件=本场任务面：逐件处置落账（销/修/条件请求三态其一）完即收口死——不继续扫全场；
队列全扫仅作背景眼过不入任务面；止血/急令直唤优先序不动。
$SLICE"

	# O-59241 机械状态卡（§4.2）——新会话只注入状态卡不继承全量历史;
	# SQL/脚本确定性生成零 LLM 摘要。败=空卡注入不阻主径。
	CARD=$("$SCRIPT_DIR/statecard.sh" 2>/dev/null || true) # tolerate: 卡生成败=空卡注入——runbook/召回面仍完整,不阻会话主径
	[ -n "$CARD" ] && PROMPT="$PROMPT

## 机械状态卡（唤起拍确定性生成——零 LLM 摘要）
$CARD"
fi

# O-60770 注入量账（dream-organ §3 质量账源——冷启注入字节随场落
# 量表行,dreamq.sh 日账聚合引用率/注入降幅；写败不阻会话主径）。
[ -n "$FIN_DSN" ] && psql "$FIN_DSN" -qAt <<SQL >/dev/null 2>&1 || true # tolerate: 账行写败=审计面缺口非闸面
INSERT INTO ops_event(seat,event,ticket,note)
VALUES('$SEAT_MACHINE','量表','session_inject',
 'unit=$COG_UNIT role=$COG_ROLE mode=$PMODE inj_bytes=${#PROMPT} rb_bytes=$(wc -c < "$RUNBOOK") recall_bytes=${#RECALL} card_bytes=${#CARD}')
SQL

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
# O-60780：burn_p90=量测缺席期（degraded）墙钟当量换算率 tok/s——
# export --export 异步写盘实证在飞全程空档（工单#22868 exit 后 mtime
# 滞后~5min+首场受帽会话在飞 4min export 仍 0 字节），sessions.db
# 流径未解出时墙钟帽独守，须使单场 token 期望≤prompt 帽：
# equiv=CAP_PROMPT_MAX÷burn_p90（首场实测 6,999,813/1460s≈4.8K tok/s
# →equiv≈416s；1800s×4.8K≈8.6M 现状不可接受）。owner 键可覆写。
CAP_BURN_P90=4800; CAP_RESOLVE_GRACE_S=${COG_CAP_RESOLVE_GRACE_S:-120}
# O-68533 L1 帽口径成本加权（业主令#68596 钦定分工——法医结案：三场
# 死尸 prompt 总量 2.1-2.6M 中 cache-read 占 94-95.6%，真实 fresh
# 仅~11万；帽把廉价 cache-read 按全价计=会计冤案）。weighted_prompt
# =(prompt−cached)+cached×discount——discount 读 app_config
# cognition.inflight.cache_discount，键缺=业主钉值 0.1（红线钉值
# 不猜别值）；键坏/值域外[0,1]=fail-closed 维现状 discount=1.0
# （=raw 全价计——不静默放松帽）。env COG_INFLIGHT_CACHE_DISCOUNT
# 终裁覆盖=复现/干跑缝（不落账）。帽阈 2m 不动；fin_llm_usage 账源
# 零改动（prompt/cached 本就分列在案）。
CAP_DISCOUNT=0.1; CAP_DISCOUNT_RAW=""
if [ -n "$FIN_DSN" ]; then
	CAPCFG=$(psql "$FIN_DSN" -qAt -F'|' -c "SELECT key,value#>>'{}' FROM app_config
		WHERE key IN ('cognition.budget.inflight_max_prompt_tokens',
		              'cognition.budget.inflight_max_steps',
		              'cognition.budget.inflight_max_wallclock_s',
		              'cognition.budget.inflight_burn_p90_tok_s',
		              'cognition.inflight.cache_discount')" 2>/dev/null || true) # tolerate: 读败=fallback 值武装（安全帽读败不禁帽——册定语义）
	while IFS='|' read -r k v; do
		case "$k" in
			cognition.budget.inflight_max_prompt_tokens) [[ "$v" =~ ^[0-9]+$ ]] && CAP_PROMPT_MAX=$v ;;
			cognition.budget.inflight_max_steps)        [[ "$v" =~ ^[0-9]+$ ]] && CAP_STEPS_MAX=$v ;;
			cognition.budget.inflight_max_wallclock_s)  [[ "$v" =~ ^[0-9]+$ ]] && CAP_WALL_S=$v ;;
			cognition.budget.inflight_burn_p90_tok_s)   [[ "$v" =~ ^[0-9]+$ ]] && CAP_BURN_P90=$v ;;
			cognition.inflight.cache_discount)          CAP_DISCOUNT_RAW=$v ;;
		esac
	done <<< "$CAPCFG"
fi
# 折扣定值：env 终裁 > 配置键 > 钉值 0.1；形坏/越域=[0,1] 外→1.0 维现状。
if [ -n "${COG_INFLIGHT_CACHE_DISCOUNT:-}" ]; then
	[[ "$COG_INFLIGHT_CACHE_DISCOUNT" =~ ^(0(\.[0-9]+)?|1(\.0+)?)$ ]] && CAP_DISCOUNT=$COG_INFLIGHT_CACHE_DISCOUNT || CAP_DISCOUNT=1.0
elif [ -n "$CAP_DISCOUNT_RAW" ]; then
	[[ "$CAP_DISCOUNT_RAW" =~ ^(0(\.[0-9]+)?|1(\.0+)?)$ ]] && CAP_DISCOUNT=$CAP_DISCOUNT_RAW || CAP_DISCOUNT=1.0
fi
CAP_FLAG=$(mktemp "$SESSION_DIR/.inflight-flag.XXXXXX"); rm -f "$CAP_FLAG"
DEVIN_PID_FILE="$SESSION_DIR/.inflight-pid"; rm -f "$DEVIN_PID_FILE" # 定名自清——$$ 形亡场留尸
# O-60780 量测信道=sessions.db message_nodes 流径（export 在飞全程
# 空档实证不可用——O-60720 求和逻辑对但「逐turn重写」前提生产不成立，
# 三维帽实存 wallclock 一维，首场受帽会话 6,999,813/73 步零拦截实证）。
# assistant 行 metadata.metrics.context_input_tokens 与 export
# steps[].metrics.prompt_tokens 逐字段实证等价（excellent-amphibian
# 3/3、almond-double 尾步全等），在飞期逐 inference 实时落行；
# request_id 同 rid 双写（live+终写）须去重；created_at≥spawn 界=
# 本场口径（续会话旧行不入）。steps 口径=agent 推理调用数（export
# total_steps 含 system/user 步——流径无对应粒度，偏宽登记 §2.4.2）。
DEVIN_DATA=${O_DEVIN_DATA_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/devin/cli}
CAP_SID=""; CAP_MODE="" # stream|degraded|""=未决（宽限内）
cap_resolve_sid() { # stdout=sid——锁径优先（锁载 acp 子 pid=devin -p
	# 直接子，父链含本场 DEVIN_PID 即本场，并发零歧义）；db 兜底=
	# sessions 表按 working_directory 最新且须有本场新行（防陈旧
	# 会话冒名——陈会话行全旧 created_at 过滤后 count=0 不收）。
	local lf lp p pp dp n=0
	dp=$(cat "$DEVIN_PID_FILE" 2>/dev/null)
	for lf in "$DEVIN_DATA"/session_locks/*.lock; do
		[ -f "$lf" ] || continue
		[ -n "$dp" ] || break
		[ "$lf" -nt "$DEVIN_PID_FILE" ] 2>/dev/null || continue # 只看 spawn 后新立锁
		lp=$(tr -dc '0-9' < "$lf" 2>/dev/null)
		[[ "$lp" =~ ^[0-9]+$ ]] || continue
		p=$lp
		for n in 1 2 3; do
			[ "$p" = "$dp" ] && { basename "$lf" .lock; return 0; }
			pp=$(ps -o ppid= -p "$p" 2>/dev/null | tr -d ' ')
			[ -n "$pp" ] && [ "$pp" != "0" ] && [ "$pp" != "1" ] || break
			p=$pp
		done
	done
	python3 - "$DEVIN_DATA/sessions.db" "$SESSION_DIR" "$DEVIN_T0" <<'PY'
import sqlite3,sys,os
db,d,t0=sys.argv[1],sys.argv[2],int(sys.argv[3])
try:
	if not os.path.exists(db): sys.exit(0)
	con=sqlite3.connect(f"file:{db}?mode=ro",uri=True)
	r=con.execute("SELECT id FROM sessions WHERE working_directory=? ORDER BY last_activity_at DESC LIMIT 1",(d,)).fetchone()
	if not r: sys.exit(0)
	n=con.execute("SELECT count(*) FROM message_nodes WHERE session_id=? AND created_at>=?",(r[0],t0-5)).fetchone()[0]
	if n>0: print(r[0])
except Exception: pass
PY
}
cap_metrics() { # $1=export路径 $2=cache折扣→"steps ctx fresh cached weighted"
	# ——双信道：①sessions.db 流径主径（CAP_SID 解出时——在飞实时逐
	# inference，export 空档不影响）;②export 档解析兜底（完场优先径
	# +devin 若回逐turn写——fm 在场直读,在飞径=Σ steps[].metrics，
	# 81/81 完场档 Σ≡total 实证等价）。sid 未解∧export 双缺/撕裂
	# =-1→本拍跳过量化闸,wallclock 恒守（canon §2.4.2 精度限——
	# 读败不宣称 token 硬帽成立）。
	# O-68533 L1：weighted=(ctx−cached)+cached×disc 逐 rid 成本加权
	# （cached⊂ctx 口径钳回 min(c,pt) 不虚增；fresh=ctx−cached）。
	if [ -n "${CAP_SID:-}" ]; then
		local dm
		dm=$(python3 - "$CAP_SID" "$DEVIN_T0" "$DEVIN_DATA/sessions.db" "$2" <<'PY'
import sqlite3,sys
sid,t0,db,disc=sys.argv[1],int(sys.argv[2]),sys.argv[3],float(sys.argv[4])
try:
	con=sqlite3.connect(f"file:{db}?mode=ro",uri=True)
	rows=con.execute("""SELECT json_extract(chat_message,'$.metadata.request_id') rid,
		MAX(COALESCE(json_extract(chat_message,'$.metadata.metrics.context_input_tokens'),-1)) pt,
		MAX(COALESCE(json_extract(chat_message,'$.metadata.metrics.cache_read_tokens'),-1)) ct
		FROM message_nodes
		WHERE session_id=? AND json_extract(chat_message,'$.role')='assistant' AND created_at>=?
		GROUP BY rid""",(sid,t0-1)).fetchall()
	rids=[r for r in rows if r[0]]
	ctx=fresh=cached=0; w=0.0
	for _,p,c in rows:
		if not (isinstance(p,(int,float)) and p>0): continue
		p=int(p); c=int(c) if isinstance(c,(int,float)) and c>0 else 0
		c=min(c,p)
		ctx+=p; cached+=c; fresh+=p-c; w+=p-c+disc*c
	print(len(rids),ctx,fresh,cached,int(round(w)))
except Exception: sys.exit(1)
PY
		) && { read -r ds dc df dch dw <<< "$dm"; echo "$ds $dc $df $dch $dw"; return 0; } # db 径成=权威返回(含 0 0 0 0=已量零烧)
	fi
	python3 - "$1" "$2" <<'PY' # export 兜底径（完场优先 fm→在飞 Σ steps[] 增量）
import json,sys # 在飞径=Σ steps[].metrics 逐turn增量（81/81完场档Σ≡total_prompt_tokens r=1.000)
disc=float(sys.argv[2])
try: d=json.load(open(sys.argv[1])) # 仍不可量化=-1→token 帽本拍让位,wallclock 恒守（canon §2.4.2 精度限）
except Exception: sys.exit(1) # 全缺/撕裂→本拍跳过量化闸
fm=d.get('final_metrics') or {}
st=fm.get('total_steps'); pt=fm.get('total_prompt_tokens'); ct=fm.get('total_cached_tokens')
steps=d.get('steps') or []
if not isinstance(st,int) or st<0:
	st=len(steps)
if not isinstance(pt,int) or pt<0 or not isinstance(ct,int) or ct<0:
	pv=[];cv=[]
	for x in steps:
		if not isinstance(x,dict): continue
		m=x.get('metrics') or {}
		a=m.get('prompt_tokens'); b=m.get('cached_tokens')
		if isinstance(a,int) and a>=0: pv.append(a)
		if isinstance(b,int) and b>=0: cv.append(b)
	pt=sum(pv) if pv else -1
	ct=sum(cv) if cv else 0
if pt<0:
	print(st,-1,-1,-1,-1)
else:
	ct=min(ct,pt); fresh=pt-ct; w=fresh+disc*ct
	print(st,pt,fresh,ct,int(round(w)))
PY
}
inflight_cap_stop() { # $1=cap名 $2=已耗时 $3=实效墙钟——单发:CAP_FLAG 锁+escalate 留账+SIGINT→宽限→SIGKILL
	[ -f "$CAP_FLAG" ] && return 0
	echo "$1" > "$CAP_FLAG"; touch "$CAP_MARKER"
	local st=-1 pt=-1 mctx=-1 fr=-1 ch=-1 m
	m=$(cap_metrics "$TRANSCRIPT_FILE" "$CAP_DISCOUNT" 2>/dev/null) && read -r st mctx fr ch pt <<< "$m"
	echo "[cognition] inflight_cap_$1: dur=${2}s steps=$st prompt=$pt(ctx=$mctx fresh=$fr cached=$ch disc=$CAP_DISCOUNT) wall_eff=${3:-$CAP_WALL_S}s mode=${CAP_MODE:-pending}——SIGINT→${CAP_GRACE_S}s→SIGKILL" >&2
	"$SCRIPT_DIR/escalate.sh" "$SEAT_MACHINE" '' '量表' "inflight_cap_$1" \
		"inflight_cap_$1" \
		"unit=$COG_UNIT outcome=blocked reason=inflight_cap_$1 dur=${2}s steps=$st prompt=$pt(ctx=$mctx fresh=$fr cached=$ch disc=$CAP_DISCOUNT) caps=tokens:$CAP_PROMPT_MAX/steps:$CAP_STEPS_MAX/wall:${3:-$CAP_WALL_S}s measure=${CAP_MODE:-pending} role=$COG_ROLE" \
		|| true # tolerate: 升件径败=CAP_FLAG 仍载停因（壳兜底行 reason= 同源读）
	local pid="" pg=""
	[ -s "$DEVIN_PID_FILE" ] && read -r pid < "$DEVIN_PID_FILE"
	[ -n "$pid" ] || return 0
	# O-60780 组杀——devin -p spawn acp 子替身同组；leader KILL 后孤儿
	# 持 tee 管道写端=主径永挂实证（桩测⑤复现：sleep 替身 600s 持管
	# 道 run.sh 卡死）。setsid spawn 使 pgid==pid 成组界；组杀须
	# pgid==pid 双证（非 setsid 形退化单 pid——防误杀本壳进程组）。
	pg=$(ps -o pgid= -p "$pid" 2>/dev/null | tr -d ' ')
	if [ "$pg" = "$pid" ]; then
		kill -INT -- -"$pid" 2>/dev/null || kill -INT "$pid" 2>/dev/null || true # tolerate: 组空/单亡=宽限环直通 KILL 段
	else
		kill -INT "$pid" 2>/dev/null || true # tolerate: pid 亡/僵尸=宽限环直通 KILL 段
	fi
	local w=0
	while [ "$w" -lt "$CAP_GRACE_S" ] && kill -0 "$pid" 2>/dev/null \
		&& [ "$(awk '{print $3}' "/proc/$pid/stat" 2>/dev/null)" != "Z" ]; do
		sleep 1; w=$((w+1))
	done
	# 宽限尽或 leader 亡均须收组——孤儿 acp 持管不收=tee 永挂；
	# 组已散 ESRCH=空发无害。
	if [ "$pg" = "$pid" ]; then
		kill -KILL -- -"$pid" 2>/dev/null || true # tolerate: 组散/全亡空发无害
	else
		kill -KILL "$pid" 2>/dev/null || true # tolerate: 已死于宽限内=KILL 空发无害（Z 态空发同义）
	fi
	return 0
}
inflight_cap_check() {
	local pid=""; [ -s "$DEVIN_PID_FILE" ] && read -r pid < "$DEVIN_PID_FILE"
	[ -n "$pid" ] && kill -0 "$pid" 2>/dev/null || return 0
	# 僵尸态排除——devin 退出→父壳回收间 kill -0 仍真，末拍恰跨阈会
	# 录假帽停（会话自终被误记止损）;procfs Z 态判=零成本剔除。
	[ "$(awk '{print $3}' "/proc/$pid/stat" 2>/dev/null)" = "Z" ] && return 0
	local dur=$(( $(date +%s) - DEVIN_T0 )) cap=""
	# O-60780 量测模式裁决：未决=宽限内按册墙钟守（量测或将至）；
	# 宽限尽 sid 仍未解=degraded 锁死——量测缺席期墙钟当量帽独守
	# （equiv=prompt帽÷burn_p90，使墙钟单独守单场 token 期望≤帽；
	# 1800s×4.8K≈8.6M 现状不可接受）。解出=stream——token/steps 帽
	# 走 sessions.db 流径实时累计，墙钟回册值。
	if [ -z "$CAP_MODE" ]; then
		CAP_SID=$(cap_resolve_sid)
		[ -n "$CAP_SID" ] && CAP_MODE=stream
		if [ -z "$CAP_MODE" ] && [ "$dur" -ge "$CAP_RESOLVE_GRACE_S" ]; then
			CAP_MODE=degraded
			echo "[cognition] inflight measure degraded: sid unresolved>${CAP_RESOLVE_GRACE_S}s——wallclock equiv=$((CAP_PROMPT_MAX / CAP_BURN_P90))s 独守" >&2
		fi
	fi
	local wall=$CAP_WALL_S
	if [ "$CAP_MODE" = degraded ]; then
		local eq=$(( CAP_PROMPT_MAX / CAP_BURN_P90 )); [ "$eq" -lt 1 ] && eq=1
		[ "$eq" -lt "$wall" ] && wall=$eq
	fi
	[ "$dur" -ge "$wall" ] && cap=wallclock
	if [ -z "$cap" ]; then
		local m
		m=$(cap_metrics "$TRANSCRIPT_FILE" "$CAP_DISCOUNT" 2>/dev/null) && {
			local mst mctx mfr mch mw; read -r mst mctx mfr mch mw <<< "$m"
			[ "$mw" -ge "$CAP_PROMPT_MAX" ] && cap=prompt
			[ -z "$cap" ] && [ "$mst" -ge "$CAP_STEPS_MAX" ] && cap=steps
		}
	fi
	[ -n "$cap" ] && inflight_cap_stop "$cap" "$dur" "$wall"; return 0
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
# PID 包装 spawn——后台 watchdog 须信号在飞 devin:BASHPID 先落盘再
# exec(同 pid 换映像)——父壳拍间经 PID_FILE 读真身;tee 管径不动。
# setsid 独立会话——devin -p 的 acp 子替身入本组,帽停组杀收孤儿
# （孤儿持 tee 管道写端=主径永挂,O-60780 桩测⑤实证）。
( echo $BASHPID > "$DEVIN_PID_FILE"
  exec setsid "$DEVIN_BIN" "${DEVIN_ARGS[@]}" --export "$TRANSCRIPT_FILE" -p --model "$MODEL" \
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
if [ -n "$FIN_DSN" ]; then
	UOUT=""
	if [ -s "$TRANSCRIPT_FILE" ]; then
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
) || UOUT="" # 解析败=空（set -e 不杀——坏 export 走流径兜底/禁续升件径非静默死）
	fi
	# O-64433 帽停 usage 流径兜底：export=异步完场档，SIGINT/SIGKILL 帽停场
	# 常零字节；sessions.db message_nodes 已在飞逐 inference 落行（同 rid
	# live+终写双写须去重）。此处取 session 全窗累计总量而非本场增量——
	# fin_llm_usage 水印语义=session cumulative total，续会话差分不双计。
	if [ -z "$UOUT" ]; then
		[ -n "${CAP_SID:-}" ] || CAP_SID=$(cap_resolve_sid 2>/dev/null || true) # tolerate: sid解析败=量测全盲——UOUT空后走 usage_unreadable 如实径，不虚构零成本
		if [ -n "${CAP_SID:-}" ]; then
			UOUT=$(python3 - "$DEVIN_DATA/sessions.db" "$CAP_SID" 2>/dev/null <<'PY'
import sqlite3,sys
db,sid=sys.argv[1],sys.argv[2]
try:
	con=sqlite3.connect(f"file:{db}?mode=ro",uri=True)
	rows=con.execute("""SELECT json_extract(chat_message,'$.metadata.request_id') rid,
		MAX(COALESCE(json_extract(chat_message,'$.metadata.metrics.context_input_tokens'),0)),
		MAX(COALESCE(json_extract(chat_message,'$.metadata.metrics.cache_read_tokens'),0)),
		MAX(COALESCE(json_extract(chat_message,'$.metadata.metrics.output_tokens'),0))
		FROM message_nodes
		WHERE session_id=? AND json_extract(chat_message,'$.role')='assistant'
		GROUP BY rid""",(sid,)).fetchall()
	rows=[r for r in rows if r[0]]
	if not rows: sys.exit(2)
	print(sid)
	print(len(rows),sum(int(r[1]) for r in rows),sum(int(r[2]) for r in rows),sum(int(r[3]) for r in rows))
except SystemExit: raise
except Exception: sys.exit(2)
PY
) || UOUT="" # db 缺/零行=空——量测全盲仍走 usage_unreadable 如实径
		fi
	fi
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
	if [ -s "$TRANSCRIPT_FILE" ]; then
		# O-70230 降级界：export 在场但解析败=真解析败——升件+禁续标
		# 照旧（账有迹可究,不虚构零成本）。
		"$SCRIPT_DIR/escalate.sh" "$SEAT_MACHINE" '' '读败' "usage_unreadable_$COG_ROLE" \
			"usage_unreadable_$COG_ROLE" \
			"export 解析败/缺——unit=$COG_UNIT role=$COG_ROLE 本场用量账缺行（不虚构零成本）;下拍禁 resume——恢复需 export 可读" \
			|| true # tolerate: 升件径败=标文件兜底（禁续语义不依赖升件落账）
	else
		# O-70230 行缺降级：export 空档（单元亡/export 未落）+sessions.db
		# 兜底零行=无可测痕——升件降级为 24h/role 量表行（#63796/#66683
		# 死单元刷屏根修）；禁续标照落防续烧盲档,开账页留痕不自喂唤。
		printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
			SELECT :'seat','量表','usage_degraded',:'note'
			WHERE NOT EXISTS (SELECT 1 FROM ops_event
			  WHERE ticket='usage_degraded' AND note ~ 'role=$COG_ROLE'
			  AND ts>now()-interval '24 hours')" \
			| psql "$FIN_DSN" -qAt -v seat="$SEAT_MACHINE" \
			-v note="unit=$COG_UNIT role=$COG_ROLE export空档+db兜底零行——用量不可测如实载（零成本不虚构）;禁续标在案下拍不 resume" \
			>/dev/null 2>&1 || true # tolerate: 量表行写败=本拍仅 stderr,降级语义不依赖账行
	fi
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
# O-73678 自我连续性缺口明账——self 场亡前无判词（帽停/败/杀/静默）
# 落 self_verdict_gap 量表行：判词缺席不再无声——「无判词死」从黑洞
# 变明账行（unit/reason/dur 机读）；floor 保底拍下拍 gate 必放行=
# 缺口有主不孤儿，24h 空白判据有对账面。判词真源仍归会话自写——
# 本行=存在性簿记层不替判词语义层（两层不替律同收口契）。
if [ "$COG_ROLE" = self ] && [ "$OK" != 1 ] && [ -n "$FIN_DSN" ]; then
	printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES(:'seat','量表','self_verdict_gap',:'note')" \
		| psql "$FIN_DSN" -qAt -v seat="$SEAT_MACHINE" \
		-v note="unit=$COG_UNIT reason=$REASON dur=$(( $(date +%s) - T0 ))s——判词缺席明账:亡前未落判词(帽停/败/杀);floor保底下拍gate放行接续" \
		>/dev/null 2>&1 || true # tolerate: 缺口账写败=唤起败行仍在案——不阻收口
fi
[ -s "$TRANSCRIPT_FILE" ] || rm -f "$TRANSCRIPT_FILE"
# O-60770 dream 尾段——巩固器产物 dream_cards.txt（SESSION_DIR 内）
# 经 dream_cards.sh 校验落账（指针强制+fp 幂等+dream_run 水印账行；
# 零产出/全废=零卡场账行照落防水印滞留）。校验败=本场账缺不虚构。
if [ "$COG_ROLE" = dream ]; then
	DREAM_WM="${COG_DREAM_WM:-0}" DREAM_UNIT="$COG_UNIT" \
		"$SCRIPT_DIR/dream_cards.sh" "$SESSION_DIR/dream_cards.txt" \
		|| true # tolerate: 校验器自管账行——败=零卡场水印不进,下轮同料重馈
	rm -f "$SESSION_DIR/dream_cards.txt" # 已处理档清场（幂等——防下轮误吃陈档）
fi
[ "$OK" = 1 ] && rm -f "$CAP_MARKER" || true # tolerate: 完整场=禁续标自清（帽停标只在亡场续存）;rm 幂等败=标残留仅致下场保守禁续非失明
[ "$OK" = 1 ] && hb done || hb dead
exit 0
