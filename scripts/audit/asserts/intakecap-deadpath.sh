#!/bin/bash
# intakecap-deadpath.sh —— 审计RED②（2026-12-09 饥饿感知域）：
# ProbeIntakeCap WIP帽背压双洞死径：
# ①宿主拍点不在/假在——o-core 容器无 git 无 /opt/o（工单#68720 实证,探针
#   宿主闸每拍静默让位零测量）,补壳后 FIN_PG_DSN 仍是 shell 局部值不进 Go beat；
# ②消费面不在——头注钦定「dispatch_worker.sh 件A闸读 freeze/resume」
#   该件随 fe7615467 除编已删,全仓 intake_freeze 零消费点。
# 产线实证：freeze/resume 各仅 2026-12-05 火一次后归零,三辅数 scope
# (intake_aux_*) 全史零行——探针等于没跑;而 landq_starved×251 簇在烧。
#
# 正确语义：探针在册 ⟹ 宿主拍点(tools/scripts 引用 ProbeIntakeCap)+
# 信号消费面(intake_freeze 读点)双在;探针退役则本断言空置绿。
# 修复=补壳+接线消费闸(或退役探针),本断言自然 GREEN。
set -u
cd "$(dirname "$0")/../../.." || exit 2

# 探针退役径:码内无 ProbeIntakeCap 定义=已退役,断言空置绿
if ! grep -rq 'func (s \*Sensor) ProbeIntakeCap' internal/portfolio/hunger/ 2>/dev/null; then
    echo "OK: ProbeIntakeCap 已退役——死径消"
    exit 0
fi

fail=0
# 洞①宿主拍点:tools/*.go 或 scripts/*.sh 须有 ProbeIntakeCap 引用
if ! grep -rl 'ProbeIntakeCap' tools/ scripts/ 2>/dev/null | grep -v 'scripts/audit/asserts/' | grep -q .; then
    echo "RED洞①: ProbeIntakeCap 宿主拍点缺席——o-core 容器宿主闸静默让位(tools/scripts 零引用,constarvebeat 同病有壳本件零壳)"
    fail=1
fi
# 洞①b 拍壳环境:land_queue 派生 DSN 必须显式进 Go beat 环境——shell 局部 DSN 不继承
if ! grep -q 'FIN_PG_DSN="\$DSN" timeout 600 go run ./tools/intakecapbeat' scripts/land_queue.sh 2>/dev/null; then
    echo "RED洞①b: intakecapbeat 环境接线缺席——land_queue 局部 DSN 不进 Go 子进程,拍壳每拍 FIN_PG_DSN 缺 fail-closed"
    fail=1
fi
# 洞②消费面:现行两路直派正径均须过同一 freeze 闸——CTO手工派票+机器P1直派
if ! grep -q 'intake_freeze_gate' tools/opstool/ticket_dispatch.sh 2>/dev/null \
    || ! grep -q 'intake_frozen' scripts/esc_auto_file.py 2>/dev/null; then
    echo "RED洞②: intake_freeze 消费面缺席/半残——ticket_dispatch 或 esc_auto_file 直派径未过闸,信号写了没人读=死端"
    fail=1
fi
[ "$fail" = 0 ] && echo "OK: intakecap 拍点+消费面双在"
exit "$fail"
