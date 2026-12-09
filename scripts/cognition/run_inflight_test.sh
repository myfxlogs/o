#!/usr/bin/env bash
# run_inflight_test.sh —— O-60720/O-60780 在飞硬帽桩测（cognition-
# economics §2.4 钦定三层帽第三层+O-60780 量测信道根修）。零真 LLM
# 零真库——桩 devin 复刻**真实在飞态**（O-60780 钦定：export 全程
# 空/迟写——--export 异步写盘 #22868 实证在飞 4min 仍 0 字节，禁再用
# 假想逐turn重写夹具当主证），量测走 sessions.db 流径：桩件立
# session_locks/<sid>.lock（载 acp 子替身 pid=本进程直接子——run.sh
# 父链识别径同构）+真 sqlite sessions.db/message_nodes 逐 turn 落
# assistant 行（同 request_id 双写=在飞 live+终写真实形，
# metadata.metrics.context_input_tokens≡export prompt_tokens 口径）。
# export 仅完场前/INT 应答时写（迟写形）。桩 psql 分径。验:
# ①未达帽→正常完场+usage落账 ②token帽→流径触发→SIGINT停+
#   inflight_cap_prompt 落账（measure=stream+steps=2 证 request_id
#   去重——同 rid 双写不双计）②b export-live 桩+无 db→兜底径同触
#   ③steps帽→inflight_cap_steps ④export/db 双缺→wallclock 帽+
#   usage_degraded 降级径(O-70230 行缺不升件) ④b 量测未解宽限尽→degraded 墙钟当量独守
#   ⑤SIGINT 不应答→SIGKILL 兜底+残档无 fm→db流径闭环
#   ⑤b INT 应答补写终态 export→usage 闭环 ⑥帽停标→下场禁 --continue
#   ⑦未触帽场 CAP_MARKER 不残留。
# STUB_CAPCFG=帽键行组 STUB_TURNS/TURN_S/TOK_INC=桩节拍(每 turn 一
# inference,TOK_INC=该次 context_input_tokens) STUB_MUTE=永不写
# export STUB_NO_DB=不立 sessions.db/锁(量测缺席形) STUB_EXPORT_LIVE=
# 每帧写 export 旧形(仅兜底径回归) STUB_INT_EXPORT=INT 应答补写终态
# export STUB_IGNORE_INT=不应答SIGINT(逼SIGKILL径)。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
RUN="$HERE/run.sh"
T=$(mktemp -d /tmp/runinfl-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin" "$T/rt" "$T/devindata/session_locks"
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""; oes=0
for a in "$@"; do
	[ "$prev" = "-c" ] && sql="$a"
	[ "$prev" = "-v" ] && { printf 'varg:%s\n' "$a" >> "${PSQL_LOG:-/dev/null}"; [ "$a" = "ON_ERROR_STOP=1" ] && oes=1; }
	prev="$a"
done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
sqlerr() { echo "$1" >&2; [ "$oes" = 1 ] && exit 3 || exit 0; }
case "$sql" in
	*session_max*) printf '%s\n' "${STUB_LIM:-}" ;;
	*inflight_max*|*inflight_burn*) printf '%s\n' "${STUB_CAPCFG:-}" ;;
	*INSERT*fin_llm_usage*) echo "1" ;;
	*fin_llm_usage*role*) printf '%s' "${STUB_RU:-}" ;;
	*outcome=*action*noop*) printf '%s\n' "${STUB_OC:-}" ;;
	*FROM\ fin_llm_usage*) printf '%s' "${STUB_LAST:-}" ;;
	*self_state*) printf '%s\n' "SS:部署x/未决2/工单3/NAV12000/闸净" ;;
	*'部署'*) printf '%s\n' "DEP:deploy abc123 rc=0" ;;
	*ops_esc_pending*) printf '%s\n' "#9 断流/x(v85)" ;;
	*closed*IS*NOT*TRUE*|*NOT\ closed*) printf '%s\n' "#11 O-60720 唤起经济" ;;
	*fin_cmc_write_intent*) printf '%s\n' "armed-1 Sell/open@0.30" ;;
	*会话收口*) printf '%s\n' "CO:上轮收口 note" ;;
	INSERT*|UPDATE*|SELECT*) echo "1" ;;
esac
exit 0
STUB
cat > "$T/bin/devin" <<'STUB'
#!/usr/bin/env bash
# 桩 devin——真实在飞形复刻（O-60780）：export 在飞全程缺席（异步
# 写盘实证），量测走 sessions.db 流径。STUB_NO_DB=1=量测缺席形
# （不立锁/db——degraded 径）；STUB_EXPORT_LIVE=1=export 逐turn旧形
# （仅兜底径回归夹具，非真实在飞形）。
printf '%s\n' "$*" >> "${DEVIN_ARGS_LOG:-/dev/null}"
[ "${1:-}" = "list" ] && { echo "${STUB_LIST:-[]}"; exit 0; }
export_path=""; prev=""
for a in "$@"; do [ "$prev" = "--export" ] && export_path="$a"; prev="$a"; done

DATA="${O_DEVIN_DATA_DIR:?}"; SID="stub-sess-$$"
DB_ON=${STUB_NO_DB:-0}; DB="$DATA/sessions.db"
ACP_PID=""
node=0; rid_n=0; cur_tok=0
write_export() { # $1=steps $2=cum_tok $3=final(1=完场档含 final_metrics)
	[ "${STUB_MUTE:-0}" = 1 ] && return 0
	[ -n "$export_path" ] || return 0
	# 真实在飞形=export 全程缺席——仅完场档($3=1)写;EXPORT_LIVE=1 旧形
	# 夹具才逐turn写(仅兜底径回归,非真实在飞形)。
	[ "${STUB_EXPORT_LIVE:-0}" != 1 ] && [ "${3:-0}" != 1 ] && return 0
	local sjson="" fm=""
	[ "$1" -ge 1 ] && sjson=$(yes \
		'{"metrics":{"prompt_tokens":'"${STUB_TOK_INC:-0}"',"completion_tokens":1}}' \
		2>/dev/null | head -n "$1" | paste -sd,)
	if [ "${3:-0}" = 1 ]; then
		fm=',"final_metrics":{"total_steps":'"$1"',"total_prompt_tokens":'"$2"',"total_cached_tokens":0,"total_completion_tokens":1}'
	fi
	printf '{"session_id":"%s","steps":[%s]%s}\n' "$SID" "$sjson" "$fm" > "$export_path"
}
emit_inference() { # 每 turn 一次 agent 推理——同 rid 双行(在飞+终写真实形)
	[ "$DB_ON" = 1 ] && return 0
	rid_n=$((rid_n+1)); cur_tok=$((rid_n*${STUB_TOK_INC:-0}))
	cur_ct=$((rid_n*${STUB_CACHE_INC:-0})) # O-68533 L1：cache_read 累计分量（0=旧形全 fresh）
	node=$((node+2)) # 每 rid 双行占两 node_id——+2 防 UNIQUE 冲突
	python3 - "$DB" "$SID" "$node" "$rid_n" "$cur_tok" "$cur_ct" "$PWD" <<'PY'
import sqlite3,sys,json,time
db,sid,node,ridn,pt,ct,cwd=sys.argv[1],sys.argv[2],int(sys.argv[3]),int(sys.argv[4]),int(sys.argv[5]),int(sys.argv[6]),sys.argv[7]
now=int(time.time())
con=sqlite3.connect(db)
con.execute("CREATE TABLE IF NOT EXISTS sessions(id TEXT PRIMARY KEY,working_directory TEXT NOT NULL,backend_type TEXT NOT NULL,model TEXT NOT NULL,agent_mode TEXT NOT NULL,created_at INTEGER NOT NULL,last_activity_at INTEGER NOT NULL,title TEXT,main_chain_id INTEGER,shell_last_seen_index INTEGER DEFAULT 0,cogs_json TEXT,workspace_dirs TEXT,hidden INTEGER NOT NULL DEFAULT 0,metadata TEXT)")
con.execute("CREATE TABLE IF NOT EXISTS message_nodes(row_id INTEGER PRIMARY KEY AUTOINCREMENT,session_id TEXT NOT NULL,node_id INTEGER NOT NULL,parent_node_id INTEGER,chat_message TEXT NOT NULL,created_at INTEGER NOT NULL,metadata TEXT,UNIQUE(session_id,node_id))")
con.execute("CREATE INDEX IF NOT EXISTS idx_message_nodes_session ON message_nodes(session_id)")
con.execute("INSERT OR IGNORE INTO sessions(id,working_directory,backend_type,model,agent_mode,created_at,last_activity_at) VALUES(?,?,?,?,?,?,?)",(sid,cwd,"local","stub","bypass",now,now))
rid=f"rid-{ridn}"
msg=json.dumps({"message_id":"m"+rid,"role":"assistant","content":"","metadata":{"request_id":rid,"metrics":{"context_input_tokens":pt,"output_tokens":1,"cache_read_tokens":ct,"input_tokens":max(0,pt-ct)}}})
for dup in range(2):  # 同 rid 双写=真实在飞 live+终写形——量测须 request_id 去重
	con.execute("INSERT INTO message_nodes(session_id,node_id,chat_message,created_at) VALUES(?,?,?,?)",(sid,node+dup,msg,now))
con.commit(); con.close()
PY
}
setup_stream() { # 立锁+db 壳——acp 子替身 pid=本进程直接子(父链识别径同构)
	[ "$DB_ON" = 1 ] && return 0
	mkdir -p "$DATA/session_locks"
	( exec sleep 600 ) & ACP_PID=$!
	echo "$ACP_PID" > "$DATA/session_locks/$SID.lock"
	node=1
	python3 - "$DB" "$SID" "$PWD" <<'PY'
import sqlite3,sys,time
db,sid,cwd=sys.argv[1],sys.argv[2],sys.argv[3]
now=int(time.time())
con=sqlite3.connect(db)
con.execute("CREATE TABLE IF NOT EXISTS sessions(id TEXT PRIMARY KEY,working_directory TEXT NOT NULL,backend_type TEXT NOT NULL,model TEXT NOT NULL,agent_mode TEXT NOT NULL,created_at INTEGER NOT NULL,last_activity_at INTEGER NOT NULL,title TEXT,main_chain_id INTEGER,shell_last_seen_index INTEGER DEFAULT 0,cogs_json TEXT,workspace_dirs TEXT,hidden INTEGER NOT NULL DEFAULT 0,metadata TEXT)")
con.execute("CREATE TABLE IF NOT EXISTS message_nodes(row_id INTEGER PRIMARY KEY AUTOINCREMENT,session_id TEXT NOT NULL,node_id INTEGER NOT NULL,parent_node_id INTEGER,chat_message TEXT NOT NULL,created_at INTEGER NOT NULL,metadata TEXT,UNIQUE(session_id,node_id))")
con.execute("CREATE INDEX IF NOT EXISTS idx_message_nodes_session ON message_nodes(session_id)")
con.execute("INSERT OR IGNORE INTO sessions(id,working_directory,backend_type,model,agent_mode,created_at,last_activity_at) VALUES(?,?,?,?,?,?,?)",(sid,cwd,"local","stub","bypass",now,now))
con.commit(); con.close()
PY
}
cleanup() { [ -n "$ACP_PID" ] && kill "$ACP_PID" 2>/dev/null; rm -f "$DATA/session_locks/$SID.lock"; }
trap cleanup EXIT
onint() {
	if [ "${STUB_INT_EXPORT:-0}" = 1 ]; then write_export "$rid_n" "$cur_tok" 1; fi
	echo "[stub-devin] SIGINT→exit130"; exit 130
}
[ "${STUB_IGNORE_INT:-0}" = 1 ] && trap '' INT || trap onint INT
setup_stream
turns=${STUB_TURNS:-0}
i=0
while [ "$i" -lt "$turns" ]; do
	sleep "${STUB_TURN_S:-1}"; i=$((i+1))
	emit_inference
	write_export "$i" "$cur_tok" 0
done
write_export "$i" "$cur_tok" 1
echo "[stub-devin] done turns=$i"
exit "${STUB_RC:-0}"
STUB
cat > "$T/bin/git" <<'STUB'
#!/usr/bin/env bash
exit 1
STUB
chmod +x "$T/bin/"*
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"
printf '# stub\n' > "$T/runbook.md"

CAPS_FAST=$'cognition.budget.inflight_max_prompt_tokens|999999999\ncognition.budget.inflight_max_steps|999999\ncognition.budget.inflight_max_wallclock_s|9999\ncognition.budget.inflight_burn_p90_tok_s|4800'
CAPDIR="$T/rt/sessions/cognition"

run_case() { # $1=tag
	rm -f "$T/psql.log" "$T/devin-args.log"
	rm -rf "$T/devindata/session_locks" "$T/devindata/sessions.db"; mkdir -p "$T/devindata/session_locks"
	env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" \
		O_WORKER_RUNTIME_DIR="$T/rt" O_WORKER_DEVIN_BIN="$T/bin/devin" \
		O_DEVIN_DATA_DIR="$T/devindata" \
		REPORT_ENV_FILE="$T/env" COG_RUNBOOK="$T/runbook.md" \
		COG_UNIT="u-$1" COG_ROLE="${STUB_ROLE:-cognition}" COG_EXPORT_WAIT_S=2 \
		COG_TICK_S=1 COG_CAP_GRACE_S="${STUB_GRACE:-2}" COG_CAP_EXPORT_WAIT_S=2 \
		COG_CAP_RESOLVE_GRACE_S="${STUB_RESOLVE_GRACE:-120}" \
		COG_INFLIGHT_CACHE_DISCOUNT="${STUB_DISC_ENV:-}" \
		PSQL_LOG="$T/psql.log" DEVIN_ARGS_LOG="$T/devin-args.log" \
		STUB_LIST="${STUB_LIST:-[]}" STUB_LIM="${STUB_LIM:-}" \
		STUB_CAPCFG="${STUB_CAPCFG:-$CAPS_FAST}" \
		STUB_TURNS="${STUB_TURNS:-0}" STUB_TURN_S="${STUB_TURN_S:-1}" \
		STUB_TOK_INC="${STUB_TOK_INC:-0}" STUB_CACHE_INC="${STUB_CACHE_INC:-0}" \
		STUB_MUTE="${STUB_MUTE:-0}" \
		STUB_NO_DB="${STUB_NO_DB:-0}" STUB_EXPORT_LIVE="${STUB_EXPORT_LIVE:-0}" \
		STUB_INT_EXPORT="${STUB_INT_EXPORT:-0}" \
		STUB_IGNORE_INT="${STUB_IGNORE_INT:-0}" STUB_RC="${STUB_RC:-0}" \
		STUB_RU="${STUB_RU:-}" STUB_OC="${STUB_OC-}" \
		bash "$RUN" >/dev/null 2>&1
}
has_continue() { grep -q -- "--continue" "$T/devin-args.log"; }
cap_reason() { grep -o "reason=inflight_cap_[a-z]*" "$T/psql.log" | head -1; }

# ①未达帽——正常完场+usage 落账,零帽停痕
STUB_TURNS=0 run_case below
grep -q "INSERT INTO fin_llm_usage" "$T/psql.log" \
	&& ok "未达帽→usage 水印落账" || bad "未达帽场 usage 缺行"
! grep -q "inflight_cap" "$T/psql.log" \
	&& ok "未达帽→零帽停账" || bad "未达帽竟落帽停账"
[ ! -f "$CAPDIR/.inflight-capped" ] \
	&& ok "未达帽→CAP_MARKER 不残留" || bad "未达帽 CAP_MARKER 残留"

# ②token 帽——流径实证：每 turn 一 inference,context_input=rid_n×
# 80K 累计增长（真实形——上下文逐调递增）;turn1 rid1=80K<150K 存活,
# turn2 rid1+rid2=80K+160K=240K≥150K→触发。每 rid 双行同 rid——
# prompt=240000∧steps=2 双证 request_id 去重（不去重则 turn1 双行
# 已合 160K≥150K 早触发,steps/prompt 形皆异）。
STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|150000\ncognition.budget.inflight_max_steps|999\ncognition.budget.inflight_max_wallclock_s|999\ncognition.budget.inflight_burn_p90_tok_s|4800' \
	STUB_TURNS=99 STUB_TURN_S=1 STUB_TOK_INC=80000 run_case cap_tok
[ "$(cap_reason)" = "reason=inflight_cap_prompt" ] \
	&& ok "token 帽→流径 inflight_cap_prompt 落账" || bad "token 帽停因错: $(cap_reason)"
grep -q "measure=stream" "$T/psql.log" \
	&& ok "token 帽→measure=stream（sessions.db 信道实证）" || bad "measure 非 stream"
grep -q "steps=2 prompt=240000" "$T/psql.log" \
	&& ok "token 帽→steps=2∧prompt=240000=rid 去重+累计口径实证（双行不双计）" \
	|| bad "去重/阈值证据缺: $(grep -o 'steps=[0-9]* prompt=[0-9-]*' "$T/psql.log" | head -1)"
grep -q "ops_esc.*inflight_cap_prompt\|prefix=inflight_cap_prompt" "$T/psql.log" \
	&& ok "token 帽→升件径调用（非静默杀）" || bad "token 帽无升件账"
grep -q "INSERT INTO fin_llm_usage" "$T/psql.log" \
	&& ok "SIGINT 停+export 缺席→sessions.db 流径 usage 兜底落账" \
	|| bad "帽停场流径 usage 缺行"
grep -q "VALUES.*2,240000,0,2" "$T/psql.log" \
	&& ok "帽停场 usage 数值=steps/prompt/cached/completion 流径累计实证" \
	|| bad "帽停场 usage 数值不符"
! grep -q "usage_unreadable" "$T/psql.log" \
	&& ok "流径可量测→不误升 usage_unreadable" || bad "流径可量测仍误升 usage_unreadable"
[ -f "$CAPDIR/.inflight-capped" ] \
	&& ok "帽停→CAP_MARKER 落" || bad "帽停场 CAP_MARKER 缺"

# ②b export-live 兜底径回归——无 db+export 逐turn旧形下 token 帽同触
# （兜底径非真实在飞形——仅证 cap_metrics export 支路未死;宽限 999
# 防 degraded 抢先,量测恒 pending→export 兜底）。
rm -f "$CAPDIR/.inflight-capped"
STUB_RESOLVE_GRACE=999 STUB_NO_DB=1 STUB_EXPORT_LIVE=1 \
	STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|150000\ncognition.budget.inflight_max_steps|999\ncognition.budget.inflight_max_wallclock_s|999\ncognition.budget.inflight_burn_p90_tok_s|4800' \
	STUB_TURNS=99 STUB_TOK_INC=80000 run_case cap_tok_fb
[ "$(cap_reason)" = "reason=inflight_cap_prompt" ] \
	&& ok "export 兜底径→token 帽仍触（支路回归）" || bad "兜底径停因错: $(cap_reason)"

# ③steps 帽——流径 rid 计数:阈=3,每 turn 一 rid→turn3 触
rm -f "$CAPDIR/.inflight-capped"
STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|999999999\ncognition.budget.inflight_max_steps|3\ncognition.budget.inflight_max_wallclock_s|999\ncognition.budget.inflight_burn_p90_tok_s|4800' \
	STUB_TURNS=99 STUB_TOK_INC=10 run_case cap_steps
[ "$(cap_reason)" = "reason=inflight_cap_steps" ] \
	&& ok "steps 帽→流径 inflight_cap_steps" || bad "steps 帽停因错: $(cap_reason)"
grep -q "steps=3 " "$T/psql.log" \
	&& ok "steps 帽→steps=3 rid 计数实证" || bad "steps 计数证据缺"

# ④wallclock 帽+export/db 双缺——量测未解宽限内按册墙钟守;
# 停后行缺降级径（O-70230：双缺=无可测痕→usage_degraded 量表留痕
# 不升件；禁续标照落）
rm -f "$CAPDIR/.inflight-capped"
STUB_NO_DB=1 STUB_MUTE=1 \
	STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|999999999\ncognition.budget.inflight_max_steps|999999\ncognition.budget.inflight_max_wallclock_s|2\ncognition.budget.inflight_burn_p90_tok_s|4800' \
	STUB_TURNS=99 run_case cap_wall
[ "$(cap_reason)" = "reason=inflight_cap_wallclock" ] \
	&& ok "双缺→wallclock 帽仍停" || bad "wallclock 帽未停: $(cap_reason)"
grep -q "usage_degraded" "$T/psql.log" \
	&& ok "帽停+export/db双缺→usage_degraded 量表降级行(O-70230)" || bad "usage_degraded 降级行缺"
! grep -q "usage_unreadable" "$T/psql.log" \
	&& ok "行缺→usage_unreadable 升件消隐(不刷屏)" || bad "行缺仍升件=降级未生效"
[ -f "$CAPDIR/.usage-unreadable" ] \
	&& ok "export 缺→USAGE_MARKER 落" || bad "USAGE_MARKER 缺"

# ④b degraded 墙钟当量独守——量测未解宽限尽(2s)→equiv=
# 5000÷1000=5s<册值999→wallclock 帽 5s 触发（过渡闸实证：墙钟单独
# 守时 token 期望=5s×1000tok/s=5000=prompt 帽值）
rm -f "$CAPDIR/.inflight-capped"
STUB_RESOLVE_GRACE=2 STUB_NO_DB=1 STUB_MUTE=1 \
	STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|5000\ncognition.budget.inflight_max_steps|999999\ncognition.budget.inflight_max_wallclock_s|999\ncognition.budget.inflight_burn_p90_tok_s|1000' \
	STUB_TURNS=99 run_case cap_degraded
[ "$(cap_reason)" = "reason=inflight_cap_wallclock" ] \
	&& ok "degraded→墙钟当量帽触发" || bad "degraded 帽未停: $(cap_reason)"
grep -q "measure=degraded" "$T/psql.log" \
	&& ok "degraded→measure=degraded 落账" || bad "measure=degraded 缺"
grep -q "wall:5s" "$T/psql.log" \
	&& ok "degraded→wall_eff=5s=equiv 换算实证(5000/1000)" || bad "wall_eff 换算错"

# ⑤SIGINT 不应答→SIGKILL 兜底——流径量测下帽停,KILL 残档无 fm 仍
# 由 sessions.db 流径补 usage（用量可知即必入账；db/export 双缺才升 unreadable）
rm -f "$CAPDIR/.inflight-capped" "$CAPDIR/.usage-unreadable"
STUB_GRACE=1 \
	STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|100\ncognition.budget.inflight_max_steps|999999\ncognition.budget.inflight_max_wallclock_s|999\ncognition.budget.inflight_burn_p90_tok_s|4800' \
	STUB_TURNS=99 STUB_TOK_INC=80000 STUB_IGNORE_INT=1 run_case cap_kill
[ "$(cap_reason)" = "reason=inflight_cap_prompt" ] \
	&& ok "SIGINT 不应答→KILL 径帽停仍落账" || bad "KILL 径帽停账缺: $(cap_reason)"
grep -q "INSERT INTO fin_llm_usage" "$T/psql.log" \
	&& ok "SIGKILL 残档无 fm→sessions.db 流径 usage 仍闭环" \
	|| bad "SIGKILL 场流径 usage 缺行"
[ ! -f "$CAPDIR/.usage-unreadable" ] \
	&& ok "SIGKILL 但 db 可量测→USAGE_MARKER 不落" || bad "SIGKILL 可量测场 USAGE_MARKER 误落"

# ⑤b INT 应答补写终态 export→usage 水印闭环（outcome=blocked）
rm -f "$CAPDIR/.inflight-capped" "$CAPDIR/.usage-unreadable"
STUB_GRACE=2 STUB_INT_EXPORT=1 \
	STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|100\ncognition.budget.inflight_max_steps|999999\ncognition.budget.inflight_max_wallclock_s|999\ncognition.budget.inflight_burn_p90_tok_s|4800' \
	STUB_TURNS=99 STUB_TOK_INC=80000 run_case cap_int_export
[ "$(cap_reason)" = "reason=inflight_cap_prompt" ] \
	&& ok "INT 补写 export→帽停落账" || bad "INT 补写场停因错: $(cap_reason)"
grep -q "INSERT INTO fin_llm_usage" "$T/psql.log" \
	&& ok "INT 补写终态档→usage 水印差分落行（会计闭环）" \
	|| bad "INT 补写场 usage 缺行"
grep -q "outcome=blocked" "$T/psql.log" \
	&& ok "INT 补写场 outcome=blocked 机读词在账" || bad "INT 补写场 outcome 非 blocked"

# ⑥帽停禁续——CAP_MARKER 在案+resume 态→判词必 deny
STUB_LIST='[{"session_id":"stub-sess-x"}]' \
	STUB_CAPCFG="$CAPS_FAST" STUB_TURNS=0 run_case no_resume
! has_continue && ok "帽停标在→下场禁 --continue（禁盲续烧穿场）" \
	|| bad "帽停后竟 --continue 盲续"

# ⑦新场 OK=1→CAP_MARKER 自清（前拍无帽停）
[ ! -f "$CAPDIR/.inflight-capped" ] \
	&& ok "完整场→CAP_MARKER 自清" || bad "完整场 CAP_MARKER 未清"

# ⑧ L1 成本加权——cache-read 95% 场不再冤死（O-68533：法医结案
# pear-antelope 等三场死尸 ctxΣ2.1-2.6M 中 cached 占94-95.6%）。
# TOK_INC=80K/turn 累计 ctx、CACHE_INC=76K/turn 累计 cached(95%)：
# weighted/rid=ctx−0.9×cached=11.6K×n，5 turn 累计 174K<200K 帽——
# 同形裸计 ctx 第3 turn 已 360K≥200K 必死（对照②冤案根修实证）。
# 键缺席=钉值 0.1 生效。
rm -f "$CAPDIR/.inflight-capped"
STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|200000\ncognition.budget.inflight_max_steps|999\ncognition.budget.inflight_max_wallclock_s|999\ncognition.budget.inflight_burn_p90_tok_s|4800' \
	STUB_TURNS=5 STUB_TURN_S=1 STUB_TOK_INC=80000 STUB_CACHE_INC=76000 run_case cap_weighted
! grep -q "reason=inflight_cap" "$T/psql.log" \
	&& ok "L1加权(键缺=0.1)→cache95%场不触prompt帽——冤案解除" \
	|| bad "L1加权仍撞帽: $(cap_reason)"
grep -q "INSERT INTO fin_llm_usage" "$T/psql.log" \
	&& ok "L1加权场→完场 usage 落账" || bad "L1加权场 usage 缺行"

# ⑧b 键坏=fail-closed 维现状——discount=abc→折扣=1.0=raw 全价计，
# 同形场第3 turn ctx=360K≥200K 必触帽（不静默放松帽实证）。
rm -f "$CAPDIR/.inflight-capped"
STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|200000\ncognition.budget.inflight_max_steps|999\ncognition.budget.inflight_max_wallclock_s|999\ncognition.budget.inflight_burn_p90_tok_s|4800\ncognition.inflight.cache_discount|abc' \
	STUB_TURNS=99 STUB_TURN_S=1 STUB_TOK_INC=80000 STUB_CACHE_INC=76000 run_case cap_disc_bad
[ "$(cap_reason)" = "reason=inflight_cap_prompt" ] \
	&& ok "折扣键坏→fail-closed维现状仍撞帽" || bad "键坏放松帽: $(cap_reason)"
grep -q "disc=1.0" "$T/psql.log" \
	&& ok "折扣键坏→disc=1.0 落账实证" || bad "disc=1.0 证据缺"

# ⑧c 显式折扣键生效——discount=0.9（cached 近全价）：weighted/rid
# =4K+0.9×76K=72.4K×n，第2 turn 累计 217K≥200K 触帽——与⑧同形
# 0.1 存活对照，证配置值真被读非钉死。
rm -f "$CAPDIR/.inflight-capped"
STUB_CAPCFG=$'cognition.budget.inflight_max_prompt_tokens|200000\ncognition.budget.inflight_max_steps|999\ncognition.budget.inflight_max_wallclock_s|999\ncognition.budget.inflight_burn_p90_tok_s|4800\ncognition.inflight.cache_discount|0.9' \
	STUB_TURNS=99 STUB_TURN_S=1 STUB_TOK_INC=80000 STUB_CACHE_INC=76000 run_case cap_disc_09
[ "$(cap_reason)" = "reason=inflight_cap_prompt" ] \
	&& ok "discount=0.9 显式键→加权口径随键变即触帽" || bad "显式折扣未生效: $(cap_reason)"
grep -q "disc=0.9" "$T/psql.log" \
	&& ok "discount=0.9 落账实证" || bad "disc=0.9 证据缺"

# ⑨ L3 领办切片注入——cognition 角色 prompt 尾须含「本场领办切片」
# 块+桩行（devin-args.log=spawn 实参全量）；worker 角色不注入
# （切片=唤知领办面——施工道领工单非领升件）。
rm -f "$T/devin-args.log"
STUB_TURNS=0 run_case slice_cog
grep -q "本场领办切片" "$T/devin-args.log" \
	&& ok "L3→cognition prompt 含领办切片块" || bad "领办切片块缺席"
grep -q "#9 断流/x(v85)" "$T/devin-args.log" \
	&& ok "L3→切片载 valence 顶件行" || bad "切片件行缺席"
rm -f "$T/devin-args.log"
STUB_ROLE=worker STUB_TURNS=0 run_case slice_wrk
! grep -q "本场领办切片" "$T/devin-args.log" \
	&& ok "L3→worker 角色不注入领办切片（唤知面专属）" || bad "worker 误注入切片"

echo "== run_inflight_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
