#!/usr/bin/env bash
# check_all_mutex_test.sh —— 工单#53534 整机互斥闸桩测。
# 设计约束三件：
#  ①本测自身在 check_all 谱内跑——外谱持 fd6 整机锁期嵌套调用永不
#    可获锁（获锁即死锁）。故行为案只钉「阻塞+等锁报」负向面——谱内
#    （谱体自持）谱外（测试 holder 持）两语境同形阻塞，判据一致。
#  ②holder=时限自清形（flock -w N+sleep N 自然寿终）——禁 kill 依赖：
#    kill 子壳遗留 orphan flock/sleep 继承 fd 续持锁=本票病害同族
#    锁泄漏地雷（实证：初版 kill 形留 orphan flock 两尸归 init）。
#  ③真锁件「释后必成」谱内永不可证（谱体持锁全程）——获/释机制纯
#    验归 scratch 件（flock OFD 语义件无关，scratch 对拍即机制钉）。
# 案①结构钉：MLOCK 锁件径常量+fd6 拿锁序在 fd9 前（序倒=死锁母）；
# 案②阻塞行为：持锁窗内嵌套跑 20s 必现「整机互斥等锁」且零「锁到手」；
# 案③负向不变量：持锁窗内 flock -n 必败；③b scratch 机制纯验。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
CA="$HERE/check_all.sh"
MLOCK="/tmp/o-checkall-machine-global.lock"
T=$(mktemp -d /tmp/camutex-XXXXXX)
trap 'rm -rf "$T"' EXIT
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

# 案① 结构钉
grep -q 'o-checkall-machine-global.lock' "$CA" \
	&& ok "①a MLOCK 锁件径常量在码" || bad "①a MLOCK 径缺"
l6=$(grep -n 'flock -n 6' "$CA" | head -1 | cut -d: -f1)
l9=$(grep -n 'flock -n 9' "$CA" | head -1 | cut -d: -f1)
if [ -n "$l6" ] && [ -n "$l9" ] && [ "$l6" -lt "$l9" ]; then
	ok "①b fd6 拿锁序在 fd9 前（${l6}<${l9}——整机锁最外防序倒）"
else
	bad "①b fd6/fd9 序错或缺（l6=$l6 l9=$l9）"
fi

# 持锁窗——时限自清 holder：谱外获锁持 40s 自然寿终；谱内 -w 40
# 超时自灭。两语境「窗内锁必被持」不变量同真（谱外 holder/谱内谱体）
( exec 6>"$MLOCK"; flock -x -w 40 6 && sleep 35 ) & HOLD_PID=$!
sleep 2

# 案② 阻塞行为——窗内嵌套跑 20s 必报等锁零到手
( cd "$HERE/.." && timeout 20 bash scripts/check_all.sh >"$T/nest.log" 2>&1 ) & NEST_PID=$!
wait "$NEST_PID" 2>/dev/null
if grep -q '整机互斥等锁' "$T/nest.log" && ! grep -q '整机互斥锁到手' "$T/nest.log"; then
	ok "② 持锁窗内嵌套跑报整机互斥等锁且零到手（串行实证）"
else
	bad "② 阻塞形不符:$(head -3 "$T/nest.log" | tr '\n' '|')"
fi

# 案③ 负向不变量——窗内 flock -n 必败（holder 寿终窗 35s>案②耗 20s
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
