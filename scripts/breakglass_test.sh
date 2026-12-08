#!/usr/bin/env bash
# breakglass_test.sh —— O-69090 急诊通道桩测（spec⑧验收面）：
#   ①伪造席闸拒——非待审席/非唤知 seat 破门行=BAD_SEAT 闸拒；
#   ②破门→豁免四态——ACTIVE 放行/VERIFIED·ROLLED 永闭/EXPIRED 截过拒/
#     截后已追验=VERIFIED 不误报 EXPIRED（终态先判序钉）；
#   ③临时斧（唤知席）——无反射烙痕=BAD_PROVISIONAL；窗内 ACTIVE；
#     窗过未追认=EXPIRED；窗内追认=转正 ACTIVE；迟到追认不复活；
#   ④watchdog——EXPIRED 破门→ops_esc valence95 升件；频率双探针+量表行；
#   ⑤push 授权链——靶不配拒/缺戳token拒/全配放行（回滚包+执行行+verify唤）；
#     rollback 径 pack 行→ssh 回滚+急诊回滚行；
#   ⑥verify 追验——check_all 绿落验证行/红自动回滚（rollback 同 env 真调）。
# 桩谱：psql 按 SQL 词面应答（$T/*.tsv/.flag 数据件驱动，-c 与 stdin 双径）
# +git（worktree 建真目录）/ssh/check_all/bootstrap/verify_cmd 全 env 注入
# ——零真库零真机。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/bg-test-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }
NOW=1800000000 # 固定钟——截窗/临时斧窗全可重放
F="$T/flags"; mkdir -p "$F"

# ── 桩件铺装 ──
mkdir -p "$T/bin"
cat > "$T/bin/psql" <<'EOF'
#!/usr/bin/env bash
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
[ -z "$sql" ] && sql=$(cat 2>/dev/null) # bg_esc 径=stdin 载 SQL
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
T="${T_BG:?}"; F="$T/flags"
flag() { [ -f "$F/$1" ]; }
case "$sql" in
  *INSERT*ops_event*|*INSERT*breakglass_gauge*)
    printf '%s\n' "$sql" >> "$T/inserts.log"; exit 0;;
  *ops_esc\(*)
    printf '%s\n' "$sql" >> "$T/esc.log"; exit 0;;
  *count*急诊破门*) cat "$T/n30" 2>/dev/null || echo 0; exit 0;;
  *count*急诊反射*) cat "$T/nref" 2>/dev/null || echo 0; exit 0;;
  *急诊回滚包*) cat "$T/pack.txt" 2>/dev/null; exit 0;;
  *急诊追验*急诊回滚*)
    bid=$(printf '%s' "$sql" | grep -oE '破门#[0-9]+' | head -1 | tr -d '破门#')
    [ -n "$bid" ] && [ -f "$T/closes.tsv" ] && \
      awk -F'\t' -v b="$bid" '$3 ~ ("破门#" b "([^0-9]|$)") {print $1"|"$2}' "$T/closes.tsv"
    exit 0;;
  *急诊反射*) flag reflex && echo 1; exit 0;;
  *急诊追认*)
    if flag ratify; then
      lim=$(printf '%s' "$sql" | grep -oE 'to_timestamp\([0-9]+\)' | grep -oE '[0-9]+' | head -1)
      rts=$(cat "$T/ratify_ts" 2>/dev/null || echo 0)
      [ -n "$lim" ] && [ "$rts" -lt "$lim" ] && echo 1
    fi
    exit 0;;
  *急诊验证*) flag verify && echo 1; exit 0;;
  *id=[0-9]*急诊破门*|*急诊破门*id=[0-9]*)
    bid=$(printf '%s' "$sql" | grep -oE 'id=[0-9]+' | head -1 | cut -d= -f2)
    [ -n "$bid" ] && [ -f "$T/doors.tsv" ] && \
      awk -F'\t' -v b="$bid" '$1==b {print $4}' "$T/doors.tsv" | head -1
    exit 0;;
  *app_config*)
    case "$sql" in
      *SELECT*|*select*) cat "$T/cfgval" 2>/dev/null;;
      *) printf '%s\n' "$sql" >> "$T/cfg.log";;
    esac
    exit 0;;
  *急诊破门\'*) # 破门行集（bg_gate_exempt/bg_open_doors 同构）——id DESC 序=PG 同义；\' 抗 case 引号剥脱
    [ -f "$T/doors.tsv" ] && tac "$T/doors.tsv" | \
      awk -F'\t' '{printf "%s|%s|%s|%s\n",$1,$2,$3,$4}'
    exit 0;;
esac
exit 0
EOF
chmod +x "$T/bin/psql"
cat > "$T/bin/git" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${GIT_LOG:-/dev/null}"
case "$*" in
  *show-toplevel*) echo "${T_BG:-/tmp}"; exit 0;;
  *origin/master*) echo "${T_GIT_MASTER:-aaaabbbbccccddddeeeeffff0000111122223333}"; exit 0;;
  *worktree*add*|*worktree*remove*)
    for a in "$@"; do case "$a" in /*) [ "${a##*/}" ] && mkdir -p "$a" 2>/dev/null;; esac; done
    case "$*" in *remove*) for a in "$@"; do case "$a" in /*/*) rm -rf "$a" 2>/dev/null;; esac; done;; esac
    exit 0;;
  *rev-parse*verify*|*commit*) echo "${T_GIT_SHA:-aaaabbbbccccddddeeeeffff0000111122223333}"; exit 0;;
  *status*porcelain*) exit 0;;
  *) exit 0;;
esac
EOF
chmod +x "$T/bin/git"
cat > "$T/bin/ssh" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${SSH_LOG:-/dev/null}"; exit 0
EOF
chmod +x "$T/bin/ssh"
cat > "$T/bin/checkall" <<'EOF'
#!/usr/bin/env bash
echo "stub check_all rc=${T_CHECKALL_RC:-0}"; exit "${T_CHECKALL_RC:-0}"
EOF
chmod +x "$T/bin/checkall"
printf '#!/usr/bin/env bash\nexit 0\n' > "$T/bin/bootstrap"; chmod +x "$T/bin/bootstrap"
cat > "$T/bin/verifycmd" <<'EOF'
#!/usr/bin/env bash
echo "verify-cmd $*" >> "${VERIFY_LOG:-/dev/null}"
EOF
chmod +x "$T/bin/verifycmd"
cat > "$T/bin/gitpush-stub" <<'EOF'
#!/usr/bin/env bash
echo "gitpush $*" >> "${PUSH_LOG:-/dev/null}"; exit "${T_PUSH_RC:-0}"
EOF
chmod +x "$T/bin/gitpush-stub"

# doors.tsv 行形：id \t seat \t 起步epoch \t note（note=破门五字段齐形）
door() { # $1=id $2=seat $3=tse $4=靶 $5=绕 $6=截epoch
  printf '%s\t%s\t%s\t急诊破门 靶=%s 据=ev#1 绕=%s 截=%s 时差=失血率Xvs管道Y\n' \
    "$1" "$2" "$3" "$4" "$5" "$6" >> "$T/doors.tsv"
}
# closes.tsv 行形：event \t seat \t 破门#id <判词>
closes() { printf '%s\t%s\t破门#%s %s\n' "$1" "$2" "$3" "$4" >> "$T/closes.tsv"; }
: > "$T/doors.tsv"; : > "$T/closes.tsv"; : > "$T/inserts.log"; : > "$T/esc.log"

export T_BG="$T" PATH="$T/bin:$PATH" O_BG_PSQL="$T/bin/psql" O_BG_DSN="stub-dsn" \
  O_BG_NOW_EPOCH="$NOW" O_BG_GIT="$T/bin/git" PSQL_LOG="$T/psql.log" GIT_LOG="$T/git.log" \
  O_BG_PUSH="$T/bin/gitpush-stub" O_BG_SSH="$T/bin/ssh" O_BG_SG="stub-sg" \
  O_BG_CHECK_ALL="$T/bin/checkall" O_BG_BOOTSTRAP="$T/bin/bootstrap" \
  O_BG_VERIFY_CMD="$T/bin/verifycmd" O_BG_VERIFY_LOCK="$T/vlock" O_BG_WT="$T" \
  O_BG_REPO="$T" VERIFY_LOG="$T/verify.log" SSH_LOG="$T/ssh.log" PUSH_LOG="$T/push.log" \
  T_CHECKALL_RC=0

. "$HERE/breakglass_lib.sh"

SHA=aaaabbbbccccddddeeeeffff0000111122223333
DUR=$((NOW+86400))
N107="急诊破门 靶=sha:$SHA 据=ev#9 绕=戳 截=$DUR 时差=x"

echo "== ① 伪造席闸拒 =="
door 101 施工席 "$NOW" "sha:$SHA" "戳,复审" "$DUR"
st=$(bg_row_state 101 施工席 "$NOW" "急诊破门 靶=sha:$SHA 据=ev#1 绕=戳,复审 截=$DUR 时差=x")
[ "$st" = "BAD_SEAT" ] && ok "伪造席=BAD_SEAT" || bad "伪造席 state=$st"
bg_gate_exempt 戳 "sha:$SHA" >/dev/null 2>&1 && bad "伪造席仍豁免" || ok "伪造席闸拒 rc1"
: > "$T/doors.tsv"

echo "== ② 破门→豁免四态 =="
door 102 待审席 "$NOW" "sha:$SHA" "戳,复审,合并验" "$DUR"
ID=$(bg_gate_exempt 戳 "sha:$SHA"); [ "$ID" = "102" ] && ok "ACTIVE 豁免戳" || bad "ACTIVE 豁免 id=$ID"
ID=$(bg_gate_exempt 复审 "sha:$SHA"); [ "$ID" = "102" ] && ok "ACTIVE 豁免复审" || bad "复审豁免 id=$ID"
bg_gate_exempt CI "sha:$SHA" >/dev/null 2>&1 && bad "未声明CI仍豁免" || ok "绕外闸不认"
closes 急诊追验 复审席 102 追验毕
N102=$(awk -F'\t' '$1==102{print $4}' "$T/doors.tsv")
st=$(bg_row_state 102 待审席 "$NOW" "$N102")
[ "$st" = "VERIFIED" ] && ok "追验=VERIFIED 永闭" || bad "追验 state=$st"
door 103 待审席 "$NOW" "sha:$SHA" "戳" "$((NOW-100))"
closes 急诊追验 复审席 103 追验毕
N103=$(awk -F'\t' '$1==103{print $4}' "$T/doors.tsv")
st=$(bg_row_state 103 待审席 "$NOW" "$N103")
[ "$st" = "VERIFIED" ] && ok "截后追验=VERIFIED 不误报" || bad "截后追验 state=$st"
door 104 待审席 "$NOW" "sha:$SHA" "戳" "$DUR"
closes 急诊回滚 探测席 104 回滚毕
N104=$(awk -F'\t' '$1==104{print $4}' "$T/doors.tsv")
st=$(bg_row_state 104 待审席 "$NOW" "$N104")
[ "$st" = "ROLLED" ] && ok "回滚=ROLLED 永闭" || bad "回滚 state=$st"
# EXPIRED/BAD_FIELDS 独立门集（前门关闭行已清——防前门 ACTIVE 误配）
: > "$T/closes.tsv"; : > "$T/doors.tsv"
door 105 待审席 "$NOW" "sha:$SHA" "戳" "$((NOW-100))"
bg_gate_exempt 戳 "sha:$SHA" >/dev/null 2>&1 && bad "EXPIRED仍豁免" || ok "EXPIRED 闸拒"
door 106 待审席 "$NOW" "sha:x" "戳" "$DUR"
awk -F'\t' 'BEGIN{OFS="\t"} $1==106{$4="急诊破门 靶=sha:x 据=e 绕=戳 截='"$DUR"'"} {print}' "$T/doors.tsv" > "$T/d2" && mv "$T/d2" "$T/doors.tsv"
st=$(bg_row_state 106 待审席 "$NOW" "急诊破门 靶=sha:x 据=e 绕=戳 截=$DUR")
[ "$st" = "BAD_FIELDS" ] && ok "缺时差=BAD_FIELDS" || bad "缺字段 state=$st"
: > "$T/doors.tsv"

echo "== ③ 临时斧（唤知席）=="
door 201 唤知 "$((NOW-3600))" "sha:$SHA" "戳" "$DUR"
st=$(bg_row_state 201 唤知 "$((NOW-3600))" "$N107")
[ "$st" = "BAD_PROVISIONAL" ] && ok "无反射烙痕=BAD_PROVISIONAL" || bad "无反射 state=$st"
touch "$F/reflex"
st=$(bg_row_state 201 唤知 "$((NOW-3600))" "$N107")
[ "$st" = "ACTIVE" ] && ok "反射在案+窗内=ACTIVE" || bad "窗内 state=$st"
door 202 唤知 "$((NOW-8000))" "sha:$SHA" "戳" "$DUR"
st=$(bg_row_state 202 唤知 "$((NOW-8000))" "$N107")
[ "$st" = "EXPIRED" ] && ok "窗过未追认=EXPIRED" || bad "窗过 state=$st"
echo $((NOW-8000+3600)) > "$T/ratify_ts"; touch "$F/ratify"
st=$(bg_row_state 202 唤知 "$((NOW-8000))" "$N107")
[ "$st" = "ACTIVE" ] && ok "追认转正=ACTIVE" || bad "追认 state=$st"
echo $((NOW-8000+7300)) > "$T/ratify_ts"
st=$(bg_row_state 202 唤知 "$((NOW-8000))" "$N107")
[ "$st" = "EXPIRED" ] && ok "迟到追认不复活" || bad "迟到追认 state=$st"
rm -f "$F/ratify" "$F/reflex"; : > "$T/doors.tsv"

echo "== ④ watchdog 升件 =="
door 301 待审席 "$NOW" "sha:$SHA" "戳" "$((NOW-100))"
bg_watchdog >/dev/null 2>&1
grep -q "breakglass_unverified" "$T/esc.log" && grep -q "破门#301" "$T/esc.log" \
  && ok "EXPIRED→valence95升件" || bad "EXPIRED未升件"
echo 9 > "$T/n30"; echo 7 > "$T/nref"
: > "$T/esc.log"; : > "$T/doors.tsv"
bg_watchdog >/dev/null 2>&1
grep -q "breakglass_freq" "$T/esc.log" && grep -q "breakglass_reflex_freq" "$T/esc.log" \
  && ok "频率双探针升件" || bad "频率探针缺"
grep -q "breakglass_gauge" "$T/inserts.log" && ok "频率量表行落账" || bad "量表行缺"
# O-84363 口径锚：频率探针=案数合并非 raw 行数——n30 查询须含
# GROUP BY(靶,小时桶)（raw count 回退=同靶写放大误报滥用复发）
grep -q "GROUP BY substring(note from '靶=" "$HERE/breakglass_lib.sh" \
  && ok "频率案数口径锚" || bad "频率探针回退 raw count"

echo "== ⑤ push 授权链 =="
door 401 待审席 "$NOW" "sha:bbbb" "直推,戳" "$DUR"
( cd "$T" && bash "$HERE/breakglass_push.sh" sha "$SHA" ) >/dev/null 2>&1 \
  && bad "靶不配仍放行" || ok "靶不配=拒"
door 402 待审席 "$NOW" "sha:$SHA" "直推" "$DUR"
( cd "$T" && bash "$HERE/breakglass_push.sh" sha "$SHA" ) >/dev/null 2>&1 \
  && bad "缺戳token仍放行" || ok "缺戳token=拒"
door 403 待审席 "$NOW" "sha:$SHA" "直推,戳" "$DUR"
: > "$T/inserts.log"
( cd "$T" && bash "$HERE/breakglass_push.sh" sha "$SHA" ) >/dev/null 2>&1
grep -q "急诊回滚包" "$T/inserts.log" && grep -q "急诊执行" "$T/inserts.log" \
  && ok "sha径回滚包+执行行在案" || bad "sha径落账缺"
# O-83535 吞参锚：推送命令实收参必须=origin + <授权sha>:master——
# bash -c 吞参回退则桩实收零参（缺省 HEAD:master=推错对象）
grep -q "gitpush origin $SHA:master" "$T/push.log" \
  && ok "直推执行(授权sha refspec实达)" || bad "直推未执行/吞参回退"
grep -q "403" "$T/verify.log" 2>/dev/null && ok "verify 唤起" || bad "verify 未唤"
cat > "$T/pack.txt" <<PK
破门#403 回滚包 kind=sha 靶=sha:$SHA 前态=aaaabbbbccccddddeeeeffff0000111122223333——回滚径=ssh stub-sg 'cd /opt/o && docker compose up -d o-core'
PK
: > "$T/inserts.log" "$T/ssh.log"
( cd "$T" && bash "$HERE/breakglass_push.sh" rollback 403 ) >/dev/null 2>&1
grep -q "急诊回滚" "$T/inserts.log" && grep -q "stub-sg" "$T/ssh.log" \
  && ok "回滚执行+落账" || bad "回滚径缺"

echo "== ⑥ verify 追验 =="
door 501 待审席 "$NOW" "sha:$SHA" "戳" "$DUR"
: > "$T/inserts.log"
T_CHECKALL_RC=0
( cd "$T" && bash "$HERE/breakglass_verify.sh" 501 ) >/dev/null 2>&1
grep -q "check_all绿" "$T/inserts.log" && ok "verify 绿→验证行" || bad "verify 绿缺"
cat > "$T/pack.txt" <<'PK'
破门#501 回滚包 kind=sha 靶=sha:aaaabbbbccccddddeeeeffff0000111122223333 前态=aaaabbbbccccddddeeeeffff0000111122223333——回滚径=ssh stub-sg up
PK
: > "$T/inserts.log" "$T/ssh.log"; T_CHECKALL_RC=1
( cd "$T" && bash "$HERE/breakglass_verify.sh" 501 ) >/dev/null 2>&1
grep -q "check_all红" "$T/inserts.log" && grep -q "急诊回滚" "$T/inserts.log" \
  && ok "verify 红→自动回滚" || bad "verify 红未回滚"

echo
echo "breakglass_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
