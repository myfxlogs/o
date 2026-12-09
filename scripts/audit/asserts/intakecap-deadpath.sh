#!/bin/bash
# intakecap-deadpath.sh —— 审计RED②（2026-12-09 饥饿感知域）：
# ProbeIntakeCap WIP帽背压双洞死径：
# ①宿主拍点不在——o-core 容器无 git 无 /opt/o（工单#68720 实证,探针
#   宿主闸每拍静默让位零测量）,而 constarvebeat 同病器官有壳本件零壳；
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
# 洞②消费面:intake_freeze 读点在产者侧(hunger探针/lifecycle接线)外须存在
if ! grep -rl 'intake_freeze' internal/ cmd/ tools/ scripts/ 2>/dev/null | grep -v 'internal/portfolio/hunger/' | grep -v 'internal/portfolio/lifecycle/' | grep -v 'scripts/audit/asserts/' | grep -q .; then
    echo "RED洞②: intake_freeze 消费面缺席——头注钦定 dispatch_worker.sh 闸读该件已删,信号写了没人读=死端"
    fail=1
fi
[ "$fail" = 0 ] && echo "OK: intakecap 拍点+消费面双在"
exit "$fail"
