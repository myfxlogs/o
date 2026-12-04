#!/usr/bin/env bash
# recall_test.sh —— O-60800 recall.sh 两阶段同族扩展桩测（桩 psql 零真库）。
# 验: ①-w 喂词径 stage-1 命中→stage-2 同 mech slug 异件入「类推」尾槽
#    （XAAPL 唯一锚=venue-newlisting→名册盲族另两件 probe-window/
#    venue-onboard 被拉入，标 类推[conf=hi][mech#名册盲]）；
# ②注入帽=总行≤8∧类推槽≤2（同帽共享防刷屏）；
# ③零命中=benny 沉默（空吐 rc0 零账行）；
# ④质量账埋点=analog 注入非零才落 量表/analog_recall 行（src=words），
#    note 携 analog=<id,…> 引用率机查锚；pending 径 src=pending。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
RECALL="$HERE/recall.sh"
T=$(mktemp -d /tmp/recall-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin"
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
	*esc_scope*) # pending 径 UNRES 查询——回两行域键喂词
		printf 'venue|dialect|okx dcd endpoint\nprobe|blind|mktstruct tick\n' ;;
	*analog_recall*) echo "INSERTED" ;;
	*) echo "" ;;
esac
exit 0
STUB
chmod +x "$T/bin/psql"
printf 'FIN_PG_DSN=postgres://stub.invalid/fin\n' > "$T/env"
export STUB_LOG="$T/psql.log"; : > "$STUB_LOG"

run() { env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T" STUB_LOG="$STUB_LOG" \
	REPORT_ENV_FILE="$T/env" bash "$RECALL" "$@"; }

# 面①-w 喂词：XAAPL 唯一锚 venue-newlisting(mech#名册盲)→同族异件类推槽
OUT=$(run -w "XAAPL")
LC=$(printf '%s\n' "$OUT" | grep -c '类推')
printf '%s\n' "$OUT" | grep -q '工程经验库:venue-newlisting-roster-blind-spot' \
	&& ok "stage-1 主命中 venue-newlisting 在列" || bad "stage-1 主命中缺: $OUT"
[ "$LC" -ge 1 ] && [ "$LC" -le 2 ] \
	&& ok "类推槽 $LC 位(≤2)" || bad "类推槽数异常=$LC"
printf '%s\n' "$OUT" | grep '类推' | grep -q 'mech#名册盲' \
	&& ok "类推行携 mech#名册盲 slug" || bad "类推行缺 slug: $(printf '%s\n' "$OUT" | grep 类推)"
printf '%s\n' "$OUT" | grep '类推' | grep -q 'conf=hi' \
	&& ok "类推行 conf 级在" || bad "类推行缺 conf"
# 类推件不得与主命中重复（扩展不替换——同族异件才入槽）
printf '%s\n' "$OUT" | grep '类推' | grep -q 'venue-newlisting' \
	&& bad "类推槽竟回拉主命中件" || ok "类推件=同族异件非主命中"
# 质量账：analog_recall 行落账且 note 携 analog= 引用锚
grep -q 'analog_recall' "$STUB_LOG" \
	&& ok "analog_recall 量表行已发" || bad "analog_recall 账行缺"
grep 'analog_recall' "$STUB_LOG" | grep -oE 'analog=[a-z0-9,-]+' | head -1 \
	| grep -q 'probe-window-keyed-by-eligible-src-blind' \
	&& ok "账行 analog= 携同族异件 id" || bad "账行 analog= 缺同族 id: $(grep analog_recall "$STUB_LOG" | tail -1)"
grep 'analog_recall' "$STUB_LOG" | grep -q 'src=words' \
	&& ok "账行 src=words(-w 径)" || bad "账行 src 词不对: $(grep analog_recall "$STUB_LOG" | tail -1)"

# 面②零命中=benny 沉默——空吐 rc0 且零 analog_recall 账行
: > "$STUB_LOG"
OUT=$(run -w "zzzqqqnomatchtoken")
[ -z "$OUT" ] && ok "零命中空吐" || bad "零命中竟吐: $OUT"
! grep -q 'analog_recall' "$STUB_LOG" \
	&& ok "零命中零账行(沉默律)" || bad "零命中竟落 analog_recall 账"

# 面③注入帽——宽词面全命中时总行≤8∧类推≤2（同帽共享）
OUT=$(run -w "venue okx binance the and for")
TL=$(printf '%s\n' "$OUT" | grep -c .)
LC=$(printf '%s\n' "$OUT" | grep -c '类推')
[ "$TL" -le 8 ] && ok "总注入行 $TL≤8" || bad "总行超帽=$TL"
[ "$LC" -le 2 ] && ok "类推槽 $LC≤2" || bad "类推槽超帽=$LC"

# 面④pending 径（无 -w）——桩 UNRES 喂词→同构两阶段+src=pending 账
: > "$STUB_LOG"
OUT=$(run)
LC=$(printf '%s\n' "$OUT" | grep -c '类推')
[ "$LC" -ge 1 ] && ok "pending 径类推槽 $LC 位" || bad "pending 径零类推: $OUT"
grep 'analog_recall' "$STUB_LOG" | grep -q 'src=pending' \
	&& ok "pending 径账行 src=pending" || bad "pending 径 src 不对"

echo "recall_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
