#!/usr/bin/env bash
# selfdomain_regex_test.sh —— 施工道自域剔除正则验收钉（工单#53878）。
# 票面验收三案机检：
#   ①scope非自域且slug=landq-*票不再被剔（实证族#53770修修/验戳票）
#   ②自域票仍被剔（dispatch-*/queue-*机制票族）
#   ③双消费点同源无漂移——dispatch_worker.sh/batchdesk.sh 皆引
#     $SELFDOMAIN_SLUG_RE 且无 inline alternation 残留（漂移闸）
# 正则=postgres ~ 语义；本桩以 bash ERE =~ 近似（交替+串首锚同构）。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
. "$HERE/selfdomain_regex.sh"
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok   $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

case_hit() { # $1=note $2=expect(hit|miss) $3=案名
	local n="$1" exp="$2" nm="$3" got=miss
	[[ $n =~ $SELFDOMAIN_SLUG_RE ]] && got=hit
	if [ "$got" = "$exp" ]; then ok "$nm"; else bad "$nm（expect=$exp got=$got）"; fi
}

# ①landq 族修修/验戳票不再被剔（产线取证三实例形）
case_hit '工单/landq-noise-rebase-stamp-r2: fix/53394 r2新尖验戳运维票' miss '①a landq验戳票不剔'
case_hit '工单/landq-receipt-cjk-delimiter: land_queue.sh作者席regex根修' miss '①b landq码修票不剔'
case_hit '工单/landq-starved-rework-aware: landq_starved探针识别返修' miss '①c landq探针票不剔'
# ②自域机制票仍剔
case_hit '工单/dispatch-pendbr-merge: 派发机制自身票' hit '②a dispatch机制票照剔'
case_hit '工单/queue-birth-cert: 队列机制票' hit '②b queue机制票照剔'
case_hit '工单/worker-runbook-x: 机件票' hit '②c worker机制票照剔'
# 常态修修票不受影响（负对照）
case_hit '工单/ledger-mtm-upl-staleness: 钱径修修票' miss '②d ledger钱径票不剔'
# ③双消费点同源——引真源变量且无 inline 残留
for f in dispatch_worker.sh batchdesk.sh; do
	if grep -q 'SELFDOMAIN_SLUG_RE' "$HERE/$f"; then ok "③ $f 引同源变量"; else bad "③ $f 未引同源变量"; fi
	if grep -q 'pin-refuse|landq' "$HERE/$f"; then bad "③ $f inline alternation 残留（漂移）"; else ok "③ $f 无inline残留"; fi
done

echo "selfdomain_regex_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
