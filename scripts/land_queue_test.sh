#!/usr/bin/env bash
# land_queue_test.sh —— 落地件桩测（工单#22577 验收①+2026-11-21滞留升件三件）：
# 桩 git（本地 bare origin+clone）+桩 psql（PATH 注入按词面应答）+
# 桩 check_all（绿=盖戳）——验三件齐→落；缺戳/缺复审过行/复审席=
# 作者席/冲突/戳陈 五反例各不落；docs-only 差分免 b 正例；
# aseat 取行双键（工单O-27955）：复审词面不毒化/施工收口与完工类
# event 认回执/自审仍拒/缺回执 fail-closed；
# depends_on 合流时序闸（工单#25800）：依赖未合拒/同支自带放/
# 已合放/无声明放 四态；
# 列车级落地败行（工单O-51979）：tips=40位全sha载全列尖（recent_fail
# 同尖冷却咬合）+check_all红 digest=首关键行+末2行（≤720字符）；
# 戳龄冻结（工单O-54606+O-60820吞吐修）：>48h陈戳无入列仍拒/7h戳
# 候选放行/入列快照放行退全验不走快径/鲜戳快径零验不回归。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
LQ="$HERE/land_queue.sh"
T=$(mktemp -d /tmp/lq-test-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

# ── 桩件铺装 ──
mkdir -p "$T/bin" "$T/wt"
cat > "$T/bin/psql" <<'EOF'
#!/usr/bin/env bash
# psql 桩：按 -c SQL 词面应答，全部查询落 $PSQL_LOG 供断言。
# T_ASEAT_ROWS 在场=按行集评 author-seat 查询（id seat event note TSV，
# 首配胜=ORDER BY id ASC LIMIT 1 同义——O-38132 取证修）；缺省回
# T_AUTHOR_SEAT 旧径。
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
if [[ "$sql" == *"SELECT seat FROM ops_event"* && "$sql" == *"seat NOT IN"* ]]; then
  seat=""
  if [ -n "${T_ASEAT_ROWS:-}" ]; then
    if [ -f "$T_ASEAT_ROWS" ]; then
      while IFS=$'\t' read -r rid rseat revent rnote; do
        [ -n "$rid" ] || continue
        [ -n "$seat" ] && break # ASC LIMIT 1——首配即取
        receipt=0
        [[ "$revent" == *完工* || "$revent" == *候审* || "$revent" == *施工收口* || "$revent" == *回执* ]] && receipt=1
        [[ "$rnote" =~ ^.{0,40}(完工回执|完工推支候审|候审回执|施工收口) ]] && receipt=1
        [[ "$revent" == "处置" && "$rnote" =~ ^O-[0-9]+[^@]*@[0-9a-f]{9,40} ]] && receipt=1
        [ "$receipt" = 1 ] || continue
        [[ "$rnote" =~ ^复审过[[:space:]]*sha= || "$rseat" == "复审席" || "$rseat" == "落地件" ]] && continue
        match=0
        if [ -z "${T_BRANCH:-}" ] && [ -z "${T_TIP9:-}" ]; then match=1; else
          # O-53394：支名匹配从 SQL 抽真 regex 评（sqlrx.py）——naive 子串
          # 不能评边界语义（fix/a 是 fix/ax 子串=假绿；CJK 粘连=假红），
          # mock 须复演 PG 正则判定否则锚测空转。抽取败落子串旧径。
          if [ -n "${T_BRANCH:-}" ]; then
            if python3 "${T_SQLRX:-/nonexistent}" "$sql" "$rnote" 2>/dev/null; then
              match=1
            elif [ $? = 2 ]; then
              [[ "$rnote" == *"$T_BRANCH"* ]] && match=1
            fi
          fi
          [ -n "${T_TIP9:-}" ] && [[ "$rnote" == *"$T_TIP9"* ]] && match=1
        fi
        [ "$match" = 1 ] && seat="$rseat"
      done < "$T_ASEAT_ROWS"
    fi
  else
    seat="${T_AUTHOR_SEAT:-施工席}"
  fi
  [ -n "$seat" ] && printf '%s\n' "$seat" > "${T_ASEAT_STATE:-/dev/null}"
  [ -n "$seat" ] && printf '%s\n' "$seat"
  exit 0
fi
case "$sql" in
  *lq:lane*) printf '%s' "${T_LANE:-}";; # O-70220 lane闸桩——T_LANE=train/direct/空(未声明)；须列case首（lane SQL含完工回执/施工收口/复审过词面会误中后位pattern）
  *lc:landed*)
    # O-70390 结案祖先判桩：SQL 内嵌 O-<tid>/支=<br> 字面——
    # T_LANDED_DLV_<tid> 分票覆写优先、T_LANDED_DLV 通用兜底，返
    # 「epoch|note」最新交付行（与真 SQL 行形同构）；缺省空=无交付
    # 行→不结案。sha 祖先判/支尖龄判走真 git（夹具仓实判——桩面
    # 只证接线+行形+分流，判据本体不桩）。须列case前位——本 SQL 含
    # 施工收口/ORDER BY id DESC/完工回执/复审过词面会误中后位pattern。
    _tk=$(printf '%s' "$sql" | grep -oE 'O-[0-9]+' | head -1 | grep -oE '[0-9]+')
    _vn="T_LANDED_DLV_$_tk"; _dv="${!_vn:-}"
    printf '%s' "${_dv:-${T_LANDED_DLV:-}}";;
  *lr:dedup*) [ "${T_LANDREJ_SEEN:-0}" = 1 ] && echo 1;; # O-69900 落地拒24h节流去重桩——1=同支同尖同因已在案→land_reject 静默返
  *落地件*落地拒*) [ "${T_LANDREJ_FAIL:-0}" = 1 ] && exit 1;; # 落地拒 INSERT 桩——T_LANDREJ_FAIL=1 模拟写败（say断流警断言面）
  *rd:rc3_cnt*) echo "${T_RCPT_CNT:-0}";;   # O-69900 review_diag rc3 回执族计数桩
  *rd:rc3_ev*) echo "${T_RCPT_NOTE:-}";;    # rc3 证据行（receipt_sha_drift 最新回执行）
  *rd:rc4_gate_cnt*) echo "${T_GATE_CNT:-0}";;    # rc4 闸形复审过行(尖=tip)计数
  *rd:rc4_gate_seats*) echo "${T_GATE_SEATS:-?}";; # 闸形行席集（same_seat 证据位）
  *rd:rc4_drift_cnt*) echo "${T_DRIFT_CNT:-0}";;   # rc4 异sha闸形行计数
  *rd:rc4_drift_shas*) echo "${T_DRIFT_SHAS:-?}";;  # 异sha闸形行 sha 集
  *rd:rc4_fmt_cnt*) echo "${T_FMT_CNT:-0}";;      # rc4 畸形复审过族行计数
  *rd:rc4_fmt_ev*) echo "${T_FMT_NOTE:-}";;       # 畸形行证据（review_format 最新行）
  *rok:shas*) printf '%s' "${T_ROK_SHAS:-}";;     # O-70260 祖先语义——可接受复审sha集候选行（支关联闸形行 sha 列表；缺省空=仅尖本体）
  *ops_ticket_desk*unnest*|*unnest*ops_ticket_desk*)
    # 落成自动销票 desk∧回执闸桩（工单O-33182）：T_DESK_ROWS 行形
    # tid\tclosed(t/f/'')\tsusp(t/f)\trulable(t/f)\treceipt(t/f)[\ttno]
    # ——同 SQL 闸语义评估：未销∧未挂起∧非裁定∧有完工回执→返 tid。
    # O-99590：第六列 tno=desk.ticket_no——提取号集对 d.id∨d.ticket_no
    # 双键命中（O 代票 id≠O 号），命中后返 d.id（销行锚 desk.id 域）；
    # 五列旧行=tno 缺席退化 id 单键（存量案零改语义）。
    if [ -n "${T_DESK_ROWS:-}" ] && [ -f "$T_DESK_ROWS" ]; then
      _tids=$(printf '%s' "$sql" | grep -oE 'ARRAY\[[0-9,]+\]' | grep -oE '[0-9]+')
      while IFS=$'\t' read -r dtid dclosed dsusp drulable drcpt dtno; do
        [ -n "$dtid" ] || continue
        _hit=0
        printf '%s\n' "$_tids" | grep -qx "$dtid" && _hit=1
        [ "$_hit" = 0 ] && [ -n "$dtno" ] \
          && printf '%s\n' "$_tids" | grep -qx "$dtno" && _hit=1
        [ "$_hit" = 0 ] && continue
        [ "$dclosed" = "t" ] && continue
        [ "$dsusp" = "t" ] && continue
        [ "$drulable" = "t" ] && continue
        [ "$drcpt" != "t" ] && continue
        echo "$dtid"
      done < "$T_DESK_ROWS"
    fi;;
  *落地件*处置*)
    # 落成自动销销行拒写桩（工单O-33705）：T_CLOSE_REJECT_TIDS=逗号
    # 集——note 提 工单#<tid> 命中集→exit1 模拟 semgate 拒写；缺省
    # 全放行 echo INSERT 0 1（与 INSERT* 桩同义）。
    if [ -n "${T_CLOSE_REJECT_TIDS:-}" ]; then
      _ctid=$(printf '%s' "$sql" | grep -oE '工单#[0-9]+' | grep -oE '[0-9]+' | head -1)
      case ",$T_CLOSE_REJECT_TIDS," in *,"$_ctid",*) exit 1;; esac
    fi
    echo "INSERT 0 1";;
  *ops_esc\(*) echo "${T_ESC_ID:-900001}";; # ops_esc() 升件函件桩——返假 id
  INSERT*) echo "INSERT 0 1";;
  *施工收口*ORDER*BY*id*DESC*) printf '%s\n' "${T_CSEAT:-}";; # O-68300 件B 收口席查询桩——T_CSEAT=席名（缺省空=无收口行→件B跳过；case 模式内单引号被语法剥除故不配 event=' 形）
  *应急授权*) [ "${T_REVIEW_AUTH:-0}" = 1 ] && echo 1;; # 件B 同席复审授权行在否桩
  *复审过*seat*NOT*IN*) [ "${T_REVIEW_INDEP:-0}" = 1 ] && echo 1;; # 件B 异席复审（≠aseat∧≠cseat）在否桩
  *复审过*)
    # 模拟 seat<>作者席 谓词：同席→空集（分席不可证不落）
    author="${T_AUTHOR_SEAT:-施工席}"
    [ -n "${T_ASEAT_STATE:-}" ] && [ -s "$T_ASEAT_STATE" ] && author=$(cat "$T_ASEAT_STATE")
    { [ "${T_REVIEW_OK:-0}" != 1 ] || [ "${T_REVIEW_SEAT:-唤知}" = "$author" ]; } && exit 0
    # O-70260 sha 集判定：T_REVIEW_SHA 在场=复审行载该全sha——须∈SQL
    # 闸形 sha 交替集（尖|祖先…，祖先语义桩面实证）；缺省=旧径任配。
    if [ -n "${T_REVIEW_SHA:-}" ]; then
      _sha_set=$(printf '%s' "$sql" | grep -oE '\([0-9a-f]{40}(\|[0-9a-f]{40})*\)' | head -1 | tr -d '()')
      _sha_ok=0
      for _s in $(printf '%s' "$_sha_set" | tr '|' ' '); do
        [ "$_s" = "$T_REVIEW_SHA" ] && _sha_ok=1
      done
      [ "$_sha_ok" = 1 ] && echo 1
    else
      echo 1
    fi;;
  *落地败*LIMIT*) [ "${T_FAILROW:-0}" = 1 ] && echo 1;;
  *SELECT*note*ops_event*landq_starved*) echo "${T_STARVED_NOTE:-}";;
  *完工回执*)
    # 在飞剔查询桩（工单#58214）：SQL 内嵌支名/尖sha9/工单#<tid> 字面——
    # T_INFL_RCPT6=空格分隔回执<6h支名集（或sha9）、T_INFL_RCPTALL=回执
    # 任意龄支名集、T_INFL_CLAIM_TIDS=认领<24h票号集。三列竖线序输出
    # 齐真 psql -qAt 形（tr '|' ' ' 消费径同构）。
    _r6=0; _ra=0; _cl=0
    for _b in ${T_INFL_RCPT6:-}; do
      case "$sql" in *"$_b"*) _r6=1;; esac
    done
    for _b in ${T_INFL_RCPTALL:-}; do
      case "$sql" in *"$_b"*) _ra=1;; esac
    done
    _tid=$(printf '%s' "$sql" | grep -oE '工单#[0-9]+' | head -1 | grep -oE '[0-9]+')
    for _t in ${T_INFL_CLAIM_TIDS:-}; do [ "$_t" = "$_tid" ] && _cl=1; done
    echo "$_r6|$_ra|$_cl";;
  *打回复修*)
    # 返修剔查询桩（工单#53981）：SQL 内嵌 工单#<tid> 字面——T_REWORK_TIDS
    # 空格分隔 tid 名单=「打回后随认领<6h」票返1余返0。时序谓词（认领晚于
    # 打回/6h窗）由真 PG ts 评，桩面只证 tid 接线+剔/留分流语义（同
    # 列车入列桩 sha 命中分工惯例）。
    _tid=$(printf '%s' "$sql" | grep -oE '工单#[0-9]+' | head -1 | grep -oE '[0-9]+')
    _rw=0
    for _t in ${T_REWORK_TIDS:-}; do [ "$_t" = "$_tid" ] && _rw=1; done
    echo "$_rw";;
  *EXTRACT*landq_starved*) echo "${T_STARVED_AGE:-99999}";;
  *check_all异常亡*) echo "${T_ABN_COUNT:-0}";; # O-60820 异常亡二连计数桩——0=首击暂缓径
  *count*esc_scope*|*esc_scope*count*) echo "${T_ESC_ROWS:-0}";; # esc()去重计数桩——0=无在案升件→INSERT放行（列车冲突/合红升件断言面）
  *列车入列*)
    # 入列快照桩（O-54606）：T_ADMIT_SHAS=空格分隔已入列 tip 全sha——
    # stamp_ok 陈戳回落查询 SQL 内嵌 note ~ '<sha>' 字面量，命中任一返1
    # （7d 窗龄界由真 PG ts 谓词担，桩面只证 sha 命中语义）。
    _ahit=0
    for _as in ${T_ADMIT_SHAS:-}; do
      case "$sql" in *"$_as"*) _ahit=1;; esac
    done
    [ "$_ahit" = 1 ] && echo 1;;
esac
exit 0
EOF
cat > "$T/bin/sqlrx.py" <<'PYEOF'
# sqlrx.py —— 从 aseat SQL 抽 note~拼接正则并评 note（O-53394 mock  fidelity：
# PG POSIX ARE 与 python re 对本式支名+边界类同构；rc0=中 rc1=否 rc2=抽败）。
import re, sys
sql, note = sys.argv[1], sys.argv[2]
m = re.search(r"note ~ \('((?:[^'\\]|\\.)*)' \|\| '((?:[^'\\]|\\.)*)'\)", sql)
if not m:
    sys.exit(2)
pat = m.group(1) + m.group(2)
sys.exit(0 if re.search(pat, note) else 1)
PYEOF
# T 未导出 mock 运行期不可见——sqlrx 径走环境变量（rc2 恒抽败=锚测空转实证）。
export T_SQLRX="$T/bin/sqlrx.py"
chmod +x "$T/bin/psql"
cat > "$T/stub_check.sh" <<'EOF'
#!/usr/bin/env bash
# 桩合并点闸：绿=往 git-common-dir 盖戳（模拟 check_all.sh 末段）
# GO_PROBE 在场=记 command -v go 实解（PATH 自足闸断言面，工单#25880）
[ -n "${GO_PROBE:-}" ] && { command -v go > "$GO_PROBE" 2>/dev/null || true; } # tolerate: 桩探针行——go 缺席=空文件如实断言面，写败不翻测判
[ -n "${CHECK_COUNT_FILE:-}" ] && echo run >> "$CHECK_COUNT_FILE" # tolerate: 计数面写败不翻测判——列车「一次验」断言用
[ "${STUB_CHECK_FAIL:-0}" = 1 ] && { echo "stub check_all red"; exit 1; }
gd=$(git rev-parse --path-format=absolute --git-common-dir) || exit 1
touch "$gd/check-green-$(git rev-parse HEAD)"
echo "stub check_all green"
EOF
chmod +x "$T/stub_check.sh"

# ── 夹具 ──
new_repo() { # $1=case目录 → bare origin + master 对齐的 clone
  local d=$1
  git init --bare -q "$d/origin.git"
  git init -q -b master "$d/o"
  git -C "$d/o" config user.email t@t
  git -C "$d/o" config user.name t
  git -C "$d/o" remote add origin "$d/origin.git"
  echo base > "$d/o/f.txt"
  mkdir -p "$d/o/scripts" "$d/o/migrations"
  cp "$HERE/mig_dep_lib.sh" "$d/o/scripts/mig_dep_lib.sh"
  printf -- '-- fin_0001_old 基线迁移（夹具）\nSELECT 1;\n' > "$d/o/migrations/fin_0001_old.sql"
  git -C "$d/o" add -A
  git -C "$d/o" commit -qm init
  git -C "$d/o" push -qu origin master
}
mk_branch() { # $1=repo $2=支名 $3=文件名 $4=内容——从 master 切支推 origin 回 master
  (cd "$1" && git checkout -q -b "$2" master \
    && echo "$4" > "$3" && git add -A && git commit -qm "wip $2" \
    && git push -qu origin "$2" && git checkout -q master)
}
tip_of() { git -C "$1" rev-parse "$2"; }
stamp() { # $1=repo $2=sha [$3=age文字] —— 盖/陈绿戳
  local gd; gd=$(git -C "$1" rev-parse --path-format=absolute --git-common-dir)
  touch ${3:+-d "$3"} "$gd/check-green-$2"
}
# ── O-100016 席位工具桩——chain_continue/rework-sign 面隔离真账 ──
# 工具名须生成期烘入（quoted heredoc 内 $_t 运行期恒空→全写 .log 同件覆写）
for _t in seat_ticket ticket_done seat_send; do
cat > "$T/bin/$_t.sh" <<STUBEOF
#!/usr/bin/env bash
echo "$_t seat=\${SEAT_NAME:-?} \$*" >> "\${STUB_DIR:-/tmp}/$_t.log"
exit 0
STUBEOF
chmod +x "$T/bin/$_t.sh"
done

run_lq() { # 余参=桩应答覆写（T_AUTHOR_SEAT/T_REVIEW_OK/T_REVIEW_SEAT/T_FAILROW/STUB_CHECK_FAIL/T_ASEAT_ROWS/T_BRANCH/T_TIP9）
  env PATH="$T/bin:$PATH" O_LAND_REPO="$T/o" O_LAND_DSN=stub \
    O_LAND_PSQL="$T/bin/psql" O_LAND_CHECK_ALL="bash $T/stub_check.sh" \
    O_LAND_BOOTSTRAP=true O_LAND_PUSH="git push" O_LAND_WT="$T/wt" \
    O_LAND_LOCK="$T/lq.lock" PSQL_LOG="$T/psql.log" T_ASEAT_STATE="$T/aseat.state" \
    O_LAND_TDB="$T/no-tickets.db" STUB_DIR="$T" \
    O_LAND_SEAT_TICKET="$T/bin/seat_ticket.sh" O_LAND_TICKET_DONE="$T/bin/ticket_done.sh" \
    O_LAND_SEAT_SEND="$T/bin/seat_send.sh" \
    T_LANE="${T_LANE:-train}" "$@" \
    bash "$LQ" >"${LQ_OUT:-/dev/null}" 2>&1
}
landed() { # $1=repo $2=tip → rc0=tip 已并入 origin/master
  git -C "$1" fetch -q origin 2>/dev/null
  git -C "$1" merge-base --is-ancestor "$2" origin/master 2>/dev/null
}
new_case() { # $1=名 → 重建 $T/o 夹具+清账
  rm -rf "$T/o" "$T/origin.git" "$T/wt"/* "$T/psql.log" "$T/aseat.state" "$T/aseat_rows.tsv"
  mkdir -p "$T/wt"
  new_repo "$T"
}

# ═══ 正例：三件齐 → 落 ═══
echo "== 正例 三件齐→落 =="
new_case
mk_branch "$T/o" fix/aaa feat_aaa.txt aaa-content
TIP=$(tip_of "$T/o" fix/aaa); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP" && grep -q '落成' "$T/psql.log"; then ok "三件齐落成"; else bad "三件齐未落"; fi

# ═══ 反例1：缺戳 → 不落 ═══
echo "== 反例 缺戳=="
new_case
mk_branch "$T/o" fix/nostamp feat_ns.txt ns
TIP=$(tip_of "$T/o" fix/nostamp)
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then bad "缺戳竟落"; else ok "缺戈不落"; fi

# ═══ 反例2：缺复审过行 → 不落 ═══
echo "== 反例 缺复审过行=="
new_case
mk_branch "$T/o" fix/norev feat_nr.txt nr
TIP=$(tip_of "$T/o" fix/norev); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=0
if landed "$T/o" "$TIP"; then bad "缺复审过行竟落"; else ok "缺复审过行不落"; fi

# ═══ 反例3：复审席=作者席 → 不落 ═══
echo "== 反例 复审席=作者席=="
new_case
mk_branch "$T/o" fix/sameseat feat_ss.txt ss
TIP=$(tip_of "$T/o" fix/sameseat); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=1 T_REVIEW_SEAT=施工席 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then bad "复审席=作者席竟落"; else ok "分席不可证不落"; fi

# ═══ 反例4：冲突 → 不落+落地败行 ═══
echo "== 反例 冲突=="
new_case
# 支改 f.txt；master 侧同文件亦改 → merge-tree 冲突（同文件同行域）
(cd "$T/o" && git checkout -q -b fix/conflict master \
  && echo branch-side > f.txt && git add -A && git commit -qm "wip conflict" \
  && git push -qu origin fix/conflict && git checkout -q master)
TIP=$(tip_of "$T/o" fix/conflict); stamp "$T/o" "$TIP"
# master 侧改 f.txt 异内容→冲突；本地 master 推 origin 保持基线闸齐
echo master-side > "$T/o/f.txt"
git -C "$T/o" add f.txt && git -C "$T/o" commit -qm "master move" \
  && git -C "$T/o" push -qu origin master
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then bad "冲突支竟落"; else ok "冲突不落"; fi
grep -q '落地败.*冲突' "$T/psql.log" && ok "冲突落地败行在账" || bad "冲突无落地败行"

# ═══ 反例5：戳陈(>48h)且无入列快照 → 不落；7h 戳不再误拒 ═══
echo "== 反例 戳陈>48h无入列 =="
new_case
mk_branch "$T/o" fix/stale feat_st.txt st
TIP=$(tip_of "$T/o" fix/stale); stamp "$T/o" "$TIP" "3 days ago"
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then bad "陈戳竟落"; else ok "陈戳不落"; fi

echo "== 正例 7h戳候选放行 =="
new_case
mk_branch "$T/o" fix/stale7h feat_st7.txt st7
TIP=$(tip_of "$T/o" fix/stale7h); stamp "$T/o" "$TIP" "7 hours ago"
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then ok "7h戳候选放行落成"; else bad "7h戳仍被误拒"; fi

# ═══ 正例2：docs-only 差分免复审行(b) ═══
echo "== 正例 docs-only免b=="
new_case
(cd "$T/o" && git checkout -q -b fix/docsonly master \
  && mkdir -p docs && echo doc > docs/x.md && git add -A && git commit -qm "doc" \
  && git push -qu origin fix/docsonly && git checkout -q master)
TIP=$(tip_of "$T/o" fix/docsonly); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=0
if landed "$T/o" "$TIP"; then ok "docs-only免b落成"; else bad "docs-only未落"; fi

# ═══ aseat 取行双键（工单O-27955）：复审词面不毒化/施工收口认回执/缺回执fail-closed ═══
echo "== aseat 复审词面不误取 =="
new_case
mk_branch "$T/o" fix/aseat-poison feat_ap.txt ap
TIP=$(tip_of "$T/o" fix/aseat-poison); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 施工席 记事 "完工回执——fix/aseat-poison@${TIP:0:9} 候审" >> "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 2 复审席 复审过 "复审过 sha=$TIP fix/aseat-poison 三维——候审回执在案" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-poison T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=复审席 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then ok "复审行候审回执词面不误取aseat"; else bad "复审行词面仍毒化aseat"; fi

echo "== aseat 施工收口认回执 =="
new_case
mk_branch "$T/o" fix/aseat-closeout feat_ac.txt ac
TIP=$(tip_of "$T/o" fix/aseat-closeout); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 施工席 记事 "[施工收口:O-27955] @ sha=$TIP 支=fix/aseat-closeout 已推 origin" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-closeout T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=唤知 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then ok "施工收口行认作回执"; else bad "施工收口行未认回执"; fi

echo "== aseat event完工类认回执 =="
new_case
mk_branch "$T/o" fix/aseat-event feat_ae.txt ae
TIP=$(tip_of "$T/o" fix/aseat-event); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 外席 完工回执 "O-25563 支=fix/aseat-event@${TIP:0:9} 已推 origin" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-event T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=复审席 T_AUTHOR_SEAT=外席
if landed "$T/o" "$TIP"; then ok "event完工类行认回执且外席可作作者"; else bad "event完工类行/外席未认回执"; fi

echo "== aseat 外派处置取证形认回执（O-38751）=="
new_case
mk_branch "$T/o" fix/aseat-foreign feat_af.txt af
TIP=$(tip_of "$T/o" fix/aseat-foreign); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 施工席 处置 "O-38751 外派票根修@${TIP:0:9}：取证定案=回执谓词缺处置形" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-foreign T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=复审席 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then ok "处置O票@sha形认回执aseat"; else bad "处置取证形未认回执——38751病复"; fi

echo "== aseat 处置非宣告形仍拒（负锚）=="
new_case
mk_branch "$T/o" fix/aseat-nondecl feat_an.txt an
TIP=$(tip_of "$T/o" fix/aseat-nondecl); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 施工席 处置 "升件销——fix/aseat-nondecl@${TIP:0:9} 处置顺带提及支尖" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-nondecl T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=唤知 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then bad "处置非宣告形竟充回执"; else ok "处置非宣告形仍fail-closed"; fi

echo "== aseat 自审仍拒 =="
new_case
mk_branch "$T/o" fix/aseat-selfreview feat_as.txt as
TIP=$(tip_of "$T/o" fix/aseat-selfreview); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 施工席 处置 "完工回执——fix/aseat-selfreview@${TIP:0:9} 候审" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-selfreview T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=施工席 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then bad "复审席=作者席竟落"; else ok "复审席=作者席仍拒"; fi

echo "== aseat 回执行缺fail-closed =="
new_case
mk_branch "$T/o" fix/aseat-noreceipt feat_an.txt an
TIP=$(tip_of "$T/o" fix/aseat-noreceipt); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 复审席 复审过 "复审过 sha=$TIP fix/aseat-noreceipt 候审回执在案" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-noreceipt T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=唤知 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then bad "回执行缺竟落"; else ok "回执行缺aseat空仍fail-closed"; fi

# ═══ O-53394：支名边界负匹配——CJK 粘连认回执/ASCII 前缀延串仍拒 ═══
echo "== aseat CJK粘连支名认回执（O-53394）=="
new_case
mk_branch "$T/o" fix/aseat-cjk feat_acjk.txt acjk
TIP=$(tip_of "$T/o" fix/aseat-cjk); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
# 纯支名径（无 sha 旁路）——「支=fix/aseat-cjk已推」CJK「已」粘连支尾：
# 旧分隔符白名单「已」不在集永失配（53394 实证 fix/52778 rc3 永滞）；
# 负匹配形「已」非支名字符=边界成立。
printf '%s\t%s\t%s\t%s\n' 1 施工席 记事 "完工回执——支=fix/aseat-cjk已推 origin 候审" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-cjk T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=唤知 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then ok "CJK粘连支名认回执"; else bad "CJK粘连支名仍失配——53394病复"; fi

echo "== aseat 支名前缀延串仍拒（负锚）=="
new_case
mk_branch "$T/o" fix/aseat-pre feat_apre.txt apre
TIP=$(tip_of "$T/o" fix/aseat-pre); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
# 文本载更长支名 fix/aseat-prex（x=支名字符延串）——短支名不得
# 在前缀处误配（负匹配 charset 内字符=非边界，语义完整性保存）。
printf '%s\t%s\t%s\t%s\n' 1 施工席 记事 "完工回执——支=fix/aseat-prex已推 origin 候审" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-pre T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=唤知 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then bad "支名前缀延串竟误配"; else ok "支名前缀延串仍fail-closed"; fi

# ═══ O-38132：元行引契词不充回执/取行序首配/异形交付行不参选 ═══
echo "== aseat 元行引述契词不充回执 =="
new_case
mk_branch "$T/o" fix/aseat-meta feat_am.txt am
TIP=$(tip_of "$T/o" fix/aseat-meta); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
# #38132/#38213 实证形：诊断票/会话叙事引契词+支名在行中（>40 字符位）
printf '%s\t%s\t%s\t%s\n' 1 处置席 工单 "工单/landq-receipt-lexeme-gap: fix/aseat-meta land_queue 永跳——施工席#1回执用「交付@sha」非契词(候审回执|施工收口),review_ok作者席不可证rc3 fail-closed;戳鲜48min+复审过sha=${TIP:0:9}均在" >> "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 2 唤知 会话收口 "unit=o-cognition-1 第N轮:fix/aseat-meta契词缝诊——票landq-receipt-lexeme-gap P2立 用帧=无 自问=无 手感=landq-aseat:诊断票引契词+支名会被闸当作者回执(施工收口契词)" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-meta T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=唤知 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then bad "元行引契词竟充回执落成"; else ok "元行引述契词不充回执(aseat空fail-closed)"; fi

echo "== aseat 元行不夺真回执(首配胜) =="
new_case
mk_branch "$T/o" fix/aseat-meta2 feat_am2.txt am2
TIP=$(tip_of "$T/o" fix/aseat-meta2); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
# 真回执在前(首配)、元行在后——旧 DESC 序会被元行夺 aseat=唤知致自审误拒
printf '%s\t%s\t%s\t%s\n' 1 施工席 施工收口 "[施工收口:O-38132] @ sha=$TIP 支=fix/aseat-meta2 已推 origin" >> "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 2 唤知 会话收口 "unit=o-cognition-2 第N轮:fix/aseat-meta2契词缝复诊——施工收口契词票待裁 用帧=无" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-meta2 T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=唤知 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then ok "真回执首配胜——元行不夺aseat"; else bad "元行仍夺aseat致自审误拒"; fi

echo "== aseat 取行序取最早契词行 =="
new_case
mk_branch "$T/o" fix/aseat-first feat_af.txt af
TIP=$(tip_of "$T/o" fix/aseat-first); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
# 双回执异席：早=外席完工回执(首报工)，晚=施工席施工收口(补行)——
# 回执语义取最早→aseat=外席；复审席=外席=自审拒；复审席=唤知放行
printf '%s\t%s\t%s\t%s\n' 1 外席 完工回执 "完工回执 fix/aseat-first @ ${TIP:0:9}——首报工" >> "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 2 施工席 施工收口 "[施工收口:O-99999] @ sha=$TIP 支=fix/aseat-first 补行" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-first T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=外席 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then bad "复审席=最早作者席竟落(取行序未取最早)"; else ok "取最早契词行——复审席=外席自审拒"; fi
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-first T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=唤知 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then ok "复审席=唤知异席放行(aseat=外席)"; else bad "异席复审未放行"; fi

echo "== aseat 处置O票@sha形参选（O-38751翻案#38000）=="
new_case
mk_branch "$T/o" fix/aseat-nonlex feat_anl.txt anl
TIP=$(tip_of "$T/o" fix/aseat-nonlex); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
# #38000 曾锚「交付@sha非契词不充回执」——O-38751翻案：行首锚
# O-票…@hex=交付宣告形同格认（容错兜），fail-closed 只守非宣告形
printf '%s\t%s\t%s\t%s\n' 1 施工席 处置 "O-99999 venue面交付@${TIP:0:9}：①面A+面B 桩测绿戳在案。支fix/aseat-nonlex已推" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/aseat-nonlex T_TIP9="${TIP:0:9}" T_REVIEW_OK=1 T_REVIEW_SEAT=唤知 T_AUTHOR_SEAT=施工席
if landed "$T/o" "$TIP"; then ok "处置O票@sha形充回执(38751容错兜)"; else bad "宣告形处置回执仍拒——38751病复"; fi

# ═══ 依赖闸1：所依未合 → 跳支不落不烧账（工单#25800）═══
echo "== 依赖闸 依赖未合拒=="
new_case
(cd "$T/o" && git checkout -q -b fix/depmiss master \
  && mkdir -p migrations \
  && printf -- '-- depmiss 依赖未合拒例\n-- depends_on: fin_0999_ghost.sql\nSELECT 1;\n' > migrations/fin_0002_dep.sql \
  && git add -A && git commit -qm "wip depmiss" \
  && git push -qu origin fix/depmiss && git checkout -q master)
TIP=$(tip_of "$T/o" fix/depmiss); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then bad "依赖未合支竟落"; else ok "依赖未合不落"; fi
grep -q '落地败 支=' "$T/psql.log" && bad "依赖未合竟烧落地败账" || ok "依赖未合不占落地账"
grep -q "landq_starved.*fix/depmiss(依赖未合)" "$T/psql.log" && ok "依赖未合支入滞留集" || bad "依赖未合支静默滞留"

# ═══ 依赖闸2：同支自带 → 放落 ═══
echo "== 依赖闸 同支自带放=="
new_case
(cd "$T/o" && git checkout -q -b fix/depself master \
  && printf -- '-- depself 基迁\nSELECT 1;\n' > migrations/fin_0002_a.sql \
  && printf -- '-- depself 子迁\n-- depends_on: fin_0002_a.sql\nSELECT 1;\n' > migrations/fin_0003_b.sql \
  && git add -A && git commit -qm "wip depself" \
  && git push -qu origin fix/depself && git checkout -q master)
TIP=$(tip_of "$T/o" fix/depself); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then ok "同支自带依赖放落"; else bad "同支自带依赖未落"; fi

# ═══ 依赖闸3：所依已在 origin/master → 放落 ═══
echo "== 依赖闸 已合放=="
new_case
(cd "$T/o" && git checkout -q -b fix/depmerged master \
  && printf -- '-- depmerged 子迁\n-- depends_on: fin_0001_old.sql\nSELECT 1;\n' > migrations/fin_0002_new.sql \
  && git add -A && git commit -qm "wip depmerged" \
  && git push -qu origin fix/depmerged && git checkout -q master)
TIP=$(tip_of "$T/o" fix/depmerged); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then ok "已合依赖放落"; else bad "已合依赖未落"; fi

# ═══ 依赖闸4：迁移无声明 → 放落（渐进启用）═══
echo "== 依赖闸 无声明放=="
new_case
(cd "$T/o" && git checkout -q -b fix/deplain master \
  && printf -- '-- deplain 迁移\nSELECT 1;\n' > migrations/fin_0002_plain.sql \
  && git add -A && git commit -qm "wip deplain" \
  && git push -qu origin fix/deplain && git checkout -q master)
TIP=$(tip_of "$T/o" fix/deplain); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then ok "无声明迁移放落"; else bad "无声明迁移未落"; fi

# ═══ PATH 自足闸（工单#25880）：唤起面最小 PATH 无 go 径→land_queue 自补 ═══
echo "== PATH 自足闸 =="
new_case
(cd "$T/o" && git checkout -q -b fix/gopath master \
  && echo gopath >> f.txt && git add -A && git commit -qm "wip gopath" \
  && git push -qu origin fix/gopath && git checkout -q master \
  && echo master-moved > m2.txt && git add -A && git commit -qm "master 进位" \
  && git push -qu origin master)
# master 进位→合并树≠支尖树——快径跳不过，合并点 check_all 必走（桩记 go 探针）
TIP=$(tip_of "$T/o" fix/gopath); stamp "$T/o" "$TIP"
# env -i 最小集——模拟 transient systemd-run 径（无 /usr/local/go/bin、
# 无继承环境；go 真件在 /usr/local/go/bin 供自足环探得）
env -i PATH="$T/bin:/usr/bin:/bin" HOME="$HOME" \
  O_LAND_REPO="$T/o" O_LAND_DSN=stub O_LAND_PSQL="$T/bin/psql" \
  O_LAND_CHECK_ALL="bash $T/stub_check.sh" O_LAND_BOOTSTRAP=true \
  O_LAND_PUSH="git push" O_LAND_WT="$T/wt" O_LAND_LOCK="$T/lq.lock" \
  PSQL_LOG="$T/psql.log" GO_PROBE="$T/go.probe" T_REVIEW_OK=1 T_LANE=train \
  bash "$LQ" >/dev/null 2>&1
if [ -s "$T/go.probe" ] && landed "$T/o" "$TIP"; then
  ok "最小PATH唤起面go自足+支落地"
else
  bad "go自足败 probe=[$(cat "$T/go.probe" 2>/dev/null)]"
fi

# ═══ hunger拍壳 FIN_PG_DSN 接线（升件#97591 复证）：O_LAND_DSN 派生值须进 Go beat 环境 ═══
echo "== beat DSN 接线 =="
new_case
for beat in constarvebeat desklifebeat intakecapbeat disposalbeat; do
	mkdir -p "$T/o/tools/$beat"
	printf 'package main\nfunc main(){}\n' > "$T/o/tools/$beat/main.go"
done
cat > "$T/bin/go" <<EOF
#!/usr/bin/env bash
printf '%s|%s\n' "\${FIN_PG_DSN:-<empty>}" "\$*" >> "$T/go-calls.log"
exit 0
EOF
chmod +x "$T/bin/go"
: > "$T/go-calls.log"
run_lq FIN_PG_DSN=
for beat in constarvebeat desklifebeat intakecapbeat disposalbeat; do
	grep -q "^stub|run ./tools/$beat\$" "$T/go-calls.log" \
		&& ok "${beat}继承O_LAND_DSN有效值" || bad "${beat}环境缺DSN: $(cat "$T/go-calls.log" 2>/dev/null)"
done
rm -f "$T/bin/go"

# ═══ 滞留支可见化（业主令2026-11-21断链根修）：缺戳/缺复审支→landq_starved升件 ═══
echo "== 滞留升件 =="
new_case
mk_branch "$T/o" fix/stranded feat_st2.txt st2
run_lq T_REVIEW_OK=1
grep -q "landq_starved.*fix/stranded" "$T/psql.log" && ok "缺戳滞留支升件名支在案" || bad "滞留支无升件"
# 节流：20h内同scope已有升件覆盖同集→不再发（桩回最近升件note+龄）
run_lq T_REVIEW_OK=1 T_STARVED_NOTE='landq_starved fix/stranded' T_STARVED_AGE=60
[ "$(grep -c '未并支滞留' "$T/psql.log")" -eq 1 ] && ok "节流20h内不复发" || bad "节流失效复发"

# ═══ 在飞三形剔滞留（工单#58214）：候审回执/认领在办/链上续建零火；真滞照火 ═══
echo "== 在飞三形剔 =="
# 形①候审新推支：完工回执<6h→剔
new_case
mk_branch "$T/o" fix/51001-inflight-rcpt if1.txt if1
run_lq T_REVIEW_OK=1 T_INFL_RCPT6="fix/51001-inflight-rcpt" T_INFL_RCPTALL="fix/51001-inflight-rcpt"
# 形②票在施工链：认领<24h∧零回执→剔
new_case
mk_branch "$T/o" fix/51002-inflight-claim if2.txt if2
run_lq T_REVIEW_OK=1 T_INFL_CLAIM_TIDS="51002"
grep -q "landq_starved.*fix/51002-inflight-claim" "$T/psql.log" && bad "形②施工链支误升" || ok "形②认领在办支零火"
# 形②反例：认领<24h但有完工回执（任意龄）→不剔（已完工归复审道）——桩面
# rcpt6=0（回执>6h陈）rcptall=1 claim=1：支应照升（回执陈+复审缺=真滞）
new_case
mk_branch "$T/o" fix/51003-stale-rcpt if3.txt if3
run_lq T_REVIEW_OK=1 T_INFL_CLAIM_TIDS="51003" T_INFL_RCPTALL="fix/51003-stale-rcpt"
grep -q "landq_starved.*fix/51003-stale-rcpt" "$T/psql.log" && ok "形②反例陈回执支照升" || bad "形②反例误剔"
# 形③链上续建支：B 支尖含 A 未并支 commit→B 剔 A 照升
new_case
mk_branch "$T/o" fix/51004-chain-base cb.txt cb
(cd "$T/o" && git checkout -q -b fix/51005-chain-next "origin/fix/51004-chain-base"   && echo x > cn.txt && git add -A && git commit -qm chain   && git push -qu origin fix/51005-chain-next && git checkout -q master)
run_lq T_REVIEW_OK=1
grep -q "landq_starved.*fix/51005-chain-next" "$T/psql.log" && bad "形③链上支误升" || ok "形③链上续建支零火"
grep -q "landq_starved.*fix/51004-chain-base" "$T/psql.log" && ok "形③基支照升留信号" || bad "形③基支误剔"
# 对照真滞：零认领零回执零复审>6h 照火（既有 fix/stranded 案同义——本段零桩覆写验证默认径不溃）
new_case
mk_branch "$T/o" fix/51006-true-stranded ts.txt ts
run_lq T_REVIEW_OK=1
grep -q "landq_starved.*fix/51006-true-stranded" "$T/psql.log" && ok "对照真滞支照火" || bad "真滞支静默=剔件过杀"

# ═══ 补扫：扫描面外支（无前缀推远端/仅本地未推）→ 同入滞留集 ═══
echo "== 面外支补扫 =="
new_case
mk_branch "$T/o" plainbranch pb.txt pb          # 无名单前缀但已推 origin
(cd "$T/o" && git checkout -q -b localonly master \
  && echo x > lo.txt && git add -A && git commit -qm wip \
  && git checkout -q master)                     # 仅本地未推
mk_branch "$T/o" fix/stranded2 st2.txt st2       # 名单内缺戳对照
run_lq T_REVIEW_OK=1
grep -q "landq_starved.*plainbranch(面外)" "$T/psql.log" && ok "无前缀远端支入滞留集" || bad "无前缀支漏报"
grep -q "landq_starved.*localonly(面外)" "$T/psql.log" && ok "仅本地支入滞留集" || bad "仅本地支漏报"
grep -q "landq_starved.*fix/stranded2" "$T/psql.log" && ok "名单内缺戳仍入集" || bad "名单内滞留丢"
grep -q "fix/stranded2(面外)" "$T/psql.log" && bad "候选跳支重列面外" || ok "候选跳支不重列面外"

# ═══ 同名远端已并/本地陈壳（工单#59416）：origin 判定优先，陈壳零 faceout ═══
echo "== 同名远端已并本地陈壳 =="
new_case
# 本地先产一版废弃尖（不推）；随后同名支重做出最终尖推 origin 并合入
# master，最后把本地支拨回废弃尖——仿真生产陈壳：local≠origin 且 local
# 未并，而 origin tip 已上岸。扫描语义须认 origin 为落地真态，陈壳不复活。
(cd "$T/o" && git checkout -q -b fix/stalelocal master \
  && echo abandoned > stalelocal-abandoned.txt && git add -A && git commit -qm "abandoned local tip")
STALE_SHELL=$(git -C "$T/o" rev-parse fix/stalelocal)
(cd "$T/o" && git reset --hard -q master \
  && echo final > stalelocal-final.txt && git add -A && git commit -qm "final remote tip" \
  && git push -qu origin fix/stalelocal && git checkout -q master)
FINAL_TIP=$(tip_of "$T/o" origin/fix/stalelocal)
git -C "$T/o" branch -f fix/stalelocal "$STALE_SHELL" >/dev/null
(cd "$T/o" && git merge -q --no-ff origin/fix/stalelocal -m "land stalelocal fixture" \
  && git push -qu origin master)
git -C "$T/o" merge-base --is-ancestor "$FINAL_TIP" origin/master \
  || bad "夹具origin尖未并入master"
run_lq T_REVIEW_OK=1
grep -q "landq_starved.*fix/stalelocal" "$T/psql.log" \
  && bad "origin已并同名本地陈壳复活faceout" || ok "origin已并同名本地陈壳零faceout"

# ═══ 补扫边界：在办支剔集/超窗前缀支/支名注入转义 ═══
echo "== 补扫边界 =="
new_case
(cd "$T/o" && git checkout -q -b wtactive master \
  && echo x > wa.txt && git add -A && git commit -qm wip \
  && git checkout -q master && git worktree add -q "$T/wtactive_wt" wtactive) # 工树在办支=非滞留
(cd "$T/o" && git checkout -q -b fix/oldbranch master \
  && echo x > ob.txt && git add -A \
  && GIT_COMMITTER_DATE='2020-01-01T00:00:00Z' git commit -qm wip --date='2020-01-01T00:00:00Z' \
  && git push -qu origin fix/oldbranch && git checkout -q master)              # 名单内但尖超7d窗
mk_branch "$T/o" "fix/ev'il" evil.txt ev                                       # 支名带单引号=注入面
run_lq T_REVIEW_OK=1
grep -q "landq_starved.*wtactive" "$T/psql.log" && bad "在办支误标滞留" || ok "在办支不入滞留集"
grep -q "landq_starved.*fix/oldbranch(面外)" "$T/psql.log" && ok "超窗前缀支入面外" || bad "超窗支漏报"
grep -q "fix/ev''il" "$T/psql.log" && ok "支名单引号sqlq转义" || bad "支名注入裸拼"
rm -rf "$T/wtactive_wt"; git -C "$T/o" worktree prune 2>/dev/null

# ═══ 返修中支剔滞留（工单#53981）：打回+后随认领<6h→剔/对照照报 ═══
echo "== 返修剔滞留 =="
new_case
mk_branch "$T/o" fix/53707-transit-redesign-r2 rw.txt rw   # 票号在 T_REWORK_TIDS→返修中剔
mk_branch "$T/o" fix/53708-other-rework rw2.txt rw2        # 票号不在名单→滞留照报
mk_branch "$T/o" fix/stranded-noticket st3.txt st3         # 无票号前缀→永不剔保守向
run_lq T_REVIEW_OK=1 T_REWORK_TIDS="53707"
grep -q "landq_starved[^']*53707-transit" "$T/psql.log" && bad "返修中支误升滞留" || ok "返修中支剔滞留（打回+认领<6h）"
grep -q "landq_starved.*fix/53708-other-rework" "$T/psql.log" && ok "无打回/认领票支滞留照报" || bad "非返修支被误剔"
grep -q "landq_starved.*fix/stranded-noticket" "$T/psql.log" && ok "无票号支滞留照报（保守向）" || bad "无票号支被误剔"
grep -q "返修中" "$T/psql.log" 2>/dev/null; grep -q "剔 fix/53707" /dev/null 2>/dev/null; true

# ═══ canon/* 收入名单:docs-only 免复审即自落（会话自然命名零改面） ═══
echo "== canon 支自落 =="
new_case
(cd "$T/o" && git checkout -q -b canon/kb-entry master \
  && mkdir -p docs && echo kb > docs/kb.md && git add -A && git commit -qm "canon entry" \
  && git push -qu origin canon/kb-entry && git checkout -q master)
TIP=$(tip_of "$T/o" canon/kb-entry); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=0
if landed "$T/o" "$TIP"; then ok "canon支docs-only无复审行自落"; else bad "canon支未落"; fi

# ═══ 滞留不误报：三件齐支不入滞留集 ═══
new_case
mk_branch "$T/o" fix/landable feat_l.txt l
TIP=$(tip_of "$T/o" fix/landable); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=1
grep -q "landq_starved.*fix/landable" "$T/psql.log" && bad "可落支误入滞留集" || ok "可落支不入滞留集"

# ═══ 列车①：3 支齐→一列一次验一次推（工单O-32267 spec①）═══
echo "== 列车 三支齐一次落 =="
new_case
# 显式 committerdate 保列序确定性：ta<tb<tc
mk_branch_d() { # $1=repo $2=支名 $3=文件名 $4=内容 $5=ISO日期
  (cd "$1" && git checkout -q -b "$2" master \
    && echo "$4" > "$3" && git add -A \
    && GIT_COMMITTER_DATE="$5" git commit -qm "wip $2" --date="$5" \
    && git push -qu origin "$2" && git checkout -q master)
}
mk_branch_d "$T/o" fix/ta ta.txt ta-content "$(date -u -d '3 hours ago' +%Y-%m-%dT%H:%M:%SZ)"
mk_branch_d "$T/o" fix/tb tb.txt tb-content "$(date -u -d '2 hours ago' +%Y-%m-%dT%H:%M:%SZ)"
mk_branch_d "$T/o" fix/tc tc.txt tc-content "$(date -u -d '1 hour ago' +%Y-%m-%dT%H:%M:%SZ)"
TIPA=$(tip_of "$T/o" fix/ta); TIPB=$(tip_of "$T/o" fix/tb); TIPC=$(tip_of "$T/o" fix/tc)
stamp "$T/o" "$TIPA"; stamp "$T/o" "$TIPB"; stamp "$T/o" "$TIPC"
cat > "$T/count_push.sh" <<'EOF'
#!/usr/bin/env bash
echo push >> "${PUSH_COUNT_FILE:-/dev/null}" # tolerate: 计数面写败不翻测判
exec git "$@"
EOF
chmod +x "$T/count_push.sh"
rm -f "$T/check.count" "$T/push.count"
run_lq T_REVIEW_OK=1 CHECK_COUNT_FILE="$T/check.count" PUSH_COUNT_FILE="$T/push.count" O_LAND_PUSH="bash $T/count_push.sh push"
if landed "$T/o" "$TIPA" && landed "$T/o" "$TIPB" && landed "$T/o" "$TIPC"; then ok "列车三支全落"; else bad "列车三支未全落"; fi
[ "$(grep -c . "$T/check.count" 2>/dev/null || echo 0)" -eq 1 ] && ok "列车合并点验一次" || bad "列车验次数=$(cat "$T/check.count" 2>/dev/null | wc -l)"
[ "$(grep -c . "$T/push.count" 2>/dev/null || echo 0)" -eq 1 ] && ok "列车推送一次" || bad "列车推送次数>1"
[ "$(grep -c '落成 支=' "$T/psql.log")" -eq 3 ] && ok "列车三支落成行逐支在账" || bad "列车落成行数=$(grep -c '落成 支=' "$T/psql.log")"

# ═══ 列车②：中支冲突→剔除续列（工单O-32267 spec②）═══
echo "== 列车 中支冲突剔除续列 =="
new_case
# ta/tb 同改 f.txt 异内容（互不相让）；tc 独占文件——tb 对 origin/master
# 预检净合（master 未动）入列，合并时撞 ta 已合内容=列内互冲剔除
mk_branch_d "$T/o" fix/ta f.txt ta-side "$(date -u -d '3 hours ago' +%Y-%m-%dT%H:%M:%SZ)"
mk_branch_d "$T/o" fix/tb f.txt tb-side "$(date -u -d '2 hours ago' +%Y-%m-%dT%H:%M:%SZ)"
mk_branch_d "$T/o" fix/tc tc2.txt tc2-content "$(date -u -d '1 hour ago' +%Y-%m-%dT%H:%M:%SZ)"
TIPA=$(tip_of "$T/o" fix/ta); TIPB=$(tip_of "$T/o" fix/tb); TIPC=$(tip_of "$T/o" fix/tc)
stamp "$T/o" "$TIPA"; stamp "$T/o" "$TIPB"; stamp "$T/o" "$TIPC"
rm -f "$T/check.count" "$T/push.count"
run_lq T_REVIEW_OK=1 CHECK_COUNT_FILE="$T/check.count" PUSH_COUNT_FILE="$T/push.count" O_LAND_PUSH="bash $T/count_push.sh push"
if landed "$T/o" "$TIPA" && landed "$T/o" "$TIPC" && ! landed "$T/o" "$TIPB"; then ok "冲突支剔除余支续列"; else bad "剔除续列判错 ta=$(landed "$T/o" "$TIPA" && echo 1) tb=$(landed "$T/o" "$TIPB" && echo 1) tc=$(landed "$T/o" "$TIPC" && echo 1)"; fi
grep -q 'landq_merge_conflict.*fix/tb\|landq_merge_conflict_fix_tb' "$T/psql.log" && ok "冲突支升件在案" || bad "冲突支无升件"
grep -q '落地败 支=fix/tb' "$T/psql.log" && ok "冲突支落地败行在账" || bad "冲突支无落地败行"
[ "$(grep -c . "$T/check.count" 2>/dev/null || echo 0)" -eq 1 ] && ok "剔后列车仍一次验" || bad "剔后验次数异常"

# ═══ 列车③：全冲突→全剔升件（工单O-32267 spec③）═══
echo "== 列车 全冲突全剔 =="
new_case
# 两支均改 f.txt；master 侧亦改 f.txt 并推——两支对新 origin/master
# 预检皆冲突=扫描期全剔（合并时全剔需竞动注入，首支对净合基线必合
# 故全剔实径=预检径——同 landq_merge_conflict 升件面）
mk_branch_d "$T/o" fix/ca f.txt ca-side "$(date -u -d '3 hours ago' +%Y-%m-%dT%H:%M:%SZ)"
mk_branch_d "$T/o" fix/cb f.txt cb-side "$(date -u -d '2 hours ago' +%Y-%m-%dT%H:%M:%SZ)"
TIPCA=$(tip_of "$T/o" fix/ca); TIPCB=$(tip_of "$T/o" fix/cb)
stamp "$T/o" "$TIPCA"; stamp "$T/o" "$TIPCB"
echo master-moved > "$T/o/f.txt"
git -C "$T/o" add f.txt && git -C "$T/o" commit -qm "master move" && git -C "$T/o" push -qu origin master
rm -f "$T/check.count" "$T/push.count"
run_lq T_REVIEW_OK=1 CHECK_COUNT_FILE="$T/check.count" PUSH_COUNT_FILE="$T/push.count" O_LAND_PUSH="bash $T/count_push.sh push"
if ! landed "$T/o" "$TIPCA" && ! landed "$T/o" "$TIPCB"; then ok "全冲突支皆不落"; else bad "全冲突支竟落"; fi
[ "$(grep -c 'landq_merge_conflict' "$T/psql.log")" -ge 2 ] && ok "全冲突支逐支升件" || bad "全冲突升件数不足"
[ ! -s "$T/check.count" ] && [ ! -s "$T/push.count" ] && ok "全剔零验零推" || bad "全剔仍验/推"
[ "$(grep -c '落成 支=' "$T/psql.log")" -eq 0 ] && ok "全剔零落成行" || bad "全剔有落成行"

# ═══ 列车④：单支→退化为现行一支一落（工单O-32267 spec④=既有全例同径）═══

# ═══ 落成自动销票细胞（工单O-33182）：三源提号→desk∧回执双闸→落地件销行 ═══
echo "== 落成自动销票 =="
new_case
mk_branch_msg() { # $1=repo $2=支名 $3=文件名 $4=提交题（载票号面）
  (cd "$1" && git checkout -q -b "$2" master \
    && echo x > "$3" && git add -A && git commit -qm "$4" \
    && git push -qu origin "$2" && git checkout -q master)
}
# 案①commit面双源 O-N+工单#N / 案②支名面嵌号 / 案③四拒形(无回执·已销·挂起·裁定) / 案④跨支同号去重
mk_branch_msg "$T/o" fix/closereceipt feat_cr.txt "wip 工单O-88001 与 工单#88002 双源"
mk_branch_msg "$T/o" fix/O-88003-named feat_cn.txt "wip 支名嵌号"
mk_branch_msg "$T/o" fix/closereject feat_cj.txt "wip refs O-88004 O-88005 O-88006 O-88007"
mk_branch_msg "$T/o" fix/closededup feat_cd.txt "wip 重复 O-88001"
for b in fix/closereceipt fix/O-88003-named fix/closereject fix/closededup; do
  _t=$(tip_of "$T/o" "$b"); stamp "$T/o" "$_t"
done
: > "$T/desk_rows.tsv"
printf '88001\tf\tf\tf\tt\n88002\tf\tf\tf\tt\n88003\tf\tf\tf\tt\n88004\tf\tf\tf\tf\n88005\tt\tf\tf\tt\n88006\tf\tt\tf\tt\n88007\tf\tf\tt\tt\n' >> "$T/desk_rows.tsv"
rm -f "$T/psql.log"
run_lq T_REVIEW_OK=1 T_DESK_ROWS="$T/desk_rows.tsv"
[ "$(grep -c "工单#88001 销" "$T/psql.log")" -eq 1 ] && ok "O-N源销行且跨支去重一行" || bad "88001销行数=$(grep -c '工单#88001 销' "$T/psql.log")"
[ "$(grep -c "工单#88002 销" "$T/psql.log")" -eq 1 ] && ok "工单#N源销行" || bad "88002销行数=$(grep -c '工单#88002 销' "$T/psql.log")"
[ "$(grep -c "工单#88003 销" "$T/psql.log")" -eq 1 ] && ok "支名面嵌号销行" || bad "88003销行数=$(grep -c '工单#88003 销' "$T/psql.log")"
_rej=1
for badt in 88004 88005 88006 88007; do
  [ "$(grep -c "工单#$badt 销" "$T/psql.log")" -eq 0 ] || { bad "拒形票$badt竟销"; _rej=0; }
done
[ "$_rej" = 1 ] && ok "无回执/已销/挂起/裁定四拒形零销行"
[ "$(grep -c "VALUES('落地件','处置','工单'" "$T/psql.log")" -eq 3 ] && ok "销行seat=落地件/event=处置/ticket=工单三列形" || bad "销行列形数=$(grep -c "落地件','处置','工单'" "$T/psql.log")"
grep -q "销——落成自动销 支=fix/closereceipt merge=" "$T/psql.log" && ok "销行note形=工单#N销——落成自动销" || bad "销行note形不符"
grep -q "落成自动销 支=" "$T/psql.log" && ok "落成自动销簿记行在账" || bad "无自动销簿记行"

# ═══ 销行被拒（工单O-33705 spec④）：DID 成功才追加+写败落升件+csv 不含败 tid ═══
echo "== 销行被拒不吞 =="
new_case
mk_branch_msg "$T/o" fix/autoclose-reject feat_ar.txt "wip 工单#9101 与 工单#9102 双票"
TIP=$(tip_of "$T/o" fix/autoclose-reject); stamp "$T/o" "$TIP"
: > "$T/desk_rows.tsv"
printf '9101\tf\tf\tf\tt\n9102\tf\tf\tf\tt\n' >> "$T/desk_rows.tsv"
rm -f "$T/psql.log"
run_lq T_REVIEW_OK=1 T_DESK_ROWS="$T/desk_rows.tsv" T_CLOSE_REJECT_TIDS=9102
# 两票销行 INSERT 均尝试（账面可见）
[ "$(grep -c "工单#9101 销" "$T/psql.log")" -eq 1 ] && [ "$(grep -c "工单#9102 销" "$T/psql.log")" -eq 1 ] \
	&& ok "双票销行均尝试在账" || bad "销行尝试缺: $(grep -c '工单#91' "$T/psql.log")"
# 汇总 csv 只含真销成 tid——9101 在、9102 不在
_sumcsv=$(grep '落成自动销 支=' "$T/psql.log" | grep -oE '票=[0-9,]+' | head -1)
case "$_sumcsv" in
	*9101*) ok "汇总csv含真销成9101" ;;
	*) bad "汇总csv缺9101: $_sumcsv" ;;
esac
case "$_sumcsv" in
	*9102*) bad "汇总csv混入写败9102: $_sumcsv" ;;
	*) ok "汇总csv不含写败9102" ;;
esac
# 写败 tid 落升件（ops_esc 函件径）
grep -q 'ops_esc' "$T/psql.log" && grep -q '落成自动销写败 tid=9102' "$T/psql.log" \
	&& grep -q 'landq_autoclose' "$T/psql.log" \
	&& ok "写败tid落升件(ops_esc landq_autoclose)" || bad "写败tid无升件"
# 反向对照：全放行时 csv 双票俱在（DID 追加语义不破坏正径）
new_case
mk_branch_msg "$T/o" fix/autoclose-ok feat_ao.txt "wip 工单#9201 与 工单#9202"
TIP=$(tip_of "$T/o" fix/autoclose-ok); stamp "$T/o" "$TIP"
: > "$T/desk_rows.tsv"
printf '9201\tf\tf\tf\tt\n9202\tf\tf\tf\tt\n' >> "$T/desk_rows.tsv"
rm -f "$T/psql.log"
run_lq T_REVIEW_OK=1 T_DESK_ROWS="$T/desk_rows.tsv"
_sumcsv2=$(grep '落成自动销 支=' "$T/psql.log" | grep -oE '票=[0-9,]+' | head -1)
case "$_sumcsv2" in *9201*9202*|*9202*9201*) ok "全放行csv双票俱在" ;; *) bad "全放行csv异常: $_sumcsv2" ;; esac
! grep -q 'ops_esc' "$T/psql.log" && ok "全放行零升件" || bad "全放行竟升件"

# ═══ O-99590：o前缀支名+ticket_no双键+NULL closed 可见 ═══
echo "== 落成自动销 O-99590 双键/ticket_no/NULLclosed =="
new_case
# 案A：支名 fix/o99001-alpha（o前缀无横杠——旧提取失明族）→提取号
#   99001→desk 行 id=89301 tno=99001（O代票 id≠O号）→销行须写
#   工单#89301（d.id 域）非 99001。
# 案B：commit 面 O-99002 → desk 行 id=89302 tno=99002 同上。
# 案C：closed=NULL（NULL 态——旧视图 NULL 票裸 NOT closed 失明族；
#   TSV 空字段经 IFS=tab 坍缩不可表 NULL，桩以 NULL 字面量建模=非t即未销）
#   → IS NOT TRUE 语义下照销（支 fix/o99003-nc 提 99003）。
# 案D：tno 不命中负例——支名 o99004 提 99004，desk 行 id=89304
#   tno=88888（别票 O 号）→零销行。
mk_branch_msg "$T/o" fix/o99001-alpha feat_oa.txt "wip o前缀支名票"
mk_branch_msg "$T/o" fix/otno-commit feat_ob.txt "wip refs O-99002 收口"
mk_branch_msg "$T/o" fix/o99003-nc feat_oc.txt "wip refs O-99003"
mk_branch_msg "$T/o" fix/o99004-mismatch feat_od.txt "wip o前缀异号"
for b in fix/o99001-alpha fix/otno-commit fix/o99003-nc fix/o99004-mismatch; do
  _t=$(tip_of "$T/o" "$b"); stamp "$T/o" "$_t"
done
: > "$T/desk_rows.tsv"
printf '89301\tf\tf\tf\tt\t99001\n89302\tf\tf\tf\tt\t99002\n89303\tNULL\tf\tf\tt\t99003\n89304\tf\tf\tf\tt\t88888\n' >> "$T/desk_rows.tsv"
rm -f "$T/psql.log"
run_lq T_REVIEW_OK=1 T_DESK_ROWS="$T/desk_rows.tsv"
[ "$(grep -c "工单#89301 销" "$T/psql.log")" -eq 1 ] && ok "o前缀支名→ticket_no命中→销行写d.id=89301" || bad "89301销行数=$(grep -c '工单#89301 销' "$T/psql.log")"
[ "$(grep -c "工单#89302 销" "$T/psql.log")" -eq 1 ] && ok "O-N commit面→ticket_no命中→销行写d.id=89302" || bad "89302销行数=$(grep -c '工单#89302 销' "$T/psql.log")"
[ "$(grep -c "工单#89303 销" "$T/psql.log")" -eq 1 ] && ok "closed=NULL票照销(空closed=未销)" || bad "89303销行数=$(grep -c '工单#89303 销' "$T/psql.log")"
[ "$(grep -c "工单#89304 销" "$T/psql.log")" -eq 0 ] && [ "$(grep -c "工单#99004 销" "$T/psql.log")" -eq 0 ] && ok "tno异号零销行(双键不误配)" || bad "89304/99004竟销"
! grep -q "工单#99001 销\|工单#99002 销\|工单#99003 销" "$T/psql.log" && ok "销行不写O号域(只写d.id)" || bad "销行误写O号"

# ═══ 正例3：迁移重号自动修（工单#43867②）═══
# 夹具仓 master 已有 fin_0001_old.sql——支带入 fin_0001_new.sql 同链
# 同号（git 净合掩不住的语义撞）+ fin_0003_user.sql depends_on 引用。
# 期望：落成且撞号件 amend 重编 fin_0002_new.sql、引用件引修新名。
echo "== 正例 迁移重号自动修=="
new_case
(cd "$T/o" && git checkout -q -b fix/migdup master \
  && printf -- '-- 夹具迁移（重号支带入）\nSELECT 1;\n' > migrations/fin_0001_new.sql \
  && printf -- '-- depends_on: fin_0001_new.sql\nSELECT 2;\n' > migrations/fin_0003_user.sql \
  && git add -A && git commit -qm "wip migdup" \
  && git push -qu origin fix/migdup && git checkout -q master)
TIP=$(tip_of "$T/o" fix/migdup); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then ok "重号支落成"; else bad "重号支未落"; fi
git -C "$T/o" fetch -q origin
_migs=$(git -C "$T/o" ls-tree --name-only origin/master migrations/)
printf '%s\n' "$_migs" | grep -q 'fin_0002_new.sql' \
  && ok "撞号件重编 fin_0002_new.sql 在 master" || bad "重号未修: $_migs"
printf '%s\n' "$_migs" | grep -q 'fin_0001_new.sql' \
  && bad "旧名残留" || ok "旧名已迁"
git -C "$T/o" show "origin/master:migrations/fin_0003_user.sql" 2>/dev/null \
  | grep -q 'depends_on: fin_0002_new.sql' \
  && ok "depends_on 引修到新名" || bad "depends_on 引修缺"
grep -q '落地重号修' "$T/psql.log" && ok "重号修事实行在账" || bad "无重号修事实行"

# ═══ O-51979：列车级落地败行 tips=全sha+check_all红digest+同尖冷却咬合 ═══
echo "== 列车合并点check_all红=tips全sha+digest =="
new_case
mk_branch "$T/o" fix/checkfail feat_cf.txt cf-content
TIP=$(tip_of "$T/o" fix/checkfail); stamp "$T/o" "$TIP"
# master 进位→合并树≠支尖树→走合并点全验径（快径跳不过）
echo master-moved > "$T/o/m2.txt"
git -C "$T/o" add m2.txt && git -C "$T/o" commit -qm "master 进位" \
  && git -C "$T/o" push -qu origin master
# 红桩：关键失败行+末两行——digest 首因可读断言面
cat > "$T/stub_check_red.sh" <<'EOF'
#!/usr/bin/env bash
echo "preable noise line"
# ❌ 恰落第 220 字符（前缀16+padding203=219）——字节截会留半个 UTF-8
# 序列，字符截须保完整 emoji；回归 digest 非法 UTF-8 防 PG 整句拒插。
pad=$(printf '%203s' '' | tr ' ' a)
echo "FAIL[stub-gate] ${pad}❌multibyte-boundary"
echo "tail-line-one"
echo "tail-line-two"
exit 1
EOF
chmod +x "$T/stub_check_red.sh"
rm -f "$T/psql.log" "$T/check.count"
run_lq T_REVIEW_OK=1 CHECK_COUNT_FILE="$T/check.count" O_LAND_CHECK_ALL="bash $T/stub_check_red.sh"
if landed "$T/o" "$TIP"; then bad "check_all红支竟落"; else ok "check_all红不落"; fi
# 落地败行：tips=须载 40 位全 sha（recent_fail 冷却 note~'$tip' 咬合面）
grep -q "落地败 列车1支 tips=$TIP " "$T/psql.log" \
  && ok "落地败行tips=40位全sha" || bad "落地败行缺全sha: $(grep '落地败' "$T/psql.log" | head -1)"
grep -q 'digest=首败=\[FAIL\[stub-gate\] ' "$T/psql.log" \
  && ok "digest首败关键行可读" || bad "digest缺首败: $(grep 'digest=' "$T/psql.log" | head -1)"
grep -q 'digest=首败=.*❌' "$T/psql.log" \
  && ok "digest字符界截保完整多字节" || bad "digest多字节被截断: $(grep 'digest=' "$T/psql.log" | head -1)"
grep 'digest=' "$T/psql.log" | iconv -f UTF-8 -t UTF-8 >/dev/null 2>&1 \
  && ok "digest UTF-8 合法可入PG" || bad "digest UTF-8 非法(PG将拒插)"
grep -q '尾=.*tail-line-one.*tail-line-two\|尾=.*tail-line-two' "$T/psql.log" \
  && ok "digest末行在账" || bad "digest缺尾行"
grep -q 'landq_merge_red' "$T/psql.log" && ok "合红升件在案" || bad "合红无升件"
# 同尖冷却：二跑 recent_fail 命中→跳支不新烧落地败行不重验
# （计数只取事实行形「落地败 列车/支」——recent_fail SELECT 字面量不计）
_n1=$(grep -cE '落地败 (列车|支)' "$T/psql.log")
rm -f "$T/check.count"
run_lq T_REVIEW_OK=1 T_FAILROW=1 CHECK_COUNT_FILE="$T/check.count" O_LAND_CHECK_ALL="bash $T/stub_check_red.sh"
_n2=$(grep -cE '落地败 (列车|支)' "$T/psql.log")
[ "$_n2" -eq "$_n1" ] && ok "同尖24h败冷却跳支(败行数不变 $_n1)" \
  || bad "冷却失效新增落地败行 $_n1→$_n2"
[ ! -s "$T/check.count" ] && ok "冷却跳支零重验" || bad "冷却跳支仍跑check_all"

# ═══ O-60820：合并点异常亡——无闸判红行首击暂缓不烧冷却/二连升件 ═══
echo "== 合并点check_all异常亡判据 =="
new_case
mk_branch "$T/o" fix/abndeath feat_ab.txt ab-content
TIP=$(tip_of "$T/o" fix/abndeath); stamp "$T/o" "$TIP"
echo master-moved2 > "$T/o/m3.txt"
git -C "$T/o" add m3.txt && git -C "$T/o" commit -qm "master 进位2" \
  && git -C "$T/o" push -qu origin master
# 异常亡桩：rc1 但零闸判红行（模拟进程被杀——尾行=正常OK件非❌/FAIL）
cat > "$T/stub_check_abn.sh" <<'EOF'
#!/usr/bin/env bash
echo "── go build"
echo "OK[some-gate] 四列全绿"
exit 1
EOF
chmod +x "$T/stub_check_abn.sh"
rm -f "$T/psql.log" "$T/check.count"
run_lq T_REVIEW_OK=1 CHECK_COUNT_FILE="$T/check.count" O_LAND_CHECK_ALL="bash $T/stub_check_abn.sh"
if landed "$T/o" "$TIP"; then bad "异常亡支竟落"; else ok "异常亡不落"; fi
grep -q '落地暂缓.*check_all异常亡' "$T/psql.log" \
  && ok "异常亡首击落地暂缓行" || bad "异常亡无暂缓行: $(grep '落地' "$T/psql.log" | tail -3)"
grep -q '落地败 列车' "$T/psql.log" && bad "异常亡首击竟烧落地败(冷却误咬)" \
  || ok "异常亡首击不烧落地败冷却"
grep -q 'landq_merge_red' "$T/psql.log" && bad "异常亡首击竟升件" \
  || ok "异常亡首击不升件"
# 二连异常亡（同尖24h内）→落地败+升件照旧（疑支闸件病 fail-closed）
run_lq T_REVIEW_OK=1 T_ABN_COUNT=1 CHECK_COUNT_FILE="$T/check.count" O_LAND_CHECK_ALL="bash $T/stub_check_abn.sh"
grep -q '落地败 列车' "$T/psql.log" && ok "二连异常亡落地败行" || bad "二连异常亡无落地败"
grep -q 'landq_merge_red' "$T/psql.log" && ok "二连异常亡升件在案" || bad "二连异常亡无升件"

# ═══ O-54606：戳龄冻结——入列快照豁免陈戳（排队不计龄）+快径须鲜戳 ═══
echo "== 入列快照 戳龄冻结 =="
new_case
mk_branch "$T/o" fix/queued feat_q.txt q-content
TIP=$(tip_of "$T/o" fix/queued); stamp "$T/o" "$TIP" "3 days ago"
# 案①>48h陈戳无入列行→仍拒（快照缺席=从未三件齐入队，龄冻结不生效）
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then bad "陈戳无入列竟落"; else ok "陈戳无入列不落"; fi
# 案②陈戳+入列行在案→放行落成；合并树≡尖树但戳陈→退合并点全验不走快径
rm -f "$T/check.count"
run_lq T_REVIEW_OK=1 T_ADMIT_SHAS="$TIP" CHECK_COUNT_FILE="$T/check.count"
if landed "$T/o" "$TIP"; then ok "入列快照陈戳放行落成"; else bad "入列快照陈戳未落"; fi
[ "$(grep -c . "$T/check.count" 2>/dev/null || echo 0)" -eq 1 ] \
	&& ok "陈戳支退合并点全验(快径拒)" || bad "陈戳支竟走快径验数=$(cat "$T/check.count" 2>/dev/null | wc -l)"
grep -q "列车入列 支=fix/queued 尖=$TIP" "$T/psql.log" \
	&& ok "入列快照行落账" || bad "入列快照行缺"
# 案③对照：鲜戳支合并树≡尖树仍走快径零验（快径不回归）
new_case
mk_branch "$T/o" fix/freshq feat_fq.txt fq-content
TIPF=$(tip_of "$T/o" fix/freshq); stamp "$T/o" "$TIPF"
rm -f "$T/check.count"
run_lq T_REVIEW_OK=1 CHECK_COUNT_FILE="$T/check.count"
if landed "$T/o" "$TIPF"; then ok "鲜戳支落成"; else bad "鲜戳支未落"; fi
[ ! -s "$T/check.count" ] && ok "鲜戳快径零验不回归" || bad "鲜戳支竟跑合并点验"

# ═══ O-68300 件B：复审独立性锚=施工收口行席（同席拒/异席放/应急授权放）═══
echo "== 件B 复审独立性锚 =="
# 案①同席拒：aseat=外席(完工回执) cseat=施工席 复审席=施工席(=cseat≠aseat
#   旧判据放行)无授权→rc4拒+拒因行
new_case
mk_branch "$T/o" fix/bseat-same feat_bs1.txt bs1
TIP=$(tip_of "$T/o" fix/bseat-same); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 外席 完工回执 "完工回执 fix/bseat-same @ ${TIP:0:9}——首报工" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/bseat-same T_TIP9="${TIP:0:9}" \
  T_REVIEW_OK=1 T_REVIEW_SEAT=施工席 T_CSEAT=施工席
if landed "$T/o" "$TIP"; then bad "复审席=收口席竟落"; else ok "复审席=收口席同席拒"; fi
grep -q '复审独立性拒.*bseat-same' "$T/psql.log" && ok "同席拒因行落账" || bad "同席拒无拒因行"

# 案②异席放：aseat=外席 cseat=施工席 复审席=唤知(∉{aseat,cseat})→放行
new_case
mk_branch "$T/o" fix/bseat-diff feat_bs2.txt bs2
TIP=$(tip_of "$T/o" fix/bseat-diff); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 外席 完工回执 "完工回执 fix/bseat-diff @ ${TIP:0:9}——首报工" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/bseat-diff T_TIP9="${TIP:0:9}" \
  T_REVIEW_OK=1 T_REVIEW_SEAT=唤知 T_CSEAT=施工席 T_REVIEW_INDEP=1
if landed "$T/o" "$TIP"; then ok "复审席异席放行落成"; else bad "异席复审未放行"; fi

# 案③应急授权放：aseat=外席 cseat=施工席 复审席=施工席(=cseat)但复审
#   note 载「应急授权」→放行+记一笔
new_case
mk_branch "$T/o" fix/bseat-auth feat_bs3.txt bs3
TIP=$(tip_of "$T/o" fix/bseat-auth); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 外席 完工回执 "完工回执 fix/bseat-auth @ ${TIP:0:9}——首报工" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/bseat-auth T_TIP9="${TIP:0:9}" \
  T_REVIEW_OK=1 T_REVIEW_SEAT=施工席 T_CSEAT=施工席 T_REVIEW_AUTH=1
if landed "$T/o" "$TIP"; then ok "应急授权同席复审放行落成"; else bad "应急授权未放行"; fi
grep -q '复审同席应急放行.*bseat-auth' "$T/psql.log" && ok "应急放行记一笔在账" || bad "应急放行无簿记行"

# 案④对照：cseat=aseat(同席收口回执)→件B跳过旧判据已覆盖→放行不误伤
new_case
mk_branch "$T/o" fix/bseat-sameae feat_bs4.txt bs4
TIP=$(tip_of "$T/o" fix/bseat-sameae); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 施工席 施工收口 "[施工收口:O-68300] @ sha=$TIP 支=fix/bseat-sameae 已推" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/bseat-sameae T_TIP9="${TIP:0:9}" \
  T_REVIEW_OK=1 T_REVIEW_SEAT=唤知 T_CSEAT=施工席
if landed "$T/o" "$TIP"; then ok "收口席=aseat件B跳过不误伤"; else bad "cseat=aseat被误拒"; fi

# ═══ O-69900 件①②：落地拒结构化落账+滞留集逐支因由后缀 ═══
echo "== 件①② 落地拒落账+分诊后缀 =="

# 案① stamp_missing：缺戳支→落地拒行(因=stamp_missing)+滞留集（戳缺）缀+升件载证
new_case
mk_branch "$T/o" fix/lrnostamp feat_lrn1.txt lrn1
TIP=$(tip_of "$T/o" fix/lrnostamp)
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then bad "缺戳支竟落"; else ok "缺戳支不落"; fi
grep -q "落地拒 支=fix/lrnostamp 尖=$TIP rc=1 因=stamp_missing" "$T/psql.log" \
  && ok "落地拒行因=stamp_missing在账" || bad "缺戳无落地拒行/因不符"
grep -q "fix/lrnostamp(戳缺)" "$T/psql.log" && ok "滞留集（戳缺）后缀在升件" || bad "滞留集无因由后缀"

# 案② rc3→receipt_missing：回执族行=0→落地拒因=receipt_missing+（回执缺）缀
new_case
mk_branch "$T/o" fix/lrnr3 feat_lrn2.txt lrn2
TIP=$(tip_of "$T/o" fix/lrnr3); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/lrnr3 T_TIP9="${TIP:0:9}" T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then bad "回执缺支竟落"; else ok "回执缺支不落"; fi
grep -q "因=receipt_missing" "$T/psql.log" && ok "rc3分诊因=receipt_missing" || bad "rc3未分诊/因不符"
grep -q "fix/lrnr3(回执缺)" "$T/psql.log" && ok "滞留集（回执缺）后缀" || bad "滞留集无回执缺缀"

# 案③ rc3→receipt_sha_drift：回执族在案但关联不证→因=receipt_sha_drift
new_case
mk_branch "$T/o" fix/lrnr3d feat_lrn3.txt lrn3
TIP=$(tip_of "$T/o" fix/lrnr3d); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/lrnr3d T_TIP9="${TIP:0:9}" \
  T_REVIEW_OK=1 T_RCPT_CNT=2 T_RCPT_NOTE="完工回执 fix/异支 @ deadbeef——旧sha"
grep -q "因=receipt_sha_drift" "$T/psql.log" && ok "rc3分诊因=receipt_sha_drift" || bad "回执漂移未分诊"
grep -q "证=.*回执族行=2在案" "$T/psql.log" && ok "漂移证据位载回执行数" || bad "漂移证据位缺"

# 案④ rc4→review_format（spec验收锚：畸形复审行→因=review_format可见）
new_case
mk_branch "$T/o" fix/lrnr4f feat_lrn4.txt lrn4
TIP=$(tip_of "$T/o" fix/lrnr4f); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 外席 完工回执 "完工回执 fix/lrnr4f @ ${TIP:0:9}——首报工" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/lrnr4f T_TIP9="${TIP:0:9}" \
  T_REVIEW_OK=0 T_FMT_CNT=1 T_FMT_NOTE="复审过(devin-cli独立复审):O-69900@${TIP:0:9}"
if landed "$T/o" "$TIP"; then bad "畸形复审支竟落"; else ok "畸形复审支不落"; fi
grep -q "因=review_format" "$T/psql.log" && ok "rc4分诊因=review_format（畸形行可见）" || bad "畸形复审未分诊"
grep -q "复审过族畸形行=1" "$T/psql.log" && ok "format证据位载畸形行数+最新行" || bad "format证据位缺"
grep -q "fix/lrnr4f(复审格式)" "$T/psql.log" && ok "滞留集（复审格式）后缀" || bad "滞留集无复审格式缀"

# 案⑤ rc4→review_absent：复审过族全无→因=review_absent
new_case
mk_branch "$T/o" fix/lrnr4a feat_lrn5.txt lrn5
TIP=$(tip_of "$T/o" fix/lrnr4a); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 外席 完工回执 "完工回执 fix/lrnr4a @ ${TIP:0:9}——首报工" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/lrnr4a T_TIP9="${TIP:0:9}" T_REVIEW_OK=0
grep -q "因=review_absent" "$T/psql.log" && ok "rc4分诊因=review_absent" || bad "复审缺未分诊"
grep -q "fix/lrnr4a(复审缺)" "$T/psql.log" && ok "滞留集（复审缺）后缀" || bad "滞留集无复审缺缀"

# 案⑥ rc4→review_sha_drift：闸形行在案但sha≠尖→因=review_sha_drift+（复审漂移）
new_case
mk_branch "$T/o" fix/lrnr4d feat_lrn6.txt lrn6
TIP=$(tip_of "$T/o" fix/lrnr4d); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 外席 完工回执 "完工回执 fix/lrnr4d @ ${TIP:0:9}——首报工" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/lrnr4d T_TIP9="${TIP:0:9}" \
  T_REVIEW_OK=0 T_DRIFT_CNT=1 T_DRIFT_SHAS=81f74a6de4f8f6d86e584e9bb07e1fb44e05cc09
grep -q "因=review_sha_drift" "$T/psql.log" && ok "rc4分诊因=review_sha_drift" || bad "复审漂移未分诊"
grep -q "其sha=81f74a6de4f8f6d86e584e9bb07e1fb44e05cc09" "$T/psql.log" && ok "漂移证据位载旧sha" || bad "漂移证据位缺sha"
grep -q "fix/lrnr4d(复审漂移)" "$T/psql.log" && ok "滞留集（复审漂移）后缀" || bad "滞留集无复审漂移缀"

# 案⑦ rc4→review_same_seat：闸形行在案但席撞→因=review_same_seat+（复审同席）
new_case
mk_branch "$T/o" fix/lrnr4s feat_lrn7.txt lrn7
TIP=$(tip_of "$T/o" fix/lrnr4s); stamp "$T/o" "$TIP"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 外席 完工回执 "完工回执 fix/lrnr4s @ ${TIP:0:9}——首报工" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/lrnr4s T_TIP9="${TIP:0:9}" \
  T_REVIEW_OK=0 T_GATE_CNT=1 T_GATE_SEATS=施工席
grep -q "因=review_same_seat" "$T/psql.log" && ok "rc4分诊因=review_same_seat" || bad "同席复审未分诊"
grep -q "席=施工席" "$T/psql.log" && ok "同席证据位载席集" || bad "同席证据位缺席"
grep -q "fix/lrnr4s(复审同席)" "$T/psql.log" && ok "滞留集（复审同席）后缀" || bad "滞留集无同席缀"

# 案⑧ 24h节流：同支同尖同因已在案→落地拒不重复INSERT（dedup生效）
new_case
mk_branch "$T/o" fix/lrthr feat_lrn8.txt lrn8
TIP=$(tip_of "$T/o" fix/lrthr)
run_lq T_REVIEW_OK=1 T_LANDREJ_SEEN=1
if landed "$T/o" "$TIP"; then bad "缺戳支竟落"; else ok "节流案支不落"; fi
_dedup_n=$(grep -c "lr:dedup" "$T/psql.log"); _ins_n=$(grep -c "VALUES('落地件','落地拒'" "$T/psql.log")
[ "$_ins_n" = "0" ] && ok "24h节流：落地拒行零重复INSERT" || bad "节流案竟写落地拒行($_ins_n)"
[ "$_dedup_n" -ge 1 ] && ok "节流案dedup查询确发" || bad "节流案dedup未发"

# 案⑨ 写败say不静默：落地拒INSERT败→say断流警（LQ_OUT捕获）
new_case
mk_branch "$T/o" fix/lrwf feat_lrn9.txt lrn9
TIP=$(tip_of "$T/o" fix/lrwf)
LQ_OUT="$T/lq.out" run_lq T_REVIEW_OK=1 T_LANDREJ_FAIL=1
grep -q "落地拒行写败" "$T/lq.out" && ok "写败say断流警不静默" || bad "写败静默无警"

# 案⑩ merge_conflict 落地拒：冲突支→落地拒因=merge_conflict（并存既有落地败+esc）
new_case
git -C "$T/o" checkout -q -b fix/lrcf master
echo cf-a > "$T/o/cf.txt"; git -C "$T/o" add -A; git -C "$T/o" commit -qm cf
TIP=$(git -C "$T/o" rev-parse fix/lrcf)
git -C "$T/o" push -qu origin fix/lrcf
git -C "$T/o" checkout -q master
echo cf-b > "$T/o/cf.txt"; git -C "$T/o" add -A; git -C "$T/o" commit -qm mastercf
git -C "$T/o" push -qu origin master
stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then bad "冲突支竟落"; else ok "冲突支不落"; fi
grep -q "因=merge_conflict" "$T/psql.log" && ok "冲突落地拒因=merge_conflict" || bad "冲突无落地拒行"

# ═══ O-70220 落地通道分区（D-70220）：lane 闸三态 ═══
echo "== lane闸 lane=direct 三件齐→不落（70150抢跑复现面）=="
new_case
mk_branch "$T/o" fix/lane-direct feat_ld.txt ld
TIP=$(tip_of "$T/o" fix/lane-direct); stamp "$T/o" "$TIP"
LQ_OUT="$T/lq.out" run_lq T_REVIEW_OK=1 T_LANE=direct
if landed "$T/o" "$TIP"; then bad "lane=direct支竟被机械合"; else ok "lane=direct支不落"; fi
grep -q '列车入列' "$T/psql.log" && bad "lane=direct支入列车" || ok "lane=direct支无列车入列行"
grep -q '会话道专属' "$T/lq.out" && ok "lane=direct跳因落say" || bad "lane=direct跳因无say"

echo "== lane闸 未声明 三件齐→不落（fail-closed）=="
new_case
mk_branch "$T/o" fix/lane-none feat_ln.txt ln
TIP=$(tip_of "$T/o" fix/lane-none); stamp "$T/o" "$TIP"
LQ_OUT="$T/lq.out" run_lq T_REVIEW_OK=1 T_LANE=
if landed "$T/o" "$TIP"; then bad "未声明lane支竟被机械合"; else ok "未声明lane支不落"; fi
grep -q '列车入列' "$T/psql.log" && bad "未声明lane支入列车" || ok "未声明lane支无列车入列行"

echo "== lane闸 lane=train 三件齐→落（列车道本职保留）=="
new_case
mk_branch "$T/o" fix/lane-train feat_lt.txt lt
TIP=$(tip_of "$T/o" fix/lane-train); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=1 T_LANE=train
if landed "$T/o" "$TIP" && grep -q '列车入列' "$T/psql.log"; then ok "lane=train支列车道落成"; else bad "lane=train支未落"; fi

echo "== lane闸 direct支不入滞留集（会话道在途非starved）=="
new_case
mk_branch "$T/o" fix/lane-strand feat_ls.txt ls
TIP=$(tip_of "$T/o" fix/lane-strand); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=1 T_LANE=direct
# STRANDED=三件缺一候选集——direct支连评估都不进，landq_starved 升件不应含其支名
grep -q 'landq_starved.*fix/lane-strand\|fix/lane-strand.*landq_starved' "$T/psql.log" \
  && bad "lane=direct支混入滞留告警" || ok "lane=direct支不入滞留集"

# ═══ O-70260 祖先语义：复审sha=候选尖祖先即合法；无关sha仍拒 ═══
echo "== 祖先语义 复审sha=祖先放行 =="
new_case
# 支两 commit：T1=复审钉点（旧尖），T2=候选尖——T1 是 T2 祖先
# （直部署律下 merge/rebase 移位常态形，O-70200 实票误判面）。
(cd "$T/o" && git checkout -q -b fix/lqanc master \
  && echo a1 > anc1.txt && git add -A && git commit -qm "wip anc1" \
  && git push -qu origin fix/lqanc)
T1=$(tip_of "$T/o" fix/lqanc)
(cd "$T/o" && git checkout -q fix/lqanc \
  && echo a2 > anc2.txt && git add -A && git commit -qm "wip anc2" \
  && git push -qu origin fix/lqanc && git checkout -q master)
T2=$(tip_of "$T/o" fix/lqanc)
stamp "$T/o" "$T2"
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 施工席 完工回执 "完工回执 fix/lqanc @ ${T1:0:9}——首报工" >> "$T/aseat_rows.tsv"
# 复审行载 T1（旧尖）——候选尖 T2 以 T1 为祖先→祖先语义放行；
# T_ROK_SHAS=T1 桩面=支关联闸形行 sha 列表含 T1，git merge-base 真判祖先。
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/lqanc T_TIP9="${T2:0:9}" \
  T_REVIEW_OK=1 T_REVIEW_SHA="$T1" T_ROK_SHAS="$T1" T_AUTHOR_SEAT=施工席
if landed "$T/o" "$T2"; then ok "复审sha=祖先放行落成"; else bad "祖先复审未放行——70260病复"; fi

echo "== 祖先语义 无关复审sha仍拒 =="
new_case
mk_branch "$T/o" fix/lqbad feat_bad.txt bad
TIP=$(tip_of "$T/o" fix/lqbad); stamp "$T/o" "$TIP"
# 无关 sha=异支尖（非本支祖先——真无关仍判拒，禁线不松）。
mk_branch "$T/o" fix/lqother feat_oth.txt oth
OTHERTIP=$(tip_of "$T/o" fix/lqother)
: > "$T/aseat_rows.tsv"
printf '%s\t%s\t%s\t%s\n' 1 施工席 完工回执 "完工回执 fix/lqbad @ ${TIP:0:9}——首报工" >> "$T/aseat_rows.tsv"
run_lq T_ASEAT_ROWS="$T/aseat_rows.tsv" T_BRANCH=fix/lqbad T_TIP9="${TIP:0:9}" \
  T_REVIEW_OK=1 T_REVIEW_SHA="$OTHERTIP" T_ROK_SHAS="$OTHERTIP" T_AUTHOR_SEAT=施工席 \
  T_DRIFT_CNT=1 T_DRIFT_SHAS="$OTHERTIP"
if landed "$T/o" "$TIP"; then bad "无关复审sha竟放行——祖先语义过宽"; else ok "无关复审sha仍拒"; fi
grep -q "因=review_sha_drift" "$T/psql.log" && ok "无关sha分诊因=review_sha_drift" || bad "无关sha未分诊漂移"

# ═══ O-70390：结案祖先判——交付sha系master祖先即跳支不拒不滞留 ═══
echo "== O-70390 结案祖先判 =="

# 案① 正例：票已落地（交付行尖=master祖先，直部署落地尖≠支尖形）
#   →跳支：不落地不写落地拒不入滞留，say 载结案因
new_case
mk_branch "$T/o" fix/99001-landed feat_lc1.txt lc1
TIP=$(tip_of "$T/o" fix/99001-landed); stamp "$T/o" "$TIP"
MTIP=$(git -C "$T/o" rev-parse origin/master)
LQ_OUT="$T/lq.out" run_lq T_REVIEW_OK=1 T_LANDED_DLV="9999999999|落成 尖=$MTIP merge=ff实证 直部署——测试票已落"
if landed "$T/o" "$TIP"; then bad "案①已落地支竟入列车"; else ok "案①已落地支跳过不落"; fi
grep -q '已落地结案' "$T/lq.out" && ok "案①跳因say载结案" || bad "案①跳因无结案say"
grep -q '落地拒 支=fix/99001-landed' "$T/psql.log" && bad "案①已落地支竟写落地拒" || ok "案①零落地拒行"
grep -q 'landq_starved.*fix/99001-landed\|fix/99001-landed.*landq_starved' "$T/psql.log" \
  && bad "案①已落地支混入滞留告警" || ok "案①不入滞留集"

# 案② 反例：交付行sha非祖先（未落地票）→常态要件径照评照拒
new_case
mk_branch "$T/o" fix/99002-unlanded feat_lc2.txt lc2
TIP=$(tip_of "$T/o" fix/99002-unlanded)
# 交付行尖=另一未并支尖（非master祖先）
mk_branch "$T/o" fix/99002-other feat_lc2o.txt lc2o
OTIP=$(tip_of "$T/o" fix/99002-other)
LQ_OUT="$T/lq.out" run_lq T_REVIEW_OK=0 T_LANDED_DLV="9999999999|[施工收口:O-99002] @ sha=$OTIP lane=train——他支尖非祖先"
grep -q '落地拒 支=fix/99002-unlanded' "$T/psql.log" && ok "案②非祖先交付sha不结案照拒" || bad "案②非祖先sha竟结案"

# 案③ 反例：最新交付=收口行载非祖先sha（落地后返修新尖在飞）→不结案
new_case
mk_branch "$T/o" fix/99003-rework feat_lc3.txt lc3
TIP=$(tip_of "$T/o" fix/99003-rework)
mk_branch "$T/o" fix/99003-other feat_lc3o.txt lc3o
OTIP=$(tip_of "$T/o" fix/99003-other)
LQ_OUT="$T/lq.out" run_lq T_REVIEW_OK=0 T_LANDED_DLV="9999999999|[施工收口:O-99003] @ sha=$OTIP lane=train——返修新尖未落"
grep -q '落地拒 支=fix/99003-rework' "$T/psql.log" && ok "案③返修在飞不结案照拒" || bad "案③返修新尖竟结案"

# 案④ 反例：交付行老但支尖新于交付行（落地后同支静默续推）→不结案
new_case
mk_branch "$T/o" fix/99004-newpush feat_lc4.txt lc4
TIP=$(tip_of "$T/o" fix/99004-newpush)
MTIP=$(git -C "$T/o" rev-parse origin/master)
# dts=2001——远早于支尖 committerdate（今）→护栏判返修在飞不结案
LQ_OUT="$T/lq.out" run_lq T_REVIEW_OK=0 T_LANDED_DLV="1000000000|落成 尖=$MTIP merge=ff实证 直部署——老落成行"
grep -q '落地拒 支=fix/99004-newpush' "$T/psql.log" && ok "案④支尖新于交付行不结案照拒" || bad "案④新推支竟结案"

# 案⑤ 面外补扫面：仅本地支票已落地→剔面外滞留；真滞留支照火对照
new_case
mk_branch "$T/o" fix/99006-stranded feat_lc6.txt lc6   # 无戳真滞留对照
(cd "$T/o" && git checkout -q -b fix/99005-localonly master \
  && echo x > lc5.txt && git add -A && git commit -qm wip \
  && git checkout -q master)                            # 仅本地未推=面外候选
MTIP=$(git -C "$T/o" rev-parse origin/master)
# 分票覆写：99005=已落地祖先sha剔面外；99006 无覆写=无交付行真滞留照火
LQ_OUT="$T/lq.out" run_lq T_REVIEW_OK=1 T_LANDED_DLV_99005="9999999999|落成 尖=$MTIP merge=ff实证 直部署——测试票已落"
grep -q 'landq_starved.*fix/99006-stranded' "$T/psql.log" && ok "案⑤真滞留支照火" || bad "案⑤真滞留支静默"
grep -q 'landq_starved.*fix/99005-localonly\|fix/99005-localonly.*landq_starved' "$T/psql.log" \
  && bad "案⑤已落地面外支混入滞留告警" || ok "案⑤已落地面外支剔滞留"
grep -q '已落地结案' "$T/lq.out" && ok "案⑤面外剔支say载结案" || bad "案⑤面外剔支无结案say"

# 案⑥ 对照：无交付行（T_LANDED_DLV 缺省空）→常态径不破（正例落成照旧）
new_case
mk_branch "$T/o" fix/99007-normal feat_lc7.txt lc7
TIP=$(tip_of "$T/o" fix/99007-normal); stamp "$T/o" "$TIP"
run_lq T_REVIEW_OK=1
if landed "$T/o" "$TIP"; then ok "案⑥无交付行常态落成不破"; else bad "案⑥无交付行支未落——结案判误伤"; fi

# ═══ O-70460：结案票号考古第二判径——rebase落地票sha不入master仍结案 ═══
echo "== O-70460 票号考古判径 =="

# 案⑦ 正例：rebase落地模型——支尖sha永不入master（交付行sha=支尖
# 非祖先，sha判物理闭不了），票号入master commit-msg（rebase后新
# sha载票号=落地链钦定形）→考古命中结案跳支：不落地不写落地拒
new_case
mk_branch "$T/o" fix/99008-rebaseland feat_rb8.txt rb8
TIP=$(tip_of "$T/o" fix/99008-rebaseland)
# 模拟rebase落地：master新commit载票号O-99008（新sha≠支尖——原sha永不入master）
(cd "$T/o" && git checkout -q master \
  && echo rb8landed > rb8landed.txt && git add -A \
  && git commit -qm "[部署:O-99008] rebase落地件——票号入commit-msg钦定形" \
  && git push -qu origin master)
LQ_OUT="$T/lq.out" run_lq T_REVIEW_OK=1 T_LANDED_DLV_99008="9999999999|[施工收口:O-99008] @ sha=$TIP lane=train——rebase落地票模型"
grep -q '已落地结案' "$T/lq.out" && ok "案⑦票号考古命中结案say" || bad "案⑦考古命中未结案"
grep -q '落地拒 支=fix/99008-rebaseland' "$T/psql.log" && bad "案⑦已落地支竟写落地拒" || ok "案⑦零落地拒行"
grep -q 'fix/99008-rebaseland.*landq_starved\|landq_starved.*fix/99008-rebaseland' "$T/psql.log" \
  && bad "案⑦已落地支混入滞留告警" || ok "案⑦不入滞留集"

# 案⑧ 反例：票号亦不在master任何commit-msg（真未落地）→两径皆败照拒
new_case
mk_branch "$T/o" fix/99009-nolog feat_rb9.txt rb9
TIP=$(tip_of "$T/o" fix/99009-nolog); stamp "$T/o" "$TIP"
LQ_OUT="$T/lq.out" run_lq T_REVIEW_OK=0 T_LANDED_DLV_99009="9999999999|[施工收口:O-99009] @ sha=$TIP lane=train——未落地票"
grep -q '落地拒 支=fix/99009-nolog' "$T/psql.log" && ok "案⑧票号不在master照拒" || bad "案⑧考古未命中竟结案——判据过宽"

# 案⑨ 词边界：master载O-99010，支票号=9901——'O-9901([^0-9]|$)'
# 不撞'O-99010'（后随数字=词内）→照拒不误结
new_case
mk_branch "$T/o" fix/9901-collision feat_rb11.txt rb11
TIP=$(tip_of "$T/o" fix/9901-collision); stamp "$T/o" "$TIP"
(cd "$T/o" && git checkout -q master \
  && echo rb10landed > rb10landed.txt && git add -A \
  && git commit -qm "[部署:O-99010] 邻号票落地——词边界反例" \
  && git push -qu origin master)
LQ_OUT="$T/lq.out" run_lq T_REVIEW_OK=0 T_LANDED_DLV_9901="9999999999|[施工收口:O-9901] @ sha=$TIP lane=train——邻号未落地票"
grep -q '落地拒 支=fix/9901-collision' "$T/psql.log" && ok "案⑨邻号票号不撞词边界照拒" || bad "案⑨O-99010误中O-9901——词边界失守"


# ═══ O-100016②返工即签：tickets.db rejected+assignee→seat_ticket building ═══
new_case
FX="$T/tickets_fix.db"
sqlite3 "$FX" "CREATE TABLE tickets(ticket TEXT PRIMARY KEY,title TEXT,spec TEXT,prio INTEGER DEFAULT 2,state TEXT NOT NULL DEFAULT 'dispatched',created_ts REAL DEFAULT (julianday('now')),assignee TEXT);
CREATE TABLE transitions(id INTEGER PRIMARY KEY AUTOINCREMENT,ticket TEXT NOT NULL,state TEXT NOT NULL,seat TEXT NOT NULL,sha TEXT DEFAULT '',note TEXT DEFAULT '',ts REAL DEFAULT (julianday('now')));
INSERT INTO tickets(ticket,state,assignee) VALUES('O-99996','rejected','Dev2');
INSERT INTO transitions(ticket,state,seat,ts) VALUES('O-99996','rejected','Land',julianday('now')-0.01);"
: > "$T/seat_ticket.log"
LQ_OUT="$T/lq-a.out" run_lq O_LAND_TDB="$FX"
grep -q 'seat=Dev2 O-99996 building' "$T/seat_ticket.log" 	&& ok "O-100016② rejected→building 代签（assignee正席SEAT_NAME）" || bad "O-100016② 代签未发/席位错"

# ═══ O-100016③停滞老化：末次转移超阈→ops_esc ticket_stall 升件 ═══
new_case
FX2="$T/tickets_stall.db"
sqlite3 "$FX2" "CREATE TABLE tickets(ticket TEXT PRIMARY KEY,title TEXT,spec TEXT,prio INTEGER DEFAULT 2,state TEXT NOT NULL DEFAULT 'dispatched',created_ts REAL DEFAULT (julianday('now')),assignee TEXT);
CREATE TABLE transitions(id INTEGER PRIMARY KEY AUTOINCREMENT,ticket TEXT NOT NULL,state TEXT NOT NULL,seat TEXT NOT NULL,sha TEXT DEFAULT '',note TEXT DEFAULT '',ts REAL DEFAULT (julianday('now')));
INSERT INTO tickets(ticket,state,assignee) VALUES('O-99995','dispatched','Dev2');
INSERT INTO transitions(ticket,state,seat,ts) VALUES('O-99995','dispatched','machine',julianday('now')-0.2);"
rm -f "$T/psql.log"
run_lq O_LAND_TDB="$FX2"
grep -q 'ops_esc' "$T/psql.log" && grep -q 'ticket_stall/O-99995' "$T/psql.log" 	&& ok "O-100016③ 停滞老化 esc 升件（scope=ticket_stall/O-99995）" || bad "O-100016③ 老化探针未升件"

# ═══ O-100016相2 chain_continue：未推支+陈绿戳→机器自接 push+ticket_done ═══
new_case
(cd "$T/o" && git checkout -qb fix/O-99997-chain 	&& echo cc > cc.txt && git add -A && git commit -qm "wip O-99997" 	&& git checkout -q master)
TIP=$(tip_of "$T/o" fix/O-99997-chain); stamp "$T/o" "$TIP" "40 minutes ago"
: > "$T/ticket_done.log"; rm -f "$T/psql.log"
run_lq
grep -q 'chain_continue' "$T/psql.log" 	&& ok "O-100016相2 chain_continue 处置行落账" || bad "O-100016相2 cc 处置行缺"
grep -q 'seat=machine O-99997' "$T/ticket_done.log" && grep -q 'direct' "$T/ticket_done.log" 	&& ok "O-100016相2 ticket_done 机器签（lane=direct 缺省解析）" || bad "O-100016相2 ticket_done 未发/参数错"

# ═══ O-100016相2 活件让位：支尖≠戳sha→cc=2 跳过不踹不推 ═══
new_case
(cd "$T/o" && git checkout -qb fix/O-99998-chain 	&& echo cc1 > cc1.txt && git add -A && git commit -qm "wip O-99998" 	&& TIP1=$(git rev-parse HEAD) 	&& echo cc2 > cc2.txt && git add -A && git commit -qm "wip O-99998 二动" 	&& git checkout -q master)
TIP=$(tip_of "$T/o" fix/O-99998-chain)
# 戳盖在首 commit（陈戳=支尖已移——活件形）
STAMP_SHA=$(cd "$T/o" && git rev-parse fix/O-99998-chain~1)
stamp "$T/o" "$STAMP_SHA" "40 minutes ago"
: > "$T/ticket_done.log"; : > "$T/seat_send.log"; rm -f "$T/psql.log"
LQ_OUT="$T/lq.out" run_lq
grep -q '支尖在动' "$T/lq.out" \
	&& ok "O-100016相2 活件让位 say 载支尖在动" || { bad "O-100016相2 陈戳未让位"; tail -15 "$T/lq.out"; }
! grep -q 'O-99998' "$T/ticket_done.log" && ! grep -q 'O-99998' "$T/seat_send.log" 	&& ok "O-100016相2 活件零 ticket_done 零踹席" || bad "O-100016相2 活件误动作"

echo "== 汇总: PASS=$PASS FAIL=$FAILN =="

[ "$FAILN" -eq 0 ]
