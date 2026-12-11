#!/usr/bin/env bash
# wakebus_test.sh —— 唤醒总线桩测（工单O-32300 验收四案；O-100009 死路由
# 清偿改判——唤知/施工 dispatch 除编 fe7615467 后原 cognition/worker 踹面
# 全归 o-cto-dispatch.service；dispatch.sh 桩测案⑤⑥随件删除不留假绿）：
# 桩 psql/git/env（dispatch_research 干跑面）+ WAKEBUS_ROWS_FILE
# 行集文件（Go 件 file 桩测面——matchRow 同文谓词预筛）+ WAKEBUS_KICK_CMD
# 踹件桩。
#   案① 工单求知行→踹 o-research-dispatch + dispatch_research RES_DRY=1
#       验 trigger 行在（踹不空转）；
#   案② 完工回执→踹 cto / 复审过→踹 land_queue（候审链两跳）；
#   案③ 未知行类（量表/处置/记事无词面）→零踹；
#   案④ 同窗多行→同单元只踹一次（攒批去重）。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
DRE="$HERE/dispatch_research.sh"
T=$(mktemp -d /tmp/wakebus-test-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

# ── 桩件铺装：Go 件一次构建 + psql/git 桩（dispatch 干跑面）──
mkdir -p "$T/bin"
export PATH="/usr/local/go/bin:$PATH"
if ! (cd "$ROOT" && go build -o "$T/bin/wakebus" ./tools/wakebus) 2>"$T/build.log"; then
	echo "  FAIL go build tools/wakebus（$(tail -3 "$T/build.log" | tr '\n' ' ')）"
	exit 1
fi
WB="$T/bin/wakebus"
cat > "$T/env" <<'EOF'
FIN_PG_DSN=postgres://stub/fin
EOF
cat > "$T/bin/psql" <<'EOF'
#!/usr/bin/env bash
# psql 桩：-c SQL 词面应答；heredoc stdin 非 tty 时补读（dispatch_research
# TRIGGERS 等喂法）——词面不识=空成功退出。
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
[ -z "$sql" ] && [ ! -t 0 ] && sql=$(cat)
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
case "$sql" in
  *intake_dry*) cat "${RES_TRIGGERS:-/dev/null}" 2>/dev/null; exit 0;;
  *"act='receipt'"*) printf '%s|%s\n' "${T_AWAIT_N:-0}" "${T_AWAIT_FRESH:-0}"; exit 0;;
  *"FROM ops_esc_pending p"*) printf '%s|%s|%s\n' "${T_N:-0}" "${T_OLDEST:-0}" "${T_MAXV:-0}"; exit 0;;
  *"WHERE rulable"*) echo "${T_RULE_N:-0}"; exit 0;;
  *"WHERE workable OR rulable"*) echo "${T_TICKET_N:-0}"; exit 0;;
  *"esc_class IN"*对账*) echo "${T_CRIT_N:-0}"; exit 0;;
  *"seat='唤知机' AND event='唤起'"*) echo "${T_LAST_WOKE:-$(date +%s)}"; exit 0;;
  INSERT*) echo "INSERT 0 1";;
esac
exit 0
EOF
chmod +x "$T/bin/psql"
cat > "$T/bin/git" <<'EOF'
#!/usr/bin/env bash
# git 桩：dispatch.sh 仓探全应答成功+空集（不触真仓）。
case " $* " in
  *" rev-parse --git-dir "*|*" rev-parse --git-dir") echo .git;;
  *fetch*) exit 0;;
  *for-each-ref*) exit 0;;
  *merge-base*|*cat-file*) exit 1;;
  *rev-parse*verify*) exit 1;;
esac
exit 0
EOF
chmod +x "$T/bin/git"
cat > "$T/kick" <<'EOF'
#!/usr/bin/env bash
echo "$1" >> "${KICK_LOG:?}"
EOF
chmod +x "$T/kick"

run_wb() { # $1=行集文件(id|event|seat|note) → 单批次跑，踹日志 $T/kick.log
  : > "$T/kick.log"
  env WAKEBUS_ONCE=1 WAKEBUS_WM=0 WAKEBUS_ROWS_FILE="$1" \
    WAKEBUS_KICK_CMD="$T/kick" KICK_LOG="$T/kick.log" \
    "$WB" >/dev/null 2>&1
}
kicks() { sort "$T/kick.log" | uniq -c; }
rows() { printf '%s\n' "$@" > "$T/rows.txt"; }

# ── 案① 工单求知行→research 踹 + RES_DRY trigger 行 ──
rows '101|工单|外席|求知：测试外拓题——venue 面'
run_wb "$T/rows.txt"
if kicks | grep -q 'o-research-dispatch.service'; then ok "①a 求知工单→research踹"; else bad "①a 求知工单→research踹（实得:$(kicks|tr '\n' ' ')）"; fi
if kicks | grep -qE 'o-worker-dispatch|o-cognition-dispatch'; then bad "①b 求知工单误踹死单元"; else ok "①b 求知工单不误踹死单元"; fi
printf 'tk#777:求知:测试外拓题\n' > "$T/res_triggers.txt"
RES_OUT=$(env PATH="$T/bin:$PATH" REPORT_ENV_FILE="$T/env" PSQL_LOG="$T/psql.log" \
  RES_TRIGGERS="$T/res_triggers.txt" RES_DRY=1 bash "$DRE" 2>/dev/null)
if printf '%s' "$RES_OUT" | grep -q 'dry: trigger=.*tk#'; then ok "①c dispatch_research RES_DRY trigger行在"; else bad "①c dispatch_research RES_DRY trigger行（实得:$RES_OUT）"; fi

# ── 案② 完工回执→cto / 复审过→landq ──
rows '102|完工回执|施工席|完工回执——O-1 支@sha 全量' \
     '103|复审过|唤知席|复审过 sha=0123456789abcdef0123456789abcdef01234567 fix/x——三维过' \
     '104|记事|外席|完工推支候审 fix/y sha=0123456789abcdef0123456789abcdef01234567——候审词面兜底'
run_wb "$T/rows.txt"
kicks | grep -q 'o-cto-dispatch.service' && ok "②a 回执/候审→cto踹" || bad "②a 回执→cto踹（实得:$(kicks|tr '\n' ' ')）"
kicks | grep -q 'o-land-queue.service' && ok "②b 复审过→landq踹" || bad "②b 复审过→landq踹（实得:$(kicks|tr '\n' ' ')）"
if kicks | grep -qE 'o-worker-dispatch|o-cognition-dispatch'; then bad "②c 回执误踹死单元:$(kicks|tr '\n' ' ')"; else ok "②c 回执不误踹死单元"; fi

# ── 案③ 未知行类→零踹 ──
rows '105|量表|唤知机|我在=v=x|0|1' \
     '106|处置|处置席|升件#1 销——已处置' \
     '107|记事|唤知|普通记事无路由词面' \
     '108|会话收口|唤知|unit=x 本轮收口'
run_wb "$T/rows.txt"
if [ ! -s "$T/kick.log" ]; then ok "③ 未知行类零踹"; else bad "③ 未知行类误踹:$(kicks|tr '\n' ' ')"; fi

# ── 案④ 同窗多行→同单元只踹一次 ──
rows '109|升件|探测席|部署/x: 测试升件' \
     '110|完工回执|施工席|完工回执——O-2' \
     '111|候审回执|外席|候审回执 fix/z sha=0123456789abcdef0123456789abcdef01234567'
run_wb "$T/rows.txt"
n=$(kicks | awk '$2=="o-cto-dispatch.service"{print $1}')
[ "${n:-0}" = 1 ] && ok "④ 同窗三行→cto只踹一次" || bad "④ 去重失效 n=$n（实得:$(kicks|tr '\n' ' ')）"

echo "wakebus_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
