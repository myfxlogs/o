#!/usr/bin/env bash
# canon_hit_stat_test.sh —— O-70790 canon 消费闸桩测：
# 夹具仓（scripts/+docs 双库条目）+桩 psql（CANON_HIT_PSQL 注入按
# SQL 词面应答——回执/上期基线/量表 INSERT/ops_esc 分径录证，
# 零真账写）+git init 真提交体隐式引用径。
# 验：scenes flow/block/缺席三形解析、lookup 命中/零命中两态、
# 聚合三径（回执应用+git 隐式+真零命中）、grace 新条分桶、
# 覆盖四字段（with_scenes/sceneless/zero_with_scenes/zero_sceneless
# ——O-99396 sceneless≠可消费零命中分列）、zero.json 清单内容、
# 量表行 kv、环比升件按 zero_with_scenes（升/平/sceneless 噪声不
# 误升三态）、receipts_ok=0 读败抑升不误吵。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/canonhit-test-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok: $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL: $1"; }
chk() { if eval "$2"; then ok "$1"; else bad "$1"; fi; }

# ── 夹具仓 ──────────────────────────────────────────────────────
mkdir -p "$T/scripts" "$T/docs/工程经验库/条目" "$T/docs/经济经验库/条目" "$T/share"
cp "$HERE/canon_lib.sh" "$HERE/canon_lookup.sh" "$HERE/canon_hit_stat.sh" "$T/scripts/"

mkentry() { # $1=id $2=dir $3=scenes行(可空) $4=first_seen
	local f="$T/docs/$2/条目/$1.md"
	{
		echo '---'
		echo 'schema_version: 2'
		echo "id: $1"
		echo 'kind: pitfall'
		echo 'status: verified'
		[ -n "${3:-}" ] && printf '%s\n' "$3"
		echo "first_seen: ${4:-2026-10-01}"
		echo "summary: fixture $1"
		echo '---'
		echo 'body'
	} > "$f"
}
mkentry receipt-hit-entry 工程经验库 'scenes: [资金闸]' 2026-10-01
mkentry implicit-hit-entry 工程经验库 '' 2026-10-01
mkentry zero-hit-entry 工程经验库 'scenes:'$'\n  - 部署' 2026-10-01
mkentry zero-new-entry 经济经验库 '' "$(date +%F)"

# git init+提交体隐式引用 implicit-hit-entry
cd "$T" && git init -q && git add -A && \
	GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t \
	git commit -qm "feat: cite canon implicit-hit-entry in body" && cd - >/dev/null

# ── 桩 psql ─────────────────────────────────────────────────────
cat > "$T/psql_stub.sh" <<'EOF'
#!/usr/bin/env bash
sql="$(cat)"
case "$sql" in
*"event='canon消费'"*)
	cat "$CANON_FIX_RECEIPTS" ;;
*substring\(note*)
	printf '%s\n' "${CANON_FIX_PREV_ZERO:-}" ;;
*INSERT\ INTO\ ops_event*)
	printf '%s\n' "$sql" >> "$CANON_FIX_SQLLOG" ;;
*ops_esc*)
	printf '%s\n' "$sql" >> "$CANON_FIX_ESCLOG" ;;
*) : ;;
esac
exit 0
EOF
chmod +x "$T/psql_stub.sh"

export CANON_FIX_RECEIPTS="$T/receipts.txt"
export CANON_FIX_SQLLOG="$T/sqllog.txt"
export CANON_FIX_ESCLOG="$T/esclog.txt"
export CANON_FIX_PREV_ZERO=""
cat > "$CANON_FIX_RECEIPTS" <<'EOF'
canon=receipt-hit-entry|scene=资金闸|verdict=应用|ctx=照条目改
canon=-|scene=部署|verdict=否决|ctx=查无适用
EOF

# ── ① lookup 命中/零命中 ────────────────────────────────────────
out=$(bash "$T/scripts/canon_lookup.sh" 资金闸 2>/dev/null); rc=$?
chk "lookup scenes 命中 receipt-hit-entry" "grep -q 'receipt-hit-entry' <<<\"$out\""
chk "lookup 命中行带 kind|status|summary" "grep -q 'pitfall|verified|fixture receipt-hit-entry' <<<\"$out\""
bash "$T/scripts/canon_lookup.sh" 无此场景 2>/dev/null; rc2=$?
chk "lookup 零命中 exit=1" "[ $rc2 -eq 1 ]"
chk "lookup 命中 exit=0" "[ $rc -eq 0 ]"

# ── ② stat 全链（首跑 prev=0→升件应发）─────────────────────────
CANON_HIT_PSQL="$T/psql_stub.sh" CANON_HIT_SHARE_DIR="$T/share" \
	bash "$T/scripts/canon_hit_stat.sh" > "$T/stat.out" 2>&1
rc=$?
chk "stat rc=0" "[ $rc -eq 0 ]"
chk "stat 输出含 zero=2" "grep -q 'zero=2' '$T/stat.out'"
chk "stat 输出含覆盖四字段" "grep -q 'with_scenes=2' '$T/stat.out' && grep -q 'sceneless=2' '$T/stat.out' && grep -q 'zero=2(with_scenes=1 sceneless=1' '$T/stat.out'"

# zero.json：两零命中在册、一命中不在、grace 分桶
grep -q '"id":"zero-hit-entry"' "$T/share/canon_hit_zero.json"
chk "zero.json 含真零命中条" "[ $? -eq 0 ]"
grep -q '"id":"zero-new-entry"' "$T/share/canon_hit_zero.json"
chk "zero.json 含 grace 新条" "[ $? -eq 0 ]"
chk "zero.json 不含回执命中条" "! grep -q 'receipt-hit-entry' '$T/share/canon_hit_zero.json'"
chk "zero.json 不含隐式命中条" "! grep -q 'implicit-hit-entry' '$T/share/canon_hit_zero.json'"
chk "zero.json grace 标记正确" "grep -q '\"grace\":1.*zero-new-entry\|zero-new-entry.*\"grace\":1' '$T/share/canon_hit_zero.json' || grep -A0 'zero-new-entry' '$T/share/canon_hit_zero.json' | grep -q '\"grace\":1'"
chk "zero.json 头载覆盖四字段" "grep -q '\"entries_with_scenes\":2' '$T/share/canon_hit_zero.json' && grep -q '\"zero_with_scenes\":1' '$T/share/canon_hit_zero.json' && grep -q '\"zero_sceneless\":1' '$T/share/canon_hit_zero.json'"

# 量表行：receipts=2 scene_veto=1 implicit_ids≥1 zero_hit=2
chk "量表行落账" "[ -s '$CANON_FIX_SQLLOG' ]"
grep -q "ticket','canon_hit'" "$CANON_FIX_SQLLOG" 2>/dev/null || grep -q "canon_hit" "$CANON_FIX_SQLLOG"
chk "量表行 receipts_ok=1" "grep -q 'receipts_ok=1' '$CANON_FIX_SQLLOG'"
chk "量表行 implicit_ok=1" "grep -q 'implicit_ok=1' '$CANON_FIX_SQLLOG'"
chk "量表行 receipts=2" "grep -q 'receipts=2' '$CANON_FIX_SQLLOG'"
chk "量表行 scene_veto=1" "grep -q 'scene_veto=1' '$CANON_FIX_SQLLOG'"
chk "量表行 implicit_ids>=1" "grep -qE 'implicit_ids=[1-9]' '$CANON_FIX_SQLLOG'"
chk "量表行 zero_hit=2" "grep -q 'zero_hit=2' '$CANON_FIX_SQLLOG'"
chk "量表行 zero_with_scenes=1 zero_sceneless=1" "grep -q 'zero_with_scenes=1' '$CANON_FIX_SQLLOG' && grep -q 'zero_sceneless=1' '$CANON_FIX_SQLLOG'"
chk "量表行 entries_with_scenes=2 sceneless=2" "grep -q 'entries_with_scenes=2' '$CANON_FIX_SQLLOG' && grep -q 'sceneless=2' '$CANON_FIX_SQLLOG'"
chk "量表行 zero_exposed=1" "grep -q 'zero_exposed=1' '$CANON_FIX_SQLLOG'"
chk "量表行 zero_new=1" "grep -q 'zero_new=1' '$CANON_FIX_SQLLOG'"

# 首跑 prev 无 zero_with_scenes 字段（旧格式基线）→ prev_ok=0 抑升不虚报
chk "首跑旧基线 prev_ok=0" "grep -q 'prev_ok=0' '$CANON_FIX_SQLLOG'"
chk "首跑升件抑制（无可比基线）" "[ ! -s '$CANON_FIX_ESCLOG' ]"

# ── ②b 可比基线 prev_zw=0<1 → 升件应发（新口径词面）────────────
: > "$CANON_FIX_ESCLOG"; : > "$CANON_FIX_SQLLOG"
export CANON_FIX_PREV_ZERO="0"
CANON_HIT_PSQL="$T/psql_stub.sh" CANON_HIT_SHARE_DIR="$T/share" \
	bash "$T/scripts/canon_hit_stat.sh" >/dev/null 2>&1
chk "可比基线升件发" "[ -s '$CANON_FIX_ESCLOG' ]"
chk "升件含新口径词面" "grep -q '可消费零命中环比升=' '$CANON_FIX_ESCLOG'"
chk "升件载 zero_with_scenes=1" "grep -q \"'||'1'||\" '$CANON_FIX_ESCLOG'"

# ── ③ 平局不升+sceneless 噪声不误升（prev_zw=1=本期；
#    旧口径 zero_hit=2>1 本会误升——新口径结构性免疫）──────────
: > "$CANON_FIX_ESCLOG"; : > "$CANON_FIX_SQLLOG"
export CANON_FIX_PREV_ZERO="1"
CANON_HIT_PSQL="$T/psql_stub.sh" CANON_HIT_SHARE_DIR="$T/share" \
	bash "$T/scripts/canon_hit_stat.sh" >/dev/null 2>&1
chk "平局不重复升件" "[ ! -s '$CANON_FIX_ESCLOG' ]"
chk "平局量表行仍落" "[ -s '$CANON_FIX_SQLLOG' ]"
chk "平局量表行 prev_ok=1" "grep -q 'prev_ok=1' '$CANON_FIX_SQLLOG'"

# ── ④ receipts 读败=抑升不误吵 ──────────────────────────────────
cat > "$T/psql_fail.sh" <<'EOF'
#!/usr/bin/env bash
sql="$(cat)"
case "$sql" in
*"event='canon消费'"*) exit 1 ;;
*substring\(note*) printf '0\n' ;;
*INSERT\ INTO\ ops_event*) printf '%s\n' "$sql" >> "$CANON_FIX_SQLLOG" ;;
*ops_esc*) printf '%s\n' "$sql" >> "$CANON_FIX_ESCLOG" ;;
esac
exit 0
EOF
chmod +x "$T/psql_fail.sh"
: > "$CANON_FIX_ESCLOG"; : > "$CANON_FIX_SQLLOG"
CANON_HIT_PSQL="$T/psql_fail.sh" CANON_HIT_SHARE_DIR="$T/share" \
	bash "$T/scripts/canon_hit_stat.sh" >/dev/null 2>&1
chk "读败量表行载 receipts_ok=0" "grep -q 'receipts_ok=0' '$CANON_FIX_SQLLOG'"
chk "读败升件抑制" "[ ! -s '$CANON_FIX_ESCLOG' ]"

echo "canon_hit_stat_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
