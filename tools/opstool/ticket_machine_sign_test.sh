#!/usr/bin/env bash
# opstool_machine_sign_test.sh —— O-71030 轮次界桩测：close→rejected→building
# 后旧收口行不得推 closed；新收口行可推；无 rejected 普通 close 仍推；
# reviewing/landed 推签同类陈行同判；无本轮起点转移 fail-closed。
# ssh/sqlite/seat_ticket/git 全缝注入（O_MS_*），fixture 全内存——零真机副作用。
set -uo pipefail
cd "$(dirname "$0")/../.."
SCRIPT="${1:-tools/opstool/ticket_machine_sign.sh}"
PASS=0; FAIL=0
ok(){ PASS=$((PASS+1)); echo "ok - $1"; }
bad(){ FAIL=$((FAIL+1)); echo "❌ $1"; }

T=$(mktemp -d /tmp/msign-test.XXXXXX)
mkdir -p "$T/bin" "$T/repo"

# ── fixture 时刻轴：陈merge/旧收口/旧落地 < 建轮界 < 新收口/新落地/新merge ──
D_STALE="2026-12-08T00:00:00Z"; D_BUILD="2026-12-08T12:00:00Z"; D_FRESH="2026-12-09T00:00:00Z"
E_BUILD=$(date -u -d "$D_BUILD" +%s)
E_OLD=$((E_BUILD-2000)); E_NEW=$((E_BUILD+2000))
E_LAND_OLD=$((E_BUILD-1000)); E_LAND_NEW=$((E_BUILD+1000))
jul(){ awk -v e="$1" 'BEGIN{printf "%.6f", 2440587.5+e/86400}'; }

# ── scratch tickets.db ──
sqlite3 "$T/tickets.db" <<'SQL'
CREATE TABLE tickets(ticket TEXT PRIMARY KEY, title TEXT, spec TEXT, prio INTEGER DEFAULT 2,
  state TEXT NOT NULL DEFAULT 'dispatched', created_ts REAL DEFAULT (julianday('now')), assignee TEXT);
CREATE TABLE transitions(id INTEGER PRIMARY KEY AUTOINCREMENT, ticket TEXT NOT NULL, state TEXT NOT NULL,
  seat TEXT NOT NULL, sha TEXT DEFAULT '', note TEXT DEFAULT '', ts REAL DEFAULT (julianday('now')));
SQL

tr(){ # <ticket> <state> <epoch> —— 追加一条转移
  sqlite3 "$T/tickets.db" "INSERT INTO transitions(ticket,state,seat,sha,ts)
    VALUES('$1','$2','fx','',$(jul $3))"
}
mk_ticket(){ # <ticket> <state> —— 票行+dispatched/accepted/building 三转移
  sqlite3 "$T/tickets.db" "INSERT INTO tickets(ticket,state) VALUES('$1','$2')"
  tr "$1" dispatched $((E_BUILD-300)); tr "$1" accepted $((E_BUILD-200)); tr "$1" building "$E_BUILD"
}

# O-90001 返工中票：上一轮 closed/rejected 后新 building——旧收口属上一轮
mk_ticket O-90001 building
tr O-90001 closed "$E_OLD"; tr O-90001 rejected $((E_OLD+100))
# O-90002 同上但本轮已交卷（收口行 epoch>E_BUILD）
mk_ticket O-90002 building
tr O-90002 rejected $((E_OLD+100))
# O-90003 普通一轮票（无 rejected）building 态
mk_ticket O-90003 building
# O-90004/05 reviewing 面：closed 态票，落地行分陈/新
mk_ticket O-90004 closed; tr O-90004 closed "$E_OLD"
mk_ticket O-90005 closed
# O-90006/07 landed 面：scratch repo merge 行分陈/新
mk_ticket O-90006 reviewing
mk_ticket O-90007 reviewing
# O-90008 零轮次转移票——bound 空=fail-closed 不推
mk_ticket O-90008 building
sqlite3 "$T/tickets.db" "DELETE FROM transitions WHERE ticket='O-90008'"
# O-90009/10/11/12 verdict 权威径面（O-99850）：ff落地/伪sha/陈轮次/ticket列权威
mk_ticket O-90009 reviewing   # ff合——merge sha∈origin/master，verdict 新鲜→应签
mk_ticket O-90010 reviewing   # verdict merge sha 不在 master 祖先链→拒签
mk_ticket O-90011 reviewing   # verdict 陈于建轮界→round_fresh 拒签
mk_ticket O-90012 reviewing   # note内嵌票号≠ticket列——ticket列权威应签O-90012
# O-90013/14 O-100014① reviewing 入场轮次界面：verdict 分陈/新——
# O-100007 实证死锁：返工票回 reviewing 后旧轮 verdict 仍过 bound
# （bound 只到上轮 building）把 reviewing 翻回 landed→deployed
mk_ticket O-90013 reviewing; tr O-90013 reviewing $((E_BUILD+3000)) # reviewing 入场晚于 verdict=陈
mk_ticket O-90014 reviewing; tr O-90014 reviewing $((E_BUILD+500))  # reviewing 入场早于 verdict=新

# ── stub sg：args 分诊 docker ps；stdin SQL 分诊收口/落地 ──
cat > "$T/bin/sg" <<SH
#!/usr/bin/env bash
case " \$* " in
  *" docker ps "*) exit 0;;   # 生产镜像空→②段早退
esac
sql=\$(cat)
case "\$sql" in
  *verdict=landed*)
    ffsha=\$(cat "\$O_MS_FIX/ff.sha")
    forged=\$(printf 'a%.0s' {1..40})
    printf 'O-90009|%s|landpipe O-90009 verdict=landed merge=%s deploy=ok\n' "$E_NEW" "\$ffsha"
    printf 'O-90010|%s|landpipe O-90010 verdict=landed merge=%s deploy=ok\n' "$E_NEW" "\$forged"
    printf 'O-90011|%s|landpipe O-90011 verdict=landed merge=%s deploy=ok\n' "$E_OLD" "\$ffsha"
    printf 'O-90012|%s|landpipe O-77777 verdict=landed merge=%s deploy=ok\n' "$E_NEW" "\$ffsha"
    printf 'O-90013|%s|landpipe O-90013 verdict=landed merge=%s deploy=ok\n' "$E_NEW" "\$ffsha"
    printf 'O-90014|%s|landpipe O-90014 verdict=landed merge=%s deploy=ok\n' "$E_NEW" "\$ffsha";;
  *施工收口*)
    printf 'O-90001|%s\nO-90002|%s\nO-90003|%s\nO-90008|%s\n' \
      "$E_OLD" "$E_NEW" "$E_NEW" "$E_NEW";;
  *落地*)
    printf 'O-90004|%s\nO-90005|%s\n' "$E_LAND_OLD" "$E_LAND_NEW";;
esac
SH
chmod +x "$T/bin/sg"

# ── stub seat_ticket：签字调用全记录 ──
cat > "$T/bin/seat_ticket.sh" <<'SH'
#!/usr/bin/env bash
echo "$*" >> "$O_MS_FIX/signs.log"
SH
chmod +x "$T/bin/seat_ticket.sh"

# ── scratch git repo：origin/master 两枚 landpipe merge（commit ts 分陈/新）
#    +一枚 ff 落地 commit（单父无 landpipe 题串——O-99840 形）──
cd "$T/repo"
git init -q . && git config user.email t@t && git config user.name t
echo f0 > f && git add f
GIT_COMMITTER_DATE="$D_STALE" GIT_AUTHOR_DATE="$D_STALE" git commit -qm "[钱径:O-90009] ff落地尖——单父无merge串"
git rev-parse HEAD > "$T/ff.sha"
echo x > f && git add f
GIT_COMMITTER_DATE="$D_STALE" GIT_AUTHOR_DATE="$D_STALE" git commit -qm "merge: landpipe O-90006 前尖=aaa"
echo y > f && git add f
GIT_COMMITTER_DATE="$D_FRESH" GIT_AUTHOR_DATE="$D_FRESH" git commit -qm "merge: landpipe O-90007 前尖=bbb"
git update-ref refs/remotes/origin/master HEAD
cd - >/dev/null

# ── 跑被测脚本 ──
: > "$T/signs.log"
O_MS_DB="$T/tickets.db" O_MS_GITDIR="$T/repo" O_MS_SEAT_TICKET="$T/bin/seat_ticket.sh" \
O_MS_SG="$T/bin/sg" O_MS_FIX="$T" bash "$SCRIPT" > "$T/out.log" 2>&1
cat "$T/out.log"
echo "── signs.log ──"; cat "$T/signs.log"

# ── 断言 ──
has(){ grep -q "$1" "$T/signs.log"; }
hasnt(){ ! grep -q "$1" "$T/signs.log"; }

# ⓪ closed 推签
has  "O-90002 closed" && ok "新收口行(>返工building)推closed" || bad "O-90002 新收口未推closed"
hasnt "O-90001 closed" && ok "旧收口行(<返工building)拒推closed——O-70940病灶根修" || bad "O-90001 陈收口误推closed"
has  "O-90003 closed" && ok "无rejected普通票收口仍推closed" || bad "O-90003 普通票未推closed"
hasnt "O-90008 closed" && ok "零轮次转移票拒推——fail-closed" || bad "O-90008 无界票误推"

# -1 reviewing 推签（同类陈行）
has  "O-90005 reviewing" && ok "新落地行(>建轮)推reviewing" || bad "O-90005 新落地未推reviewing"
hasnt "O-90004 reviewing" && ok "旧落地行(<建轮)拒推reviewing——同类根修" || bad "O-90004 陈落地误推reviewing"

# ① landed 补签（merge commit ts 受轮次界）
has  "O-90007 landed" && ok "新merge(>建轮)补签landed" || bad "O-90007 新merge未补签"
hasnt "O-90006 landed" && ok "陈merge(<建轮返工)拒补签landed——同类根修" || bad "O-90006 陈merge误补签"

# ①' verdict 权威径（O-99850 ff 合根修）
has  "O-90009 landed" && ok "ff落地verdict行补签landed——git log串判盲区根修" || bad "O-90009 ff verdict未补签"
has  "O-90009 landed 机签:verdict=landed" && ok "O-90009 签字note载权威径证据" || bad "O-90009 签字note缺verdict证据"
hasnt "O-90010 landed" && ok "verdict merge sha非master祖先拒签——拓扑实证闸" || bad "O-90010 伪sha误签"
hasnt "O-90011 landed" && ok "verdict陈于建轮界拒签——round_fresh同律" || bad "O-90011 陈verdict误签"
has  "O-90012 landed" && ok "ticket列权威签——note内嵌他票号不误归" || bad "O-90012 ticket列权威失效"
hasnt "O-77777 landed" && ok "note内嵌票号不产生幽灵签——substring失明根修" || bad "O-77777 幽灵票误签"

# O-100014① reviewing 入场轮次界（O-100007 实证病灶根修）
hasnt "O-90013 landed" && ok "verdict陈于reviewing入场拒签——旧轮证据翻 reviewing 实证根修" || bad "O-90013 陈verdict误签"
has  "O-90014 landed" && ok "verdict新于reviewing入场仍签——landpipe 正常径不误杀" || bad "O-90014 新verdict误拒"

echo "── PASS=$PASS FAIL=$FAIL ──"
[ "$FAIL" = 0 ]
