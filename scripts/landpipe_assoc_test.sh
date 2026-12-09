#!/usr/bin/env bash
# landpipe_assoc_test.sh —— O-70960 票关联分层回归锚（红→绿）。
# 病灶实证：#97575（ticket=O-70930 叙事尾载 O-70870/O-70890）id 较新
# 被 bind ORDER BY id DESC 劫持——note 票号词被当归属键。
# 判据（spec 分层）：①ticket 列精确本票 > ②note 机读头
#   （[施工收口:O-tid]/工单#tid）> ③note 自由文本；②③仅当 ticket 列
#   未显式属他票（O号∈{'',本票}——空/非O形/同票变体放行，他票拒）。
# 单源纪律：谓词/排序段从 landpipe.sh sed 抽出 eval——不镜像代码，
# 改脚本本测试即跟。
# 夹具面：TEMP ops_event（会话级，真表零触）——DSN=O_TEST_PG_DSN||
#   LP_ASSOC_DSN||本机 5434 惯例口；不可达=skip（同 claim_ticket_test 径）。
set -uo pipefail
REPO=$(cd "$(dirname "$0")/.." && pwd)
DSN="${O_TEST_PG_DSN:-${LP_ASSOC_DSN:-postgres://o:o@localhost:5434/o_test?sslmode=disable}}"
command -v psql >/dev/null 2>&1 || { echo "SKIP: psql 缺席"; exit 0; }
psql "$DSN" -qAt -c 'SELECT 1' >/dev/null 2>&1 \
	|| { echo "SKIP: 测试库不可达 $DSN"; exit 0; }

# ── 抽 landpipe.sh 关联段（lp:bind:assoc 锚注释界）─────────────────
FRAG=$(sed -n '/^ASSOC_GUARD=/,/ELSE 2 END"/p' "$REPO/scripts/landpipe.sh")
BFRAG=$(sed -n '/^BIND=$(q "/,/^\tORDER BY \$ASSOC_ORD, id DESC LIMIT 1")/p' \
	"$REPO/scripts/landpipe.sh")
[ -n "$FRAG" ] && [ -n "$BFRAG" ] || { echo "FAIL: 关联段抽取空——landpipe.sh 结构漂移"; exit 1; }

SHA_A=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
SHA_B=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
SHA_C=cccccccccccccccccccccccccccccccccccccccc
SHA_D=dddddddddddddddddddddddddddddddddddddddd
SHA_E=eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee

TMP_SQL=$(mktemp /tmp/lpassoc-XXXXXX.sql)
trap 'rm -f "$TMP_SQL"' EXIT

# ── 夹具（复刻 #97575 劫持案+spec 四案）─────────────────────────────
# F1 正主收口行 ticket=O-70870（旧 id）
# F2 劫持行 ticket=O-70930 note 叙事载 O-70870（新 id——旧径必劫持）
# F3 legacy 空 ticket 机读头行（O-77777 唯一绑定源）
# F4 他票行自由文本提 O-77777（ticket=O-99999 不碰 88888 面）
# F6/F5 同票空 ticket：机读头先落（id 小）自由文本后落（id 大）——
#   若层级生效仍取头者=层级压 id 序实证
cat > "$TMP_SQL" <<EOF
CREATE TEMP TABLE ops_event(id bigserial, ts timestamptz DEFAULT now(),
	seat text, event text, ticket text, note text);
INSERT INTO ops_event(seat,event,ticket,note) VALUES
 ('施工席','施工收口','O-70870','[施工收口:O-70870] @ sha=$SHA_A lane=direct 支=feat/o70870-autofile——x'),
 ('施工席','施工收口','O-70930','[施工收口:O-70930] @ sha=$SHA_B lane=direct 支=non-git——叙事提 O-70870#97472/O-70890#97505'),
 ('施工席','施工收口','','[施工收口:O-77777] @ sha=$SHA_C lane=direct 支=feat/o77777-legacy——legacy空ticket机读头'),
 ('施工席','处置','O-99999','处置叙事：另见 O-77777 收口 sha=$SHA_D lane=direct 支=feat/evil——他票自由文本'),
 ('施工席','施工收口','','[施工收口:O-88888] @ sha=$SHA_A lane=direct 支=feat/o88888-hdr——机读头层'),
 ('施工席','处置','','叙事行提 O-88888 @ sha=$SHA_E lane=direct 支=feat/narr——自由文本层');
EOF

q() { printf '%s\n' "$1"; }
bind_sql_for() { # $1=TID → stdout=bind SQL 文本（eval 抽段单源）
	local TID="$1" BIND=""
	eval "$FRAG" || return 1
	eval "$BFRAG" || return 1      # BIND=$(q "...") ——q 桩回显 SQL
	printf '%s' "$BIND"
}

fail=0
for tid in 70870 77777 88888; do
	printf "SELECT 'BIND|%s';\n" "$tid" >> "$TMP_SQL"
	sql=$(bind_sql_for "$tid") || { echo "FAIL: tid=$tid SQL 构造败"; fail=1; continue; }
	printf '%s;\n' "$sql" >> "$TMP_SQL"
done
[ "$fail" = 0 ] || exit 1

# tn 提取段（digest cand 同构判据——ticket O号权威/否则 note 链）
cat >> "$TMP_SQL" <<'EOF'
SELECT 'TN|'||id||'|'||COALESCE(
	substring(ticket from '^(?:O-|工单#)?([0-9]+)'),
	substring(note from '\[施工收口:O-([0-9]+)\]'),
	substring(note from '工单#([0-9]+)'),
	substring(note from 'O-([0-9]+)([^0-9]|$)'))||'|'||ticket
FROM ops_event ORDER BY id;
EOF

OUT=$(psql "$DSN" -qAt -f "$TMP_SQL" 2>&1) || { echo "FAIL: psql 执行败"; echo "$OUT" | head -10; exit 1; }

bind_of() { printf '%s\n' "$OUT" | awk -v t="BIND|$1" '
	$0==t {f=1;next} /^BIND\|/{f=0} f{print;exit}'; }

# ── 断言 ──
B70=$(bind_of 70870); B77=$(bind_of 77777); B88=$(bind_of 88888)
[ "$B70" = "feat/o70870-autofile|$SHA_A|direct" ] \
	|| { echo "FAIL 案1: 70870 bind='$B70' want feat/o70870-autofile|$SHA_A|direct（F2 他票闸未除）"; fail=1; }
[ "$B77" = "feat/o77777-legacy|$SHA_C|direct" ] \
	|| { echo "FAIL 案2: 77777 bind='$B77' want feat/o77777-legacy|$SHA_C|direct（legacy空ticket机读头应绑/F4他票自由文本不得劫持）"; fail=1; }
[ "$B88" = "feat/o88888-hdr|$SHA_A|direct" ] \
	|| { echo "FAIL 案3: 88888 bind='$B88' want feat/o88888-hdr|$SHA_A|direct（机读头层应压更新自由文本层）"; fail=1; }

# 案4：tn 归属——F2(ticket=O-70930) 只产 tn=70930，不产 70870/70890
TN_BAD=$(printf '%s\n' "$OUT" | awk -F'|' '$1=="TN" && $4=="O-70930" && ($3=="70870" || $3=="70890"){print "BAD:"$0}')
[ -z "$TN_BAD" ] || { echo "FAIL 案4: 他票行 tn 误归 $TN_BAD"; fail=1; }
TN_GOOD=$(printf '%s\n' "$OUT" | awk -F'|' '$1=="TN" && $4=="O-70930"{print $3}' | sort -u)
[ "$TN_GOOD" = "70930" ] || { echo "FAIL 案4b: O-70930 行 tn='$TN_GOOD' want 70930"; fail=1; }

if [ "$fail" = 0 ]; then
	echo "landpipe_assoc_test 绿——4案过（他票闸/legacy机读头/层级序/ticket权威tn）"
	exit 0
fi
exit 1
