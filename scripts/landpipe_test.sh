#!/usr/bin/env bash
# landpipe_test.sh —— O-70320 链式固化桩测（验收硬指标：五坑逐坑消灭实证）：
# 真 git 夹具（bare origin+clone）+桩 psql（PATH 注入按词面应答——
# landpipe 绑定/复审/分步行同走桩，零真账写）+桩 check_all（按
# LP_CA_MODE 产真戳/.mode-only/败/无戳四态）+桩 push（lie 模式=报成功
# 不真推——WOUND③对拍面）+桩 deploy/ssh（WOUND④镜像对拍面）。
# 验：缺参显式红/三要件齐全链零人工/ .mode-only 假戳拒合零推送零簿记/
# lie-push 拒簿记/合冲突停报升件/净合 M2 落成/部署对拍败 rc2/lane≠direct
# 拒/复审缺拒/分步行+result 物化。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
LP="$HERE/landpipe.sh"
T=$(mktemp -d /tmp/lp-test-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t

# ── git 夹具 ──
mkdir -p "$T/origin.git" "$T/repo" "$T/bin"
git init -q --bare "$T/origin.git"
git init -q "$T/repo" && cd "$T/repo"
git remote add origin "$T/origin.git"
mkdir -p scripts/cognition scripts deploy docs
echo '#!/usr/bin/env bash
echo "BOOTSTRAP $(git rev-parse HEAD)" >> "${BOOTSTRAP_LOG:-/dev/null}"
[ "${LP_BOOTSTRAP_DIRTY:-0}" = "1" ] && echo leftover > bootstrap_leftover.txt
exit 0' > scripts/bootstrap_worktree.sh
# O-70550⑯验前预检面——夹具须带判官同构件：check_immune 桩（LP_IMMUNE_FAIL
# 判红）+immune_paths 清单（本件自身在册——landpipe.sh 触面宣告面同判）。
echo 'scripts/landpipe.sh' > deploy/immune_paths.txt
echo '#!/usr/bin/env bash
[ "${LP_IMMUNE_FAIL:-0}" = "1" ] && { echo "❌ [immune] 桩判红——触面未宣告"; exit 1; }
echo "OK: check_immune（桩）"; exit 0' > scripts/check_immune.sh
echo '#!/usr/bin/env bash
echo "ESC $*" >> "${ESC_LOG:-/dev/null}"; exit 0' > scripts/cognition/escalate.sh
cat > scripts/lp_push_stub.sh <<'EOF'
#!/usr/bin/env bash
echo "PUSH $2" >> "${PUSH_LOG:-/dev/null}"
# O-100002 竞态夹具钩——push 成功后票态翻转（deploy-gate 案：push/簿记后
# 窗口内票态转负，deploy 前权威复核必须 abort 不外溢）。
[ -n "${LP_TDB_FLIP_PUSH:-}" ] && sqlite3 "$LP_TDB_FLIP_PUSH" "UPDATE tickets SET state='${LP_TDB_FLIP_STATE:-rejected}' WHERE ticket='${LP_TICKET:-}'" 2>/dev/null || true # tolerate: 桩翻转钩尽力而为——db 缺席/锁争用不阻 stub 主径
case "${LP_PUSH_MODE:-real}" in
  lie)    exit 0;;                                   # 报成功不真推——WOUND③对拍面
  reject) echo "pre-push 闸: 无绿戳 check-green-x" >&2; exit 1;; # 免疫闸拒——O-70370⑧分类面
esac
cd "$LP_REPO_DIR" && git push origin "$2"
EOF
echo '#!/usr/bin/env bash
echo "DEPLOY $1" >> "${DEPLOY_LOG:-/dev/null}"
[ "${LP_DEPLOY_CLEAN:-0}" = "1" ] && echo "[deploy_image] 谱系证空——镜像面零重建 sha=$1（桩）"
exit ${LP_DEPLOY_RC:-0}' > scripts/lp_deploy_stub.sh
echo '态势页 base' > docs/态势.md
echo base > f.txt && git add -A && git commit -qm base
git push -q origin HEAD:master && git fetch -q origin
BASE=$(git rev-parse origin/master)
cd / # 测试壳驻 /——wt_busy /proc cwd 实证才不把本树判活

mk_branch() { # $1=支名 $2=文件名 $3=内容 → 支尖 sha
	git -C "$T/repo" checkout -qb "$1" "$BASE" 2>/dev/null || { git -C "$T/repo" checkout -q "$1" && git -C "$T/repo" reset -q --hard "$BASE"; }
	echo "$3" > "$T/repo/$2" && git -C "$T/repo" add "$2" && git -C "$T/repo" commit -qm "work $1"
	# O-99800：产线收口支必推远端（landpipe digest 僵尸壳判据=
	# origin/$br 缺席+本地壳在）——桩面同构推送，local-only 支在产线
	# 属异常态非正道。
	git -C "$T/repo" push -q origin "$1" 2>/dev/null || true # tolerate: 推送败=下行 sha 仍返（digest 桩案不依赖远端支在案）
	git -C "$T/repo" rev-parse HEAD
}

# ── 桩 psql（PATH 注入——landpipe 绑定/复审/分步行/escalate 同走）──
cat > "$T/bin/psql" <<'EOF'
#!/usr/bin/env bash
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
[[ "$sql" == "SELECT 1" ]] && { echo 1; exit 0; }
[[ "$sql" == INSERT* ]] && { echo "INSERT $sql" >> "${PSQL_INSERTS:-/dev/null}"; exit "${LP_PSQL_INSERT_RC:-0}"; }
[[ "$sql" == *ops_esc* ]] && { echo "ESC $sql" >> "${PSQL_INSERTS:-/dev/null}"; echo 1; exit 0; }
# O-70550 digest 面——候选/预算/败因窗/复审预检四查询桩应答
# （须先于 bind 模式——cand SQL 含 substring(note from '支= 会撞）
[[ "$sql" == *"lp:digest:cand"* ]] && { printf '%s' "${LP_DIGEST_CAND:-}"; exit 0; }
[[ "$sql" == *"lp:digest:att"* ]] && { printf '%s' "${LP_DIGEST_ATT:-0|0}"; exit 0; }
[[ "$sql" == *"lp:digest:last"* ]] && { printf '%s' "${LP_DIGEST_LAST:-}"; exit 0; }
[[ "$sql" == *"lp:digest:rok"* ]] && { printf '%s' "${LP_DIGEST_REVIEW:-}"; exit 0; }
[[ "$sql" == *"lp:rok"* ]] && { printf '%s' "${LP_REVIEW:-}"; exit 0; }
[[ "$sql" == *"substring(note from '支="* ]] && { printf '%s' "${LP_BIND:-}"; exit 0; }
exit 0
EOF
chmod +x "$T/bin/psql"
# 桩 check_all：LP_CA_MODE=stamp|modeonly|nostamp|fail 四态；
# O-70380 桩缝 LP_CA_DRIFT=statepage|code|always——验窗内向 origin/master
# 真推漂移 commit（自我席态势页簿记致 ff 必坏=70360 实证面；plumbing
# 造 commit 不碰工作树）。once 语义=每票首个 check_all 漂移后标记免再
# 漂（always=每跑皆漂——resync 上界桩面）。
cat > "$T/bin/checkall_stub.sh" <<'EOF'
#!/usr/bin/env bash
sha=$(git rev-parse HEAD); gd=$(git rev-parse --path-format=absolute --git-common-dir)
echo "CHECKALL $sha mode=${LP_CA_MODE:-stamp}" | tee -a "${CA_LOG:-/dev/null}"
# O-100002 竞态夹具钩——verify 中票态翻转（rejected-during-verify 案：
# check_all 跑完票态已负，push 前权威复核必须拦）。
[ -n "${LP_TDB_FLIP:-}" ] && sqlite3 "$LP_TDB_FLIP" "UPDATE tickets SET state='${LP_TDB_FLIP_STATE:-rejected}' WHERE ticket='${LP_TICKET:-}'" 2>/dev/null || true # tolerate: 桩翻转钩尽力而为——db 缺席/锁争用不阻 stub 主径
if [ -n "${LP_CA_DRIFT:-}" ]; then
  _df="${LP_CA_DRIFT_FILE:-docs/态势.md}"
  [ "$LP_CA_DRIFT" = "code" ] && _df="drift_code_70380.go"
  _mk="${CA_LOG:-/tmp}.drift.${LP_TICKET:-x}"
  if [ "$LP_CA_DRIFT" = "always" ] || [ ! -f "$_mk" ]; then
    _om=$(git -C "$LP_REPO_DIR" rev-parse origin/master 2>/dev/null)
    _blob=$(printf 'drift %s %s\n' "$sha" "$_df" | git -C "$LP_REPO_DIR" hash-object -w --stdin 2>/dev/null)
    _idx=$(mktemp "${TMPDIR:-/tmp}/lp-drift-idx-XXXXXX" 2>/dev/null)
    if [ -n "$_om" ] && [ -n "$_blob" ] && [ -n "$_idx" ]; then
      if GIT_INDEX_FILE="$_idx" git -C "$LP_REPO_DIR" read-tree "$_om" 2>/dev/null \
        && GIT_INDEX_FILE="$_idx" git -C "$LP_REPO_DIR" update-index --add --cacheinfo "100644,$_blob,$_df" 2>/dev/null \
        && _tree=$(GIT_INDEX_FILE="$_idx" git -C "$LP_REPO_DIR" write-tree 2>/dev/null) \
        && _cmt=$(git -C "$LP_REPO_DIR" commit-tree "$_tree" -p "$_om" -m "桩窗内漂移 $_df" 2>/dev/null) \
        && git -C "$LP_REPO_DIR" push -q origin "$_cmt:master" 2>/dev/null; then
        echo "$_cmt $_df" >> "${DRIFT_LOG:-/dev/null}"
      fi
    fi
    rm -f "$_idx" 2>/dev/null; touch "$_mk"
  fi
fi
case "${LP_CA_MODE:-stamp}" in
  stamp)    date -Is > "$gd/check-green-$sha"; printf 'merge-scoped\n' > "$gd/check-green-$sha.mode";;
  modeonly) printf 'merge-scoped\n' > "$gd/check-green-$sha.mode";; # 只产 .mode——WOUND①假戳面
  nostamp)  : ;;
  fail)     echo "❌ [check-all] 桩判红——绿了才推"; exit 1;; # 真红终判行——O-70550③机械死/码红分流面
  die)      exit 1;;                                       # 进程亡无判词——O-70550③验证死面
  dieonce)  _dm="${CA_LOG:-/tmp}.dieonce.${LP_TICKET:-x}"
            [ -f "$_dm" ] || { touch "$_dm"; exit 1; }
            date -Is > "$gd/check-green-$sha"; printf 'merge-scoped\n' > "$gd/check-green-$sha.mode";; # 首跑亡次跑成
esac
exit 0
EOF
chmod +x "$T/bin/checkall_stub.sh"
# 桩 ssh：deploy 对拍应答=SSH_STUB_RESP 文件内容
echo '#!/usr/bin/env bash
cat "${SSH_STUB_RESP:-/dev/null}" 2>/dev/null || true # tolerate: 桩应答面——resp 缺席=空回包由 landpipe 对拍判 fail，桩自身不吞主径' > "$T/bin/ssh_stub.sh"
chmod +x "$T/bin/ssh_stub.sh"
printf 'FIN_PG_DSN=postgres://stub.invalid/db\n' > "$T/env"
# 桩 fetch：LP_FETCH_MODE=failonce(首败次成)/failalways——O-70370⑨重试面
cat > "$T/bin/fetch_stub.sh" <<'EOF'
#!/usr/bin/env bash
case "${LP_FETCH_MODE:-ok}" in
  failonce)   [ -f "${FETCH_MARKER:-/tmp/fmark-x}" ] || { touch "${FETCH_MARKER:-/tmp/fmark-x}"; exit 1; };;
  failalways) exit 1;;
esac
cd "${LP_REPO_DIR}" && git fetch origin -q --prune
EOF
chmod +x "$T/bin/fetch_stub.sh"
# 桩 ls-remote：LP_LSREMOTE_MODE=empty1(首返空次返正)/emptyall(恒返空)
# ——O-70450 瞬断对拍重试面（70380 实证 push 成验证器返空=僵尸票）
cat > "$T/bin/lsremote_stub.sh" <<'EOF'
#!/usr/bin/env bash
case "${LP_LSREMOTE_MODE:-ok}" in
  empty1)    [ -f "${LSREMOTE_MARKER:-/tmp/lrmark-x}" ] || { touch "${LSREMOTE_MARKER:-/tmp/lrmark-x}"; exit 0; };;
  emptyall)  exit 0;;
esac
cd "${LP_REPO_DIR}" && git ls-remote origin master
EOF
chmod +x "$T/bin/lsremote_stub.sh"

# ── O-100002 桩 tickets.db——landpipe 票态负闸权威面（O_LP_TDB 注入）──
# 全测试票号预置 closed=待消化放行态；负闸案按需 UPDATE tickets /
# INSERT transitions（ts=julianday——与 seat_ticket 台账同构）。
sqlite3 "$T/tickets.db" <<'SQL'
CREATE TABLE tickets(ticket TEXT PRIMARY KEY, title TEXT, spec TEXT, prio INTEGER DEFAULT 2, state TEXT NOT NULL DEFAULT 'dispatched', created_ts REAL DEFAULT (julianday('now')), assignee TEXT);
CREATE TABLE transitions(id INTEGER PRIMARY KEY AUTOINCREMENT, ticket TEXT NOT NULL, state TEXT NOT NULL, seat TEXT NOT NULL, sha TEXT DEFAULT '', note TEXT DEFAULT '', ts REAL DEFAULT (julianday('now')));
SQL
for i in $(seq 90040 90120); do
	sqlite3 "$T/tickets.db" "INSERT OR IGNORE INTO tickets(ticket,state,assignee) VALUES('O-$i','closed','Dev')"
done
tdb_sql() { sqlite3 "$T/tickets.db" "$1"; }
tdb_tr() { tdb_sql "INSERT INTO transitions(ticket,state,seat,ts) VALUES('$1','$2','Land',julianday('now','${3:-0 seconds}'))"; }

run_lp() { # → 全链 env 注入跑 landpipe（参数=$1票 $2sha 余参直通；--digest 亦走此径）
	LP_BIND="${LP_BIND:-}" LP_REVIEW="${LP_REVIEW:-}" \
	LP_CA_MODE="${LP_CA_MODE:-stamp}" LP_PUSH_MODE="${LP_PUSH_MODE:-real}" \
	LP_DEPLOY_RC="${LP_DEPLOY_RC:-0}" LP_DEPLOY_CLEAN="${LP_DEPLOY_CLEAN:-0}" LP_REPO_DIR="$T/repo" \
	LP_TICKET="$LP_TICKET" LP_CA_DRIFT="${LP_CA_DRIFT:-}" \
	LP_CA_DRIFT_FILE="${LP_CA_DRIFT_FILE:-}" \
	LP_BOOTSTRAP_DIRTY="${LP_BOOTSTRAP_DIRTY:-0}" LP_IMMUNE_FAIL="${LP_IMMUNE_FAIL:-0}" \
	LP_DIGEST_CAND="${LP_DIGEST_CAND:-}" LP_DIGEST_ATT="${LP_DIGEST_ATT:-0|0}" \
	LP_DIGEST_LAST="${LP_DIGEST_LAST:-}" LP_DIGEST_REVIEW="${LP_DIGEST_REVIEW:-}" \
	PSQL_LOG="$T/psql.log" PSQL_INSERTS="$T/inserts.log" \
	PUSH_LOG="$T/push.log" DEPLOY_LOG="$T/deploy.log" CA_LOG="$T/ca.log" BOOTSTRAP_LOG="$T/bootstrap.log" \
	DRIFT_LOG="$T/drift.log" \
	ESC_LOG="$T/esc.log" SSH_STUB_RESP="$T/ssh.resp" \
	REPORT_ENV_FILE="$T/env" OPS_ESC_ENV_FILE="$T/env" \
	PATH="$T/bin:$PATH" \
	O_LP_REPO="$T/repo" O_LP_PSQL="$T/bin/psql" O_LP_DSN="postgres://stub" \
	O_LP_TDB="${O_LP_TDB_OVERRIDE:-$T/tickets.db}" \
	O_LP_CHECK_ALL="bash $T/bin/checkall_stub.sh" \
	O_LP_PUSH="bash scripts/lp_push_stub.sh" O_LP_WT="$T/lpwt" \
	O_LP_LOCK="$T/lp-${LP_TICKET:-x}.lock" O_LP_RESULT_DIR="$T/res" \
	O_STAGE_TIMING_LOG="$T/stage_timing.jsonl" \
	O_LP_DEPLOY="bash scripts/lp_deploy_stub.sh" \
	O_LP_SG="stub@sg" O_LP_SSH="$T/bin/ssh_stub.sh" \
	O_LP_FETCH="${LP_FETCH_CMD:-}" \
	O_LP_LSREMOTE="${LP_LSREMOTE_CMD:-}" O_LP_LSREMOTE_SLEEP="${LP_LSREMOTE_SLEEP:-10}" \
	O_LP_DIGEST_LOCK="$T/digest.lock" O_LP_DIGEST_GRACE_S="${LP_DIGEST_GRACE_S:-0}" \
	O_LP_DIGEST_BEAT_S=3600 O_LP_DIGEST_MAX="${LP_DIGEST_MAX:-3}" \
	O_LP_DIGEST_ATTEMPTS="${LP_DIGEST_ATTEMPTS:-3}" \
	LP_PSQL_INSERT_RC="${LP_PSQL_INSERT_RC:-0}" LP_FETCH_MODE="${LP_FETCH_MODE:-ok}" \
	LP_TDB_FLIP="${LP_TDB_FLIP:-}" LP_TDB_FLIP_STATE="${LP_TDB_FLIP_STATE:-rejected}" \
	LP_TDB_FLIP_PUSH="${LP_TDB_FLIP_PUSH:-}" \
	FETCH_MARKER="$T/fetch.mark" \
	LP_LSREMOTE_MODE="${LP_LSREMOTE_MODE:-ok}" LSREMOTE_MARKER="$T/lsremote.mark" \
	bash "$LP" "$@" 2>&1
}
res() { cat "$T/res/landpipe-$LP_TICKET.result" 2>/dev/null; }
master_of() { git -C "$T/repo" ls-remote origin master | awk '{print $1}'; }

# ══ 案① 缺参/形坏→立即显式红（WOUND④静默死根修面）══
OUT=$(bash "$LP" 2>&1); RC=$?
[ "$RC" = 2 ] && echo "$OUT" | grep -q '用法' && ok "缺参 rc2+用法显式" || { bad "缺参未显式红 rc=$RC"; echo "$OUT"; }
OUT=$(bash "$LP" O-1 notasha40 2>&1); RC=$?
[ "$RC" = 2 ] && ok "sha形坏 rc2" || { bad "sha形坏 rc=$RC"; echo "$OUT"; }

# ══ 案② 三要件齐快径→全链零人工（WOUND②⑤消灭实证）══
LP_TICKET=O-90041; BR=fix/90041-land; SHA=$(mk_branch "$BR" w41.txt branch41)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"
printf 'o-core:%s|healthy\n' "${SHA:0:12}" > "$T/ssh.resp"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(run_lp "$LP_TICKET" "$SHA")
RC=$?
[ "$RC" = 0 ] && ok "快径全链 rc0" || { bad "快径 rc=$RC"; echo "$OUT"; }
res | grep -q 'verdict=landed.*deploy=ok' && ok "result 终态 landed+deploy ok" || { bad "result 终态缺"; res; }
[ "$(master_of)" = "$SHA" ] && ok "origin/master==收口sha(ff实证)" || bad "master 未至 $SHA 实=$(master_of)"
grep -q "PUSH $SHA:master" "$T/push.log" && ok "master 推送实证" || { bad "push 缺"; cat "$T/push.log"; }
grep -q "落成 支=$BR 尖=$SHA merge=$SHA" "$T/inserts.log" && ok "落成行在账(尖=merge=收口sha)" || { bad "落成行缺"; cat "$T/inserts.log"; }
grep -q "DEPLOY $SHA" "$T/deploy.log" && ok "deploy_at_sha 显式 sha 实参" || { bad "deploy 实参缺"; cat "$T/deploy.log"; }
for s in bind sync verify review push book deploy; do res | grep -q "step=$s state=ok" && ok "分步行 $s" || bad "分步行 $s 缺"; done
res | grep -q 'step=start' && ok "result 起手行在案(状态物化)" || bad "result 起手缺"

# ══ 案②b O-70730 证空跳径——deploy_image 谱系证空→deploy=clean-skip 不冒充换件 ══
LP_TICKET=O-90043; BR=fix/90043-cleanskip; SHA=$(mk_branch "$BR" w43.txt branch43)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"
printf 'o-core:%s|healthy\n' "deadbeef0000" > "$T/ssh.resp" # 谱系证空径不该消费对拍——错值也过=跳验证实
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(LP_DEPLOY_CLEAN=1 run_lp "$LP_TICKET" "$SHA")
RC=$?
[ "$RC" = 0 ] && ok "证空跳径 rc0" || { bad "证空跳径 rc=$RC"; echo "$OUT"; }
res | grep -q 'verdict=landed.*deploy=clean-skip' && ok "终态 deploy=clean-skip 如实" || { bad "终态缺 clean-skip"; res; }
res | grep -q 'step=deploy state=clean-skip' && ok "分步行 deploy clean-skip" || bad "分步行 clean-skip 缺"
# O-70730 合批：deploy 实参=origin/master 最新尖（本案与上案分叉→M=merge
# commit 非收口sha——实参应=推后 master_of 而非 SHA_IN）
grep -q "DEPLOY $(master_of)" "$T/deploy.log" && ok "deploy_at_sha 实参=master尖" || { bad "deploy 实参缺/非尖"; cat "$T/deploy.log"; }

# ══ 案③ WOUND① .mode-only 假戳→拒合零推送零簿记 ══
LP_TICKET=O-90042; BR=fix/90042-fakestamp; SHA=$(mk_branch "$BR" w42.txt branch42)
gd=$(git -C "$T/repo" rev-parse --path-format=absolute --git-common-dir)
printf 'merge-scoped\n' > "$gd/check-green-$SHA.mode" # 只产 .mode 无真戳——glob 会误中
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=nostamp
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=verify' && ok ".mode-only 拒合 rc=$RC" || { bad ".mode 放行"; echo "$OUT"; res; }
[ ! -s "$T/push.log" ] && ok "假戳零推送" || bad "假戳有推送"
! grep -q '落成 支=' "$T/inserts.log" && ok "假戳零簿记" || bad "假戳有簿记"
grep -q 'step=verify state=fail' "$T/inserts.log" && ok "verify 败分步行在账" || bad "verify 败行缺"

# ══ 案④ WOUND③ lie-push 报成功不推→ls-remote 对拍拒簿记 ══
LP_TICKET=O-90043; BR=fix/90043-liepush; SHA=$(mk_branch "$BR" w43.txt branch43)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=lie
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=push' && ok "lie-push 对拍拒 rc=$RC" || { bad "lie-push 放行"; echo "$OUT"; res; }
! grep -q '落成 支=' "$T/inserts.log" && ok "未验先簿记零发生" || { bad "假簿记发生"; cat "$T/inserts.log"; }
[ "$(master_of)" != "$SHA" ] && ok "远端 master 未被假推" || bad "远端被假推"

# ══ 案⑤a master 前进+冲突→停报升件不瞎合 ══
LP_TICKET=O-90044; BR=fix/90044-conflict; SHA=$(mk_branch "$BR" shared.txt branchside)
LP_CA_MODE=stamp; LP_PUSH_MODE=real
# master 前进改同文件冲突面
git -C "$T/repo" checkout -q master && git -C "$T/repo" fetch -q origin && git -C "$T/repo" reset -q --hard origin/master && echo masterver > "$T/repo/shared.txt" && git -C "$T/repo" add shared.txt && git -C "$T/repo" commit -qm adv-conflict && git -C "$T/repo" push -q origin HEAD:master && git -C "$T/repo" fetch -q origin
ADV=$(git -C "$T/repo" rev-parse origin/master)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"; : > "$T/esc.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=sync' && ok "冲突停报 rc=$RC" || { bad "冲突被瞎合"; echo "$OUT"; res; }
grep -q 'landpipe_conflict' "$T/esc.log" && ok "冲突升件在案" || bad "冲突未升件"
[ "$(master_of)" = "$ADV" ] && ok "冲突远端 master 未动" || bad "冲突远端被改"
! grep -q '落成 支=' "$T/inserts.log" && ok "冲突零簿记" || bad "冲突有簿记"
git -C "$T/repo" checkout -q --detach "$BASE" 2>/dev/null || true # tolerate: 测试壳归位尽力件——夹具 teardown 兜底

# ══ 案⑤b master 前进+净合→M2 落成（merge 非 rebase——复审祖先存活）══
LP_TICKET=O-90045; BR=fix/90045-cleanadv; SHA=$(mk_branch "$BR" w45.txt branch45)
LP_CA_MODE=stamp; LP_PUSH_MODE=real
git -C "$T/repo" checkout -q master && git -C "$T/repo" fetch -q origin && git -C "$T/repo" reset -q --hard origin/master && echo adv2 > "$T/repo/adv2.txt" && git -C "$T/repo" add adv2.txt && git -C "$T/repo" commit -qm adv-clean && git -C "$T/repo" push -q origin HEAD:master && git -C "$T/repo" fetch -q origin
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(run_lp "$LP_TICKET" "$SHA" --no-deploy); RC=$?
M2=$(res | sed -n 's/.*step=sync state=ok detail=M=\([0-9a-f]*\).*/\1/p' | head -1)
[ "$RC" = 0 ] && [ -n "$M2" ] && [ "$M2" != "$SHA" ] && ok "净合产 M2=${M2:0:9}" || { bad "净合败 rc=$RC M2=$M2"; echo "$OUT"; res; }
[ "$(master_of)" = "$M2" ] && ok "origin/master==M2" || bad "master≠M2 实=$(master_of)"
git -C "$T/repo" fetch -q origin && git -C "$T/repo" merge-base --is-ancestor "$SHA" "$M2" && ok "原尖为 M2 祖先(复审绑定存活)" || bad "原尖非祖先"
grep -q "落成 支=$BR 尖=$SHA merge=$M2" "$T/inserts.log" && ok "落成行尖=原尖 merge=M2" || { bad "落成行形坏"; cat "$T/inserts.log"; }
git -C "$T/repo" checkout -q --detach "$BASE" 2>/dev/null || true # tolerate: 测试壳归位尽力件——夹具 teardown 兜底

# ══ 案⑥ WOUND④ 部署后 SG 对拍败→rc2（落成仍立——簿记在先部署在后）══
LP_TICKET=O-90046; BR=fix/90046-badimg; SHA=$(mk_branch "$BR" w46.txt branch46)
LP_CA_MODE=stamp; LP_PUSH_MODE=real; LP_REVIEW="$SHA"
printf 'o-core:%s|healthy\n' "000000000000" > "$T/ssh.resp"
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" = 2 ] && res | grep -q 'verdict=landed.*deploy=fail\|step=deploy_verify state=fail' && ok "部署对拍败 rc2" || { bad "部署对拍放行 rc=$RC"; echo "$OUT"; res; }
grep -q '落成 支=' "$T/inserts.log" && ok "落成已立(部署败不翻簿记)" || bad "簿记缺"

# ══ 案⑦ lane≠direct→拒（D-70220 分区——train 归列车/未声明 fail-closed）══
LP_TICKET=O-90047; BR=fix/90047-train; SHA=$(mk_branch "$BR" w47.txt branch47)
LP_BIND="$BR|$SHA|train"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
: > "$T/inserts.log"; : > "$T/push.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=bind' && ok "lane=train 拒 rc=$RC" || { bad "lane=train 放行"; echo "$OUT"; }
[ ! -s "$T/push.log" ] && ok "lane 拒零推送" || bad "lane 拒有推送"

# ══ 案⑧ 复审缺→拒（分席闸不归本件裁）══
LP_TICKET=O-90048; BR=fix/90048-norev; SHA=$(mk_branch "$BR" w48.txt branch48)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW=""; LP_CA_MODE=stamp; LP_PUSH_MODE=real
: > "$T/inserts.log"; : > "$T/push.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=review' && ok "复审缺拒 rc=$RC" || { bad "复审缺放行"; echo "$OUT"; res; }
[ ! -s "$T/push.log" ] && ok "复审缺零推送" || bad "复审缺有推送"

# ══ 案⑨ O-70370⑪ deploy 败+对拍面——DEP_STATE 显式追踪防假绿 ══
# 旧径：deploy fail 行后 verify ok 行 tail-1 覆盖→deploy=ok rc0 账实分叉。
LP_TICKET=O-90049; BR=fix/90049-depfail; SHA=$(mk_branch "$BR" w49.txt branch49)
LP_CA_MODE=stamp; LP_PUSH_MODE=real; LP_DEPLOY_RC=1; LP_REVIEW="$SHA"
printf 'o-core:%s|healthy\n' "${SHA:0:12}" > "$T/ssh.resp"
LP_BIND="$BR|$SHA|direct"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"; : > "$T/esc.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" = 2 ] && res | grep -q 'verdict=landed.*deploy=fail' && ok "deploy 败 rc2+deploy=fail(假绿根修)" || { bad "deploy 假绿回归 rc=$RC"; echo "$OUT"; res; }
res | grep -q 'step=deploy state=fail' && ok "deploy fail 分步行在案" || bad "deploy fail 行缺"

# ══ 案⑩ O-70370⑧ push 拒因分类——戳拒签名入 detail+push.log 落盘 ══
LP_TICKET=O-90050; BR=fix/90050-pushrej; SHA=$(mk_branch "$BR" w50.txt branch50)
LP_CA_MODE=stamp; LP_PUSH_MODE=reject; LP_REVIEW="$SHA"; LP_DEPLOY_RC=0
LP_BIND="$BR|$SHA|direct"
: > "$T/inserts.log"; : > "$T/push.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=push' && res | grep -q '拒因=戳拒' && ok "push 拒因分类=戳拒" || { bad "拒因未分类"; echo "$OUT"; res; }
[ -s "$T/res/landpipe-$LP_TICKET-logs/push.log" ] && ok "push.log 证据链落盘" || bad "push.log 缺"
! grep -q '落成 支=' "$T/inserts.log" && ok "push 拒零簿记" || bad "push 拒有簿记"

# ══ 案⑪ O-70370⑦ check_all 败——log= 径入 detail+check_all.log 落盘+残壳自清 ══
LP_TICKET=O-90051; BR=fix/90051-cafail; SHA=$(mk_branch "$BR" w51.txt branch51)
LP_CA_MODE=fail; LP_PUSH_MODE=real; LP_REVIEW="$SHA"
LP_BIND="$BR|$SHA|direct"
: > "$T/inserts.log"; : > "$T/push.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=verify' && res | grep -q 'log=.*check_all.log' && ok "verify 败 detail 载 log 径" || { bad "verify 败无证据链"; echo "$OUT"; res; }
[ -s "$T/res/landpipe-$LP_TICKET-logs/check_all.log" ] && ok "check_all.log 落盘" || bad "check_all.log 缺"
[ ! -d "$T/lpwt/$LP_TICKET" ] && ok "die 后残壳自清(工树+父目录)" || { bad "残壳滞留"; ls -la "$T/lpwt/" 2>/dev/null; }

# ══ 案⑫ O-70370⑦ result 截断前 .prev 归档——上跑败因不灭迹 ══
LP_TICKET=O-90052; BR=fix/90052-prev; SHA=$(mk_branch "$BR" w52.txt branch52)
LP_BIND=""; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC1=$?   # 首跑 bind 败（无绑定行）
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC2=$?   # 次跑同票——RES 非空先归档 .prev
[ -s "$T/res/landpipe-$LP_TICKET.result.prev" ] && grep -q 'verdict=failed' "$T/res/landpipe-$LP_TICKET.result.prev" && ok "result.prev 归档上跑 verdict" || { bad ".prev 归档缺"; ls -la "$T/res/" | grep 90052; }

# ══ 案⑬ O-70370⑫ 孤儿壳起跑扫——>24h 无活进程清/新殼不碰 ══
mkdir -p "$T/lpwt/O-99998/wt" "$T/lpwt/O-99997"
touch -d '2 days ago' "$T/lpwt/O-99998" "$T/lpwt/O-99998/wt"
LP_TICKET=O-90053; BR=fix/90053-orphan; SHA=$(mk_branch "$BR" w53.txt branch53)
LP_BIND=""; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ ! -d "$T/lpwt/O-99998" ] && ok "孤儿壳>24h 已清" || bad "孤儿壳滞留"
[ -d "$T/lpwt/O-99997" ] && ok "新殻不碰(并发在跑保护)" || bad "新殻被误清"

# ══ 案⑭ O-70370⑨ bind fetch 重试——failonce 次成放行/failalways 死 bind ══
LP_TICKET=O-90054; BR=fix/90054-fetch1; SHA=$(mk_branch "$BR" w54.txt branch54)
LP_FETCH_MODE=failonce; LP_FETCH_CMD="bash $T/bin/fetch_stub.sh"
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real; LP_DEPLOY_RC=0
printf 'o-core:%s|healthy\n' "${SHA:0:12}" > "$T/ssh.resp"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(run_lp "$LP_TICKET" "$SHA" --no-deploy); RC=$?
[ "$RC" = 0 ] && ok "fetch failonce 重试放行 rc0" || { bad "fetch 重试仍死 rc=$RC"; echo "$OUT"; res; }
LP_TICKET=O-90055; BR=fix/90055-fetch2; SHA=$(mk_branch "$BR" w55.txt branch55)
LP_FETCH_MODE=failalways
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
: > "$T/push.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=bind' && res | grep -q 'fetch 败' && ok "fetch failalways 死 bind+重试一次仍败" || { bad "fetch 单发毙未根修"; echo "$OUT"; res; }
[ ! -s "$T/push.log" ] && ok "fetch 败零推送" || bad "fetch 败有推送"
LP_FETCH_MODE=ok; LP_FETCH_CMD=""

# ══ 案⑮ O-70370⑩ 簿记写败→escalate 升件（master 已合无落成行=僵尸票面）══
LP_TICKET=O-90056; BR=fix/90056-bookfail; SHA=$(mk_branch "$BR" w56.txt branch56)
LP_PSQL_INSERT_RC=1; LP_CA_MODE=stamp; LP_PUSH_MODE=real; LP_REVIEW="$SHA"; LP_DEPLOY_RC=0
LP_BIND="$BR|$SHA|direct"
printf 'o-core:%s|healthy\n' "${SHA:0:12}" > "$T/ssh.resp"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"; : > "$T/esc.log"
OUT=$(run_lp "$LP_TICKET" "$SHA" --no-deploy); RC=$?
[ "$RC" = 0 ] && res | grep -q 'verdict=landed' && ok "簿记写败不阻链 rc0" || { bad "簿记写败阻链 rc=$RC"; echo "$OUT"; res; }
grep -q "landpipe_bookfail_$LP_TICKET" "$T/esc.log" && ok "簿记写败 escalate 升件在案" || { bad "簿记写败未升件"; cat "$T/esc.log"; }
LP_PSQL_INSERT_RC=0

# ══ 案⑯ 残壳自清——成功径工树+父目录亦收（案② O-90041 早前已跑）══
[ ! -d "$T/lpwt/O-90041" ] && ok "成功径残壳自清" || { bad "成功残壳滞留"; ls "$T/lpwt/"; }

# ══ 案⑪ O-70380 态势页窗内漂移→末刻resync+戳随树迁→落成 ══
# 自我席每拍态势页簿记推master尖=70360实证ff必坏面——漂移面全中
# docs/态势.md（check_all零消费面）→码面逐比特同→戳迁M2直推。
LP_TICKET=O-90051; BR=fix/90049-driftstate51; SHA=$(mk_branch "$BR" w51.txt branch51)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
LP_CA_DRIFT=statepage
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"; : > "$T/drift.log"; : > "$T/ca.log"
OUT=$(run_lp "$LP_TICKET" "$SHA" --no-deploy); RC=$?
M51=$(res | sed -n 's/.*verdict=landed sha=[0-9a-f]* merge=\([0-9a-f]*\).*/\1/p')
[ "$RC" = 0 ] && [ -n "$M51" ] && [ "$M51" != "$SHA" ] && ok "态势页漂移resync落成 M51=${M51:0:9}" || { bad "态势页漂移链败 rc=$RC M51=$M51"; echo "$OUT"; res; }
res | grep -q 'step=resync state=ok detail=态势页漂移戳随树迁' && ok "resync态势页分步行在案" || { bad "resync行缺"; res; }
D51=$(awk '{print $1}' "$T/drift.log" | head -1)
[ -n "$D51" ] && git -C "$T/repo" fetch -q origin && git -C "$T/repo" merge-base --is-ancestor "$D51" "$M51" \
	&& ok "漂移commit为M9祖先(共存实证)" || bad "漂移commit未入合并"
grep -q "落成 支=$BR 尖=$SHA merge=$M51" "$T/inserts.log" && ok "落成行尖=原尖 merge=M9" || { bad "落成行形坏"; cat "$T/inserts.log"; }
[ "$(grep -c CHECKALL "$T/ca.log")" = "1" ] && ok "态势页漂移零重验(戳随树迁)" || { bad "态势页漂移误重验"; cat "$T/ca.log"; }

# ══ 案⑫ O-70380 码面窗内漂移→末刻resync+原地重验→落成 ══
# 漂移含他件=绿判定不可外推——原地重跑check_all再验（不赌窗不裸迁）。
LP_TICKET=O-90052; BR=fix/90050-driftcode52; SHA=$(mk_branch "$BR" w52.txt branch52)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
LP_CA_DRIFT=code
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"; : > "$T/drift.log"; : > "$T/ca.log"
OUT=$(run_lp "$LP_TICKET" "$SHA" --no-deploy); RC=$?
M10=$(res | sed -n 's/.*verdict=landed sha=[0-9a-f]* merge=\([0-9a-f]*\).*/\1/p')
[ "$RC" = 0 ] && [ -n "$M10" ] && ok "码面漂移重验落成 M10=${M10:0:9}" || { bad "码面漂移链败 rc=$RC M10=$M10"; echo "$OUT"; res; }
res | grep -q 'step=resync state=ok detail=码面漂移原地重验' && ok "resync重验分步行在案" || { bad "reverify行缺"; res; }
[ "$(grep -c CHECKALL "$T/ca.log")" = "2" ] && ok "码面漂移原地重验=check_all×2" || { bad "重验次数≠2"; cat "$T/ca.log"; }
grep -q "落成 支=$BR 尖=$SHA merge=$M10" "$T/inserts.log" && ok "码面漂移落成行在案" || bad "码面漂移簿记缺"

# ══ 案⑪ O-70380 窗内持续漂移→resync上界3拍显式败零推送 ══
# 每跑check_all皆推码面漂移=窗永不闭——上界耗尽die push让位人工，
# 不静默重试不烧推送（push段零发起=远端未触）。
LP_TICKET=O-90051; BR=fix/90051-driftloop; SHA=$(mk_branch "$BR" w51.txt branch51)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
LP_CA_DRIFT=always LP_CA_DRIFT_FILE=drift_code_70380.go
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"; : > "$T/drift.log"; : > "$T/ca.log"
OUT=$(run_lp "$LP_TICKET" "$SHA" --no-deploy); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=push' && res | grep -q '持续漂移' \
	&& ok "持续漂移上界显式败 rc=$RC" || { bad "持续漂移未显式败"; echo "$OUT"; res; }
[ "$(grep -c CHECKALL "$T/ca.log")" = "4" ] && ok "持续漂移验跑=初验+3重验=4" || { bad "验跑数≠4"; cat "$T/ca.log"; }
[ ! -s "$T/push.log" ] && ok "持续漂移零推送发起" || bad "持续漂移有推送"
! grep -q '落成 支=' "$T/inserts.log" && ok "持续漂移零簿记" || bad "持续漂移有簿记"
# O-70550①顶牛自闭环——上界耗尽不再裸 die：escalate 升件带 diff 摘要
grep -q "landpipe_resync_exhausted_$LP_TICKET" "$T/esc.log" && ok "持续漂移超限升件在案(带diff摘要)" || { bad "超限未升件"; cat "$T/esc.log"; }

# ══ 案⑰ O-70450 ls-remote 首返空次返正→重试放行 verdict=landed ══
# 70380 实证面：push 成而验证器瞬断返空（remote=?）单拍 die=僵尸票——
# 返空/未含重试 3 拍，首拍空不杀链，次拍对拍实证续走簿记/部署。
LP_TICKET=O-90057; BR=fix/90057-lrtrans; SHA=$(mk_branch "$BR" w57.txt branch57)
LP_LSREMOTE_MODE=empty1 LP_LSREMOTE_CMD="bash $T/bin/lsremote_stub.sh" LP_LSREMOTE_SLEEP=0
LP_CA_MODE=stamp; LP_PUSH_MODE=real; LP_REVIEW="$SHA"; LP_CA_DRIFT=; LP_CA_DRIFT_FILE=
printf 'o-core:%s|healthy\n' "${SHA:0:12}" > "$T/ssh.resp"
LP_BIND="$BR|$SHA|direct"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(run_lp "$LP_TICKET" "$SHA" --no-deploy); RC=$?
[ "$RC" = 0 ] && res | grep -q 'verdict=landed' && ok "ls-remote 首空次正重试放行 landed" || { bad "ls-remote 瞬断仍杀链 rc=$RC"; echo "$OUT"; res; }
grep -q "落成 支=$BR 尖=$SHA" "$T/inserts.log" && ok "瞬断重试后簿记在案" || bad "瞬断簿记缺"
M57=$(res | sed -n 's/.*verdict=landed sha=[0-9a-f]* merge=\([0-9a-f]*\).*/\1/p')
[ -n "$M57" ] && [ "$(master_of)" = "$M57" ] && ok "瞬断案远端 master==M" || bad "瞬断案 master 未至 M=$M57 实=$(master_of)"

# ══ 案⑱ O-70450 ls-remote 恒返空→3 拍重试毕显式 die 零簿记 ══
# 重试不改 WOUND③ 语义——真未含（推报成功但远端永不含）重试耗尽
# 仍拒簿记，detail 载重试拍数。
LP_TICKET=O-90058; BR=fix/90058-lrvoid; SHA=$(mk_branch "$BR" w58.txt branch58)
LP_LSREMOTE_MODE=emptyall LP_LSREMOTE_CMD="bash $T/bin/lsremote_stub.sh" LP_LSREMOTE_SLEEP=0
LP_CA_MODE=stamp; LP_PUSH_MODE=real; LP_REVIEW="$SHA"; LP_CA_DRIFT=; LP_CA_DRIFT_FILE=
LP_BIND="$BR|$SHA|direct"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=push' && res | grep -q '重试毕' && ok "ls-remote 恒空重试毕显式败" || { bad "恒空未显式败"; echo "$OUT"; res; }
! grep -q '落成 支=' "$T/inserts.log" && ok "恒空零簿记(WOUND③不破)" || bad "恒空有簿记"
[ ! -s "$T/deploy.log" ] && ok "恒空零部署" || bad "恒空有部署"
LP_LSREMOTE_MODE=ok; LP_LSREMOTE_CMD=""; LP_LSREMOTE_SLEEP=10

# ══ 案⑲ O-70550③ 验证死自动重跑——dieonce 首跑亡次跑成→landed ══
# 进程亡无判词（rc≠0 无 ✅/❌ [check-all] 终判行）自动重跑上限2——
# 机械死与码红分流：桩 dieonce=首跑静默亡次跑 stamp，验重跑救回链。
LP_TICKET=O-90059; BR=fix/90059-dieonce; SHA=$(mk_branch "$BR" w59.txt branch59)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=dieonce; LP_PUSH_MODE=real; LP_DEPLOY_RC=0
printf 'o-core:%s|healthy\n' "${SHA:0:12}" > "$T/ssh.resp"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"; : > "$T/ca.log"
OUT=$(run_lp "$LP_TICKET" "$SHA" --no-deploy); RC=$?
[ "$RC" = 0 ] && res | grep -q 'verdict=landed' && ok "验证死重跑救回 landed rc0" || { bad "验证死未救回 rc=$RC"; echo "$OUT"; res; }
[ "$(grep -c CHECKALL "$T/ca.log")" = "2" ] && ok "验证死重跑=check_all×2(亡+成)" || { bad "重跑次数≠2"; cat "$T/ca.log"; }
[ -f "$T/res/landpipe-$LP_TICKET-logs/check_all.log.rerun2" ] && ok "rerun 日志分件在案(证据链不断)" || bad "rerun 日志缺"

# ══ 案⑳ O-70550③ 验证死重跑上限——die 恒亡→3跑尽显式败 ══
# 上限=1初跑+2重跑=3——防死循环；真死非瞬死让位人工，败因指末跑日志。
LP_TICKET=O-90060; BR=fix/90060-dieloop; SHA=$(mk_branch "$BR" w60.txt branch60)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=die; LP_PUSH_MODE=real
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/ca.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=verify' && res | grep -q 'check_all.log.rerun3' \
	&& ok "验证死3跑尽显式败(上限2重跑)" || { bad "死循环未封顶/败因不对"; echo "$OUT"; res; }
[ "$(grep -c CHECKALL "$T/ca.log")" = "3" ] && ok "验证死跑数=初跑+2重跑=3" || { bad "跑数≠3"; cat "$T/ca.log"; }
[ ! -s "$T/push.log" ] && ok "验证死尽零推送" || bad "验证死尽有推送"

# ══ 案㉑ O-70550④ 验前预检·脏树——bootstrap 留痕→precheck 秒拒零验证 ══
# 旧径：check_all 全谱跑完尾闸才见脏树拒戳=~30min 白烧；新径 WT 建后
# 即判 porcelain 非空 die——闸红从验证末端提到动手前。
LP_TICKET=O-90061; BR=fix/90061-dirty; SHA=$(mk_branch "$BR" w61.txt branch61)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
LP_BOOTSTRAP_DIRTY=1
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/ca.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=precheck' && res | grep -q '工树脏' \
	&& ok "脏树预检秒拒 rc=$RC" || { bad "脏树未预检拦"; echo "$OUT"; res; }
[ ! -s "$T/ca.log" ] && ok "脏树零 check_all 白烧" || { bad "脏树仍烧验证"; cat "$T/ca.log"; }
[ ! -s "$T/push.log" ] && ok "脏树零推送" || bad "脏树有推送"
LP_BOOTSTRAP_DIRTY=0

# ══ 案㉒ O-70550④ 验前预检·免疫trailer——触面未宣告→precheck 秒拒 ══
LP_TICKET=O-90062; BR=fix/90062-immune; SHA=$(mk_branch "$BR" w62.txt branch62)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
LP_IMMUNE_FAIL=1
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/ca.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=precheck' && res | grep -q '免疫件 trailer 缺' \
	&& ok "免疫trailer预检秒拒 rc=$RC" || { bad "免疫未预检拦"; echo "$OUT"; res; }
[ ! -s "$T/ca.log" ] && ok "免疫缺零 check_all 白烧" || { bad "免疫缺仍烧验证"; cat "$T/ca.log"; }
LP_IMMUNE_FAIL=0

# ══ 案㉓a O-84361 postmerge gen stale——初 sync 合并后重生 bootstrap ══
# 支尖 BASE 落后 origin/master，初 sync 必产 merge commit；bootstrap 面
# 首跑须钉支尖 SHA、次跑须钉合并尖 M——缺次跑则 verify 用支尖陈 gen。
LP_TICKET=O-90065; BR=fix/90065-postmerge-gen; SHA=$(mk_branch "$BR" w65.txt branch65)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
LP_CA_DRIFT=; LP_CA_DRIFT_FILE=
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/ca.log"; : > "$T/bootstrap.log"
OUT=$(run_lp "$LP_TICKET" "$SHA" --no-deploy); RC=$?
M65=$(res | sed -n 's/.*verdict=landed sha=[0-9a-f]* merge=\([0-9a-f]*\).*/\1/p')
[ "$RC" = 0 ] && [ -n "$M65" ] && [ "$M65" != "$SHA" ] && ok "postmerge 初sync落成 M65=${M65:0:9}" || { bad "postmerge 初sync链败 rc=$RC M65=$M65"; echo "$OUT"; res; }
[ "$(grep -c '^BOOTSTRAP ' "$T/bootstrap.log")" = "2" ] && ok "初sync后bootstrap重生=2跑" || { bad "初sync bootstrap跑数≠2"; cat "$T/bootstrap.log"; }
[ "$(sed -n '1s/^BOOTSTRAP //p' "$T/bootstrap.log")" = "$SHA" ] && ok "bootstrap首跑钉支尖" || bad "bootstrap首跑sha错"
[ "$(sed -n '2s/^BOOTSTRAP //p' "$T/bootstrap.log")" = "$M65" ] && ok "bootstrap次跑钉合并尖" || { bad "bootstrap次跑未钉M"; cat "$T/bootstrap.log"; }

# ══ 案㉓b O-84361 postmerge gen stale——末刻resync 合并后亦重生 bootstrap ══
LP_TICKET=O-90066; BR=fix/90066-resync-gen; SHA=$(mk_branch "$BR" w66.txt branch66)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
LP_CA_DRIFT=code LP_CA_DRIFT_FILE=drift_code_84361.go
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/ca.log"; : > "$T/bootstrap.log"; : > "$T/drift.log"
OUT=$(run_lp "$LP_TICKET" "$SHA" --no-deploy); RC=$?
M66=$(res | sed -n 's/.*verdict=landed sha=[0-9a-f]* merge=\([0-9a-f]*\).*/\1/p')
[ "$RC" = 0 ] && [ -n "$M66" ] && ok "postmerge resync落成 M66=${M66:0:9}" || { bad "postmerge resync链败 rc=$RC M66=$M66"; echo "$OUT"; res; }
[ "$(grep -c '^BOOTSTRAP ' "$T/bootstrap.log")" = "3" ] && ok "resync后bootstrap重生=3跑" || { bad "resync bootstrap跑数≠3"; cat "$T/bootstrap.log"; }
[ "$(sed -n '3s/^BOOTSTRAP //p' "$T/bootstrap.log")" = "$M66" ] && ok "bootstrap末跑钉resync合并尖" || { bad "bootstrap末跑未钉M"; cat "$T/bootstrap.log"; }
LP_CA_DRIFT=; LP_CA_DRIFT_FILE=

# ══ 案㉓ O-70550⑰ digest·dry-run——候选齐但不落地不写 spawn ══
LP_TICKET=""; LP_BIND=""; LP_REVIEW=""
LP_TICKET=O-90063; BR=fix/90063-digest; SHA=$(mk_branch "$BR" w63.txt branch63)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_DIGEST_REVIEW="$SHA"
LP_DIGEST_CAND="O-90063|$BR|$SHA|direct|$(( $(date +%s) - 400 ))|100"
LP_CA_MODE=stamp; LP_PUSH_MODE=real; LP_DEPLOY_RC=0
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(run_lp --digest --dry-run); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q 'DRY 可消化 O-90063' && echo "$OUT" | grep -q 'digest 拍讫 spawned=1' \
	&& ok "digest dry-run 候选可消化判读" || { bad "dry-run 判读异常 rc=$RC"; echo "$OUT"; }
! grep -q 'landpipe_digest 启' "$T/inserts.log" && ok "dry-run 零 spawn 行零子件" || bad "dry-run 有 spawn"
[ ! -s "$T/push.log" ] && ok "dry-run 零推送" || bad "dry-run 有推送"

# ══ 案㉔ O-70550⑰ digest·真消化——spawn 行+串行唤起全链 landed ══
# 收口落账→无人接力自转验收面：digest_spawn 落账→子件 landpipe 同径
# 全链（bind→wt→precheck→sync→verify→review→push→book→deploy skip）。
LP_TICKET=O-90064; BR=fix/90064-digest; SHA=$(mk_branch "$BR" w64.txt branch64)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_DIGEST_REVIEW="$SHA"
LP_DIGEST_CAND="O-90064|$BR|$SHA|direct|$(( $(date +%s) - 400 ))|100"
LP_CA_MODE=stamp; LP_PUSH_MODE=real; LP_DEPLOY_RC=0
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"; : > "$T/ca.log"
OUT=$(run_lp --digest --no-deploy); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q '▶ 消化 O-90064' && echo "$OUT" | grep -q 'digest 拍讫 spawned=1' \
	&& ok "digest 真消化唤起+拍讫" || { bad "digest 消化异常 rc=$RC"; echo "$OUT"; }
grep -q "landpipe_digest 启 sha=$SHA" "$T/inserts.log" && ok "digest_spawn 落账行在案(sha全值=预算键)" || { bad "spawn 行缺"; cat "$T/inserts.log"; }
grep -q "landpipe_digest 拍讫 spawned=1" "$T/inserts.log" && ok "拍级簿记行在案" || bad "拍级行缺"
grep -q "ops_headless" "$T/psql.log" && ok "LPDIG headless beat 在案" || bad "beat 缺"
DRES=$(cat "$T/res/landpipe-O-90064.result" 2>/dev/null)
echo "$DRES" | grep -q 'verdict=landed.*deploy=skip' && ok "子件全链 landed+--no-deploy 透传" || { bad "子件未落成"; echo "$DRES"; }
M64=$(echo "$DRES" | sed -n 's/.*verdict=landed sha=[0-9a-f]* merge=\([0-9a-f]*\).*/\1/p')
[ -n "$M64" ] && [ "$(master_of)" = "$M64" ] && ok "digest 消化远端 master==M" || bad "digest 消化 master 未至 M=$M64"

# ══ 案㉕ O-70550⑰ digest·预检跳集——dry-run 五类跳因同拍判读 ══
# 已落地祖先/lane≠direct/支尖漂移——预检不过跳过不烧验证不写 spawn。
LP_TICKET=""
EKS=$(git -C "$T/repo" rev-parse origin/master)   # 已落地面=master 尖本体
git -C "$T/repo" checkout -qb fix/90066-drift2 "$BASE" 2>/dev/null && echo d1 > "$T/repo/d66.txt" && git -C "$T/repo" add d66.txt && git -C "$T/repo" commit -qm c1 && SHA66A=$(git -C "$T/repo" rev-parse HEAD) && echo d2 > "$T/repo/d66.txt" && git -C "$T/repo" add d66.txt && git -C "$T/repo" commit -qm c2 && SHA66B=$(git -C "$T/repo" rev-parse HEAD)
LP_BIND=""; LP_REVIEW=""; LP_DIGEST_REVIEW="deadbeef"
LP_DIGEST_CAND="O-90065|fix/90065-x|$EKS|direct|$(( $(date +%s) - 400 ))|101
O-90066|fix/90066-train|$SHA66B|train|$(( $(date +%s) - 400 ))|102
O-90067|fix/90066-drift2|$SHA66A|direct|$(( $(date +%s) - 400 ))|103"
: > "$T/inserts.log"; : > "$T/push.log"
OUT=$(run_lp --digest --dry-run); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q '跳 O-90065.*已落地' && echo "$OUT" | grep -q '跳 O-90066.*非 direct' \
	&& echo "$OUT" | grep -q '跳 O-90067.*支尖漂移' && echo "$OUT" | grep -q 'digest 拍讫 spawned=0' \
	&& ok "digest 三类预检跳因同拍判读" || { bad "预检跳因判读异常"; echo "$OUT"; }
! grep -q 'landpipe_digest 启' "$T/inserts.log" && ok "预检跳过零 spawn 零验证" || bad "跳票有 spawn"

# ══ 案㉖ O-70550⑰ digest·复审缺跳——无复审过不烧 check_all ══
LP_TICKET=O-90068; BR=fix/90068-norev; SHA=$(mk_branch "$BR" w68.txt branch68)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW=""; LP_DIGEST_REVIEW=""
LP_DIGEST_CAND="O-90068|$BR|$SHA|direct|$(( $(date +%s) - 400 ))|104"
: > "$T/inserts.log"; : > "$T/ca.log"
OUT=$(run_lp --digest --dry-run); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q '跳 O-90068.*复审过未在案' && ok "复审缺预检跳" || { bad "复审缺未跳"; echo "$OUT"; }
[ ! -s "$T/ca.log" ] && ok "复审缺零 check_all 烧" || bad "复审缺烧验证"

# ══ 案㉗ O-70550⑰ digest·尝试预算尽——att≥3 升件一次不烧 spawn ══
LP_TICKET=O-90069; BR=fix/90069-budget; SHA=$(mk_branch "$BR" w69.txt branch69)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_DIGEST_REVIEW="$SHA"
LP_DIGEST_ATT="3|555"; LP_DIGEST_ATTEMPTS=3
LP_DIGEST_CAND="O-90069|$BR|$SHA|direct|$(( $(date +%s) - 400 ))|105"
: > "$T/inserts.log"; : > "$T/esc.log"
OUT=$(run_lp --digest --dry-run); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q '跳 O-90069.*预算尽' && ok "预算尽预检跳" || { bad "预算尽未跳"; echo "$OUT"; }
grep -q 'landpipe_digest_budget_O-90069' "$T/esc.log" && ok "预算尽升件在案(24h去重兜底)" || { bad "预算尽未升件"; cat "$T/esc.log"; }
! grep -q 'landpipe_digest 启' "$T/inserts.log" && ok "预算尽零 spawn" || bad "预算尽有 spawn"
LP_DIGEST_ATT="0|0"; LP_DIGEST_ATTEMPTS=3

# ══ 案㉘ O-70550⑰ digest·败因分类——人工裁决类不重试/机械可重试放行 ══
LP_TICKET=O-90070; BR=fix/90070-term; SHA=$(mk_branch "$BR" w70.txt branch70)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_DIGEST_REVIEW="$SHA"
LP_DIGEST_LAST="landpipe O-90070 step=sync state=fail detail=对 origin/master 合冲突已 abort+升件"
LP_DIGEST_CAND="O-90070|$BR|$SHA|direct|$(( $(date +%s) - 400 ))|106"
OUT=$(run_lp --digest --dry-run); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q '跳 O-90070.*人工裁决类' && ok "合冲突败因=人工裁决类不重试" || { bad "终态败因误重试"; echo "$OUT"; }
LP_TICKET=O-90071; BR=fix/90071-retry; SHA=$(mk_branch "$BR" w71.txt branch71)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_DIGEST_REVIEW="$SHA"
LP_DIGEST_LAST="landpipe O-90071 step=verify state=fail detail=check_all 红（wt=x M=abc）"
LP_DIGEST_CAND="O-90071|$BR|$SHA|direct|$(( $(date +%s) - 400 ))|107"
OUT=$(run_lp --digest --dry-run); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q 'DRY 可消化 O-90071' && ok "check_all红败因=机械可重试放行" || { bad "可重试败因误杀"; echo "$OUT"; }
LP_DIGEST_LAST=""

# ══ 案㉙ O-70550⑰ digest·grace 窗+在途锁——双闸各自让位 ══
LP_TICKET=O-90072; BR=fix/90072-grace; SHA=$(mk_branch "$BR" w72.txt branch72)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_DIGEST_REVIEW="$SHA"
LP_DIGEST_GRACE_S=999999
LP_DIGEST_CAND="O-90072|$BR|$SHA|direct|$(date +%s)|108"
OUT=$(run_lp --digest --dry-run); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q '跳 O-90072.*grace 窗内' && ok "grace 窗预检跳(收口未满不抢跑)" || { bad "grace 未跳"; echo "$OUT"; }
LP_DIGEST_GRACE_S=0
# 在途锁——主壳真持 O_LP_LOCK=lp-x.lock（LP_TICKET 空→x）跨 digest 调用，
# 探占失败=本拍让位不烧 spawn 预算（flock 在打开文件描述上——fd9 持锁）。
LP_TICKET=O-90073; BR=fix/90073-lock; SHA=$(mk_branch "$BR" w73.txt branch73)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_DIGEST_REVIEW="$SHA"
LP_DIGEST_CAND="O-90073|$BR|$SHA|direct|$(( $(date +%s) - 400 ))|109"
LP_TICKET=""
exec 9>"$T/lp-x.lock" && flock -n 9 || { bad "在途锁预置失败"; }
OUT=$(run_lp --digest --dry-run); RC=$?
exec 9>&-
[ "$RC" = 0 ] && echo "$OUT" | grep -q '跳 O-90073.*在途' && ok "在途锁预检跳(不烧spawn预算)" || { bad "在途锁未跳"; echo "$OUT"; }

# ══ O-99800 僵尸壳预检③b（#81411 实证：远端支删+本地壳残留→支尖判过
# →sync merge 撞「内容已上游」冲突白烧 spawn 预算）══
# 案A 支亡未上游——远端支删、本地壳在、cherry 非空→跳过待人工不烧预算
LP_TICKET=O-90074; BR=fix/90074-zombie; SHA=$(mk_branch "$BR" w74.txt branch74)
LP_DIGEST_CAND="O-90074|$BR|$SHA|direct|$(( $(date +%s) - 400 ))|110"
git -C "$T/repo" push -q origin ":refs/heads/$BR" 2>/dev/null # 远端支删——本地壳 refs/heads/$BR 残留
OUT=$(run_lp --digest --dry-run); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q '跳 O-90074.*僵尸壳.*支亡' && ok "僵尸壳支亡预检跳(不烧spawn预算)" || { bad "僵尸壳支亡未跳"; echo "$OUT"; }
# 案B 票已落地——支内容经 cherry-pick 等价上游(cherry 空)+远端支删→死件跳过
LP_TICKET=O-90075; BR=fix/90075-landed; SHA=$(mk_branch "$BR" w75.txt branch75)
git -C "$T/repo" checkout -q master && git -C "$T/repo" reset -q --hard origin/master \
	&& git -C "$T/repo" -c core.editor=true cherry-pick "$SHA" >/dev/null 2>&1 \
	&& git -C "$T/repo" push -q origin master && git -C "$T/repo" fetch -q origin
# cherry-pick 产生同 patch-id 新尖——origin/master 已含等价补丁→cherry 空
git -C "$T/repo" push -q origin ":refs/heads/$BR" 2>/dev/null
LP_DIGEST_CAND="O-90075|$BR|$SHA|direct|$(( $(date +%s) - 400 ))|111"
OUT=$(run_lp --digest --dry-run); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q '跳 O-90075.*僵尸壳.*票已落地' && ok "僵尸壳已落地预检跳(cherry空死件)" || { bad "僵尸壳已落地未跳"; echo "$OUT"; }

# ══ O-100002 票态负闸（O-99995 aff59baa 实证根修）══
# 案A spec① rejected-before-scan——票态=rejected digest 不 spawn 不烧预算；
# 同票手动径 bind 后 ticketgate 早死不建树不烧验证。
LP_TICKET=O-90076; BR=fix/90076-rejscan; SHA=$(mk_branch "$BR" w76.txt branch76)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_DIGEST_REVIEW="$SHA"
LP_DIGEST_CAND="O-90076|$BR|$SHA|direct|$(( $(date +%s) - 400 ))|112"
tdb_sql "UPDATE tickets SET state='rejected' WHERE ticket='O-90076'"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/ca.log"
OUT=$(run_lp --digest --dry-run); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q '跳 O-90076.*非待消化' && echo "$OUT" | grep -q 'digest 拍讫 spawned=0' \
	&& ok "rejected 票 digest 扫描期跳(不spawn不烧预算)" || { bad "rejected 票仍被消化"; echo "$OUT"; }
! grep -q 'landpipe_digest 启' "$T/inserts.log" && ok "rejected 票零 spawn 行" || bad "rejected 票有 spawn"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=ticketgate' && ok "rejected 票手动径 bind后早死" || { bad "rejected 票手动径放行"; echo "$OUT"; res; }
[ ! -s "$T/ca.log" ] && ok "rejected 票零 check_all 白烧" || bad "rejected 票烧验证"
tdb_sql "UPDATE tickets SET state='closed' WHERE ticket='O-90076'"

# 案B spec② 轮次序负闸——state=closed 但收口 epoch 后 rejected 转移在案
# 无新一轮恢复链→旧复审过不得消化（态面干净≠轮次干净）。
LP_TICKET=O-90077; BR=fix/90077-rejround; SHA=$(mk_branch "$BR" w77.txt branch77)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_DIGEST_REVIEW="$SHA"
E77=$(( $(date +%s) - 400 ))
LP_DIGEST_CAND="O-90077|$BR|$SHA|direct|$E77|113"
tdb_tr O-90077 rejected "-300 seconds"   # 收口(400s前)后 100s 处 rejected
: > "$T/inserts.log"
OUT=$(run_lp --digest --dry-run); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q '跳 O-90077.*轮次序负闸' && ok "收口后 rejected 无恢复链=轮次序负闸跳" || { bad "轮次序负闸未拦"; echo "$OUT"; }
! grep -q 'landpipe_digest 启' "$T/inserts.log" && ok "轮次序负闸零 spawn" || bad "轮次序负闸有 spawn"

# 案C spec⑤ 新轮恢复——同上 rejected 后有更新一轮 closed 转移→放行不黑名单。
LP_TICKET=O-90078; BR=fix/90078-recover; SHA=$(mk_branch "$BR" w78.txt branch78)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_DIGEST_REVIEW="$SHA"
E78=$(( $(date +%s) - 400 ))
LP_DIGEST_CAND="O-90078|$BR|$SHA|direct|$E78|114"
tdb_tr O-90078 rejected "-300 seconds"
tdb_tr O-90078 closed "-200 seconds"     # rejected 后新一轮 closed=恢复链
OUT=$(run_lp --digest --dry-run); RC=$?
[ "$RC" = 0 ] && echo "$OUT" | grep -q 'DRY 可消化 O-90078' && ok "新一轮 closed 恢复链放行(历史 rejected 不黑名单)" || { bad "恢复链误杀"; echo "$OUT"; }

# 案D spec④ rejected-during-verify——check_all 跑完票态翻 rejected，
# push 前权威复核必须 abort：零推送零簿记零部署，步态=push fail 负闸因由。
LP_TICKET=O-90079; BR=fix/90079-race; SHA=$(mk_branch "$BR" w79.txt branch79)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
LP_TDB_FLIP="$T/tickets.db"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"; : > "$T/ca.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=push' && res | grep -q '票态负闸' \
	&& ok "verify中rejected→push前负闸abort rc=$RC" || { bad "竞态未拦"; echo "$OUT"; res; }
[ ! -s "$T/push.log" ] && ok "竞态案零推送(止于push前)" || { bad "竞态案仍推送"; cat "$T/push.log"; }
! grep -q '落成 支=' "$T/inserts.log" && ok "竞态案零簿记" || bad "竞态案有簿记"
[ ! -s "$T/deploy.log" ] && ok "竞态案零部署" || bad "竞态案有部署"
res | grep -q 'step=ticketgate state=ok' && ok "bind后闸过/verify窗内翻转=push闸兜底" || bad "ticketgate 步态缺"
LP_TDB_FLIP=""

# 案E spec③ deploy 前复核——push 成功后票态翻 rejected：簿记后 deploy
# 前窗口内负闸 abort 不外溢（merged 留人工裁决，deploy.log 零唤起）。
LP_TICKET=O-90080; BR=fix/90080-depgate; SHA=$(mk_branch "$BR" w80.txt branch80)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
LP_TDB_FLIP_PUSH="$T/tickets.db"
printf 'o-core:%s|healthy\n' "${SHA:0:12}" > "$T/ssh.resp"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" = 2 ] && res | grep -q 'verdict=landed.*deploy=fail' && res | grep -q 'step=deploy state=fail.*票态负闸' \
	&& ok "push后rejected→deploy前负闸abort rc2" || { bad "deploy闸未拦"; echo "$OUT"; res; }
[ ! -s "$T/deploy.log" ] && ok "deploy 闸零 deploy 唤起(不外溢)" || { bad "deploy 闸仍部署"; cat "$T/deploy.log"; }
grep -qE "PUSH [0-9a-f]+:master" "$T/push.log" && ok "push 已成(负闸止于deploy不追push)" || bad "push 缺"
LP_TDB_FLIP_PUSH=""

# 案F spec⑥ tickets.db 不可读——digest 拍 fail-closed 让位；手动径
# ticketgate 死（禁查询失败默认放行）。
LP_TICKET=O-90081; BR=fix/90081-nodb; SHA=$(mk_branch "$BR" w81.txt branch81)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_DIGEST_REVIEW="$SHA"
LP_DIGEST_CAND="O-90081|$BR|$SHA|direct|$(( $(date +%s) - 400 ))|115"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(O_LP_TDB_OVERRIDE="$T/nonexistent.db" run_lp --digest --dry-run); RC=$?
[ "$RC" != 0 ] && echo "$OUT" | grep -q '票台账不可达' && ok "tickets.db 缺席 digest fail-closed 让位" || { bad "db缺席仍消化"; echo "$OUT"; }
OUT=$(O_LP_TDB_OVERRIDE="$T/nonexistent.db" run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" != 0 ] && res | grep -q 'verdict=failed step=ticketgate' && ok "tickets.db 缺席手动径负闸死" || { bad "db缺席手动径放行"; echo "$OUT"; res; }
[ ! -s "$T/push.log" ] && ok "db缺席案零推送" || bad "db缺席案有推送"

# ══ 案G O-100012① deploy步白名单——push/簿记后票态翻 landed（簿记转录
#    先于闸读竞态输家=O-100010 f843e4c4 实证）：landed=已合待署正是
#    deploy 步存在意义，专用闸 lp_deploy_gate 必须直通不自锁。══
LP_TICKET=O-90082; BR=fix/90082-deplanded; SHA=$(mk_branch "$BR" w82.txt branch82)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
LP_TDB_FLIP_PUSH="$T/tickets.db"; LP_TDB_FLIP_STATE=landed
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(LP_DEPLOY_CLEAN=1 run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" = 0 ] && res | grep -q 'verdict=landed.*deploy=clean-skip' \
	&& ok "push后landed→deploy步直通 rc0(竞态输家不自锁)" || { bad "landed态deploy被拦"; echo "$OUT"; res; }
[ -s "$T/deploy.log" ] && grep -q "DEPLOY " "$T/deploy.log" && ok "landed案 deploy 实参唤起在案" || { bad "landed案 deploy 未唤起"; cat "$T/deploy.log"; }
res | grep -q 'step=deploy state=clean-skip' && ok "landed案 deploy 分步行在案" || bad "landed案 deploy 分步行缺"
LP_TDB_FLIP_PUSH=""

# ══ 案H O-100012① deploy步白名单负侧——push/簿记后票态翻 building
#    （返工负态）：专用闸仍须 abort 不外溢（rejected 案E 在案，本案
#    锚 dispatched/accepted/building 返工族同拒）。══
LP_TICKET=O-90083; BR=fix/90083-depwip; SHA=$(mk_branch "$BR" w83.txt branch83)
LP_BIND="$BR|$SHA|direct"; LP_REVIEW="$SHA"; LP_CA_MODE=stamp; LP_PUSH_MODE=real
LP_TDB_FLIP_PUSH="$T/tickets.db"; LP_TDB_FLIP_STATE=building
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/deploy.log"
OUT=$(run_lp "$LP_TICKET" "$SHA"); RC=$?
[ "$RC" = 2 ] && res | grep -q 'verdict=landed.*deploy=fail' && res | grep -q 'step=deploy state=fail.*票态负闸' \
	&& ok "push后building→deploy步负闸abort rc2(返工族仍拦)" || { bad "building态deploy误放"; echo "$OUT"; res; }
[ ! -s "$T/deploy.log" ] && ok "building案 deploy 零唤起(不外溢)" || { bad "building案仍部署"; cat "$T/deploy.log"; }
grep -qE "PUSH [0-9a-f]+:master" "$T/push.log" && ok "building案 push 已成(负闸止于deploy)" || bad "building案 push 缺"
LP_TDB_FLIP_PUSH=""

echo "════ landpipe_test: $PASS ok / $FAILN fail ════"
[ "$FAILN" = 0 ]
