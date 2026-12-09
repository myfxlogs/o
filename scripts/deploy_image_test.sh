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
# （①②径 ssh 不可达语义不变——锁段即败）。
[ "$(cat "${SSH_MODE_FILE:-/dev/null}" 2>/dev/null)" = "smart" ] || exit 1
case "$*" in
  *"State.Health"*) echo healthy; exit 0;;
  *"docker inspect o-core"*) echo "o-core:stubsha"; exit 0;;
esac
case "$*" in *"cat > /tmp/"*) cat >/dev/null; exit 0;; esac # 船运件——吞 stdin 防破管
exit 0
EOF
chmod +x "$T/bin/ssh"
# docker 桩（③）：build/save 应答——save 出假 tar 载荷走真 gzip 链
cat > "$T/bin/docker" <<'EOF'
#!/usr/bin/env bash
case "$1" in
  build) exit 0;;
  save)  printf 'fake-o-core-tar-payload';;
  *)     exit 0;;
esac
EOF
chmod +x "$T/bin/docker"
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
		O_STAGE_TIMING_LOG="$T/stage.jsonl" O_MD_MIGRATE_SKIP=1 \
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

# ═══ ③ O-71070 船运分段+计时账（ssh/docker 桩全应答——save→gzip→
#     传→load 四段实测落 JSONL；临时件清场；_run ok 终态）══════════
echo "== ③ 船运分段计时账 =="
new_repo
echo smart > "$T/ssh_mode"
run_di; rc=$?
[ "$rc" = 0 ] && ok "船运全链 rc=0" || bad "船运全链 rc=$rc"
STG="$T/stage.jsonl"
for s in docker_save compress ssh_transfer sg_load compose_up health_verify; do
	grep -q "\"stage\":\"$s\"" "$STG" 2>/dev/null \
		&& ok "计时段 $s 在账" || bad "计时段 $s 缺"
done
grep -q '"stage":"_run".*"state":"ok"' "$STG" 2>/dev/null \
	&& ok "_run ok 终态行" || bad "_run 缺/态坏"
grep -q 'bytes=[0-9]' "$STG" 2>/dev/null \
	&& ok "ssh_transfer bytes 实测载" || bad "bytes 载缺"
ls /tmp/o-core-ship-*.tar /tmp/o-core-ship-*.tar.gz 2>/dev/null \
	&& bad "船运临时件残留 /tmp" || ok "船运临时件清场"

echo "== 汇总: PASS=$PASS FAIL=$FAILN =="
[ "$FAILN" -eq 0 ]
