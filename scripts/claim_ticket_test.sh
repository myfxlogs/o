#!/usr/bin/env bash
# claim_ticket_test.sh —— O-69800 接票互斥机械闸桩测（真库+真git
# worktree——advisory lock 并发语义须真 PG，桩 psql 测不出）：
#   ①单claim→won+契形接票行；②复claim→already_claimed+接票退行
#   （对手seat载上）+败退方worktree拆除；③midhook注入lock旁路裸写
#   →retreated+接票退行（序2验专捕径）；④双并发同票→恰一won一退+
#   接票退行在账；⑤异票并发→双胜不互斥（锁粒度=票号）；⑥同名碰撞
#   →不拆路径（或为对手树）；⑦>死线窗旧接票行不拦（窗外票复用——
#   O-70270 窗=ticket_desk.claim_ttl_hours 缺省8h，夹具无 app_config
#   走缺省，25h 旧行仍窗外）；⑧已退claim对不再拦（接票退配对有效性）。
# DSN 径：O_CLAIM_TEST_DSN||O_TEST_PG_DSN||本机5434惯例口；不可达=skip。
set -uo pipefail

DSN="${O_CLAIM_TEST_DSN:-${O_TEST_PG_DSN:-postgres://o:o@localhost:5434/o_test?sslmode=disable}}"
# 缺省径=本机测试实例惯例口（testutil 同口径 5434）；不可达=skip
# 不打生产（O_TEST_PG_DSN 在 check_all 租约面已就位时优先从其取）。
psql "$DSN" -X -qAt -c 'SELECT 1' >/dev/null 2>&1 \
	|| { echo "SKIP: 测试库不可达 $DSN（不打生产实例）"; exit 0; }
PSQL=psql
SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/claim_ticket.sh"
T=$(mktemp -d /tmp/claimtest.XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAIL=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAIL=$((FAIL+1)); echo "  FAIL $1"; }

# ── 夹具：scratch ops_event（真表结构子集——sem_matrix/gate 不在
#    测面，互斥逻辑不依赖 gate；链列/hash 列不触）────────────────
"$PSQL" "$DSN" -X -qAt -v ON_ERROR_STOP=1 <<'SQL'
CREATE TABLE IF NOT EXISTS ops_event(
  id bigserial PRIMARY KEY, ts timestamptz NOT NULL DEFAULT now(),
  seat text NOT NULL, event text NOT NULL,
  ticket text NOT NULL DEFAULT '', note text NOT NULL DEFAULT '',
  esc_class text, esc_scope text);
DELETE FROM ops_event WHERE ticket ~ '^O-99[0-9]{4}$';
SQL
[ $? -eq 0 ] || { echo "FAIL: 夹具建表败"; exit 1; }

# git 夹具仓（worktree 拆除判面隔离——不碰 /opt/o 真册）
git init -q "$T/repo" && cd "$T/repo" \
	&& git -c user.email=t@t -c user.name=t commit -qm init --allow-empty \
	&& git branch -M master

cd "$T/repo" || exit 1
export O_CLAIM_REPO="$T/repo" O_CLAIM_DSN="$DSN"

q() { "$PSQL" "$DSN" -X -qAt -c "$1"; }
rows() { q "SELECT count(*) FROM ops_event WHERE event='$1' AND ticket='$2'"; }

verdict_of() { printf '%s\n' "$1" | grep -oE 'VERDICT=[a-z_]+' | head -1 | cut -d= -f2; }

echo "== ①单claim→won =="
OUT=$(bash "$SCRIPT" O-990001 施工席 wt-a devin-t 2>/dev/null)
[ "$(verdict_of "$OUT")" = "won" ] && ok "won" || bad "won 判=$OUT"
[ "$(rows 接票 O-990001)" = "1" ] && ok "接票行=1" || bad "接票行=$(rows 接票 O-990001)"
N=$(q "SELECT count(*) FROM ops_event WHERE event='接票' AND ticket='O-990001' AND note LIKE '[接票:O-990001]%wt=wt-a%'")
[ "$N" = "1" ] && ok "契形note" || bad "契形note=$N"

echo "== ②复claim→already_claimed+接票退+拆己树 =="
git worktree add -q "$T/wt-b" -b tb 2>/dev/null
OUT=$(bash "$SCRIPT" O-990001 施工席 wt-b devin-t 2>/dev/null)
[ "$(verdict_of "$OUT")" = "already_claimed" ] && ok "already_claimed" || bad "复claim判=$OUT"
[ "$(rows 接票退 O-990001)" = "1" ] && ok "接票退行=1" || bad "接票退行=$(rows 接票退 O-990001)"
N=$(q "SELECT count(*) FROM ops_event WHERE event='接票退' AND ticket='O-990001' AND note LIKE '%对手=施工席%' AND note LIKE '%wt=wt-b%'")
[ "$N" = "1" ] && ok "接票退载对手+己wt" || bad "接票退note=$N"
git worktree list --porcelain | grep -q "worktree $T/wt-b" \
	&& bad "败退树未拆" || ok "败退树已拆"

echo "== ③midhook旁路写→retreated =="
export O_CLAIM_MIDHOOK="INSERT INTO ops_event(seat,event,ticket,note) VALUES('施工席','接票','O-990002','[接票:O-990002] seat=rival-x wt=wt-rival——bypass')"
git worktree add -q "$T/wt-c" -b tc 2>/dev/null
OUT=$(bash "$SCRIPT" O-990002 施工席 wt-c devin-t 2>/dev/null)
unset O_CLAIM_MIDHOOK
[ "$(verdict_of "$OUT")" = "retreated" ] && ok "retreated" || bad "midhook判=$OUT"
[ "$(rows 接票退 O-990002)" = "1" ] && ok "retreated接票退行" || bad "retreated退行=$(rows 接票退 O-990002)"
git worktree list --porcelain | grep -q "worktree $T/wt-c" \
	&& bad "retreated树未拆" || ok "retreated树已拆"

echo "== ④双并发同票→恰一胜一退 =="
git worktree add -q "$T/wt-d1" -b td1 2>/dev/null
git worktree add -q "$T/wt-d2" -b td2 2>/dev/null
bash "$SCRIPT" O-990003 施工席 wt-d1 devin-a >/tmp/ct-a.out 2>/dev/null &
P1=$!
bash "$SCRIPT" O-990003 施工席 wt-d2 devin-b >/tmp/ct-b.out 2>/dev/null &
P2=$!
wait $P1 $P2
VA=$(verdict_of "$(cat /tmp/ct-a.out)"); VB=$(verdict_of "$(cat /tmp/ct-b.out)")
WINS=$(q "SELECT count(*) FROM ops_event WHERE event='接票' AND ticket='O-990003'")
RETS=$(q "SELECT count(*) FROM ops_event WHERE event='接票退' AND ticket='O-990003'")
{ [ "$VA" = "won" ] || [ "$VB" = "won" ]; } && [ "$WINS" = "1" ] && [ "$RETS" = "1" ] \
	&& { [ "$VA" != "$VB" ]; } \
	&& ok "并发一胜一退($VA/$VB)" || bad "并发判=[$VA,$VB] wins=$WINS rets=$RETS"

echo "== ⑤异票并发→双胜 =="
bash "$SCRIPT" O-990004 施工席 wt-e1 devin-a >/tmp/ct-c.out 2>/dev/null &
P1=$!
bash "$SCRIPT" O-990005 施工席 wt-e2 devin-b >/tmp/ct-d.out 2>/dev/null &
P2=$!
wait $P1 $P2
VC=$(verdict_of "$(cat /tmp/ct-c.out)"); VD=$(verdict_of "$(cat /tmp/ct-d.out)")
[ "$VC" = "won" ] && [ "$VD" = "won" ] && ok "异票双胜" || bad "异票判=[$VC,$VD]"

echo "== ⑥同名碰撞→不拆路径 =="
# 胜方wt=shared-x 在案（wt=shared-x 接票行）——己树同名路径或为对手件
q "INSERT INTO ops_event(seat,event,ticket,note) VALUES('施工席','接票','O-990006','[接票:O-990006] seat=opp wt=shared-x——manual')"
git worktree add -q "$T/shared-x" -b tsx 2>/dev/null
OUT=$(bash "$SCRIPT" O-990006 施工席 shared-x devin-t 2>/tmp/ct-err.out)
git worktree list --porcelain | grep -q "worktree $T/shared-x" \
	&& ok "同名树保留（collision闸）" || bad "同名树被误拆"
grep -q 'collision' /tmp/ct-err.out && ok "collision日志" || bad "collision日志缺"

echo "== ⑦死线窗外旧接票行不拦 =="
q "INSERT INTO ops_event(seat,event,ticket,note,ts) VALUES('施工席','接票','O-990007','[接票:O-990007] seat=old wt=wt-old——manual',now()-interval '25 hours')"
OUT=$(bash "$SCRIPT" O-990007 施工席 wt-f devin-t 2>/dev/null)
[ "$(verdict_of "$OUT")" = "won" ] && ok "窗外票复用won" || bad "窗外判=$OUT"

echo "== ⑧已退claim对不拦 =="
q "INSERT INTO ops_event(seat,event,ticket,note) VALUES('施工席','接票','O-990008','[接票:O-990008] seat=dead wt=wt-dead——manual')"
Q1=$(q "SELECT id FROM ops_event WHERE event='接票' AND ticket='O-990008'")
q "INSERT INTO ops_event(seat,event,ticket,note) VALUES('施工席','接票退','O-990008','[接票退:O-990008] seat=dead 对手=x wt=wt-dead')"
OUT=$(bash "$SCRIPT" O-990008 施工席 wt-g devin-t 2>/dev/null)
[ "$(verdict_of "$OUT")" = "won" ] && ok "退配对后复用won" || bad "退配对判=$OUT"

echo "== 汇总: PASS=$PASS FAIL=$FAIL =="
[ "$FAIL" -eq 0 ]
