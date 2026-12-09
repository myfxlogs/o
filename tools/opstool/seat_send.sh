#!/bin/bash
# seat_send.sh —— tmux席位投递百发百中件（业主令2026-12-08）
# O-70940 签名信封化：强制 seatmail v1 外层信封+来源 fail-closed+发送审计。
# O-70940R 返工：信封加 tok=<每信随机token>——屏验 MARK 唯一化（§3a，
#   前20字信封前缀雷同会拿旧消息误判注入/提交）；审计 fail-closed——
#   审计面不可写拒发(rc=4)，投递后审计写败显式报错非零退(rc=4)，
#   禁 ||true 静默吞（§3 COS修订）。
# 用法: seat_send.sh <席名> <正文>
# 信封(脚本生成,不信调用方自称): [seatmail v1 src=<src> dst=<dst> ts=<UTC ISO>{ mismatch=1 declared=<SEAT_NAME>} tok=<rand>] <原正文>
# 来源判定 fail-closed:
#   ①tmux内(TMUX非空且#S可查)=源席=#S;SEAT_NAME与之冲突→拒发,
#     逃生SEAT_SEND_ALLOW_MISMATCH=1→放行但信封载 mismatch=1 declared=<SEAT_NAME>
#   ②非tmux(cron/systemd/裸shell)=SEAT_NAME白名单必需(COS CTO Dev Dev2 Land machine 立案环)
#     ——O-99387 Devin→Dev2正名：Devin非tmux拒发(rc=3)，tmux内仍按#S会话名走(改名归CTO)
# 审计: /opt/o-research/share/seat_send.log 每次调用(成败/拒发)一行,
#   flock串行; ts|src|dst|rc|sha256(原正文)|原正文单行转义截断500字
# 退出码: 0=投递成 1=投递败(注字/滞留) 2=用法 3=来源拒发 4=审计面故障
set -uo pipefail
SEAT="$1"; MSG="$2"
[ -n "$SEAT" ] && [ -n "$MSG" ] || { echo "用法: seat_send.sh <席名> <正文>"; exit 2; }

LOG=/opt/o-research/share/seat_send.log
TS=$(date -u +%Y-%m-%dT%H:%M:%SZ)

# audit <rc> <src_for_log> ——成败/拒发皆记;flock防并发交错。
# rc 透传：flock超时/写败/锁面打不开皆非零——调用方必须处置，禁吞。
audit() {
  local rc="$1" src="$2" sum one
  sum=$(printf '%s' "$MSG" | sha256sum | cut -d' ' -f1)
  one=$(printf '%s' "$MSG" | tr '\n\t' '  ' | tr -s ' ' | cut -c1-500)
  (
    flock -w 5 9 || exit 1
    printf '%s | %s | %s | %s | %s | %s\n' "$TS" "$src" "$SEAT" "$rc" "$sum" "$one" >> "$LOG"
  ) 9>>"$LOG.lock"
}

# audit_preflight ——发送前审计面可写性探针（fail-closed闸：审计必有账
# 才准注字）。只验可开不写行——LOG存在验-w，缺席验目录可写+锁面可开。
audit_preflight() {
  local d; d=$(dirname "$LOG")
  [ -d "$d" ] && [ -w "$d" ] || return 1
  if [ -e "$LOG" ] && [ ! -w "$LOG" ]; then return 1; fi
  ( exec 9>>"$LOG.lock" ) 2>/dev/null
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
    COS|CTO|Dev|Dev2|Land|machine|立案环) SRC="$SEAT_NAME";;
    *) REJECT="非tmux且SEAT_NAME缺失/不在白名单(COS CTO Dev Dev2 Land machine 立案环——Devin已正名Dev2)";;
  esac
fi
if [ -n "$REJECT" ]; then
  echo "seat_send 拒发: $REJECT" >&2
  audit 3 "${SRC:-UNRESOLVED}" || echo "seat_send 审计写败(拒发行)——$LOG 不可写" >&2
  exit 3
fi

# —— 强制信封(脚本生成——正文自称签名只是内容非来源证明) ——
# tok=每信随机唯一成分：屏验 MARK 只认它——信封前缀(src/dst/ts形态)
# 高度雷同，取前20字会拿屏上旧 seatmail 误判本次注入/提交（§3a）。
TOK=$(head -c 6 /dev/urandom 2>/dev/null | od -An -tx1 | tr -d ' \n')
[ -n "$TOK" ] || TOK="$(date +%s%N)-$$-$RANDOM"
BODY="[seatmail v1 src=$SRC dst=$SEAT ts=$TS$MISMATCH tok=$TOK] $MSG"
MARK="$TOK"

# 审计面 fail-closed 闸：不可写=拒发（投递必有账，先验后注字）。
if ! audit_preflight; then
  echo "seat_send 拒发: 审计面不可写($LOG/$LOG.lock)——fail-closed" >&2
  exit 4
fi

# —— 两阶段闭环: ①注字验入(-l后屏载我文,缺=重注≤3) ②C-m提交验交 ——
for j in 1 2 3; do
  tmux send-keys -t "$SEAT" -l "$BODY"; sleep 2
  tmux capture-pane -t "$SEAT" -p | grep -qF "$MARK" && break
  if [ "$j" = 3 ]; then
    echo "seat_send $SEAT 注字三败——人工介入" >&2
    audit 1 "$SRC" || echo "seat_send 审计写败(注字败行)——$LOG 不可写" >&2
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
      audit 0 "$SRC" || {
        echo "seat_send $SEAT 投递已发但审计写败——结果不可信,人工核屏($LOG)" >&2
        exit 4; }
      exit 0;;
  esac
done
echo "seat_send $SEAT 8拍仍滞留——人工介入" >&2
audit 1 "$SRC" || echo "seat_send 审计写败(滞留行)——$LOG 不可写" >&2
exit 1
