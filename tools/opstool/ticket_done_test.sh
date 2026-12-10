#!/usr/bin/env bash
# ticket_done_test.sh —— O-100004 §16律二 完工递单钩桩测（真 sha 校验+
# seat_ticket/ticket_next/ops_event 三桩，零真账零 tmux零 ssh）：
#   ①正径=收口行落账+closed 签(O_ST_SKIP_NEXT=1 让位)+递单钩发本席
#   ②递单钩败=收口主果不吞(rc0)+可观测错误(NLOG+stderr 警)
#   ③seat_ticket 内建钩让位实证——skip 旗标传到签字件
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/td-done-XXXXXX)
trap 'rm -rf "$T"' EXIT
OPS="$T/ops.log"; STLOG="$T/st.log"; NXLOG="$T/nx.log"; NLOG="$T/next.log"
SHA="0123456789abcdef0123456789abcdef01234567"
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

cat > "$T/stub_st.sh" <<EOF
#!/usr/bin/env bash
printf 'STUB|SEAT=%s|SKIP=%s|ARGS=%s\n' "\${SEAT_NAME:-}" "\${O_ST_SKIP_NEXT:-<unset>}" "\$*" >> "$STLOG"
EOF
cat > "$T/stub_next.sh" <<EOF
#!/usr/bin/env bash
echo "NEXT|SEAT=\$1" >> "$NXLOG"
[ "\${NX_RC:-0}" = "0" ] || exit "\$NX_RC"
EOF
chmod +x "$T/stub_st.sh" "$T/stub_next.sh"
: > "$OPS"; : > "$STLOG"; : > "$NXLOG"

run_done() { # $1=extra env assignments string(eval 安全——测试内自控)
  env SEAT_NAME=Dev O_TD_ST="$T/stub_st.sh" O_TD_NEXT="$T/stub_next.sh" \
    O_TD_OPS_FILE="$OPS" O_TD_NEXTLOG="$NLOG" $1 \
    bash "$HERE/ticket_done.sh" O-TD9 "$SHA" direct 2>&1
}

echo "== ①正径：收口+签字+递单三件齐 =="
OUT=$(run_done "")
RC=$?
[ $RC = 0 ] && ok "rc=0" || bad "rc=$RC out=$OUT"
grep -q "施工收口.*O-TD9.*sha=$SHA" "$OPS" && ok "收口行落账(OPS_FILE径)" || bad "收口行缺:$(cat "$OPS")"
grep -q "STUB|SEAT=Dev|SKIP=1|ARGS=O-TD9 closed" "$STLOG" && ok "closed 签+SKIP_NEXT=1 让位" || bad "签字缺/让位旗标失:$(cat "$STLOG")"
grep -q "NEXT|SEAT=Dev" "$NXLOG" && ok "递单钩发本席 Dev" || bad "递单钩未发:$(cat "$NXLOG")"
echo "$OUT" | grep -q "收口讫" && ok "收口讫回显" || bad "回显缺"

echo "== ②递单钩败不吞主果+可观测 =="
: > "$NXLOG"; : > "$STLOG"; : > "$OPS"; rm -f "$NLOG"
OUT=$(NX_RC=3 run_done "NX_RC=3")
RC=$?
[ $RC = 0 ] && ok "钩败 rc 仍 0(主果不吞)" || bad "钩败吞主果 rc=$RC"
echo "$OUT" | grep -q "递单钩败" && ok "stderr 可观测警" || bad "无可观测警: $OUT"
[ -f "$NLOG" ] && grep -q "递单钩败" "$NLOG" && ok "NLOG 落账警" || bad "NLOG 缺警"
grep -q "closed" "$STLOG" && ok "签字仍落(钩败不影响②)" || bad "签字被钩败拖累"

echo "== ③lane 归一回归(direct/train 双合法) =="
: > "$NXLOG"
OUT=$(env SEAT_NAME=Dev O_TD_ST="$T/stub_st.sh" O_TD_NEXT="$T/stub_next.sh" \
  O_TD_OPS_FILE="$OPS" O_TD_NEXTLOG="$NLOG" \
  bash "$HERE/ticket_done.sh" O-TD8 "$SHA" lane=train 2>&1)
[ $? = 0 ] && grep -q "NEXT|SEAT=Dev" "$NXLOG" && ok "lane=train 收口+递单" || bad "lane=train 败: $OUT"

echo ""
echo "PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
