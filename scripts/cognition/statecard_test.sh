#!/usr/bin/env bash
# statecard_test.sh —— O-59241 机械状态卡桩测（桩 psql/git 零真库）。
# 验: 字段七面齐(self_state/deploy/未决升件/OPEN票/armed/在飞支/末收口)
# + 读败段如实 '不可知(读败)' 不虚构 + git 败='无/不可知'。
# O-59753 硬修面: 读败(权限拒/连接死)≠合法零行——三面桩:
#   FAILARMED=1 psql 对 intent 查退1(权限拒) → armed_intents=不可知(读败) 禁显无;
#   EMPTYARMED=1 intent 查询成功零行 → armed_intents=无(合法零行词);
#   FAILPEND=1 未决升件查退1 → pending_esc=不可知(读败)。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
CARD="$HERE/statecard.sh"
T=$(mktemp -d /tmp/statecard-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin"
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
case "$sql" in
	*fin_cmc_write_intent*)
		if [ "${FAILARMED:-0}" = 1 ]; then
			echo "psql: ERROR: permission denied for table fin_cmc_write_intent" >&2
			exit 1
		fi
		[ "${EMPTYARMED:-0}" = 1 ] || echo "armed-1 Sell/open@0.30" ;;
	*ops_esc_pending*)
		if [ "${FAILPEND:-0}" = 1 ]; then
			echo "psql: could not connect to server" >&2
			exit 1
		fi
		echo "#9 断流/x(v85)" ;;
	*self_state*) echo "SS:部署abc/未决2/工单3/NAV12000/闸净" ;;
	*'部署'*) echo "DEP:deploy abc123 rc=0 @12-03 10:00" ;;
	*closed*IS*NOT*TRUE*|*NOT\ closed*) echo "#11 O-59241 唤起经济" ;;
	*会话收口*) echo "CO:上轮收口 note 未决=候审支2" ;;
	*) echo "" ;;
esac
exit 0
STUB
cat > "$T/bin/git" <<'STUB'
#!/usr/bin/env bash
exit 1
STUB
chmod +x "$T/bin/"*
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"

runcard() { env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" REPORT_ENV_FILE="$T/env" "$@" bash "$CARD" 2>/dev/null; }

# 面①有权且查询成功——全字段在,armed 行明文可见
OUT=$(runcard)
for f in "self_state=SS:" "deploy=DEP:" "pending_esc=#9" "open_tickets=#11" \
	"armed_intents=armed-1" "inflight_branches=" "last_closeout=CO:"; do
	printf '%s\n' "$OUT" | grep -qF "$f" && ok "卡字段 $f" || bad "卡字段缺 $f"
done
printf '%s\n' "$OUT" | grep -q "inflight_branches=无/不可知" \
	&& ok "git 败→在飞支'无/不可知'如实显" || bad "git 败面虚构"

# 面②armed 读败(权限拒)+未决升件读败(连接死)→不可知(读败)禁显零行词
OUT=$(runcard FAILARMED=1 FAILPEND=1)
printf '%s\n' "$OUT" | grep -qF "armed_intents=不可知(读败)" \
	&& ok "armed 读败→不可知(读败)" || bad "armed 读败未显不可知(读败): $(printf '%s\n' "$OUT" | grep armed_intents)"
printf '%s\n' "$OUT" | grep -qF "pending_esc=不可知(读败)" \
	&& ok "pending_esc 读败→不可知(读败)" || bad "pending_esc 读败未显不可知(读败)"
printf '%s\n' "$OUT" | grep -qF "armed_intents=无" \
	&& bad "armed 读败竟显'无'(吞错病灶)" || ok "armed 读败不显'无'"
printf '%s\n' "$OUT" | grep -qF "armed_intents=armed-1" \
	&& bad "armed 读败竟显旧行(虚构)" || ok "armed 读败无旧行残留"
printf '%s\n' "$OUT" | grep -qF "open_tickets=#11" \
	&& ok "读败不整卡静默——open_tickets 段仍发" || bad "读败段拖死整卡"

# 面③armed 有权合法零行→显'无'(零行词仅限成功空结果)
OUT=$(runcard EMPTYARMED=1)
printf '%s\n' "$OUT" | grep -qF "armed_intents=无" \
	&& ok "armed 有权零行→'无'" || bad "armed 零行未显'无': $(printf '%s\n' "$OUT" | grep armed_intents)"
printf '%s\n' "$OUT" | grep -qF "不可知(读败)" \
	&& bad "全成功面竟显不可知(读败)" || ok "全成功面零读败标"

# DSN 读败→退 1 不虚构卡
env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" REPORT_ENV_FILE="$T/nonexist" \
	bash "$CARD" >/dev/null 2>&1
[ $? -ne 0 ] && ok "DSN 读败→退非零不虚构" || bad "DSN 读败竟发卡"

echo "statecard_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
