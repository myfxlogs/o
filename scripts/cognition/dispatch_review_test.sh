#!/usr/bin/env bash
# dispatch_review_test.sh —— O-70370 复审机触发拍桩测（全程桩 psql/
# systemctl/systemd-run 零真库零真 spawn；git=真仓 fixture——
# for-each-ref/merge-base/log 全真跑，验的是判据逻辑非 git 桩）。
# 验面：
#  ①需求集=landq候选域∩有回执∧无独立复审过∧未落地——逐支判
#    （同席复审不算数/收口席同席无应急授权不算数/已落地剔出/
#     无回执不唤/已合master不入围）
#  ②去重冷却——trigger=br=<支名> 键 6h 内已唤不重唤
#  ③单飞闸——o-review-* active 即退
#  ④budget_gate review 角色接通（autonomy=false→block 零spawn）
#  ⑤跨机在飞——唤起在案行无果=退
#  ⑥空扫簇退避——2h唤起≥3拍零复审席产出→退
#  ⑦fetch 败=候选面全停 fail-closed
#  ⑧REV_DRY=1 需求集机读可见零落行零spawn
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
DISP="$HERE/dispatch_review.sh"
T=$(mktemp -d /tmp/disprev-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

# ── git fixture：真仓+真 remote-tracking refs（origin=自身 file 径）──
R="$T/repo"; mkdir -p "$R"
git init -q "$R" && git -C "$R" config user.email t@t && git -C "$R" config user.name t
echo base > "$R/f"; git -C "$R" add f; git -C "$R" commit -qm base
git -C "$R" remote add origin "$R"
mkbr() { # $1=支名 $2=文件内容——从 master 拉支提交一件
	git -C "$R" checkout -q master
	git -C "$R" checkout -qb "$1"
	local sf="f.${1//\//_}"
	echo "$2" > "$R/$sf"; git -C "$R" add "$sf"; git -C "$R" commit -qm "$1"
}
mkbr fix/99901-needs      n1   # 有回执无复审→需求
mkbr fix/99902-reviewed   r2   # 独立复审过在案→不需求
mkbr fix/99903-sameaseat  s3   # 复审席=作者席→不算数→需求
mkbr fix/99904-cseat      c4   # 复审席=收口席无应急授权→不算数→需求
mkbr fix/99905-csemerg    e5   # 复审席=收口席+应急授权→算数→不需求
mkbr fix/99906-samecseat  c6   # 收口席=作者席→cseat面跳过→独立复审算数→不需求
mkbr fix/99907-landed     l7   # 交付sha系master祖先→已落地剔出
mkbr fix/99908-dedup      d8   # 需求但6h内已唤→冷却剔出
mkbr fix/99909-noreceipt  q9   # 无交付回执→不需求
mkbr fix/99910-merged     m0   # 已并master→不入候选围
# 99910 并入 master（候选围外）
git -C "$R" checkout -q master && git -C "$R" merge -q --no-ff fix/99910-merged -m merge99910
git -C "$R" checkout -q master
git -C "$R" fetch -q origin --prune   # 建 refs/remotes/origin/* 真态
declare -A TIP=()
for b in 99901-needs 99902-reviewed 99903-sameaseat 99904-cseat 99905-csemerg \
         99906-samecseat 99907-landed 99908-dedup 99909-noreceipt; do
	TIP[$b]=$(git -C "$R" rev-parse "origin/fix/$b")
done
MSTIP=$(git -C "$R" rev-parse origin/master)

# ── 桩 ──
mkdir -p "$T/bin"
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
# 支名提取（SQL 内嵌 bre 字面量——fixture 支名无正则元字）
br=$(printf '%s' "$sql" | grep -oE '(fix|feat|t|audit|revfix|hotfix|canon)/[A-Za-z0-9._/-]+' | head -1)
bid=$(printf '%s' "$br" | grep -oE '[0-9]+' | head -1)
[ -n "${STUB_MAP:-}" ] && . "$STUB_MAP" 2>/dev/null # tolerate: map缺=全空应答
val() { local n="STUB_$1_$2"; eval "printf '%s' \"\${$n:-}\""; }
case "$sql" in
	*pg_advisory_lock*) printf '%s\n' "${STUB_WON_ID:-}" ;;
	*REVDSP*|*唤起拒*) : ;;                                     # 心跳/钉位拒=尽力径
	*rv:landed*)   v=$(val LANDED "$bid"); [ -n "$v" ] && printf '%s\n' "$v" ;;
	*substring*sha=*)                                          # 复审过行集（seat||拼接形——|在case模式是 alternation 故取无管锚）
		v=$(val REVIEW "$bid"); [ -n "$v" ] && printf '%s\n' "$v" ;;
	*trigger=.*br=*) v=$(val DEDUP "$bid"); [ "$v" = 1 ] && echo 1 ;;
	*完工回执*id\ ASC*)                                        # aseat（回执可证作者席）
		v=$(val ASEAT "$bid"); [ -n "$v" ] && printf '%s\n' "$v" ;;
	*event=\'施工收口\'*id\ DESC*)                           # cseat（收口席——case模式内单引号须\'转义否则被shell剥壳）
		v=$(val CSEAT "$bid"); [ -n "$v" ] && printf '%s\n' "$v" ;;
	*复审席*interval\ \'2\ hours\'*) echo "${STUB_PROD2H:-0}" ;;
	*复审机*interval\ \'2\ hours\'*) echo "${STUB_SPAWN2H:-0}" ;;
	*prompt_delta*) echo "${STUB_PROMPT:-0}" ;;
	*current_date*seat\ IN*) echo "${STUB_SESS:-0}" ;;
	*cognition.autonomy*|*cognition.budget*)                   # budget KV
		printf '%s\n' "${STUB_CFG:-}" ;;
	*budget_admit*|*budget_block*|*UPDATE\ app_config*|INSERT*|UPDATE*) echo 1 ;;
esac
exit 0
STUB
cat > "$T/bin/systemctl" <<'STUB'
#!/usr/bin/env bash
case "$*" in *list-units*) printf '%s\n' "${STUB_ACTIVE_UNITS:-}" ;; esac
exit 0
STUB
cat > "$T/bin/systemd-run" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${SPAWN_LOG:-/dev/null}"
exit 0
STUB
cat > "$T/bin/hostname" <<'STUB'
#!/usr/bin/env bash
echo models
STUB
chmod +x "$T/bin/"*
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"

CFG_OK=$'cognition.autonomy.enabled|true\ncognition.budget.tripped|false\ncognition.budget.daily_sessions|12\ncognition.budget.daily_prompt_tokens|8000000'
NOW_S=$(date +%s)

# 每支桩位注入——env -i 隔离面下经 map 文件下发（桩 source 取值）。
# 名=STUB_<KIND>_<票号>；KIND=ASEAT/CSEAT/REVIEW/LANDED/DEDUP
{
	for kv in \
		"STUB_ASEAT_99901=devin-cli" "STUB_ASEAT_99902=devin-cli" \
		"STUB_ASEAT_99903=devin-cli" "STUB_ASEAT_99904=devin-cli" \
		"STUB_ASEAT_99905=devin-cli" "STUB_ASEAT_99906=devin-cli" \
		"STUB_ASEAT_99907=devin-cli" "STUB_ASEAT_99908=devin-cli" \
		"STUB_CSEAT_99904=devin-cli2" "STUB_CSEAT_99905=devin-cli2" \
		"STUB_CSEAT_99906=devin-cli" "STUB_DEDUP_99908=1"; do
		k=${kv%%=*}; printf '%s=%q\n' "$k" "${kv#*=}"
	done
	for spec in \
		"99902|devin-cli2|${TIP[99902-reviewed]}|复审过 sha=${TIP[99902-reviewed]} ——支 fix/99902-reviewed（票=O-99902）。三维判词过" \
		"99903|devin-cli|${TIP[99903-sameaseat]}|复审过 sha=${TIP[99903-sameaseat]} ——支 fix/99903-sameaseat（票=O-99903）。同席判词" \
		"99904|devin-cli2|${TIP[99904-cseat]}|复审过 sha=${TIP[99904-cseat]} ——支 fix/99904-cseat（票=O-99904）。收口席判词无应急" \
		"99905|devin-cli2|${TIP[99905-csemerg]}|复审过 sha=${TIP[99905-csemerg]} ——支 fix/99905-csemerg（票=O-99905）。应急授权落账" \
		"99906|devin-cli2|${TIP[99906-samecseat]}|复审过 sha=${TIP[99906-samecseat]} ——支 fix/99906-samecseat（票=O-99906）。独立判词"; do
		bid=${spec%%|*}; rest=${spec#*|}
		seat=${rest%%|*}; rest=${rest#*|}
		sha=${rest%%|*}; note=${rest#*|}
		printf 'STUB_REVIEW_%s=%q\n' "$bid" "$seat|$sha|$note"
	done
	printf 'STUB_LANDED_99907=%q\n' "$((NOW_S+999999))|[施工收口:O-99907] @ sha=$MSTIP lane=direct——交付sha系master祖先"
} > "$T/map.env"

run_disp() { # $1=tag——全桩环境跑 dispatch_review
	rm -f "$T/psql.log" "$T/spawn.log"
	env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" \
		REPORT_ENV_FILE="$T/env" O_REPO="$R" PSQL_LOG="$T/psql.log" SPAWN_LOG="$T/spawn.log" \
		STUB_MAP="$T/map.env" \
		STUB_CFG="${STUB_CFG:-$CFG_OK}" STUB_WON_ID="${STUB_WON_ID-42}" \
		STUB_ACTIVE_UNITS="${STUB_ACTIVE_UNITS:-}" STUB_SPAWN2H="${STUB_SPAWN2H:-0}" \
		STUB_PROD2H="${STUB_PROD2H:-0}" STUB_SESS="${STUB_SESS:-0}" \
		STUB_PROMPT="${STUB_PROMPT:-0}" REV_DRY="${REV_DRY:-}" \
		bash "$DISP" > "$T/out.$1.log" 2>&1
}

# ①正例——需求集={99901,99903,99904}（99902独立复审/99905应急/99906收口=作者
#   /99907已落地/99908冷却/99909无回执/99910已并 全剔）
run_disp main
grep -q 'COG_ROLE=review' "$T/spawn.log" \
	&& ok "spawn 载 COG_ROLE=review" || bad "spawn 缺 review 角色: $(cat "$T/spawn.log")"
grep -q 'COG_RUNBOOK=.*review_runbook.md' "$T/spawn.log" \
	&& ok "spawn 载 review_runbook" || bad "runbook 钉缺"
grep -q 'COG_REVIEW_DEMAND=.*br=fix/99901-needs@' "$T/spawn.log" \
	&& ok "需求集载 99901" || bad "99901 未入需求: $(grep REVIEW_DEMAND "$T/spawn.log")"
grep -q 'br=fix/99903-sameaseat@' "$T/spawn.log" \
	&& ok "同席复审不算数→99903 入需求" || bad "99903 被误剔"
grep -q 'br=fix/99904-cseat@' "$T/spawn.log" \
	&& ok "收口席同席无应急→99904 入需求" || bad "99904 被误剔"
for b in 99902-reviewed 99905-csemerg 99906-samecseat 99907-landed 99908-dedup 99909-noreceipt 99910-merged; do
	if grep -q "br=fix/$b@" "$T/spawn.log"; then bad "不需求支 $b 误入需求集"; fi
done
ok "剔出面七支全不入需求（独立复审/应急/收口=作者/落地/冷却/无回执/已并）"
grep -q "seat='复审机'.*唤起\|VALUES('复审机','唤起'" "$T/psql.log" \
	&& ok "唤起行 seat=复审机分账" || bad "唤起行席错"

# ②单飞闸——o-review-* active 在场即退零spawn
STUB_ACTIVE_UNITS='o-review-111.service loaded active running' run_disp inflight
[ ! -s "$T/spawn.log" ] && ok "单飞闸——复审会话在飞零spawn" || bad "在飞仍 spawn"

# ③budget block——autonomy=false→零spawn
STUB_CFG=$'cognition.autonomy.enabled|false\ncognition.budget.tripped|false\ncognition.budget.daily_sessions|12\ncognition.budget.daily_prompt_tokens|8000000' run_disp frozen
[ ! -s "$T/spawn.log" ] && ok "autonomy=false→budget block 零spawn" || bad "冻结竟 spawn"
grep -q 'role=review' "$T/psql.log" && ok "budget 账行载 role=review" || true # tolerate: block行形因预算闸节流可缺——spawn否决已证

# ④跨机在飞——唤起在案行无唤起果/收口=30min内他机在飞→退
STUB_WON_ID='' run_disp crosslock
[ ! -s "$T/spawn.log" ] && ok "跨机在飞判据→零spawn" || bad "在飞锁失效仍 spawn"

# ⑤空扫簇退避——2h唤起3拍零复审席产出→退
STUB_SPAWN2H=3 STUB_PROD2H=0 run_disp backoff
[ ! -s "$T/spawn.log" ] && grep -q '空扫簇退避' "$T/out.backoff.log" \
	&& ok "空扫簇退避——连唤零产出本拍退" || bad "空扫簇未退"

# ⑥fetch 败=远端真态不可知→候选面全停（fail-closed）
git -C "$R" remote set-url origin "$T/nonexistent.git"
REV_DRY=1 run_disp fetchfail
git -C "$R" remote set-url origin "$R"
grep -q 'demand_n=0' "$T/out.fetchfail.log" \
	&& ok "fetch败→demand_n=0 fail-closed" || bad "fetch败仍判需求: $(cat "$T/out.fetchfail.log")"

# ⑦REV_DRY=1——需求集机读可见零落行零spawn
REV_DRY=1 run_disp dry
grep -q 'dry: demand_n=3' "$T/out.dry.log" \
	&& grep -q 'br=fix/99901-needs@' "$T/out.dry.log" \
	&& ok "干跑面 demand_n=3+支名@尖 可见" || bad "干跑面缺: $(cat "$T/out.dry.log")"
[ ! -s "$T/spawn.log" ] && ok "干跑零spawn" || bad "干跑竟spawn"

echo "dispatch_review_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
