#!/usr/bin/env bash
# analog_cards_test.sh —— O-60800 analog_cards.sh 帧契校验落账器桩测
# （桩 psql 零真库——SELECT count/INSERT 全桩回；KB 正本=worktree 实册）。
# 验: ①合格卡落账（注册 slug+跨域 ev 指针实证）②自造 slug=废行
#    （§3 slug 登记册闸）③ev 单 dom/幻影指针/缺字段=废行
#    （§3「≥2 域各 ≥1 指针」+指针实证闸）④fp 幂等重跑=skipped
#    ⑤analog_run 账行恒落（零卡场也落）。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
CARDS="$HERE/analog_cards.sh"
T=$(mktemp -d /tmp/analogcards-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin"; : > "$T/fp.state"
cat > "$T/bin/psql" <<'STUB'
#!/usr/bin/env bash
sql=""; prev=""; note=""
for a in "$@"; do
	[ "$prev" = "-c" ] && sql="$a"
	[ "$prev" = "-v" ] && [[ "$a" == note=* ]] && note="${a#note=}"
	prev="$a"
done
[ -z "$sql" ] && sql=$(cat 2>/dev/null)
echo "PSQL[$sql] NOTE[$note]" >> "$STUB_LOG"
case "$sql" in
	*'count(*) FROM ops_event WHERE id='*)
		# 指针实证：62268/62222 在册=1，他 id=0
		case "$sql" in *'id=62268'*|*'id=62222'*) echo 1;; *) echo 0;; esac ;;
	*analog_card*)
		# 幂等桩：fp 已见=空回（RETURNING 无行）；新 fp=回 id 并记账
		fp=$(printf '%s' "$note" | grep -oE 'v=[0-9a-f]+' | head -1)
		if grep -qF "$fp" "$STUB_STATE" 2>/dev/null; then
			echo ""
		else
			echo "$fp" >> "$STUB_STATE"; echo 900001
		fi ;;
	*) echo "" ;;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"
export STUB_LOG="$T/psql.log" STUB_STATE="$T/fp.state"; : > "$STUB_LOG"

runcards() { env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" \
	STUB_LOG="$STUB_LOG" STUB_STATE="$STUB_STATE" \
	REPORT_ENV_FILE="$T/env" ANALOG_UNIT=test \
	bash "$CARDS" "$1" 2>/dev/null; }

# 卡件①合格卡——注册 slug+双 dom ev（kb 正本+#id 实证混合）
cat > "$T/good.txt" <<'EOF'
scope=mech#名册盲 st=测试不变量_适用域=桩测 ev=dom-a:kb:venue-newlisting-roster-blind-spot,dom-b:#62268 conf=hi hz=inf src=test
EOF
OUT=$(runcards "$T/good.txt")
printf '%s' "$OUT" | grep -q 'cards=1 skipped=0 dropped=0' \
	&& ok "合格卡落账 cards=1" || bad "合格卡未落: $OUT"
grep -q 'analog_card' "$STUB_LOG" && ok "analog_card INSERT 已发" || bad "INSERT 缺"

# 卡件②自造 slug——登记册闸废行
cat > "$T/badslug.txt" <<'EOF'
scope=mech#自造族 st=测试 ev=a:kb:x,b:kb:y conf=hi hz=inf
EOF
: > "$STUB_LOG"
OUT=$(runcards "$T/badslug.txt")
printf '%s' "$OUT" | grep -q 'dropped=1' \
	&& ok "自造 slug=废行" || bad "自造 slug 未拦: $OUT"
! grep -q 'analog_card' "$STUB_LOG" && ok "废行零 INSERT" || bad "废行竟 INSERT"

# 卡件③ev 单 dom——「域内不并凑」闸
cat > "$T/oned om.txt" <<'EOF'
scope=mech#名册盲 st=测试 ev=samedom:kb:venue-newlisting-roster-blind-spot,samedom:#62268 conf=hi hz=inf
EOF
OUT=$(runcards "$T/oned om.txt")
printf '%s' "$OUT" | grep -q 'dropped=1' \
	&& ok "单 dom ev=废行(≥2域闸)" || bad "单 dom 未拦: $OUT"

# 卡件④幻影指针——kb 无此条目 + #id 不在册 双废
cat > "$T/phantom.txt" <<'EOF'
scope=mech#名册盲 st=测试 ev=a:kb:no-such-entry-xyz,b:#999999 conf=hi hz=inf
scope=mech#名册盲 st=测试 ev=a:kb:venue-newlisting-roster-blind-spot,b:kb:probe-window-keyed-by-eligible-src-blind conf=hi hz=bad hz2=1
EOF
OUT=$(runcards "$T/phantom.txt")
printf '%s' "$OUT" | grep -q 'dropped=2' \
	&& ok "幻影指针+坏hz 双废" || bad "幻影/hz 未拦: $OUT"

# 卡件⑤幂等——同文件重跑=skipped
OUT2=$(runcards "$T/good.txt")
printf '%s' "$OUT2" | grep -q 'cards=0 skipped=1 dropped=0' \
	&& ok "重跑幂等 skipped=1" || bad "幂等失效: $OUT2"

# 卡件⑥零卡场——analog_run 账行恒落（空文件也落）
: > "$T/empty.txt"
: > "$STUB_LOG"
OUT=$(runcards "$T/empty.txt")
printf '%s' "$OUT" | grep -q 'cards=0 skipped=0 dropped=0' \
	&& ok "零卡场计数零" || bad "零卡场计数异常: $OUT"
grep -q 'analog_run' "$STUB_LOG" \
	&& ok "analog_run 账行恒落" || bad "analog_run 缺"

# 卡件⑦真种子档——六族种子全过形闸（与产线落账同径验证）
OUT=$(runcards "$HERE/analog_cards_seed.txt")
printf '%s' "$OUT" | grep -q 'cards=6 skipped=0 dropped=0' \
	&& ok "种子档六卡全过" || bad "种子档未全过: $OUT"

echo "analog_cards_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
