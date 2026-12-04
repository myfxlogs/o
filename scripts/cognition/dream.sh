#!/usr/bin/env bash
# dream.sh —— 做梦器官 LLM 巩固器触发拍（O-60770/canonical §1/§4 钦定）。
# dispatch 15min 细胞槽调用，静默=常态。职责链：
#   ①触发判：自上次 dream_run 水印以来 非量表语义行≥500 ∨ 收口行≥8
#     ∨ 距上次巩固≥12h且有新料（先到先发；零增量=静默——canonical
#     「冻结期/零增量=静默不跑」）。
#   ②预算闸：budget_gate.sh dream 同径（§4 钦定 role=dream——日帽
#     cognition.budget.dream_daily_tokens=400K=醒着日预算5%在闸内判）。
#   ③跨机单飞：pg_advisory_lock(7971)+在飞判据（做梦机唤起行30min
#     无果败∧无 DRM- 心跳）——与唤知 7969 同型分锁不互拦。
#   ④原料组装：非量表增量行+现卡快照+pending 教训+usage 元数据→文件
#     （≤DREAM_INPUT_BYTES=240KB≈80K tok 帽——canonical §4 输入帽；
#     超窗截断注载如实用量）。量表原文/export 全文禁喂（§1 禁线）。
#   ⑤spawn：systemd-run o-dream-<ts> → run.sh COG_ROLE=dream（巩固会
#     话产出 dream_cards.txt→run.sh 尾段 dream_cards.sh 校验落账——
#     指针强制/st 非空/fp 幂等在校验器侧不在本会话侧）。
# 冻结期 autonomy.enabled=false→budget_gate 直接 block——Phase 0 不跑
# （canonical §4/§5 在案）。
set -u
SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
source "${O_WORKER_RUNTIME_LIB:-$SCRIPT_DIR/worker_runtime.sh}"
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
[ -n "$DSN" ] || exit 0 # DSN 读不出=本拍静默（细胞层 fail-open）

DREAM_MIN_ROWS=${DREAM_MIN_ROWS:-500}   # 非量表增量阈
DREAM_MIN_CLOSE=${DREAM_MIN_CLOSE:-8}   # 收口行阈
DREAM_MAX_AGE_S=${DREAM_MAX_AGE_S:-43200} # 12h 兜底
DREAM_INPUT_BYTES=${DREAM_INPUT_BYTES:-240000} # ≈80K tok（混合中英 ~3B/tok 保守口径）

# ①触发判（一单查询——wm=最近 dream_run 覆盖水印，缺行=0 首扫按新料
#    全量触但原料组装按字节帽截最近窗）。
read -r WM NEWN CLOSES AGE < <(psql "$DSN" -qAt -F' ' <<'SQL' 2>/dev/null | head -1
WITH lr AS (
  SELECT max(ts) lts,
         COALESCE(max(substring(note from 'wm=([0-9]+)')::bigint),0) wm
  FROM ops_event WHERE ticket='dream_run'
)
SELECT lr.wm, count(*) FILTER (WHERE e.id>lr.wm) newn,
  count(*) FILTER (WHERE e.id>lr.wm AND e.event IN ('会话收口','施工收口','收口')) closes,
  COALESCE(extract(epoch from now()-lr.lts),999999)::int age
FROM lr LEFT JOIN ops_event e ON true
  AND e.event NOT IN ('量表','在办','心跳','等锁','方言mint','态账')
GROUP BY lr.wm, lr.lts
UNION ALL SELECT 0,0,0,999999 WHERE NOT EXISTS (SELECT 1 FROM lr)
LIMIT 1
SQL
)
[[ "${WM:-}" =~ ^[0-9]+$ ]] || exit 0 # 读败=静默（下拍重判，不猜不跑）

FIRE=""; [ "$NEWN" -ge "$DREAM_MIN_ROWS" ] && FIRE="rows=$NEWN"
[ -z "$FIRE" ] && [ "$CLOSES" -ge "$DREAM_MIN_CLOSE" ] && FIRE="closes=$CLOSES"
[ -z "$FIRE" ] && [ "$AGE" -ge "$DREAM_MAX_AGE_S" ] && [ "$NEWN" -gt 0 ] && FIRE="age=${AGE}s"
[ -n "$FIRE" ] || exit 0 # 未达阈=静默常态

# ②统一预算闸（role=dream——日帽/熔断/开关全在闸内；阻=账行在案本拍退）
"$SCRIPT_DIR/budget_gate.sh" dream "dream:$FIRE" || exit 0

# ③模型档=triage 钦定（canonical §4——禁用 deep/max；键缺/词表外=
#    fail-closed 与唤知同口径）
MODEL=$(psql "$DSN" -qAt -c "SELECT value#>>'{}' FROM app_config WHERE key='cognition.model.triage'" 2>/dev/null)
case "$MODEL" in
	swe-2-1-max|swe-2-1-xhigh|swe-2-1-high|swe-2-max|swe-2-high|swe-2-medium|swe-2-flash-high) ;;
	*) echo "[dream] model_cfg_unreadable triage=${MODEL:-NULL}——fail-closed 本拍退" >&2; exit 0 ;;
esac

# ④跨机单飞+唤起行（7969 唤知同型分锁——做梦面独立在飞判据：
#    做梦机唤起行 30min 无果/败/收口 ∧ 无 DRM- 心跳在活）。
UNIT="o-dream-$(date +%s)"
WON=$(psql "$DSN" -qAt <<SQL
SELECT pg_advisory_lock(7971);
INSERT INTO ops_event(seat,event,ticket,note)
SELECT '做梦机','唤起','','unit=$UNIT host=$(hostname) trigger=$FIRE model=$MODEL wm=$WM'
WHERE NOT EXISTS (
	SELECT 1 FROM ops_event e
	WHERE e.seat='做梦机' AND e.event='唤起' AND e.ts>now()-interval '30 minutes'
	  AND NOT EXISTS (SELECT 1 FROM ops_event x
	    WHERE x.ts>e.ts AND (
	      (x.seat='做梦机' AND x.event IN ('唤起败','唤起果')
	        AND x.note ~ (substring(e.note from 'unit=[^ ]+')||'([^0-9A-Za-z_-]|\$)'))
	      OR (x.event='会话收口'
	        AND x.note ~ (substring(e.note from 'unit=[^ ]+')||'([^0-9A-Za-z_-]|\$)')))))
AND NOT EXISTS (
	SELECT 1 FROM ops_headless h
	WHERE h.ticket ~ '^DRM-' AND h.state='alive'
	  AND h.last_activity > now() - interval '100 seconds')
RETURNING id;
SELECT pg_advisory_unlock(7971);
SQL
)
WON=$(printf '%s\n' "$WON" | grep -oE '^[0-9]+$' | head -1)
[ -n "$WON" ] || exit 0 # 在飞/唤起落败=本拍退

# ⑤原料组装——非量表增量行（近行优先）+现卡快照（rev/sup 续链底本）
#    +pending 教训+usage 元数据（export 全文禁喂——元数据行在案）。
RTDIR=$(o_worker_runtime_dir)
INFILE="$RTDIR/dream_input.$$.txt"
{
	echo "### 现卡快照（同 scope 续 rev/sup——最新卡行照抄字段位）"
	psql "$DSN" -qAt <<'SQL' 2>/dev/null
SELECT DISTINCT ON (substring(note from 'scope=([^ ]+)'))
	'card#'||id||' '||note FROM ops_event
WHERE ticket='dream_card' ORDER BY substring(note from 'scope=([^ ]+)'), id DESC
SQL
	echo; echo "### 非量表增量行（id>wm——#id ts seat/event ticket class/scope note）"
	psql "$DSN" -qAt -v wm="$WM" <<'SQL' 2>/dev/null
SELECT '#'||e.id||' '||to_char(e.ts,'MM-DD HH24:MI')||' '||e.seat||'/'||e.event
	||CASE WHEN e.ticket<>'' THEN ' t:'||e.ticket ELSE '' END
	||CASE WHEN e.esc_class<>'' THEN ' '||e.esc_class||'/'||e.esc_scope ELSE '' END
	||' | '||left(replace(e.note,E'\n',' ⏎ '),300)
FROM ops_event e
WHERE e.id > :'wm'::bigint
  AND e.event NOT IN ('量表','在办','心跳','等锁','方言mint','态账')
ORDER BY e.id DESC
SQL
	echo; echo "### pending 教训（fin_eng_lesson 未分流候选）"
	psql "$DSN" -qAt <<'SQL' 2>/dev/null
SELECT 'lesson#'||id||' sig='||signature||' cluster='||cluster_n
	||' verify='||verify_state FROM fin_eng_lesson WHERE status='pending'
SQL
	echo; echo "### 会话元数据（usage 行——export 全文禁喂，只取账面）"
	psql "$DSN" -qAt <<'SQL' 2>/dev/null
SELECT 'sess '||unit||' role='||role||' steps='||COALESCE(steps_total::text,'?')
	||' prompt='||COALESCE(prompt_delta::text,'?')||' outcome='||COALESCE(outcome,'?')
FROM fin_llm_usage WHERE ts>now()-interval '3 days' ORDER BY ts DESC LIMIT 20
SQL
} > "$INFILE.raw" 2>/dev/null
# 输入帽截断（超窗=保留近行截旧行+截断注如实载——帽=80K tok 硬钉）
RAW_N=$(wc -c < "$INFILE.raw" 2>/dev/null || echo 0)
if [ "$RAW_N" -gt "$DREAM_INPUT_BYTES" ]; then
	head -c "$DREAM_INPUT_BYTES" "$INFILE.raw" > "$INFILE"
	printf '\n### [截断注] raw=%sB > cap=%sB——近行优先旧段弃（帽=canonical §4 80K tok）\n' "$RAW_N" "$DREAM_INPUT_BYTES" >> "$INFILE"
else
	mv "$INFILE.raw" "$INFILE"
fi
rm -f "$INFILE.raw"

# 旧原料档清场（>2d——spawn 读败/杀场留尸不积）
find "$RTDIR" -maxdepth 1 -name 'dream_input.*.txt' -mtime +2 -delete 2>/dev/null || true # tolerate: 清场败=留尸无害

systemd-run --user --unit="$UNIT" --collect \
	--property=Description="做梦巩固会话(trigger=$FIRE)" \
	--property=RuntimeMaxSec=3600 \
	--setenv=COG_UNIT="$UNIT" --setenv=COG_ROLE=dream \
	--setenv=COG_RUN_MODEL="$MODEL" \
	--setenv=COG_RUNBOOK="$SCRIPT_DIR/dream_runbook.md" \
	--setenv=COG_DREAM_INPUT="$INFILE" --setenv=COG_DREAM_WM="$WM" \
	"$SCRIPT_DIR/run.sh" || {
		psql "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('做梦机','唤起败','','unit=$UNIT host=$(hostname) spawn落败')" >/dev/null 2>&1
		echo "[dream] systemd-run 唤起落败(败迹已清锁)" >&2; exit 1; }
echo "[dream] 唤起 $UNIT trigger=$FIRE wm=$WM infile_bytes=$(wc -c < "$INFILE")"
exit 0
