#!/usr/bin/env bash
# checktest_slot_test.sh —— O-69600 N 槽信号量桩测（checktest_slot.sh 直测）：
#   ①结构钉：槽件在码/三级解析链/槽数钳制/fd 固定谱；
#   ②并行语义：N=2 两槽并发各得互不排斥（零互污地基）；
#   ③互斥语义：槽占满后第三路阻塞→超时 rc1+holder 报告；
#   ④释槽语义：release/进程亡→槽复得；
#   ⑤check_all 接线钉：source+acquire+子进程关域 11..15 在码；
#   ⑥O-70110 三级解析：env>app_config verify.test_slots>缺省 2——
#     假 envf+假 psql 桩全程零 DB（O_CHECKTEST_SLOTS_PSQL/ENVF 缝）。
# 锁件径=/tmp/o-checktest-slot-*.lock 生产共享面——桩测一律
# TESTDB_LEASE_LOCKDIR 同款缝：CHECKTEST_SLOT_DIR 指沙箱目录
# （槽件函数读 CHECKTEST_SLOT_DIR?? 缺省 /tmp——缝在件内）。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d /tmp/ctslot-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

# 沙箱槽域：件内槽径函数走 CHECKTEST_SLOT_DIR 缝（缺省 /tmp 生产面）。
# O-70110：source 时 _checktest_slots_cfg 会读 envf→psql——桩测钉
# 缺 envf 件+false psql 双保险，零 DB 依赖（真库值漂移不污染断言）。
export CHECKTEST_SLOT_DIR="$T"
export O_CHECKTEST_SLOTS_ENVF="$T/no-such-env" O_CHECKTEST_SLOTS_PSQL=false
unset O_CHECKTEST_SLOTS
. "$HERE/checktest_slot.sh"

# ── ① 结构钉 ──
grep -q 'checktest-slot-' "$HERE/checktest_slot.sh" \
	&& ok "①a 槽件径模板在码" || bad "①a 槽件径缺"
grep -q 'verify.test_slots' "$HERE/checktest_slot.sh" \
	&& ok "①b app_config 键 verify.test_slots 在码" || bad "①b config 键缺"
grep -q 'CHECKTEST_SLOTS=2' "$HERE/checktest_slot.sh" \
	&& ok "①c 缺省 2 槽钉在码" || bad "①c 缺省槽数钉缺"
CA="$HERE/check_all.sh"
grep -q 'checktest_slot.sh' "$CA" && grep -q 'checktest_slots_acquire' "$CA" \
	&& ok "①d check_all 接线 acquire 在码" || bad "①d 接线缺"
grep -q '11>&- 12>&- 13>&- 14>&- 15>&-' "$CA" \
	&& ok "①e 子进程关域 11..15 防泄钉在码" || bad "①e 关域钉缺"

# ── ② N=2 并行各得（子壳持槽-1，主壳抢槽-2=并行零互斥实证）──
# holder 寿命须 >③acquire 全窗（首试+sleep10 粒度重试≈11s）+③c 探针——
# sleep 8 实证窗内寿终=③c 假空档（首版踩坑）。
CHECKTEST_SLOTS=2; CHECKTEST_SLOT_WAIT=5
( exec 11>>"$T/o-checktest-slot-1.lock"; flock -x 11; sleep 25 ) & HPID=$!
sleep 1
if checktest_slots_try; then
	ok "② N=2 槽并行：邻槽占用下本槽即得（slot=$(basename "$CHECKTEST_SLOT_HELD")）"
	checktest_slot_release
else
	bad "② N=2 槽并行败——邻槽占用误排斥"
fi
# 占槽壳存活期第三路全忙→acquire 短超时 rc1（CHECKTEST_SLOTS=1 压单槽验互斥）
CHECKTEST_SLOTS=1; CHECKTEST_SLOT_WAIT=3; CHECKTEST_SLOT_WAITED=0
if checktest_slots_acquire 2>/dev/null; then
	bad "③ 单槽占用下 acquire 应超时实得"
else
	ok "③ 单槽占用 acquire 超时 rc1（互斥在）"
fi
[ "${CHECKTEST_SLOT_WAITED:-0}" = "1" ] \
	&& ok "③b 等锁标记实落（WAITED=1）" || bad "③b WAITED 未落"
checktest_slots_busy_report > "$T/br.txt" 2>/dev/null || true # tolerate: 报告件败=空档如实
# pipefail+grep -q 早退收 SIGPIPE=141 假阴（仓内同坑在案）——落文件再判
if grep -q 'slot1=' "$T/br.txt"; then
	ok "③c busy_report 报 holder 在案"
else
	bad "③c busy_report 空:$(cat "$T/br.txt")"
fi
wait "$HPID" 2>/dev/null

# ── ④ 释槽复得（holder 壳寿终→槽-1 复得）──
CHECKTEST_SLOTS=1; CHECKTEST_SLOT_WAIT=5
if checktest_slots_try; then
	ok "④ holder 寿终后槽复得（slot=$(basename "$CHECKTEST_SLOT_HELD")）"
	checktest_slot_release
else
	bad "④ 释槽后仍抢不得"
fi

# ── ⑤ 钳制：SLOTS=0/越界归一（钳制在 source 时生效——子壳各喂 env 重载验）──
( export O_CHECKTEST_SLOTS=9; . "$HERE/checktest_slot.sh"; [ "$CHECKTEST_SLOTS" = "5" ] ) \
	&& ok "⑤a SLOTS=9 钳 5（池宽界）" || bad "⑤a 钳制败"
( export O_CHECKTEST_SLOTS=abc; . "$HERE/checktest_slot.sh"; [ "$CHECKTEST_SLOTS" = "2" ] ) \
	&& ok "⑤b 非数归缺省 2" || bad "⑤b 非数钳败"

# ── ⑥ O-70110 三级解析：env>app_config>缺省（假 envf+假 psql 零 DB）──
printf 'FIN_PG_DSN="postgres://stub/db"\n' > "$T/stub.env"
mkstub() { printf '#!/usr/bin/env bash\necho "${STUB_N:-3}"\n' > "$1"; chmod +x "$1"; }
mkstub "$T/stubpsql"
( unset O_CHECKTEST_SLOTS; export O_CHECKTEST_SLOTS_ENVF="$T/stub.env" O_CHECKTEST_SLOTS_PSQL="$T/stubpsql"
  . "$HERE/checktest_slot.sh"; [ "$CHECKTEST_SLOTS" = "3" ] ) \
	&& ok "⑥a env 缺席→app_config=3 生效" || bad "⑥a config 径败"
( export O_CHECKTEST_SLOTS=4 O_CHECKTEST_SLOTS_ENVF="$T/stub.env" O_CHECKTEST_SLOTS_PSQL="$T/stubpsql"
  . "$HERE/checktest_slot.sh"; [ "$CHECKTEST_SLOTS" = "4" ] ) \
	&& ok "⑥b env=4 压 config=3（env 优先钉死）" || bad "⑥b env 优先败"
( unset O_CHECKTEST_SLOTS; export O_CHECKTEST_SLOTS_ENVF="$T/stub.env" O_CHECKTEST_SLOTS_PSQL=false
  . "$HERE/checktest_slot.sh"; [ "$CHECKTEST_SLOTS" = "2" ] ) \
	&& ok "⑥c psql 读败→缺省 2（吞吐面不 fail-closed）" || bad "⑥c 读败回退败"
printf '#!/usr/bin/env bash\necho abc\n' > "$T/badpsql"; chmod +x "$T/badpsql"
( unset O_CHECKTEST_SLOTS; export O_CHECKTEST_SLOTS_ENVF="$T/stub.env" O_CHECKTEST_SLOTS_PSQL="$T/badpsql"
  . "$HERE/checktest_slot.sh"; [ "$CHECKTEST_SLOTS" = "2" ] ) \
	&& ok "⑥d config 非数→缺省 2" || bad "⑥d 非数回退败"
( unset O_CHECKTEST_SLOTS STUB_N; export STUB_N=9 O_CHECKTEST_SLOTS_ENVF="$T/stub.env" O_CHECKTEST_SLOTS_PSQL="$T/stubpsql"
  . "$HERE/checktest_slot.sh"; [ "$CHECKTEST_SLOTS" = "5" ] ) \
	&& ok "⑥e config=9 钳 5（池宽界同律）" || bad "⑥e config 钳制败"
( unset O_CHECKTEST_SLOTS; export O_CHECKTEST_SLOTS_ENVF="$T/no-such-env" O_CHECKTEST_SLOTS_PSQL="$T/stubpsql"
  . "$HERE/checktest_slot.sh"; [ "$CHECKTEST_SLOTS" = "2" ] ) \
	&& ok "⑥f envf 缺席→缺省 2（DSN 空跳过 config）" || bad "⑥f envf 缺席败"

echo "checktest_slot_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
