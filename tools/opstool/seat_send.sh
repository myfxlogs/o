#!/bin/bash
# seat_send.sh —— tmux席位投递百发百中件（业主令2026-12-08）
# O-70940 签名信封化：强制 seatmail v1 外层信封+来源 fail-closed+发送审计。
# 用法: seat_send.sh <席名> <正文>
# 信封(脚本生成,不信调用方自称): [seatmail v1 src=<src> dst=<dst> ts=<UTC ISO>{ mismatch=1 declared=<SEAT_NAME>}] <原正文>
# 来源判定 fail-closed:
#   ①tmux内(TMUX非空且#S可查)=源席=#S;SEAT_NAME与之冲突→拒发,
#     逃生SEAT_SEND_ALLOW_MISMATCH=1→放行但信封载 mismatch=1 declared=<SEAT_NAME>
#   ②非tmux(cron/systemd/裸shell)=SEAT_NAME白名单必需(COS Dev Devin Land machine 立案环)
# 审计: /opt/o-research/share/seat_send.log 每次调用(成败/拒发)一行,
#   flock串行; ts|src|dst|rc|sha256(原正文)|原正文单行转义截断500字
set -uo pipefail
SEAT="$1"; MSG="$2"
[ -n "$SEAT" ] && [ -n "$MSG" ] || { echo "用法: seat_send.sh <席名> <正文>"; exit 2; }

LOG=/opt/o-research/share/seat_send.log
TS=$(date -u +%Y-%m-%dT%H:%M:%SZ)

# audit <rc> <src_for_log> ——成败/拒发皆记;flock防并发交错。
audit() {
  local rc="$1" src="$2" sum one
  sum=$(printf '%s' "$MSG" | sha256sum | cut -d' ' -f1)
  one=$(printf '%s' "$MSG" | tr '\n\t' '  ' | tr -s ' ' | cut -c1-500)
  (
    flock -w 5 9 || exit 0
    printf '%s | %s | %s | %s | %s | %s\n' "$TS" "$src" "$SEAT" "$rc" "$sum" "$one" >> "$LOG"
  ) 9>>"$LOG.lock" 2>/dev/null || true
}

# —— 来源判定 fail-closed ——
SRC=""
MISMATCH=""
REJECT=""
if [ -n "${TMUX:-}" ]; then
  TMUXSEAT=$(tmux display-message -p '#S' 2>/dev/null || true)
  if [ -n "$TMUXSEAT" ]; then
    SRC="$TMUXSEAT"
    if [ -n "${SEAT_NAME:-}" ] && [ "$SEAT_NAME" != "$TMUXSEAT" ]; then
      if [ "${SEAT_SEND_ALLOW_MISMATCH:-0}" = "1" ]; then
        MISMATCH=" mismatch=1 declared=$SEAT_NAME"
      else
        REJECT="TMUX源席=$TMUXSEAT 与 SEAT_NAME=$SEAT_NAME 冲突(逃生 SEAT_SEND_ALLOW_MISMATCH=1)"
      fi
    fi
  fi
fi
if [ -z "$REJECT" ] && [ -z "$SRC" ]; then
  case "${SEAT_NAME:-}" in
    COS|Dev|Devin|Land|machine|立案环) SRC="$SEAT_NAME";;
    *) REJECT="非tmux且SEAT_NAME缺失/不在白名单(COS Dev Devin Land machine 立案环)";;
  esac
fi
if [ -n "$REJECT" ]; then
  echo "seat_send 拒发: $REJECT" >&2
  audit 3 "${SRC:-UNRESOLVED}"
  exit 3
fi

# —— 强制信封(脚本生成——正文自称签名只是内容非来源证明) ——
BODY="[seatmail v1 src=$SRC dst=$SEAT ts=$TS$MISMATCH] $MSG"
MARK="${BODY:0:20}"

# —— 两阶段闭环: ①注字验入(-l后屏载我文,缺=重注≤3) ②C-m提交验交 ——
for j in 1 2 3; do
  tmux send-keys -t "$SEAT" -l "$BODY"; sleep 2
  tmux capture-pane -t "$SEAT" -p | grep -qF "$MARK" && break
  if [ "$j" = 3 ]; then
    echo "seat_send $SEAT 注字三败——人工介入" >&2
    audit 1 "$SRC"
    exit 1
  fi
done
for i in $(seq 1 8); do
  tmux send-keys -t "$SEAT" C-m; sleep 3
  LAST=$(tmux capture-pane -t "$SEAT" -p | grep "❭" | tail -1)
  case "$LAST" in
    *"$MARK"*) ;;
    *)
      echo "seat_send $SEAT 投递成(第${i}拍)"
      audit 0 "$SRC"
      exit 0;;
  esac
done
echo "seat_send $SEAT 8拍仍滞留——人工介入" >&2
audit 1 "$SRC"
exit 1
