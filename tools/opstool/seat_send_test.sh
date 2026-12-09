#!/usr/bin/env bash
# seat_send_test.sh —— O-70940R 返工桩测：tok唯一MARK/审计fail-closed/
# 来源判定fail-closed/信封形态/旧消息不误判。tmux+flock全PATH stub、
# LOG sed副本——零真席零真账零产线副作用。
set -uo pipefail
cd "$(dirname "$0")/../.."
SRC_SCRIPT="tools/opstool/seat_send.sh"
PASS=0; FAIL=0
ok(){ PASS=$((PASS+1)); echo "ok - $1"; }
bad(){ FAIL=$((FAIL+1)); echo "❌ $1"; }

# ── 桩件工厂：$1=case目录——产 sed(LOG改$T内) 副本+tmux stub+flock stub ──
mkcase(){
  T="$1"; mkdir -p "$T/bin" "$T/state"
  sed "s|/opt/o-research/share/seat_send.log|$T/seat_send.log|g" \
    "$SRC_SCRIPT" > "$T/seat_send.sh" && chmod +x "$T/seat_send.sh"
  cat > "$T/bin/tmux" <<'STUB'
#!/usr/bin/env bash
# stub tmux：display-message→$TMUXSTUB_SEAT；send-keys -l→pending+sent.log；
# C-m→pending转history清空；capture-pane→history+❭(pending|空)屏面。
D="${TMUXSTUB_DIR:?}"; cmd="${1:-}"; [ $# -gt 0 ] && shift
case "$cmd" in
  display-message) printf '%s\n' "${TMUXSTUB_SEAT:-}" ;;
  send-keys)
    BODY=""; CM=""
    while [ $# -gt 0 ]; do
      case "$1" in
        -t) shift 2;; -l) BODY="$2"; shift 2;; C-m) CM=1; shift;; *) shift;;
      esac
    done
    if [ -n "$CM" ]; then
      [ -n "${TMUXSTUB_NOCM:-}" ] || { [ ! -s "$D/pending" ] || { cat "$D/pending" >> "$D/history"; : > "$D/pending"; }; }
    elif [ -n "$BODY" ]; then
      [ -n "${TMUXSTUB_NOECHO:-}" ] || printf '%s\n' "$BODY" > "$D/pending"
      printf '%s\n' "$BODY" >> "$D/sent.log"
    fi ;;
  capture-pane)
    cat "$D/history" 2>/dev/null
    if [ -s "$D/pending" ]; then printf '❭ %s\n' "$(cat "$D/pending")"; else printf '❭ \n'; fi ;;
esac
exit 0
STUB
  chmod +x "$T/bin/tmux"
  # 屏面史：一条旧 seatmail（tok=olDtok00001——§3a 前缀雷同陷阱实物）
  printf '%s\n' '[seatmail v1 src=Land dst=Dev ts=2026-01-01T00:00:00Z tok=olDtok00001] 旧控制消息' \
    > "$T/state/history"; : > "$T/state/pending"; : > "$T/state/sent.log"
}

run(){ # <case目录> <额外env...> —— 末两参=SEAT MSG 前的 env 由调用方备
  :
}

B=/tmp/ss-test.$$
rm -rf "$B"; mkdir -p "$B"

# ══ 案1：tmux内正常投递——信封全字段+tok唯一+MARK=tok+审计rc=0 ══
mkcase "$B/c1"
env -i PATH="$B/c1/bin:/usr/bin:/bin" HOME="$HOME" \
  TMUX=/tmp/fake TMUXSTUB_DIR="$B/c1/state" TMUXSTUB_SEAT=Dev2 \
  bash "$B/c1/seat_send.sh" COS '返工通知正文' >"$B/c1/out" 2>&1
rc=$?
body=$(head -1 "$B/c1/state/sent.log" 2>/dev/null)
{ [ $rc = 0 ] && printf '%s' "$body" | grep -q '^\[seatmail v1 src=Dev2 dst=COS ts=' \
  && printf '%s' "$body" | grep -q ' tok=[0-9a-f]\{12\}\] 返工通知正文$'; } \
  && ok "案1 tmux内投递rc=0+信封src/dst/ts/tok全字段" || bad "案1 rc=$rc body=$body"
grep -q " | Dev2 | COS | 0 | " "$B/c1/seat_send.log" \
  && ok "案1 审计行rc=0 src=Dev2" || bad "案1 审计行缺/错"

# ══ 案2：两信tok互异（§3a唯一成分实证） ══
: > "$B/c1/state/sent.log"; : > "$B/c1/state/pending"
env -i PATH="$B/c1/bin:/usr/bin:/bin" HOME="$HOME" \
  TMUX=/tmp/fake TMUXSTUB_DIR="$B/c1/state" TMUXSTUB_SEAT=Dev2 \
  bash "$B/c1/seat_send.sh" COS '第二条' >/dev/null 2>&1
b1=$(head -1 "$B/c1/state/sent.log"); t1=$(printf '%s' "$b1" | grep -oE 'tok=[0-9a-f]+' | head -1)
: > "$B/c1/state/sent.log"; : > "$B/c1/state/pending"
env -i PATH="$B/c1/bin:/usr/bin:/bin" HOME="$HOME" \
  TMUX=/tmp/fake TMUXSTUB_DIR="$B/c1/state" TMUXSTUB_SEAT=Dev2 \
  bash "$B/c1/seat_send.sh" COS '第三条' >/dev/null 2>&1
b2=$(head -1 "$B/c1/state/sent.log"); t2=$(printf '%s' "$b2" | grep -oE 'tok=[0-9a-f]+' | head -1)
[ -n "$t1" ] && [ -n "$t2" ] && [ "$t1" != "$t2" ] \
  && ok "案2 两信tok互异($t1 vs $t2)" || bad "案2 tok同/缺 t1=$t1 t2=$t2"

# ══ 案3：非tmux白名单SEAT_NAME=machine放行 ══
mkcase "$B/c3"
env -i PATH="$B/c3/bin:/usr/bin:/bin" HOME="$HOME" \
  TMUXSTUB_DIR="$B/c3/state" TMUXSTUB_SEAT= \
  SEAT_NAME=machine bash "$B/c3/seat_send.sh" Land '机器代发' >"$B/c3/out" 2>&1
rc=$?; body=$(head -1 "$B/c3/state/sent.log" 2>/dev/null)
{ [ $rc = 0 ] && printf '%s' "$body" | grep -q 'src=machine'; } \
  && ok "案3 非tmux+SEAT_NAME=machine放行src=machine" || bad "案3 rc=$rc body=$body"

# ══ 案4：非tmux无SEAT_NAME拒发rc=3+审计rc=3+零注字 ══
mkcase "$B/c4"
env -i PATH="$B/c4/bin:/usr/bin:/bin" HOME="$HOME" TMUXSTUB_DIR="$B/c4/state" \
  bash "$B/c4/seat_send.sh" COS '无身份' >"$B/c4/out" 2>&1
rc=$?
{ [ $rc = 3 ] && [ ! -s "$B/c4/state/sent.log" ] && grep -q ' | UNRESOLVED | COS | 3 | ' "$B/c4/seat_send.log"; } \
  && ok "案4 无身份拒发rc=3+审计在+零注字" || bad "案4 rc=$rc sent=$(wc -l <"$B/c4/state/sent.log" 2>/dev/null)"

# ══ 案5：tmux内SEAT_NAME冲突拒发；逃生变量放行载mismatch ══
mkcase "$B/c5"
env -i PATH="$B/c5/bin:/usr/bin:/bin" HOME="$HOME" \
  TMUX=/tmp/fake TMUXSTUB_DIR="$B/c5/state" TMUXSTUB_SEAT=Dev SEAT_NAME=COS \
  bash "$B/c5/seat_send.sh" Land '冲突测试' >"$B/c5/out" 2>&1
rc=$?
{ [ $rc = 3 ] && [ ! -s "$B/c5/state/sent.log" ]; } \
  && ok "案5 tmux源≠SEAT_NAME拒发rc=3零注字" || bad "案5 rc=$rc"
env -i PATH="$B/c5/bin:/usr/bin:/bin" HOME="$HOME" \
  TMUX=/tmp/fake TMUXSTUB_DIR="$B/c5/state" TMUXSTUB_SEAT=Dev SEAT_NAME=COS \
  SEAT_SEND_ALLOW_MISMATCH=1 bash "$B/c5/seat_send.sh" Land '逃生测试' >"$B/c5/out2" 2>&1
rc=$?; body=$(tail -1 "$B/c5/state/sent.log" 2>/dev/null)
{ [ $rc = 0 ] && printf '%s' "$body" | grep -q 'src=Dev' && printf '%s' "$body" | grep -q 'mismatch=1 declared=COS'; } \
  && ok "案5b 逃生放行信封载mismatch=1 declared=COS" || bad "案5b rc=$rc body=$body"

# ══ 案6：审计面不可写→fail-closed拒发rc=4+零注字（§3 COS修订） ══
mkcase "$B/c6"
sed -i "s|LOG=.*|LOG=\"$B/c6/nodir/seat_send.log\"|" "$B/c6/seat_send.sh"
env -i PATH="$B/c6/bin:/usr/bin:/bin" HOME="$HOME" \
  TMUX=/tmp/fake TMUXSTUB_DIR="$B/c6/state" TMUXSTUB_SEAT=Dev2 \
  bash "$B/c6/seat_send.sh" COS '审计坏仍发?' >"$B/c6/out" 2>&1
rc=$?
{ [ $rc = 4 ] && [ ! -s "$B/c6/state/sent.log" ] && grep -q 'fail-closed' "$B/c6/out"; } \
  && ok "案6 审计面坏拒发rc=4零注字——fail-closed" || bad "案6 rc=$rc sent=$(wc -l <"$B/c6/state/sent.log" 2>/dev/null)"

# ══ 案7：投递成但审计写败→显式报错rc=4（flock stub恒败） ══
mkcase "$B/c7"
printf '#!/usr/bin/env bash\nexit 1\n' > "$B/c7/bin/flock"; chmod +x "$B/c7/bin/flock"
env -i PATH="$B/c7/bin:/usr/bin:/bin" HOME="$HOME" \
  TMUX=/tmp/fake TMUXSTUB_DIR="$B/c7/state" TMUXSTUB_SEAT=Dev2 \
  bash "$B/c7/seat_send.sh" COS '投递成审计坏' >"$B/c7/out" 2>&1
rc=$?
{ [ $rc = 4 ] && [ -s "$B/c7/state/sent.log" ] && grep -q '审计写败' "$B/c7/out"; } \
  && ok "案7 投递后审计写败rc=4显式报错（非静默吞）" || bad "案7 rc=$rc out=$(cat "$B/c7/out")"

# ══ 案8：注字三败（NOECHO）——旧seatmail在屏仍不误判（tok唯一实证） ══
mkcase "$B/c8"
env -i PATH="$B/c8/bin:/usr/bin:/bin" HOME="$HOME" \
  TMUX=/tmp/fake TMUXSTUB_DIR="$B/c8/state" TMUXSTUB_SEAT=Dev2 TMUXSTUB_NOECHO=1 \
  bash "$B/c8/seat_send.sh" COS '注不进' >"$B/c8/out" 2>&1
rc=$?
{ [ $rc = 1 ] && grep -q ' | Dev2 | COS | 1 | ' "$B/c8/seat_send.log"; } \
  && ok "案8 屏载旧seatmail+本信缺席→注字三败rc=1（MARK唯一不误判）" || bad "案8 rc=$rc"

# ══ 案9：提交滞留（NOCM）——8拍仍滞留rc=1+审计rc=1 ══
mkcase "$B/c9"
env -i PATH="$B/c9/bin:/usr/bin:/bin" HOME="$HOME" \
  TMUX=/tmp/fake TMUXSTUB_DIR="$B/c9/state" TMUXSTUB_SEAT=Dev2 TMUXSTUB_NOCM=1 \
  bash "$B/c9/seat_send.sh" COS '卡住' >"$B/c9/out" 2>&1
rc=$?
{ [ $rc = 1 ] && grep -q ' | Dev2 | COS | 1 | ' "$B/c9/seat_send.log"; } \
  && ok "案9 C-m不清屏→8拍滞留rc=1+审计rc=1" || bad "案9 rc=$rc"

# ══ 案10：非tmux白名单SEAT_NAME=CTO放行src=CTO（O-99329编制令） ══
mkcase "$B/c10"
env -i PATH="$B/c10/bin:/usr/bin:/bin" HOME="$HOME" \
  TMUXSTUB_DIR="$B/c10/state" TMUXSTUB_SEAT= \
  SEAT_NAME=CTO bash "$B/c10/seat_send.sh" Dev 'CTO代发' >"$B/c10/out" 2>&1
rc=$?; body=$(head -1 "$B/c10/state/sent.log" 2>/dev/null)
{ [ $rc = 0 ] && printf '%s' "$body" | grep -q 'src=CTO'; } \
  && ok "案10 非tmux+SEAT_NAME=CTO放行src=CTO" || bad "案10 rc=$rc body=$body"

# ══ 案11：非tmux白名单SEAT_NAME=Dev2放行src=Dev2（O-99387正名） ══
mkcase "$B/c11"
env -i PATH="$B/c11/bin:/usr/bin:/bin" HOME="$HOME" \
  TMUXSTUB_DIR="$B/c11/state" TMUXSTUB_SEAT= \
  SEAT_NAME=Dev2 bash "$B/c11/seat_send.sh" Land 'Dev2代发' >"$B/c11/out" 2>&1
rc=$?; body=$(head -1 "$B/c11/state/sent.log" 2>/dev/null)
{ [ $rc = 0 ] && printf '%s' "$body" | grep -q 'src=Dev2'; } \
  && ok "案11 非tmux+SEAT_NAME=Dev2放行src=Dev2" || bad "案11 rc=$rc body=$body"

# ══ 案12：非tmux SEAT_NAME=Devin 拒发rc=3+零注字（正名后旧名fail-closed） ══
mkcase "$B/c12"
env -i PATH="$B/c12/bin:/usr/bin:/bin" HOME="$HOME" TMUXSTUB_DIR="$B/c12/state" \
  SEAT_NAME=Devin bash "$B/c12/seat_send.sh" COS '旧名发信' >"$B/c12/out" 2>&1
rc=$?
{ [ $rc = 3 ] && [ ! -s "$B/c12/state/sent.log" ] && grep -q ' | UNRESOLVED | COS | 3 | ' "$B/c12/seat_send.log"; } \
  && ok "案12 非tmux+SEAT_NAME=Devin拒发rc=3零注字" || bad "案12 rc=$rc sent=$(wc -l <"$B/c12/state/sent.log" 2>/dev/null)"

rm -rf "$B"
echo "── PASS=$PASS FAIL=$FAIL ──"
[ "$FAIL" = 0 ]
