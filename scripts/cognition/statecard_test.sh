#!/usr/bin/env bash
# statecard_test.sh —— O-59241 机械状态卡桩测（桩 psql/git 零真库）。
# 验: 字段七面齐(self_state/deploy/未决升件/OPEN票/armed/在飞支/末收口)
# + 读败段如实 '?' 不虚构 + git 败='无/不可知'。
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
	*self_state*) echo "SS:部署abc/未决2/工单3/NAV12000/闸净" ;;
	*'部署'*) echo "DEP:deploy abc123 rc=0 @12-03 10:00" ;;
	*ops_esc_pending*) echo "#9 断流/x(v85)" ;;
	*NOT\ closed*) echo "#11 O-59241 唤起经济" ;;
	*fin_cmc_write_intent*) echo "armed-1 Sell/open@0.30" ;;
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

OUT=$(env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" REPORT_ENV_FILE="$T/env" \
	bash "$CARD" 2>/dev/null)

for f in "self_state=SS:" "deploy=DEP:" "pending_esc=#9" "open_tickets=#11" \
	"armed_intents=armed-1" "inflight_branches=" "last_closeout=CO:"; do
	printf '%s\n' "$OUT" | grep -qF "$f" && ok "卡字段 $f" || bad "卡字段缺 $f"
done
printf '%s\n' "$OUT" | grep -q "inflight_branches=无/不可知" \
	&& ok "git 败→在飞支'无/不可知'如实显" || bad "git 败面虚构"

# DSN 读败→退 1 不虚构卡
env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" REPORT_ENV_FILE="$T/nonexist" \
	bash "$CARD" >/dev/null 2>&1
[ $? -ne 0 ] && ok "DSN 读败→退非零不虚构" || bad "DSN 读败竟发卡"

echo "statecard_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
