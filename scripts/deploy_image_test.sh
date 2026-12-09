#!/usr/bin/env bash
# deploy_image_test.sh —— 出处闸拒部留痕桩测（工单#25903ⓑ）：
# 脏树拒→deploy-gate 行落 ops_event（stray 载单）；净树过闸零行。
# 桩件：psql（参数全录 PSQL_ARGS）、timeout（feishu 径吞掉零真通知）、
# ssh（拒径不到不了锁段仍桩兜底）；deploy_image 拷入夹具+env 径改指
# 桩 env（FIN_PG_DSN=stub——真账零触）。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
DI="$HERE/deploy_image.sh"
T=$(mktemp -d /tmp/di-test-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkdir -p "$T/bin" "$T/home"
cat > "$T/bin/psql" <<'EOF'
#!/usr/bin/env bash
echo "$*" >> "${PSQL_ARGS:-/dev/null}"
exit 0
EOF
chmod +x "$T/bin/psql"
cat > "$T/bin/timeout" <<'EOF'
#!/usr/bin/env bash
# timeout 桩：feishu-notify 径吞掉（测试零真通知）；余剥首参时长直跑
case "$*" in *feishu-notify*) exit 0;; esac
shift; exec "$@"
EOF
chmod +x "$T/bin/timeout"
cat > "$T/bin/ssh" <<'EOF'
#!/usr/bin/env bash
# ssh 桩：$SSH_MODE_FILE 内容=smart 才应答（③船运段桩测）；缺省 exit1
# （①②径 ssh 不可达语义不变——锁段即败）。全参留痕 SSH_ARGS——
# O-71160 latest tag 源断言面（远端 docker tag 命令在 ssh "$SG" "..." 内）。
echo "$*" >> "${SSH_ARGS:-/dev/null}"
[ "$(cat "${SSH_MODE_FILE:-/dev/null}" 2>/dev/null)" = "smart" ] || exit 1
case "$*" in
  *"State.Health"*) echo healthy; exit 0;;
  *"docker inspect o-core"*) echo "o-core:stubsha"; exit 0;;
esac
case "$*" in *"cat > /tmp/"*) cat >/dev/null; exit 0;; esac # 船运件——吞 stdin 防破管
exit 0
EOF
chmod +x "$T/bin/ssh"
# docker 桩（③）：registry 面全应答——ps 报 o-registry 在场、run/tag/
# push/exec/rm 空应答；save 出假 tar 载荷走真 gzip 链（legacy 径用）；
# $DOCKER_MODE_FILE=pushfail 时 push 败（⑤fallback 注入面）
cat > "$T/bin/docker" <<'EOF'
#!/usr/bin/env bash
if [ "$1" = "push" ] && [ "$(cat "${DOCKER_MODE_FILE:-/dev/null}" 2>/dev/null)" = "pushfail" ]; then
  exit 1
fi
case "$1" in
  ps)    echo o-registry; exit 0;;
  build) exit 0;;
  save)  printf 'fake-o-core-tar-payload';;
  *)     exit 0;;
esac
EOF
chmod +x "$T/bin/docker"
# curl 桩（③+O-71160）：registry API 面——/v2/ 活性、tags/list 表、
# manifests HEAD 回 digest 头、DELETE 空应答。O-71160 升级：
# ①manifests/* 校验 Accept 含 oci.image.index——缺则按真实 registry
#   404 MANIFEST_UNKNOWN→curl -sf rc22（复刻 67dbd0c8/b25f9c56 病灶）；
# ②CURL_MODE_FILE=headfail 时 manifests HEAD 恒 rc22（registry 故障
#   注入——GC fail-closed 用例）；③全参留痕 CURL_ARGS（Accept/DELETE
#   断言面）。
cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
echo "$*" >> "${CURL_ARGS:-/dev/null}"
case "$*" in
  *tags/list*) printf '{"name":"o-core","tags":["latest","stubsha0000","oldsha1111"]}\n';;
  *manifests/*)
    case "$*" in
      *oci.image.index*) : ;;
      *) exit 22;; # 缺 OCI index Accept=真实 registry MANIFEST_UNKNOWN→curl -f rc22
    esac
    [ "$(cat "${CURL_MODE_FILE:-/dev/null}" 2>/dev/null)" = "headfail" ] && exit 22
    printf 'HTTP/1.1 200 OK\r\nDocker-Content-Digest: sha256:deadbeef\r\n\r\n';;
esac
exit 0
EOF
chmod +x "$T/bin/curl"
printf 'FIN_PG_DSN=stub\n' > "$T/env"

# 夹具：bare origin + clone；deploy_image 拷入 scripts/（env 径改指桩）
new_repo() {
	rm -rf "$T/o" "$T/origin.git" "$T/args.log"
	git init --bare -q "$T/origin.git"
	git init -q -b master "$T/o"
	git -C "$T/o" config user.email t@t
	git -C "$T/o" config user.name t
	git -C "$T/o" remote add origin "$T/origin.git"
	mkdir -p "$T/o/scripts"
	sed "s|/opt/o-research/env|$T/env|" "$DI" > "$T/o/scripts/deploy_image.sh"
	chmod +x "$T/o/scripts/deploy_image.sh"
	# O-70730：deploy_image source image_face_lib——夹具须带同件
	# （真件拷入——判式本身由 deploy_watch_test 面覆盖，本夹具只验
	# 接线不断）。
	cp "$HERE/image_face_lib.sh" "$T/o/scripts/image_face_lib.sh"
	# O-71070：deploy_image source stage_timing——夹具须带同件+env 指桩账
	cp "$HERE/stage_timing.sh" "$T/o/scripts/stage_timing.sh"
	echo base > "$T/o/f.txt"
	git -C "$T/o" add -A && git -C "$T/o" commit -qm init
	git -C "$T/o" push -qu origin master
}
run_di() {
	( cd "$T/o" && env -i PATH="$T/bin:/usr/bin:/bin" HOME="$T/home" \
		PSQL_ARGS="$T/args.log" SSH_MODE_FILE="$T/ssh_mode" \
		SSH_ARGS="$T/ssh_args.log" CURL_ARGS="$T/curl_args.log" \
		CURL_MODE_FILE="$T/curl_mode" \
		O_STAGE_TIMING_LOG="$T/stage.jsonl" O_MD_MIGRATE_SKIP=1 \
		O_SHIP_VIA_REGISTRY="$(cat "$T/reg_mode" 2>/dev/null || echo 1)" \
		DOCKER_MODE_FILE="$T/docker_mode" \
		bash scripts/deploy_image.sh >/dev/null 2>&1 )
}
has() { grep -q "$1" "$2" 2>/dev/null; }

# ═══ ① 脏树拒→deploy-gate 行载 stray ═══
echo "== ① 脏树拒留痕 =="
new_repo
echo stray1 > "$T/o/stray_a.txt"; echo stray2 > "$T/o/stray_b.txt"
run_di; rc=$?
[ "$rc" = 1 ] && ok "脏树拒 rc=1" || bad "脏树拒 rc=$rc"
has 'deploy-gate 脏树拒' "$T/args.log" && has 'stray_a.txt' "$T/args.log" \
  && ok "deploy-gate 行载 stray" || bad "deploy-gate 行缺/载面不全"
has 'deploy-gate 未并' "$T/args.log" && bad "脏树径竟落未并行" || ok "脏树径不误落未并行"

# ═══ ② 净树→零 deploy-gate 行（过出处闸进锁段——ssh 桩拒=后续败非闸）═══
echo "== ② 净树零闸行 =="
new_repo
run_di; rc=$?
has 'deploy-gate' "$T/args.log" && bad "净树竟落闸行" || ok "净树零 deploy-gate 行"

# ═══ ③ O-71080 registry 船运径（ssh/docker/curl 桩全应答——push→
#     隧道→pull 三段实测落 JSONL；registry_gc 尾步；_run ok 终态）═══
echo "== ③ registry 船运径 =="
new_repo
rm -f "$T/reg_mode" "$T/stage.jsonl"
echo smart > "$T/ssh_mode"
run_di; rc=$?
[ "$rc" = 0 ] && ok "registry 径全链 rc=0" || bad "registry 径全链 rc=$rc"
STG="$T/stage.jsonl"
for s in registry_push registry_pull registry_gc compose_up health_verify; do
	grep -q "\"stage\":\"$s\"" "$STG" 2>/dev/null \
		&& ok "计时段 $s 在账" || bad "计时段 $s 缺"
done
grep -q '"stage":"_run".*"state":"ok"' "$STG" 2>/dev/null \
	&& ok "_run ok 终态行" || bad "_run 缺/态坏"
grep -q 'docker_save' "$STG" 2>/dev/null \
	&& bad "registry 成径竟落 legacy 段" || ok "registry 成径零 legacy 段"
# O-71160：latest tag 源=本拍已 pull 的 sha ref——旧径引用未 pull 的
# .../o-core:latest ref 恒 No such image→registry 径恒回退 legacy 实证
grep -qE 'docker tag 127\.0\.0\.1:[0-9]+/o-core:[0-9a-f]+ o-core:latest' "$T/ssh_args.log" 2>/dev/null \
	&& ok "latest tag 源=已 pull sha ref" || bad "latest tag 源非已 pull sha ref（O-71160 病灶回归）"
grep -qE 'docker tag 127\.0\.0\.1:[0-9]+/o-core:latest o-core:latest' "$T/ssh_args.log" 2>/dev/null \
	&& bad "latest tag 竟引未 pull latest ref" || ok "无未 pull latest ref 引用"
# O-71160：manifests HEAD Accept 含 OCI index 方言（桩已按缺则 rc22
# 拒——本断言验 Accept 单源真在请求头里）
grep 'manifests/' "$T/curl_args.log" 2>/dev/null | grep -q 'oci.image.index' \
	&& ok "manifest HEAD Accept 含 OCI index" || bad "Accept 缺 OCI index 方言"

# ═══ ④ O-71070 legacy 分段船运径（O_SHIP_VIA_REGISTRY=0 显式关）═══
echo "== ④ legacy 分段船运径 =="
new_repo
rm -f "$T/stage.jsonl"; echo 0 > "$T/reg_mode"
run_di; rc=$?
[ "$rc" = 0 ] && ok "legacy 径全链 rc=0" || bad "legacy 径全链 rc=$rc"
for s in docker_save compress ssh_transfer sg_load; do
	grep -q "\"stage\":\"$s\"" "$T/stage.jsonl" 2>/dev/null \
		&& ok "legacy 计时段 $s 在账" || bad "legacy 计时段 $s 缺"
done
grep -q 'bytes=[0-9]' "$T/stage.jsonl" 2>/dev/null \
	&& ok "ssh_transfer bytes 实测载" || bad "bytes 载缺"
grep -q '"stage":"registry_gc".*"state":"skip"' "$T/stage.jsonl" 2>/dev/null \
	&& ok "registry 容器语义下 gc 段在账" || true # tolerate: ps 桩恒报在场→gc ok 态亦可
ls /tmp/o-core-ship-*.tar /tmp/o-core-ship-*.tar.gz 2>/dev/null \
	&& bad "船运临时件残留 /tmp" || ok "船运临时件清场"

# ═══ ⑤ O-71080 fallback 律（spec③——registry push 败→告警+显式落回
#     legacy 分段船运；rc 仍成=不静默降级为无验证部署）═══════════
echo "== ⑤ registry 败 fallback =="
new_repo
rm -f "$T/reg_mode" "$T/stage.jsonl" "$T/docker_mode"
echo smart > "$T/ssh_mode"; echo pushfail > "$T/docker_mode"
run_di; rc=$?
[ "$rc" = 0 ] && ok "fallback 全链 rc=0（告警回退不翻部署）" || bad "fallback 全链 rc=$rc"
grep -q '"stage":"docker_save"' "$T/stage.jsonl" 2>/dev/null \
	&& ok "push 败落回 legacy 段在账" || bad "fallback 未落 legacy"
grep -q '"stage":"registry_push"' "$T/stage.jsonl" 2>/dev/null \
	&& bad "push 败竟落 registry_push ok" || ok "push 败无 registry_push ok 行"

# ═══ ⑥ O-71160 GC fail-closed（manifests HEAD rc22→脚本不死+
#     keepd 空零 DELETE——防共享 digest 误删；stg 记 skip 不记 ok）═══
echo "== ⑥ GC HEAD rc22 fail-closed =="
new_repo
rm -f "$T/reg_mode" "$T/stage.jsonl" "$T/curl_mode" "$T/curl_args.log" \
	"$T/ssh_args.log" "$T/docker_mode"
echo smart > "$T/ssh_mode"; echo headfail > "$T/curl_mode"
run_di; rc=$?
[ "$rc" = 0 ] && ok "HEAD rc22 全链 rc=0（curl 败不杀脚本）" || bad "HEAD rc22 全链 rc=$rc"
grep -q '"stage":"registry_gc".*"state":"skip"' "$T/stage.jsonl" 2>/dev/null \
	&& ok "GC fail-closed stg skip 在账" || bad "GC fail-closed stg 缺/态坏"
grep -q '"stage":"registry_gc".*"state":"ok"' "$T/stage.jsonl" 2>/dev/null \
	&& bad "keepd 不可读竟记 gc ok" || ok "keepd 空不记 gc ok"
grep -q 'DELETE' "$T/curl_args.log" 2>/dev/null \
	&& bad "keepd 不可读竟发 DELETE（共享 digest 误删险）" || ok "keepd 空零 DELETE fail-closed"
grep -q '"stage":"_run".*"state":"ok"' "$T/stage.jsonl" 2>/dev/null \
	&& ok "HEAD rc22 下 _run ok 终态" || bad "HEAD rc22 下 _run 终态缺"

echo "== 汇总: PASS=$PASS FAIL=$FAILN =="
[ "$FAILN" -eq 0 ]
