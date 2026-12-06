#!/usr/bin/env bash
# deploypipe_test.sh —— 直部署接力桩测（工单O-70030 验收①②③）：
# 真 git 夹具（bare origin+clone）+桩 psql（PATH 注入按词面应答——
# deploypipe q/fact 与 escalate.sh ops_esc 同走桩，零真账写）+
# 桩 systemd-run（记账壳+check_all 绿=盖戳）。
# 验：漂移拒/三要件齐 ff合master+落成+幂等/复审缺等待/
# master前进机械重并+续行+check_all起手/重并冲突落账。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
DP="$HERE/deploypipe.sh"
T=$(mktemp -d /tmp/dp-test-XXXXXX)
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
mkdir -p scripts
echo 'exit 0' > scripts/bootstrap_worktree.sh  # 桩：ensure_wt bootstrap 面
echo base > f.txt && git add f.txt scripts/bootstrap_worktree.sh && git commit -qm base
git push -q origin HEAD:master
git fetch -q origin
BASE=$(git rev-parse origin/master)
cd / # 测试壳驻 /——wt_busy /proc cwd 实证才不把本树判活

mk_branch() { # $1=支名 $2=文件内容 → 造「合master进支」尖，echo 尖sha
	local fn="w_$(printf '%s' "$1" | tr '/' '_').txt"
	git -C "$T/repo" checkout -qb "$1" "$BASE" 2>/dev/null || { git -C "$T/repo" checkout -q "$1" && git -C "$T/repo" reset -q --hard "$BASE"; }
	echo "$2" > "$T/repo/$fn" && git -C "$T/repo" add "$fn" && git -C "$T/repo" commit -qm "work $1"
	git -C "$T/repo" merge -q --no-ff -m "merge master into $1" origin/master >/dev/null 2>&1 || git -C "$T/repo" merge --abort >/dev/null 2>&1
	git -C "$T/repo" rev-parse HEAD
}

# ── 桩 psql（PATH 注入——deploypipe 与 escalate.sh 同走）──
cat > "$T/bin/psql" <<'EOF'
#!/usr/bin/env bash
sql=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && sql="$a"; prev="$a"; done
printf '%s\n' "$sql" >> "${PSQL_LOG:-/dev/null}"
[[ "$sql" == INSERT* ]] && { echo "INSERT $sql" >> "${PSQL_INSERTS:-/dev/null}"; echo 1; exit 0; }
[[ "$sql" == *ops_esc* ]] && { echo "ESC $sql" >> "${PSQL_INSERTS:-/dev/null}"; echo 1; exit 0; }
[[ "$sql" == *"DISTINCT ON (br)"* ]] && {
  [ -z "${T_BINDINGS:-}" ] && exit 0
  printf '%s\n' "$T_BINDINGS"; exit 0; }
[[ "$sql" == *"note ~ '落成'"* && "$sql" == *"dp:dedup"* ]] && exit 0
[[ "$sql" == *"落成补清"* ]] && { grep -q "落成补清" "${PSQL_INSERTS:-/dev/null}" 2>/dev/null && echo 1 || exit 0; }
[[ "$sql" == *"落成"* ]] && { grep -q "落成 支=" "${PSQL_INSERTS:-/dev/null}" 2>/dev/null && echo 1 || exit 0; }
[[ "$sql" == *"落地拒"* && "$sql" == *"dp:dedup"* ]] && exit 0
[[ "$sql" == *"count(*)"* && "$sql" == *"直部署续"* ]] && { echo "${T_ROUNDS:-0}"; exit 0; }
[[ "$sql" == *"count(*)"* && "$sql" == *"落地败"* ]] && { echo "${T_PUSHFAILS:-0}"; exit 0; }
[[ "$sql" == *"count(*)"* && "$sql" == *"直部署补验"* ]] && { echo "${T_BUYAN:-0}"; exit 0; }
[[ "$sql" == *"count(*)"* && "$sql" == *"直部署重验"* ]] && { echo "${T_CHONGYAN:-0}"; exit 0; }
[[ "$sql" == *"extract(epoch"* ]] && { echo "${T_RAGE:-10}"; exit 0; }
[[ "$sql" == *"dp:rok"* ]] && { printf '%s' "${T_ROK_SHAS:-}"; exit 0; }
[[ "$sql" == *"复审过"* && "$sql" == *"sha="* ]] && {
  [ "${T_REVIEW_OFF:-0}" = "1" ] && exit 0
  # O-70260：T_REVIEW_SHA 在场=复审行载该全sha——字面尖查询精确命中才
  # 返 1（祖先放行走 dp:rok+git merge-base 真判，桩面只证消费语义）。
  if [ -n "${T_REVIEW_SHA:-}" ]; then
    _rsha=$(printf '%s' "$sql" | grep -oE '[0-9a-f]{40}' | head -1)
    [ "$_rsha" = "$T_REVIEW_SHA" ] && { echo 1; exit 0; }
    exit 0
  fi
  echo 1; exit 0; }
exit 0
EOF
chmod +x "$T/bin/psql"
# 假 env（escalate.sh DSN 发现面——FIN_PG_DSN 指 stub 不可达库，ops_esc
# 经 PATH 桩 psql 应答不落真账）
printf 'FIN_PG_DSN=postgres://stub.invalid/db\n' > "$T/env"
# 桩 systemd-run：记账+check_all 绿=盖戳
cat > "$T/bin/systemd-run" <<'EOF'
#!/usr/bin/env bash
echo "SRUN $*" >> "${SRUN_LOG:-/dev/null}"
wd=""
for a in "$@"; do case "$a" in --property=WorkingDirectory=*) wd="${a#*=}";; esac; done
if [ -n "$wd" ]; then
  sha=$(git -C "$wd" rev-parse HEAD 2>/dev/null)
  gd=$(git -C "$wd" rev-parse --git-common-dir 2>/dev/null)
  [ -n "$sha" ] && [ -n "$gd" ] && date -Is > "$gd/check-green-$sha"
  echo "STUB_GREEN $sha" >> "${SRUN_LOG:-/dev/null}"
fi
exit 0
EOF
chmod +x "$T/bin/systemd-run"
# 桩 git_push：真 push 记账（夹具无钩）
mkdir -p "$T/repo/scripts"
cat > "$T/repo/scripts/git_push_stub.sh" <<'EOF'
#!/usr/bin/env bash
echo "PUSH $2" >> "${PUSH_LOG:-/dev/null}"
cd "$T_REPO_DIR" && git push origin "$2"
EOF
chmod +x "$T/repo/scripts/git_push_stub.sh"

run_dp() { # $1=支名 $2=尖sha → 环境注入跑一拍
  T_BINDINGS="${BR:-}|${SHA:-}|1" PSQL_LOG="$T/psql.log" PSQL_INSERTS="$T/inserts.log" \
  SRUN_LOG="$T/srun.log" PUSH_LOG="$T/push.log" T_REPO_DIR="$T/repo" \
  REPORT_ENV_FILE="$T/env" OPS_ESC_ENV_FILE="$T/env" \
  PATH="$T/bin:$PATH" \
  O_DP_REPO="$T/repo" O_DP_PSQL="$T/bin/psql" O_DP_DSN="postgres://stub" \
  O_DP_PUSH="bash scripts/git_push_stub.sh" O_DP_WT="$T/dpwt" O_DP_LOCK="$T/dp.lock" \
  O_DP_SYSTEMD_RUN="$T/bin/systemd-run" \
  bash "$DP" 2>&1
}

stamp() { local gd; gd=$(git -C "$T/repo" rev-parse --path-format=absolute --git-common-dir); date -Is > "$gd/check-green-$1"; }

# ══ 案① 支尖漂移→落地拒不推 ══
BR=fix/90031-drift; SHA=$(mk_branch "$BR" driftcase); stamp "$SHA"
: > "$T/inserts.log"; : > "$T/push.log"
git -C "$T/repo" update-ref "refs/heads/$BR" "$(git -C "$T/repo" rev-parse HEAD)~0" # 尖仍=SHA
echo x >> "$T/repo/drift.txt" 2>/dev/null; git -C "$T/repo" add drift.txt 2>/dev/null; git -C "$T/repo" commit -qm drift2 2>/dev/null
git -C "$T/repo" checkout -q "$BR" 2>/dev/null; git -C "$T/repo" reset -q --hard "$SHA" # 先对齐再漂
# 真漂移：支尖≠绑定sha
echo y > "$T/repo/y.txt"; git -C "$T/repo" add y.txt; git -C "$T/repo" commit -qm drift3
git -C "$T/repo" checkout -q master 2>/dev/null || git -C "$T/repo" checkout -qb master "$BASE"
OUT=$(run_dp)
grep -q "receipt_sha_drift" "$T/inserts.log" && ok "漂移拒因落地拒在账" || { bad "漂移未拒"; echo "$OUT"; grep receipt_sha_drift "$T/inserts.log"; }
[ ! -s "$T/push.log" ] && ok "漂移零推送" || bad "漂移有推送"

# ══ 案② 三要件齐→ff合master+落成+幂等 ══
BR=fix/90032-happy; SHA=$(mk_branch "$BR" happycase); stamp "$SHA"
git -C "$T/repo" checkout -q --detach "$BASE"  # 支不被 checkout——清场删支才过
: > "$T/inserts.log"; : > "$T/push.log"
OUT=$(run_dp)
echo "$OUT" | grep -q "落成" && ok "落成行产出" || { bad "无落成行"; echo "$OUT"; }
grep -q "master" "$T/push.log" && ok "master 推送实证" || { bad "master 推送缺"; cat "$T/push.log"; }
git -C "$T/repo" fetch -q origin && [ "$(git -C "$T/repo" rev-parse origin/master)" = "$SHA" ] && ok "origin/master==绑定尖(ff实证)" || bad "master 未至绑定尖"
grep -q "落成 支=$BR 尖=$SHA" "$T/inserts.log" && ok "落成行在账" || bad "落成行缺"
# 幂等重入：再跑一拍不重复推
OUT=$(run_dp)
[ "$(grep -c 'master' "$T/push.log")" = "1" ] && ok "幂等：同sha不重复推" || bad "重复推"
! git -C "$T/repo" rev-parse --verify -q "refs/heads/$BR" >/dev/null && ok "本地支已清" || bad "本地支残留"

# ══ 案③ 复审缺→等待不推 ══
BR=fix/90033-norev; SHA=$(mk_branch "$BR" norevcase); stamp "$SHA"
git -C "$T/repo" checkout -q --detach "$BASE"
: > "$T/inserts.log"; : > "$T/push.log"
OUT=$(T_REVIEW_OFF=1 run_dp)
echo "$OUT" | grep -q "复审未至" && ok "复审缺等待" || { bad "复审缺仍推进"; echo "$OUT"; }
[ ! -s "$T/push.log" ] && ok "复审缺零推送" || bad "复审缺有推送"
git -C "$T/repo" checkout -q --detach "$BASE"

# ══ 案④ master前进→机械重并+续行+check_all起手 ══
# 先造 master 前进（origin/master 新 commit 非 SHA 祖先）
git -C "$T/repo" checkout -q master && git -C "$T/repo" fetch -q origin && git -C "$T/repo" reset -q --hard origin/master && echo adv > "$T/repo/adv.txt" && git -C "$T/repo" add adv.txt && git -C "$T/repo" commit -qm advance && git -C "$T/repo" push -q origin HEAD:master && git -C "$T/repo" fetch -q origin && git -C "$T/repo" checkout -q --detach "$BASE"
OUT=$(run_dp)  # 案③支此时 master 已进——预检非ff→重并
echo "$OUT" | grep -q "重并" && ok "重并发生" || { bad "未重并"; echo "$OUT"; }
grep -q "直部署续 支=$BR" "$T/inserts.log" && ok "续行载新绑定" || bad "续行缺"
grep -q "SRUN" "$T/srun.log" && ok "check_all detached 起手" || bad "check_all 未起手"
grep -q -- "--setenv=PATH=" "$T/srun.log" && ok "systemd-run PATH 传播钉在案" || bad "systemd-run PATH 传播缺"
grep -q '\[ "$wtpath" = "$REPO" \] && continue' "$DP" && ok "主部署树清场豁免钉在案" || bad "主部署树清场豁免缺"
NEWB=$(git -C "$T/repo" rev-parse "refs/heads/$BR" 2>/dev/null || true) # tolerate: 支或已清=空串落下行判拒
[ -n "$NEWB" ] && [ "$NEWB" != "$SHA" ] && ok "本地支尖推进 ${NEWB:0:9}" || bad "支尖未推进"

# ══ 案⑤ 重并冲突→落账不死循环 ══
# 人造冲突：master 改 w_<支>.txt 同名文件
git -C "$T/repo" fetch -q origin
git -C "$T/repo" checkout -q master && git -C "$T/repo" reset -q --hard origin/master && echo master-side > "$T/repo/w_fix_90035-conflict.txt" && git -C "$T/repo" add "w_fix_90035-conflict.txt" && git -C "$T/repo" commit -qm "master side" && git -C "$T/repo" push -q origin HEAD:master && git -C "$T/repo" fetch -q origin
BR2=fix/90035-conflict; SHA2=$(mk_branch "$BR2" conflictcase); stamp "$SHA2"
git -C "$T/repo" checkout -q --detach "$BASE"
: > "$T/inserts.log"; : > "$T/push.log"; : > "$T/srun.log"
OUT=$(BR="$BR2" SHA="$SHA2" run_dp)
grep -q "重并冲突" "$T/inserts.log" && ok "冲突落账行在案" || { bad "冲突落账缺"; echo "$OUT"; }
[ -s "$T/inserts.log" ] && ! grep -q "直部署续 支=$BR2" "$T/inserts.log" && ok "冲突不产续行(不烧轮)" || bad "冲突仍产续行"

# ══ 案⑥ 复审sha=绑定尖祖先→放行（O-70260 祖先语义）══
# 绑定尖=M2（支两 commit 后尖），复审钉 M1（祖先）——直部署 ff 链
# rebase/merge 移位常态形；git merge-base 真判祖先非桩面空转。
BR=fix/90036-anc; M1=$(mk_branch "$BR" anccase)
_ancf="anc2_$(printf '%s' "$BR" | tr '/' '_').txt"
echo anc2 > "$T/repo/$_ancf"
git -C "$T/repo" add "$_ancf" && git -C "$T/repo" commit -qm "anc second"
SHA=$(git -C "$T/repo" rev-parse "$BR"); git -C "$T/repo" checkout -q --detach "$BASE"
stamp "$SHA"
: > "$T/inserts.log"; : > "$T/push.log"
OUT=$(T_REVIEW_SHA="$M1" T_ROK_SHAS="$M1" run_dp)
echo "$OUT" | grep -q "落成" && ok "祖先复审放行落成" || { bad "祖先复审未放行——70260病复"; echo "$OUT"; }
grep -q "master" "$T/push.log" && ok "祖先案 master 推送实证" || bad "祖先案 master 推送缺"

# ══ 案⑦ 复审sha=无关→仍拒（真无关不松——禁线）══
BR=fix/90037-unrel; SHA=$(mk_branch "$BR" unrelcase); stamp "$SHA"
# 无关 sha=另一支尖（非本支祖先）
BRX=fix/90037-other; SHAX=$(mk_branch "$BRX" othercase)
git -C "$T/repo" checkout -q --detach "$BASE"
: > "$T/inserts.log"; : > "$T/push.log"
OUT=$(T_REVIEW_SHA="$SHAX" T_ROK_SHAS="$SHAX" run_dp)
echo "$OUT" | grep -q "复审未至" && ok "无关复审sha仍拒(复审未至)" || { bad "无关复审sha竟放行——祖先语义过宽"; echo "$OUT"; }
[ ! -s "$T/push.log" ] && ok "无关案零推送" || bad "无关案有推送"

echo ""; echo "deploypipe_test: PASS=$PASS FAIL=$FAILN"; [ "$FAILN" = 0 ]
