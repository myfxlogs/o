#!/usr/bin/env bash
# check_all_mutex_test.sh —— 整机互斥闸桩测（O-69600 改判后形）。
# 背景翻转：#53534 fd6 整机串行已退役为回退档——缺省 CHECK_ALL_
# MACHINE_LOCK≠1 时 fd6 块整段跳过（非测试段并行面=只读文件扫，
# 真约束面=test 谱 N 槽信号量归 checktest_slot_test.sh 钉）。
# 本测改钉三件：
#  ①结构钉：回退档闸在码（env 门+fd6 块在闸内+拿锁序仍在 fd9 前）；
#  ②回退档行为：CHECK_ALL_MACHINE_LOCK=1 + 持锁窗内嵌套跑必报
#    「整机互斥等锁」零「锁到手」（原串行语义逐字保留实证）；
#  ②b 缺省档行为：同持锁窗内嵌套跑（不设 env）——「整机互斥等锁」
#    零出现且后程标记在案（fd9 等锁/戳复用/脏树拒/go build 任一=
#    已越过 fd6 点=缺省档不再整机串行实证）；
#  ③负向不变量+机制纯验：持锁窗 flock -n 必败；scratch OFD 语义钉。
# holder=时限自清形（flock -w N+sleep N 自然寿终）——禁 kill 依赖：
# kill 子壳遗留 orphan flock/sleep 继承 fd 续持锁=锁泄漏地雷
# （docs/工程经验库/条目/lock-holder-kill-orphan.md 在案）。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
CA="$HERE/check_all.sh"
MLOCK="/tmp/o-checkall-machine-global.lock"
T=$(mktemp -d /tmp/camutex-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

# 案① 结构钉——回退档闸形+锁序
l6=$(grep -n 'CHECK_ALL_MACHINE_LOCK:-0' "$CA" | head -1 | cut -d: -f1)
lw=$(grep -n 'flock -n 6' "$CA" | head -1 | cut -d: -f1)
l9=$(grep -n 'flock -n 9' "$CA" | head -1 | cut -d: -f1)
if [ -n "$l6" ] && [ -n "$lw" ] && [ -n "$l9" ] && [ "$l6" -lt "$lw" ] && [ "$lw" -lt "$l9" ]; then
	ok "①a 回退档闸在码且 fd6 块居闸内（env门${l6}<fd6${lw}<fd9${l9}——序不倒）"
else
	bad "①a 结构钉缺/序错（env=${l6:-?} fd6=${lw:-?} fd9=${l9:-?}）"
fi
grep -q 'o-checkall-machine-global.lock' "$CA" \
	&& ok "①b MLOCK 锁件径常量在码" || bad "①b MLOCK 径缺"
grep -q 'checktest_slots_acquire' "$CA" \
	&& ok "①c N 槽接线在码（fd10 单槽已退役——详见 checktest_slot_test.sh）" \
	|| bad "①c 槽接线缺"

# 持锁窗——时限自清 holder：两嵌套案共用窗（各 ~20s+探针耗<55s 寿）。
# ②回退档先行（须窗内），②b 缺省档窗内——holder 覆盖两案全程。
( exec 6>"$MLOCK"; flock -x -w 70 6 && sleep 55 ) & HOLD_PID=$!
sleep 2

# 案② 回退档阻塞行为——env=1 嵌套跑 20s 必报整机互斥等锁零到手
( cd "$HERE/.." && CHECK_ALL_MACHINE_LOCK=1 timeout 20 bash scripts/check_all.sh >"$T/fb.log" 2>&1 ) & FB_PID=$!
wait "$FB_PID" 2>/dev/null
if grep -q '整机互斥等锁' "$T/fb.log" && ! grep -q '整机互斥锁到手' "$T/fb.log"; then
	ok "② 回退档(env=1)持锁窗内嵌套跑报整机互斥等锁且零到手（串行语义保留实证）"
else
	bad "② 回退档阻塞形不符:$(head -3 "$T/fb.log" | tr '\n' '|')"
fi

# 案②b 缺省档放行行为——不设 env 嵌套跑 20s：零整机互斥等锁+后程标记在案
( cd "$HERE/.." && timeout 20 bash scripts/check_all.sh >"$T/df.log" 2>&1 ) & DF_PID=$!
wait "$DF_PID" 2>/dev/null
if ! grep -q '整机互斥等锁' "$T/df.log" \
	&& grep -qE '等锁——另一跑在途|同SHA绿戳已在|同SHA戳域等锁|工作树脏|── go build|锁到手 key=' "$T/df.log"; then
	ok "②b 缺省档(env 未设)持锁窗内嵌套跑零整机互斥等锁+已越 fd6 点（退役实证）"
else
	bad "②b 缺省档形不符:$(head -3 "$T/df.log" | tr '\n' '|')"
fi

# 案③ 负向不变量——窗内 flock -n 必败（holder 寿终窗 55s>两案耗 ~42s
# +sleep2+探针耗——时序包线在案）
if flock -n "$MLOCK" -c true 2>/dev/null; then
	bad "③ 持锁窗内 flock -n 应败实成=互斥失效"
else
	ok "③ 持锁窗内 flock -n 败（互斥在）"
fi
wait "$HOLD_PID" 2>/dev/null

# ③b 机制纯验——scratch 件获/释循环（flock OFD 语义=设计地基）
SLOCK="$T/scratch.lock"
if flock -n "$SLOCK" -c true 2>/dev/null; then
	ok "③b flock 获/释机制纯验成（scratch 件——OFD 语义地基在）"
else
	bad "③b scratch 件 flock -n 应成实败=机制地基塌"
fi

echo "check_all_mutex_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" -eq 0 ]
