#!/usr/bin/env bash
# deploy_image.sh — 本机构建镜像船运 SG（业主令 2026-10-24：SG 5Mbps 构建链慢，
# 镜像传输取代远端编译）。流：出处闸 → SG 部署锁 → 本机 build → save|gzip →
# SG load → compose up（无 --build）→ 产地尾拍 + 健康闸。
# T-0217/D-0035：部署唯一合法径（直 docker compose 改产=绕锁违例）——
# ① 出处闸：脏树拒 / HEAD 不在 origin/master 拒（O_DEPLOY_ALLOW_UNPUSHED=1 放行
#   回滚/热补），堵陈码静默盖新码；
# ② SG 部署锁：ssh mkdir /opt/o/.deploy-lock 原子互斥（dev→SG 实证 rc=1 撞拒），
#   持锁写 holder=席位@主机+sha+ISO ts，陈锁 30min 或 O_DEPLOY_FORCE=1 可抢
#   （抢前 WARN），EXIT trap 释锁；
# ③ SHA tag 留痕：o-core:<sha12> 主 tag + o-core:latest 同层别名双 ref 齐运，
#   compose image: ${O_CORE_IMAGE:-o-core:latest} 环境可覆写，容器
#   {{.Config.Image}} 自报所跑源码 commit。
# ④ 完工投件：EXIT trap 统一发完工回执（feishu 直推——mbus 邮箱总线
#   2026-11-05 前后清档退役：/opt/meta/mbus.sh→archive+箱面尽撤，悬空径
#   每窗「回执缺」实证 devin-relay#8618+；T-0375 件③修通改活通知面）。
#   成功/失败/被闸三路同径；败静默不影响部署 rc；业主令 2026-10-31
#   「事事有应答」。
# ⑤ OCI PG-md 迁移随窗（T-0336）：arm64 migrate scp 上盒跑 -domain=md+
#   水位断言——PG-md 欠账不再靠手补（O_MD_MIGRATE_SKIP=1 跳步哨兵照红）。
# 健康闸后皆尾步（工单#17818）：败不翻部署 rc——记 TAIL_FAIL 进部署行
# tail= 并经 escalate.sh 自报升件；deployed-sha 锚=健康闸非尾步。
set -euo pipefail
SG="${O_SG_HOST:-root@192.229.85.35}"
LOCK_DIR=/opt/o/.deploy-lock
cd "$(dirname "$0")/.."
# O-71070 分段计时账——stage_timing.sh 源入；缺席=空桩降级不翻主径。
if [ -f scripts/stage_timing.sh ]; then . scripts/stage_timing.sh; else stg_begin(){ :;}; stg_mark(){ :;}; stg_end(){ :;}; fi
stg_begin deploy_image "${O_STAGE_TICKET:-}" "" # O_STAGE_TICKET=landpipe 传票号——deploy 内段可归票
die() { echo "❌ [deploy_image] $1" >&2; exit 1; }

# O-70730 计时分解面——各段耗时随行落 deploy.log（业主令「计时分解
# 进收口行不许猜」：本件自此每部署自带分段实测，收口引日志不引估）。
T0=$(date +%s)
# O-71070：tmark 双写——stdout 累计行照旧 + stg_mark 段界行落 JSONL
# 账（$2=机读段名缺省=$1 中文标签；段时=自上段界至今）。
# O-99800 租约形审计（#81906「.lock租约形审计」）：陈锁判据=锁目录
# mtime 龄>1800s——活部署长跑（build+船运可超 30min）会被误判陈锁
# 被抢=并发部署。持锁期每 tmark touch 一次续租：活锁恒鲜、死锁
# 30min 自陈——租约语义=「进程活证」非「目录创建时刻」。
tmark() { echo "[deploy_image] ⏱ $1（累计 $(( $(date +%s) - T0 ))s）"; stg_mark "${2:-$1}" ok;
	[ "${LOCK_HELD:-0}" = 1 ] && ssh "$SG" "touch $LOCK_DIR" >/dev/null 2>&1 || true; } # tolerate: 续租败=租约回落创建时刻陈锁判，30min 兜底不翻主径

# O-71070 船运行段临时件清场——本地 tar/tgz+SG 侧半成品+registry 隧道
# 子壳（败径 EXIT trap 兜底；成径 ship 段自清后置空=trap 幂等空打）。
# 尽力不翻 rc。
ship_tmp_cleanup() {
  [ -n "${TUN_PID:-}" ] && kill "$TUN_PID" 2>/dev/null || true # tolerate: 隧道子壳清场尽力
  rm -f "${IMG_TAR:-}" "${IMG_TGZ:-}" 2>/dev/null || true # tolerate: 清场尽力——残件=/tmp 代谢兜底
  [ -n "${IMG_TGZ:-}" ] && ssh -o ConnectTimeout=10 -o BatchMode=yes "$SG" \
    "rm -f /tmp/o-core-ship-${SHA:-?}.tar.gz" >/dev/null 2>&1 || true # tolerate: SG 不可达/无件=静默
  return 0
}

# 镜像面谱系证空判归 scripts/image_face_lib.sh（O-70730 抽库——
# deploy_watch 滞差判同源共用，防双写漂；arm_faces_lib 同例）。
. scripts/image_face_lib.sh

# gate_event <闸名> <细节> —— 出处闸拒部留痕行（工单#25903②：拒部
# esc_row 与现有滞差探并行不替——deploy_watch 脏树连拍计数消费面；
# 单拍不升件，连拍阈在 watch 侧防瞬时脏误报）。写径同 deploy_event
# DSN 径；败静默不翻拒 rc。
gate_event() {
  local dsn
  dsn=$(grep '^FIN_PG_DSN=' /opt/o-research/env 2>/dev/null | cut -d= -f2- | tr -d '"')
  [ -n "$dsn" ] || return 0
  timeout 15 psql "$dsn" -Atc     "INSERT INTO ops_event(seat,event,ticket,note) VALUES('DEPLOY','部署','','deploy-gate $1拒 sha=$(git rev-parse --short=12 HEAD 2>/dev/null || echo ?) $2')"     >/dev/null 2>&1 || true # tolerate: 拒部留痕末环——写败只剩连拍计数缺行,不翻拒 rc
  return 0
}

OPS_ESC_SH="${O_OPS_ESC_SH:-$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/cognition/escalate.sh}"
TAIL_FAIL=""
tail_fail() { # $1=尾步名 $2=败因短述——记账+自报升件，不翻部署 rc
  local step=$1 detail=${2:-}
  TAIL_FAIL="${TAIL_FAIL:+$TAIL_FAIL,}$step"
  echo "⚠️  [deploy_image] 尾步败 $step（健康闸已过——不翻部署 rc）" >&2
  if [ -x "$OPS_ESC_SH" ]; then
    "$OPS_ESC_SH" DEPLOY "" "部署" "deploy_tail_$step" \
      "部署/deploy_tail/$step" \
      "deploy ${SHA:-unknown} 尾步 $step 败——$detail（健康闸已过，部署 rc 不翻；欠账归升件面追）" \
      >/dev/null 2>&1 || true # tolerate: 尾步升件写径末环——写败不翻部署 rc（结构性限度同 escalate.sh）
  fi
  return 0
}

# ── ⓪ 退场义务（EXIT trap 统一径：释锁 + 完工投件）──────────────
# 投件设闸前——出处闸拒也须报（业主令「事事有应答」）；败静默：mbus 缺席/投败
# 仅落本地 relay log，部署 rc 不受影响（件是回执非命门）。SG 侧不投（mbus 是
# dev 件）；DEPLOY 不在 SEATS 枚举，同 GHEVT 裁量借 MANAGE via 标记。
release_lock() {
  [ "$LOCK_HELD" = 1 ] || return 0
  # 只释自己锁——holder token 对不上（抢锁后原主 trap 等情形）不动
  ssh "$SG" "grep -q '^token=$TOKEN\$' $LOCK_DIR/holder 2>/dev/null && rm -rf $LOCK_DIR" \
    >/dev/null 2>&1 || true
}
deploy_event() {
  local rc=$1 sha=${SHA:-$(git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)}
  local tail_note=""
  [ -n "${TAIL_FAIL:-}" ] && tail_note=" tail=${TAIL_FAIL}"
  # O-70730 证空跳径诚实标记：镜像未建未运，image= 不得写 o-core:<sha>
  # （DEPLOYED 基线 regex 会把它当真部署账=假新账）。clean-skip 无
  # o-core: 词不入基线集，语义=「本拍无需换件」。
  local img="${DEPLOY_IMAGE_TAG:-o-core:$sha}"
  # 回执径（T-0375 件③修通）：mbus 邮箱总线清档退役（脚本→archive、
  # /opt/meta/mail 箱面尽撤——复活即逆清档令），改 feishu-notify 直推
  # （同 report.sh 自报径的活通知面；实活验证 rc=0）。
  echo "[deploy_image] 完工回执 deploy $sha rc=$rc image=$img$tail_note" >>"$HOME/devin-relay.log" 2>/dev/null || true # tolerate: relay 留痕行 best-effort——回执本体 feishu 推送败已显报（下行回执缺 echo）
  timeout 15 /opt/meta/scripts/feishu-notify.sh \
    "[部署回执] deploy $sha rc=$rc image=$img$tail_note" >>"$HOME/devin-relay.log" 2>&1 \
    || echo "[deploy_image] 完工投件败（回执缺，不影响部署 rc=$rc）" >&2
  # 驾驶舱 v4 完结线（设计稿钉：完结=部署上线）：部署事件落 ops_event
  # （event=部署,ticket=''——管道按部署 ts≥票末事件退场判，fin_0092 触发器
  # 同拍 NOTIFY→前端行秒级退场）。凭据取径同 report.sh（FIN_PG_DSN 自
  # /opt/o-research/env）；败静默不影响部署 rc。尾步败走 tail= 后缀——
  # rc 仍锚健康闸（工单#17818：尾步假败不再把 deployed-sha 钉陈）。
  local dsn
  dsn=$(grep '^FIN_PG_DSN=' /opt/o-research/env 2>/dev/null | cut -d= -f2- | tr -d '"')
  if [ -n "$dsn" ]; then
    timeout 15 psql "$dsn" -Atc \
      "INSERT INTO ops_event(seat,event,ticket,note) VALUES('DEPLOY','部署','','deploy $sha rc=$rc image=$img$tail_note')" \
      >/dev/null 2>&1 \
      || echo "[deploy_image] ops_event 部署事件落簿败（管道完结线缺本拍，不影响部署 rc=$rc）" >&2
  fi
  # O-71070：_run 终态行——EXIT trap 唯一收口径（闸拒/败/成/clean-skip 全覆盖）
  stg_end "$([ "$rc" = 0 ] && echo ok || echo fail)" "rc=$rc image=${img:-?}"
}
# O-99800 锁释放序根修（#81906 实证）：release_lock 提到 deploy_event 前——
# 完工投件（feishu/psql 双 timeout 最坏 ~30s）在释锁前跑，投件慢/进程死
# 窗口内锁滞留顶 1800s 租约（70570 完工未释锁实证）。释锁=时间敏感面
# 先行，投件=尽力面后随；deploy_event 自身全路径 ||true/||echo 恒 rc0。
LOCK_HELD=0
trap 'rc=$?; release_lock; deploy_event "$rc"; ship_tmp_cleanup' EXIT

# ── ① 出处闸 ────────────────────────────────────────────────
DIRTY=$(git status --porcelain 2>/dev/null | head -8 | tr '\n' ';' | cut -c1-240)
if [ -n "$DIRTY" ]; then
  gate_event "脏树" "stray=$DIRTY"
  die "工作树脏（git status 非空）——commit/stash 后再部署"
fi
git fetch origin master --quiet 2>/dev/null \
  || echo "⚠️  [deploy_image] git fetch 失败——按本地 origin/master 快照判"
if ! git merge-base --is-ancestor HEAD origin/master; then
  if [ "${O_DEPLOY_ALLOW_UNPUSHED:-0}" != 1 ]; then
    echo "❌ [deploy_image] HEAD 不在 origin/master——未并码禁部署。待推 commits:" >&2
    git log --oneline origin/master..HEAD | head -10 >&2
    gate_event "未并" "unpushed=$(git log --oneline origin/master..HEAD 2>/dev/null | head -3 | tr '\n' ';' | cut -c1-200)"
    die "回滚/热补显式放行：O_DEPLOY_ALLOW_UNPUSHED=1"
  fi
  echo "⚠️  [deploy_image] O_DEPLOY_ALLOW_UNPUSHED=1——放行未并 HEAD（回滚/热补径）"
fi

SHA=$(git rev-parse --short=12 HEAD)
TAG="o-core:$SHA"
SEAT="${O_DEPLOY_SEAT:-$(whoami)}@$(hostname -s 2>/dev/null || hostname)"
TOKEN="$SEAT-$$-$(date +%s)"
tmark 出处闸 gate
tmark 证空判前 face_check_pre

# ── ②' 镜像面谱系证空闸（O-70730 部署分级根修——判式归
# image_face_lib 与 deploy_watch 滞差判同源）：diff DEPLOYED..HEAD
# 全件在 cmd/core 依赖闭包∪构建输入外=二进制运行行为不可变，
# build(实测~19s)+船运(实测2m16s/167MB)+swap+健康闸(~35s) 纯税——
# 本拍只落 tree_sync+o-core-clean 水位行即完（秒级非分钟级）。
# 不可证空/基线缺/回滚径（HEAD 非 DEPLOYED 后代）照走全段
# fail-closed；clean-skip 不占 SG 部署锁（不碰 compose/镜像面）。
DEPLOYED=$(deployed_core_sha "$(grep '^FIN_PG_DSN=' /opt/o-research/env 2>/dev/null | cut -d= -f2- | tr -d '"')")
if [ -n "$DEPLOYED" ] && image_face_clean "$DEPLOYED"; then
  DEPLOY_IMAGE_TAG="clean-skip"
  tmark 证空判 face_check
  DSN_CLEAN=$(grep '^FIN_PG_DSN=' /opt/o-research/env 2>/dev/null | cut -d= -f2- | tr -d '"')
  if [ -n "$DSN_CLEAN" ]; then
    timeout 15 psql "$DSN_CLEAN" -Atc \
      "INSERT INTO ops_event(seat,event,ticket,note) VALUES('DEPLOY','部署','','o-core-clean:$SHA rc=0 base=$DEPLOYED 谱系证空——diff全件在cmd/core依赖闭包(go list -deps实算)∪构建输入外,镜像面零重建(deploy_image闸)')" \
      >/dev/null 2>&1 \
      || echo "⚠️  [deploy_image] o-core-clean 水位行写败（下拍重判重跳，不影响本拍）" >&2
  fi
  # nondeploy 面仍须归 SG synced 树——deploy_watch 下拍 reconcile 兜底，
  # 本拍顺手幂等（水位在案=零 rsync 秒级）。
  bash scripts/deploy_tree_sync.sh \
    || tail_fail "deploy_tree_sync" "谱系证空径 tree_sync 败（deploy_watch 下拍 reconcile 自愈）"
  tmark clean-skip完 clean_skip_done
  echo "[deploy_image] 谱系证空——镜像面零重建 sha=$SHA base=${DEPLOYED:0:12}（build/船运/swap/健康闸全跳），tree_sync+水位落"
  exit 0
fi
tmark 证空判 face_check

# ── ② SG 部署锁 ─────────────────────────────────────────────
if ssh "$SG" "mkdir $LOCK_DIR" 2>/dev/null; then
  LOCK_HELD=1
else
  holder=$(ssh "$SG" "cat $LOCK_DIR/holder 2>/dev/null" || true)
  age=$(ssh "$SG" "echo \$(( \$(date +%s) - \$(stat -c %Y $LOCK_DIR 2>/dev/null || echo 0) ))")
  if [ "${O_DEPLOY_FORCE:-0}" = 1 ] || [ "${age:-0}" -gt 1800 ]; then
    echo "⚠️  [deploy_image] WARN 抢部署锁（force=${O_DEPLOY_FORCE:-0} age=${age}s/1800s）holder: ${holder:-<空>}" >&2
    ssh "$SG" "rm -rf $LOCK_DIR && mkdir $LOCK_DIR" \
      || die "抢锁失败——他席恰持锁，下轮再试"
    LOCK_HELD=1
  else
    die "部署锁占用（age=${age}s/1800s 未陈）holder: ${holder:-<空>} ——待释或 O_DEPLOY_FORCE=1 抢"
  fi
fi
ssh "$SG" "printf 'seat=%s\nsha=%s\nts=%s\ntoken=%s\n' '$SEAT' '$SHA' \"\$(date -Is)\" '$TOKEN' > $LOCK_DIR/holder"
echo "[deploy_image] 锁持 $LOCK_DIR holder=$SEAT sha=$SHA"
tmark 锁 sg_lock

# ── ③ SHA tag 留痕 ──────────────────────────────────────────
echo "[deploy_image] 本机构建 $TAG（+latest 同层别名）"
docker build -q -f Dockerfile.core -t "$TAG" -t o-core:latest .
tmark build docker_build
# ── O-71080 registry/layer 化船运 ─────────────────────────────
# registry 径（默认首选）：本机自建 registry:2（127.0.0.1:5000——
#   鉴权/网络边界=localhost 绑定+SG 侧 ssh -R 临时隧道，无新凭据无
#   公网口；OCI/公网 registry 中转径预留 O_REGISTRY_ADDR 覆写——
#   OCI:5000 公网段待业主 security list 放行后可切）。docker push
#   层 digest 寻址——未变层零重传（spec②天然满足）；SG pull 后本地
#   tag 别名 o-core:<sha>——下游解析面零改（compose image/deployed_
#   core_sha 正则/landpipe deploy_verify 全不感 registry 前缀）。
# fallback 律（spec③）：registry 任一段败→escalate 告警+显式落回
#   O-71070 分段旧船运——不静默降级为无验证部署；O_SHIP_VIA_REGISTRY=0
#   直走旧径。构建/check/健康闸全保不跳（spec④）。
REG_ADDR="${O_REGISTRY_ADDR:-127.0.0.1:5000}"
REG_REPO="${O_REGISTRY_REPO:-o-core}"
REG_NAME="${O_REGISTRY_NAME:-o-registry}"
REG_TUN_PORT="${O_REGISTRY_TUNNEL_PORT:-15500}"
# O-71160：manifest HEAD Accept 单源——docker push 产 OCI index 形，
# 缺 index 方言时 registry 回 404 MANIFEST_UNKNOWN→curl -sf rc22，
# set -e 下杀脚本=deploy rc=22 假阴性（67dbd0c8/b25f9c56 实证）。
# registry_gc keepd/dig 两处 HEAD 同引本常量，禁再各写一份。
REG_MANIFEST_ACCEPT='application/vnd.oci.image.index.v1+json,application/vnd.docker.distribution.manifest.list.v2+json,application/vnd.docker.distribution.manifest.v2+json,application/vnd.oci.image.manifest.v1+json'
SHIP_REG_WHY=""
TUN_PID=""

ship_registry() { # → rc0=registry 径成；rc1=败（SHIP_REG_WHY 载因由）
  # ① registry 容器在场（缺席自起——registry:2 首拉一次性成本；
  #    DELETE_ENABLED 保 manifest GC 径）
  if ! docker ps --format '{{.Names}}' 2>/dev/null | grep -qx "$REG_NAME"; then
    docker rm -f "$REG_NAME" >/dev/null 2>&1 || true # tolerate: 清残容器尽力
    docker run -d --name "$REG_NAME" --restart unless-stopped \
      -e REGISTRY_STORAGE_DELETE_ENABLED=true \
      -p 127.0.0.1:5000:5000 -v o-registry-data:/var/lib/registry \
      registry:2 >/dev/null 2>&1 \
      || { SHIP_REG_WHY="registry 容器起败（registry:2 拉/起）"; return 1; }
  fi
  # /v2/ 活性探——起后短暂就绪窗
  local i ok=0
  for i in 1 2 3 4 5; do
    curl -sf --connect-timeout 2 "http://$REG_ADDR/v2/" >/dev/null 2>&1 && { ok=1; break; }
    sleep 1
  done
  [ "$ok" = 1 ] || { SHIP_REG_WHY="registry /v2/ 不可达 $REG_ADDR"; return 1; }
  # ② tag+push（sha+latest 双 ref 齐运同旧径语义；未变层 push 端按
  #    digest 跳过零重传——registry 天然层去重）
  docker tag "$TAG" "$REG_ADDR/$REG_REPO:$SHA" \
    && docker tag o-core:latest "$REG_ADDR/$REG_REPO:latest" \
    || { SHIP_REG_WHY="docker tag 败"; return 1; }
  docker push "$REG_ADDR/$REG_REPO:$SHA" \
    && docker push "$REG_ADDR/$REG_REPO:latest" \
    || { SHIP_REG_WHY="docker push 败"; return 1; }
  stg_mark registry_push ok "repo=$REG_REPO:$SHA"
  # ③ SG 侧 ssh -R 临时隧道→registry（绑 SG localhost——docker pull
  #    127.0.0.1 免 insecure-registries 配置）→pull→本地 tag 别名
  ssh -R "127.0.0.1:$REG_TUN_PORT:127.0.0.1:5000" -N \
    -o ExitOnForwardFailure=yes -o ServerAliveInterval=15 -o BatchMode=yes \
    "$SG" >/dev/null 2>&1 &
  TUN_PID=$!
  ok=0
  for i in 1 2 3 4 5 6 7 8; do
    ssh "$SG" "timeout 2 bash -c '</dev/tcp/127.0.0.1/$REG_TUN_PORT'" >/dev/null 2>&1 \
      && { ok=1; break; }
    sleep 1
  done
  if [ "$ok" != 1 ]; then
    kill "$TUN_PID" 2>/dev/null || true; TUN_PID="" # tolerate: 隧道子壳清场尽力——成败由 return/SHIP_REG_WHY 承载
    SHIP_REG_WHY="ssh -R 隧道未就绪（SG:$REG_TUN_PORT）"; return 1
  fi
  # O-71160：latest tag 源=本拍已 pull 的 sha ref——旧径 tag 源写
  # 127.0.0.1:$PORT/$REPO:latest 但该 ref 从未 pull 到 SG 本地
  # （No such image 恒败→registry 径恒回退 legacy 实证）。latest
  # 与 sha 同 digest 本拍 push 齐运，以 sha ref 为源语义等价。
  if ssh "$SG" "docker pull 127.0.0.1:$REG_TUN_PORT/$REG_REPO:$SHA \
      && docker tag 127.0.0.1:$REG_TUN_PORT/$REG_REPO:$SHA o-core:$SHA \
      && docker tag 127.0.0.1:$REG_TUN_PORT/$REG_REPO:$SHA o-core:latest"; then
    stg_mark registry_pull ok "via=tunnel:$REG_TUN_PORT"
    kill "$TUN_PID" 2>/dev/null || true; TUN_PID="" # tolerate: 隧道子壳清场尽力——成败由 return/SHIP_REG_WHY 承载
    return 0
  fi
  kill "$TUN_PID" 2>/dev/null || true; TUN_PID="" # tolerate: 隧道子壳清场尽力——成败由 return/SHIP_REG_WHY 承载
  SHIP_REG_WHY="SG docker pull/tag 败"; return 1
}

ship_legacy() { # O-71070 分段旧船运（registry fallback/显式关闭径）
  echo "[deploy_image] 船运→SG（save→gzip→传→load 分段，双 ref 齐运）"
  IMG_TAR="/tmp/o-core-ship-$SHA.tar"; IMG_TGZ="$IMG_TAR.gz"
  docker save "$TAG" o-core:latest > "$IMG_TAR"
  stg_mark docker_save ok "tar=$(du -m "$IMG_TAR" 2>/dev/null | cut -f1)MB"
  gzip -1 "$IMG_TAR" # 产 .tar.gz 并自删 .tar
  stg_mark compress ok
  SHIP_BYTES=$(wc -c < "$IMG_TGZ" 2>/dev/null || echo 0)
  ssh "$SG" "cat > /tmp/o-core-ship-$SHA.tar.gz" < "$IMG_TGZ"
  stg_mark ssh_transfer ok "bytes=$SHIP_BYTES"
  ssh "$SG" "gunzip -c /tmp/o-core-ship-$SHA.tar.gz | docker load && rm -f /tmp/o-core-ship-$SHA.tar.gz"
  stg_mark sg_load ok
  rm -f "$IMG_TAR" "$IMG_TGZ" 2>/dev/null || true # tolerate: 本地清场尽力——trap 兜底
  IMG_TAR=""; IMG_TGZ="" # 运讫置空——trap 幂等不再空打 ssh rm
}

# O-71080 registry 留存窗（尾步尽力件）——manifest 只留本 sha+latest
# （blob 由 garbage-collect 收无引用件；相邻部署共享层 blob 仍在引用=
# 去重收益不受损——删 manifest 不删在用 blob）。败不翻部署 rc。
registry_gc() {
  docker ps --format '{{.Names}}' 2>/dev/null | grep -qx "$REG_NAME" || return 0
  local tags tag dig keepd
  tags=$(curl -sf --connect-timeout 3 "http://$REG_ADDR/v2/$REG_REPO/tags/list" 2>/dev/null \
    | tr ',' '\n' | sed -n 's/.*"\([^"]*\)".*/\1/p' || true) # tolerate: 表列败=空→下行空转
  # O-71160：keepd/dig HEAD 单 curl 败局部 tolerate（|| true 内嵌——
  # pipefail 下 curl rc22 会穿出命令替换杀全脚本=deploy rc=22 假阴性）。
  keepd=$(curl -sfI --connect-timeout 3 \
    -H "Accept: $REG_MANIFEST_ACCEPT" \
    "http://$REG_ADDR/v2/$REG_REPO/manifests/$SHA" 2>/dev/null | tr -d '\r' \
    | awk 'tolower($1)=="docker-content-digest:"{print $2}' || true) # tolerate: HEAD 败=keepd 空→下行 fail-closed 跳 GC 不删件
  # fail-closed：keepd 空=manifest 元数据不可读——此时删任何 manifest
  # 都无法证与 current 共享 digest（同 digest 连带误删在用件风险），
  # 整段跳过 GC 留存待下轮；stg 段记 skip 不记 ok。
  if [ -z "$keepd" ]; then
    echo "⚠️  [deploy_image] registry_gc keepd 不可读——fail-closed 跳过 manifest 删除（防共享 digest 误删）" >&2
    stg_mark registry_gc skip "keepd 不可读 fail-closed"
    return 1
  fi
  for tag in $tags; do
    [ "$tag" = "latest" ] && continue
    [ "$tag" = "$SHA" ] && continue
    dig=$(curl -sfI --connect-timeout 3 \
      -H "Accept: $REG_MANIFEST_ACCEPT" \
      "http://$REG_ADDR/v2/$REG_REPO/manifests/$tag" 2>/dev/null | tr -d '\r' \
      | awk 'tolower($1)=="docker-content-digest:"{print $2}' || true) # tolerate: HEAD 败=dig 空→[ -n ] 闸跳过该 tag 下轮再收
    [ -n "$dig" ] && [ "$dig" != "$keepd" ] \
      && curl -sf -X DELETE --connect-timeout 3 "http://$REG_ADDR/v2/$REG_REPO/manifests/$dig" >/dev/null 2>&1 || true # tolerate: 单删败=下件兜底
  done
  docker exec "$REG_NAME" garbage-collect -m >/dev/null 2>&1 || true # tolerate: GC 败=blob 残留下轮再收
  return 0
}

echo "[deploy_image] 船运→SG（registry 首选/${O_SHIP_VIA_REGISTRY:-1}）"
if [ "${O_SHIP_VIA_REGISTRY:-1}" = 1 ] && ship_registry; then
  tmark 船运 ship_done "registry"
else
  if [ "${O_SHIP_VIA_REGISTRY:-1}" = 1 ]; then
    echo "⚠️  [deploy_image] registry 船运败（${SHIP_REG_WHY:-?}）——告警+显式回退分段旧船运（不静默降级）" >&2
    if [ -x "$OPS_ESC_SH" ]; then
      "$OPS_ESC_SH" DEPLOY "" "部署" "ship_registry_fallback" \
        "部署/ship_registry_fallback/$SHA" \
        "deploy_image $SHA registry 船运败（${SHIP_REG_WHY:-?}）回退 save|gzip|ssh|load 分段旧径——registry 面待修" \
        >/dev/null 2>&1 || true # tolerate: 升件末环——写败不翻部署 rc
    fi
  fi
  ship_legacy
  tmark 船运 ship_done "legacy"
fi
ssh "$SG" "cd /opt/o && O_CORE_IMAGE=$TAG docker compose -f docker-compose.yml -f docker-compose.sg.yml up -d o-core"
echo "[deploy_image] 产地尾拍——容器自报镜像："
ssh "$SG" "docker inspect o-core --format '{{.Config.Image}}'"
stg_mark compose_up ok # O-71070：compose up+产地尾拍段（健康闸前的换件步）

# 健康闸：等 compose healthcheck 转 healthy（验收锚——部署后 o-core 健康，
# 不绿禁收工；none=无 healthcheck 定义按过）。
for i in $(seq 1 18); do
  st=$(ssh "$SG" "docker inspect o-core --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}'")
  if [ "$st" = healthy ] || [ "$st" = none ]; then break; fi
  [ "$i" = 18 ] && die "o-core 部署后 90s 未转 healthy（现态=$st）——docker logs o-core 查因"
  sleep 5
done
echo "[deploy_image] o-core 健康态=$st"
tmark 健康闸 health_verify

# 健康闸=部署主体成锚（工单#17818）：此后皆尾步——败记 TAIL_FAIL+升件，
# 不翻 rc；deployed-sha 账只认 rc=0 部署行，尾步欠账走升件面追。
# T-0153 船运后镜像自剪——留 72h 回滚余量（SG 盘 76% 实证病灶面治）。
ssh "$SG" 'docker image prune -f --filter "until=72h" && echo "[deploy_image] prune≤72h done"' \
  || tail_fail "sg_image_prune" "ssh/docker image prune 败"
# SG 侧 tag 保留窗同窗——until=72h 只摘 dangling,SHA tag 永不剪
# =镜像单调堆（2026-11-10 实证 43 枚 4.6G,+3G/高峰日）。同策近5+latest。
ssh "$SG" 'bash /opt/o/scripts/image_tag_gc.sh' \
  || tail_fail "sg_tag_gc" "ssh image_tag_gc 败（tag 残留下轮再收）" # 保洁尽力件——败记尾步升件，部署成败不绑保洁
stg_mark sg_tail ok "image_prune+tag_gc" # O-71070：SG 侧保洁尾步段

# ── ⑤ OCI PG-md 迁移随窗步（T-0336）──────────────────────────
# 病灶（T-0333 红②③在案）：本径原只船 SG o-core——PG-md 迁移从不随窗，
# projector boot 迁移是 OCI 旧件不随 master 进，md_1087+bridge-reverse
# 五表欠账无人补。此步随锁同窗：arm64 migrate 交叉建→scp 上盒→env 件取
# MD_PG_DSN 跑 -domain=md→水位断言 live≥迁移面水位（O-41367 文件名派生）（「已合并≠已执行」机检，
# 同 check_schema_live 判据）。O_MD_MIGRATE_SKIP=1 跳步（OCI 失联/演习——
# 跳步即欠账，哨兵照样报红）。健康闸后本步属尾步——败走 tail_fail 不翻 rc。
pg_md_tail() {
  local reg_md live_md
  # 水位派生（O-41367——登记表已删，migrations/md_*.sql 文件名=版本源；
  # 0* 前缀吃前导零防八进制误判）。
  reg_md=$(ls migrations/md_*.sql 2>/dev/null | xargs -r -n1 basename \
    | sed -nE 's/^md_0*([0-9]+)_.*/\1/p' | sort -n | tail -1) || return 1
  [ -n "$reg_md" ] || return 1
  echo "[deploy_image] OCI PG-md 迁移随窗——host=$MD_HOST 迁移面水位=$reg_md"
  GOARCH=arm64 GOOS=linux go build -o "/tmp/o-migrate-md.$$" ./cmd/migrate \
    || { rm -f "/tmp/o-migrate-md.$$"; return 1; }
  if ! scp -q -o BatchMode=yes -o ConnectTimeout=10 $O_OCI_JARG "/tmp/o-migrate-md.$$" "$MD_HOST:/tmp/o-migrate-md"; then
    rm -f "/tmp/o-migrate-md.$$"; return 1
  fi
  rm -f "/tmp/o-migrate-md.$$"
  if ! ssh -o BatchMode=yes -o ConnectTimeout=10 $O_OCI_JARG "$MD_HOST" '
    set -e
    MD_PG_DSN=$(grep "^MD_PG_DSN=" ~/o-projector.env | cut -d= -f2- | tr -d "\"")
    [ -n "$MD_PG_DSN" ] || { echo "o-projector.env MD_PG_DSN 缺" >&2; exit 1; }
    PG_DSN="$MD_PG_DSN" /tmp/o-migrate-md -domain=md'; then
    return 1
  fi
  live_md=$(ssh -o BatchMode=yes -o ConnectTimeout=10 $O_OCI_JARG "$MD_HOST" \
    "sudo docker exec o-postgres-md psql -U o -d o -tc 'SELECT COALESCE(max(version),0) FROM schema_migrations'" | tr -d ' ') || return 1
  [ "${live_md:-0}" -ge "$reg_md" ] || return 1
  echo "[deploy_image] PG-md 水位 live=$live_md ≥ 迁移面=$reg_md"
}
if [ "${O_MD_MIGRATE_SKIP:-0}" = 1 ]; then
  echo "⚠️  [deploy_image] O_MD_MIGRATE_SKIP=1——PG-md 迁移步跳（欠账哨兵照红）" >&2
else
  MD_HOST="${O_MD_HOST:-ubuntu@149.118.58.98}"
  source scripts/oci_ssh_route.sh "$MD_HOST" # OCI 路由自愈(直连死→SG跳板)
  pg_md_tail || tail_fail "pg_md_migrate" "OCI PG-md 迁移/水位断言败（欠账由升件面追）"
fi
stg_mark md_migrate "$([ "${O_MD_MIGRATE_SKIP:-0}" = 1 ] && echo skip || echo ok)" # O-71070：PG-md 随窗段（tail_fail 败不翻态——欠账在 TAIL_FAIL/升件面）

# ── ⑥ 本机构建面 tag 保留窗（T-0466 件②）────────────────────
# 一 commit 一 tag 永不删=镜像堆单调增长病灶（66 tag≈5G 实证）；
# 留近 5 个 sha tag+latest 保回滚径。保洁件尽力——败记尾步升件不翻部署结果。
bash scripts/image_tag_gc.sh \
  || tail_fail "local_tag_gc" "image_tag_gc 败（tag 残留下轮 deploy 再收）" # 保洁尽力件——败记尾步升件，部署成败不绑保洁

# ── ⑦ 本机 builder cache 窗（2026-11-14 病灶：build cache 213G 塞满盘
# 断写 runbook——每部署 Go/npm 构建层堆积，tag_gc 只剪镜像不剪缓存；
# 2026-12-06 病灶再发：until=72h 窗=3天×日增40G≈122G 实证）。
# O-70250：prune 政策单源归 scripts/docker_prune.sh（--max-used-space
# 封顶 LRU+o-docker-prune.timer 每小时拍）——本步调同件不重复实现。
# 保洁件尽力——败记尾步升件。
bash scripts/docker_prune.sh \
  || tail_fail "builder_prune" "docker_prune 败（缓存残留下轮 deploy/o-docker-prune 再收）" # 保洁尽力件——败记尾步升件，部署成败不绑保洁

# ── ⑧ 源码树随链同步（2026-11-16 病灶：只换镜像不带 scripts——
# SG 唤知/施工/自我调度件与 runbook 滞版数小时，两机契约面分叉；
# 修复靠人手跑 deploy_sync，无自动环）。O-51896：同步唯一实现归
# deploy_tree_sync.sh（HEAD 精确 archive+水位幂等）——deploy_watch
# 收敛段已先跑过本面，此处复用同件水位在案=零 rsync 幂等；直跑
# deploy_image 的应急径才实跑同步。尾步——败升件不翻部署结果。
bash scripts/deploy_tree_sync.sh \
  || tail_fail "deploy_tree_sync" "源码树同步败（镜像已上，SG synced 树滞版——deploy_watch 下拍 reconcile 自愈，或手动补跑 scripts/deploy_tree_sync.sh）"
stg_mark local_tail ok "tag_gc+docker_prune+tree_sync" # O-71070：本机保洁+树同步尾步段
# O-71080 registry 留存窗尾步——manifest 只留本 sha+latest+GC 收无引用
# blob（registry 容器缺席=skip 如实；败不翻部署 rc）。
if docker ps --format '{{.Names}}' 2>/dev/null | grep -qx "$REG_NAME"; then
  # O-71160：registry_gc rc1=fail-closed 跳过（keepd 不可读）——函数内
  # 已自记 stg skip，不叠 ok；败不翻部署 rc 由 if 条件语境承载。
  if registry_gc; then
    stg_mark registry_gc ok
  fi
else
  stg_mark registry_gc skip "registry 容器缺席"
fi
tmark 全程 done

echo "[deploy_image] done→$SG（部署锁 trap 已释）"
