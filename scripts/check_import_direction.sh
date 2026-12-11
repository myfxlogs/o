#!/usr/bin/env bash
# check_import_direction.sh —— D-514：internal/* 包间 import 方向白名单门禁（自 nox 誊入）。
# O 骨架未落位期：白名单=空集（实拍边集随 T-0006 骨架冻结——新增跨包 import 须评审
# 方向合规并更新本表）；删边不拦。无 Go 面=条件未备直通（如实跳过非谎报）。
# 模块名动态取 go list -m，不钉字面量。
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

if [ ! -f go.mod ] || [ ! -d internal ]; then
	echo "check_import_direction: 条件未备跳过（无 Go 面——go.mod/internal 未落位）"
	exit 0
fi
MOD=$(go list -m)

# 白名单冻结表（格式：src -> dst，一行一边）。T-0006 骨架实拍冻结：codegen 固有边。
ALLOWED=$(cat <<'EOF'
internal/data/okxpriv -> internal/platform/config
internal/data/okxpriv -> internal/platform/cryptoutil
internal/data/okxpriv -> internal/platform/rejects
internal/data/okxpriv -> internal/platform/roster
internal/data/okxpriv -> internal/platform/signutil
internal/data/okxws -> internal/platform/config
internal/data/okxws -> internal/platform/legset
internal/data/okxws -> internal/platform/notify
internal/data/okxws -> internal/platform/scanwm
internal/trading/okxexec -> internal/platform/httpread
# O-47514：binanceexec=okxexec 同形姊妹包——同 platform 边合法。
internal/trading/binanceexec -> internal/platform/httpread
internal/ledger -> internal/platform/config
internal/ledger -> internal/platform/rejects
internal/ledger/holding -> internal/platform/rejects
internal/ledger/funding -> internal/platform/rejects
# O-52774：滞留升件显形走 escpost 唯一 Go 写径（diff_brief 同径姊妹边）；
# funding→ledger 父包边=测试消费真读面 DcdBaselineAmt/FundCcy（锚测
# 断言走真函数非 SQL 复写——读面语义漂移随函件同轨）。
internal/ledger/funding -> internal/platform/escpost
internal/ledger/funding -> internal/ledger
internal/ledger/retention -> internal/platform/legset
internal/ledger/retention -> internal/platform/rejects
internal/ledger/report -> internal/platform/config
internal/ledger/report -> internal/platform/cryptoutil
internal/ledger/report -> internal/platform/notify
internal/ledger/report -> internal/platform/rejects
internal/ledger/report -> internal/platform/capscope
internal/ledger -> internal/platform/notify
internal/earn -> internal/platform/notify
internal/guard -> internal/platform/notify
internal/trading/execution -> internal/platform/notify
internal/trading/mtexec -> internal/gen/mtapi/mt5
internal/trading/mtexec -> internal/trading/execution
internal/earn -> internal/platform/events
internal/guard -> internal/platform/events
internal/guard -> internal/platform/escpost
internal/ledger -> internal/platform/events
internal/ledger -> internal/platform/escpost
# O-100015 资产处置章法：disposal 册别+阈值闸（assetbook 同域册件）+
# 简报观测走 escpost 唯一 Go 写径（funding→escpost O-52774 先例同形）。
internal/ledger/disposal -> internal/platform/escpost
internal/ledger/disposal -> internal/ledger/assetbook
internal/ledger/holding -> internal/platform/events
internal/portfolio/lifecycle -> internal/platform/events
internal/research/funding -> internal/platform/events
internal/review -> internal/platform/events
internal/data/okxpriv -> internal/platform/netmeter
internal/data/okxws -> internal/platform/netmeter
internal/platform/config -> internal/platform/cryptoutil
# O-60950：credput=秘件入仓共享核（secput CLI+/cred/ingest 端点同库）——
# Seal/Open 消费 cryptoutil 同 config 径合法边。
internal/platform/credput -> internal/platform/cryptoutil
internal/data/collect -> internal/data/fact
internal/data/trx -> internal/data/fact
internal/data/trx -> internal/platform/safego
internal/data/btcwatch -> internal/platform/httpread
internal/data/trx -> internal/store/pgstore
internal/data/cmc -> internal/data/fact
internal/data/cmc -> internal/platform/safego
internal/data/cmc -> internal/store/pgstore
# cmcweb 浏览器中继（业主裁 2026-11-16）：复用 cmc 认证链(AuthManager/基址)+
# condreq 凭据求援盒——采集面同位合法边。
internal/data/cmcweb -> internal/data/cmc
internal/data/cmcweb -> internal/platform/condreq
internal/data/fact -> internal/store/pgstore
internal/mt5 -> internal/platform/netmeter
internal/ledger/report -> internal/platform/roster
internal/ledger -> internal/platform/roster
internal/portfolio/lifecycle -> internal/platform/config
internal/portfolio/hunger -> internal/platform/config
internal/portfolio/hunger -> internal/platform/condreq
internal/portfolio/hunger -> internal/platform/legset
internal/portfolio/hunger -> internal/platform/selfprobe
internal/portfolio/hunger -> internal/platform/escpost
# O-54610：portcap=组合风险帽纯函数包——evstat 纯统计库（Pearson
# 相关性输入）同 platform 基础件边，零 IO 零状态。
internal/portfolio/portcap -> internal/platform/evstat
# O-54616：allocin=引擎输入卡纯函数包——evstat.Pearson 同 portcap
# 先例（相关性维两两相关同源统计件），零 IO 零状态。
internal/portfolio/allocin -> internal/platform/evstat
internal/research/ctx -> internal/platform/selfprobe
internal/risk -> internal/platform/config
internal/trading/execution -> internal/platform/config
internal/trading/execution -> internal/platform/rejects
internal/trading/execution -> internal/platform/roster
# O-41383：-SWAP 键形谓词收编 legset.IsSwapInst（单源归一域）。
internal/trading/execution -> internal/platform/legset
internal/trading/execution -> internal/trading/okxexec
# O-37449：mt5-proto 腿分类判据（IsMt5ProtoVenue=fin_venue_roster proto
# 读面唯一真源——mt5/roster.go 名册读面宿主；mt5 为叶包不回指两域无环）。
internal/trading/execution -> internal/mt5
internal/trading/okxgrid -> internal/platform/config
# O-68900：网格快照态变观测走 escpost 唯一 Go 写径（ledger/funding→escpost O-52774 先例同形）。
internal/trading/okxgrid -> internal/platform/escpost
internal/trading/okxgrid -> internal/platform/roster
internal/trading/okxgrid -> internal/trading/okxexec
# O-70510：判决环收编规模阶梯——tier 词表/ParseSegs 契约正本消费
# （evladder 纯叶包 math+strings 零回指，trading→portfolio 证据词表
# 单源边——禁第二副本漂移同 allocin→evstat 先例形）。
internal/trading/okxgrid -> internal/portfolio/evladder
internal/risk -> internal/platform/rejects
internal/risk -> internal/platform/roster
# 升件#52170+#52171：合约类谓词/simdrill产线滤单源件消费——legset 为叶包
# 纯谓词集无回指两域无环,guard→legset 同粒度边在案（谓词 SSOT 归一域）。
internal/risk -> internal/platform/legset
internal/guard -> internal/platform/config
internal/guard -> internal/platform/legset
# O-79253：execfam=platform 层执行族册唯一真源；guard 读 FundingFlip
# 平闸适用族与 lifecycle 两口同源（非 portfolio 反向依赖）。
internal/guard -> internal/platform/execfam
internal/guard -> internal/platform/rejects
internal/guard -> internal/platform/roster
internal/guard -> internal/risk
# O-37449：同上——guard 腿分类器 CFD/现货判据收编 IsMt5ProtoVenue。
internal/guard -> internal/mt5
# O-41383：lifecycle xvenue 双腿 paper 户 venue=名册活 CFD 求解
# （ActiveCfdVenue——fin_venue_roster 读面唯一真源同 IsCfdProtoVenue 宿主）。
internal/portfolio/lifecycle -> internal/mt5
internal/portfolio/lifecycle -> internal/platform/rejects
internal/portfolio/lifecycle -> internal/platform/roster
internal/portfolio/lifecycle -> internal/platform/opschain
internal/portfolio/lifecycle -> internal/portfolio/hunger
internal/portfolio/lifecycle -> internal/research/funding
internal/portfolio/lifecycle -> internal/research/grammar
internal/repair -> internal/platform/config
internal/repair -> internal/platform/selfprobe
internal/review -> internal/platform/config
internal/review -> internal/platform/rejects
internal/review -> internal/platform/roster
internal/research/funding -> internal/platform/config
internal/research/funding -> internal/platform/rejects
internal/research/funding -> internal/platform/roster
internal/research/funding -> internal/platform/notify
internal/research/scout -> internal/platform/config
internal/research/scout -> internal/platform/notify
internal/research/scout -> internal/platform/rejects
internal/research/scout -> internal/research/funding
internal/platform/notify -> internal/gen/scoutv1
internal/platform/hostmetrics -> internal/platform/selfprobe
internal/research/scout -> internal/gen/scoutv1
internal/review -> internal/gen/econv1
internal/eventbus -> internal/gen/eventv1
internal/gen/eventv1/eventv1connect -> internal/gen/eventv1
internal/research/analyst -> internal/platform/config
internal/research/analyst -> internal/platform/notify
internal/research/analyst -> internal/platform/rejects
internal/research/ctx -> internal/platform/rejects
internal/research/dcd -> internal/platform/config
internal/research/grammar -> internal/platform/config
internal/research/dcd -> internal/platform/events
internal/research/grammar -> internal/platform/events
internal/research/dcd -> internal/platform/notify
internal/research/dcd -> internal/platform/rejects
internal/research/grammar -> internal/platform/rejects
# O-46775：dcd/volsell 复役请托与 holding 分流并入 condreq 盒件——
# 新 pending 行同事务落 Act 条件请求榜行（孤儿坑根修，RequestTx 变体）。
internal/research/dcd -> internal/platform/condreq
internal/research/grammar -> internal/platform/condreq
internal/research/grammar -> internal/research/dcd
internal/research/dcd -> internal/research/armwatch
internal/research/grammar -> internal/research/armwatch
internal/research/grammar -> internal/research/funding
internal/research/banrecheck -> internal/platform/config
internal/research/banrecheck -> internal/platform/notify
internal/research/banrecheck -> internal/platform/rejects
internal/research/banrecheck -> internal/research/armwatch
internal/research/dirmom -> internal/platform/config
internal/research/dirmom -> internal/platform/execfam
internal/research/dirmom -> internal/platform/notify
internal/research/dirmom -> internal/platform/rejects
internal/research/dirmom -> internal/platform/roster
internal/research/dirmom -> internal/research/armwatch
internal/research/dirtrend -> internal/platform/config
internal/research/dirtrend -> internal/platform/execfam
internal/research/dirtrend -> internal/platform/notify
internal/research/dirtrend -> internal/platform/rejects
internal/research/dirtrend -> internal/platform/roster
internal/research/dirtrend -> internal/research/armwatch
internal/research/gridcfd -> internal/platform/config
internal/research/gridcfd -> internal/platform/execfam
internal/research/gridcfd -> internal/platform/notify
internal/research/gridcfd -> internal/platform/rejects
internal/research/gridcfd -> internal/platform/roster
internal/research/gridcfd -> internal/research/armwatch
internal/research/gridfit -> internal/platform/config
internal/research/gridfit -> internal/platform/execfam
internal/research/gridfit -> internal/platform/notify
internal/research/gridfit -> internal/platform/rejects
internal/research/gridfit -> internal/platform/roster
internal/research/gridfit -> internal/research/armwatch
# 工单O-54600 GOLD# Donchian60/20 探针评估臂（goldtr——dirtrend 同形
# 臂壳边集+writefail 拍败通道）。
internal/research/goldtr -> internal/platform/config
internal/research/goldtr -> internal/platform/execfam
internal/research/goldtr -> internal/platform/notify
internal/research/goldtr -> internal/platform/rejects
internal/research/goldtr -> internal/platform/roster
internal/research/goldtr -> internal/platform/writefail
internal/research/goldtr -> internal/research/armwatch
internal/research/goldtr -> internal/research/evalgate
internal/research/trendmech -> internal/platform/config
internal/research/trendmech -> internal/platform/notify
internal/research/trendmech -> internal/platform/rejects
internal/research/trendmech -> internal/platform/roster
internal/research/trendmech -> internal/platform/writefail
internal/research/trendmech -> internal/research/armwatch
internal/research/trendmech -> internal/research/evalgate
internal/research/regime -> internal/platform/config
internal/research/regime -> internal/platform/notify
internal/research/regime -> internal/platform/rejects
internal/research/regime -> internal/platform/roster
internal/research/regime -> internal/research/armwatch
# 工单O-41394 OSS 三族骨架评估臂（ossfam——candidate 态影子产出
# 零执行零提案；边集=gridcfd 同形臂壳）。
internal/research/ossfam -> internal/platform/config
internal/research/ossfam -> internal/platform/notify
internal/research/ossfam -> internal/platform/rejects
internal/research/ossfam -> internal/platform/roster
internal/research/ossfam -> internal/research/armwatch
internal/research/armwatch -> internal/platform/notify
internal/research/armwatch -> internal/platform/config
internal/research/researcher -> internal/platform/notify
internal/research/researcher -> internal/platform/roster
internal/research/sigdist -> internal/platform/rejects
# T-0168 projector 投影臂（桥面搬运工——events 听脊+notify 告警+roster 席位，
# 同 research 臂边集形）。
internal/projector -> internal/platform/events
internal/projector -> internal/platform/legset
internal/projector -> internal/platform/notify
internal/projector -> internal/platform/roster
internal/research/sigdist -> internal/platform/roster
internal/research/sigdist -> internal/platform/config
internal/research/sigdist -> internal/mt5
internal/research/funding -> internal/research/armwatch
internal/research/gapscan -> internal/research/armwatch
internal/research/hypothesis -> internal/research/armwatch
internal/research/hypothesis -> internal/research/funding
# 工单#22904 fin_opp_eval 指纹闸单点件（evalgate）——8 写面同消费防判据漂移；
# research→research/evalgate 同域边（research↛trading 红线不触）。
internal/research/dirtrend -> internal/research/evalgate
internal/research/dirmom -> internal/research/evalgate
internal/research/gridcfd -> internal/research/evalgate
internal/research/gridfit -> internal/research/evalgate
internal/research/grammar -> internal/research/evalgate
internal/research/gapscan -> internal/research/evalgate
internal/research/funding -> internal/research/evalgate
internal/research/dcd -> internal/research/evalgate
internal/research/hypothesis -> internal/research/evalgate
internal/research/ossfam -> internal/research/evalgate
internal/research/gapscan -> internal/platform/config
internal/research/gapscan -> internal/platform/rejects
internal/research/gapscan -> internal/platform/roster
internal/research/gapscan -> internal/platform/notify
internal/research/hypothesis -> internal/platform/config
internal/research/hypothesis -> internal/platform/events
internal/research/hypothesis -> internal/platform/rejects
internal/research/hypothesis -> internal/platform/roster
internal/research/hypothesis -> internal/platform/notify
# O-49732 机会面扫描臂——gapscan/dcd 同形边（platform 五件+research 同域
# dcd 复用件：yieldGate/ScreenYield/EarnAPY/LockedCcy/SpotPx 同源单点）。
internal/research/oppsurface -> internal/platform/config
internal/research/oppsurface -> internal/platform/legset
internal/research/oppsurface -> internal/platform/notify
internal/research/oppsurface -> internal/platform/rejects
internal/research/oppsurface -> internal/platform/roster
internal/research/oppsurface -> internal/research/armwatch
internal/research/oppsurface -> internal/research/dcd
internal/portfolio/trxvote -> internal/platform/safego
internal/portfolio/trxvote -> internal/store/pgstore
internal/store/pgstore -> internal/platform/pgguard
internal/platform/testutil -> internal/platform/pgguard
internal/platform/legset -> internal/platform/execfam
internal/data/okxws -> internal/platform/rejects
internal/data/okxws -> internal/platform/roster
internal/gen/mtapi/mt5/mt5connect -> internal/gen/mtapi/mt5
internal/facts -> internal/gen/mtapi/mt5
internal/facts -> internal/mt5
internal/facts -> internal/platform/rejects
internal/facts -> internal/platform/roster
internal/facts -> internal/trading/okxexec
internal/mt5 -> internal/gen/mtapi/mt5
internal/mt5 -> internal/platform/config
internal/mt5 -> internal/platform/cryptoutil
internal/mt5 -> internal/platform/rejects
internal/mt5 -> internal/platform/roster
internal/earn -> internal/ledger
internal/earn -> internal/platform/config
internal/earn -> internal/platform/rejects
internal/earn -> internal/platform/roster
internal/earn -> internal/trading/okxexec
internal/trading/okxexec -> internal/platform/signutil
internal/trading/binanceexec -> internal/platform/signutil
# O-41383：instId 族判 -SWAP 尾收编 legset.IsSwapInst。
internal/trading/okxexec -> internal/platform/legset
internal/gen/dashboardv1/dashboardv1connect -> internal/gen/dashboardv1
internal/gen/scoutv1/scoutv1connect -> internal/gen/scoutv1
internal/portfolio/lifecycle -> internal/platform/execfam
internal/portfolio/lifecycle -> internal/platform/legset
internal/research/dcd -> internal/platform/execfam
internal/research/funding -> internal/platform/execfam
internal/research/gapscan -> internal/platform/execfam
internal/research/grammar -> internal/platform/execfam
internal/research/hypothesis -> internal/platform/execfam
internal/research/hypothesis -> internal/platform/condreq
# O-41383：xshadow 呈批建议目标 venue=名册活 CFD 户求解（ActiveCfdVenue
# 同真源——死户建议呈批=误导件）。
internal/research/hypothesis -> internal/mt5
# T-0379 venue 接入臂（凭据发现[app_secrets+master key+condreq 盒]→mtapi 探测
# →映射闸→paper 态——o-research 臂边集形：platform 面+mt5 只读会话件）。
internal/venue/onboard -> internal/mt5
internal/venue/onboard -> internal/platform/condreq
internal/venue/onboard -> internal/platform/config
internal/venue/onboard -> internal/platform/cryptoutil
internal/venue/onboard -> internal/platform/events
internal/venue/onboard -> internal/platform/rejects
internal/venue/onboard -> internal/platform/roster
# O-41375 venue 上岗普查臂（o-research 细胞层——onboard 同构臂边集：
# 台账驱动五步全读检查表+承接面判词；platform 面+mt5 只读会话件+
# execfam 声明册机读面，零写单禁拍板）。
internal/venue/survey -> internal/mt5
internal/venue/survey -> internal/platform/config
internal/venue/survey -> internal/platform/events
internal/venue/survey -> internal/platform/execfam
internal/venue/survey -> internal/platform/rejects
internal/venue/survey -> internal/platform/roster
# T-0415 ops_decision 写径（platform 基础件——guard/lifecycle/review 三域机件
# 决策记忆写面；seat 域裁词走库内镜像触发器不经本包）。T-0420 扩 ledger
# 边——结案判定机 outcome 判词同径（同族 platform 消费边非新方向类）。
internal/guard -> internal/platform/decision
internal/portfolio/lifecycle -> internal/platform/decision
internal/review -> internal/platform/decision
internal/ledger -> internal/platform/decision
# T-0426 执行径仿真层（纸面跑 venue 语义——simvenue 只替 IO 缝实现 execution
# Executor+Sizer 双面；simdrill 演习 harness=跨消费域组合根边集同 cmd 形；
# execwiring 装配缝单源自 cmd/core 拆立——guard×execution×okxexec 组合根，
# cmd 与演习同槽消费防影子缝）。
internal/trading/simvenue -> internal/trading/execution
internal/trading/execwiring -> internal/guard
internal/trading/execwiring -> internal/trading/execution
internal/trading/execwiring -> internal/trading/okxexec
# O-41383：LotSz 乐器族判 -SWAP 尾收编 legset.IsSwapInst。
internal/trading/execwiring -> internal/platform/legset
internal/trading/simdrill -> internal/guard
internal/trading/simdrill -> internal/ledger
internal/trading/simdrill -> internal/platform/config
internal/trading/simdrill -> internal/risk
internal/trading/simdrill -> internal/trading/execution
internal/trading/simdrill -> internal/trading/execwiring
internal/trading/simdrill -> internal/trading/simvenue
# T-0461 矩阵演习层（excell=格集唯一真源 platform 件；dcdexec=DCD 执行径
# 抽立单源（产线+演习同缝）；mt5sim=MT5 CFD 仿真 venue（gen 码+mtexec
# 缝同消费）；simdrill 矩阵径=跨消费域组合根边集同 cmd 形）。
internal/platform/excell -> internal/platform/execfam
internal/portfolio/lifecycle -> internal/platform/excell
# O-54602：riskunit shadow 旁路——lifecycle 消费纯函数换算层（portfolio 同域子包）
internal/portfolio/lifecycle -> internal/portfolio/riskunit
# O-54613 B2 帽约束层——riskcap 消费 riskunit 纯函数+excell 判形
# （R_unit 解析单源化）；三决策点挂线：lifecycle/okxgrid/dcdexec。
internal/portfolio/riskcap -> internal/platform/excell
internal/portfolio/riskcap -> internal/portfolio/riskunit
# O-54618：riskaudit=仓位风险审计纯函数层——ResolveRUnit/riskunit.Units
# 单源消费（禁平行口径钦定），零 IO 零状态同 riskcap 先例。
internal/portfolio/riskaudit -> internal/portfolio/riskcap
internal/portfolio/riskaudit -> internal/portfolio/riskunit
internal/portfolio/lifecycle -> internal/portfolio/riskcap
internal/trading/okxgrid -> internal/portfolio/riskcap
internal/trading/dcdexec -> internal/portfolio/riskcap
internal/trading/dcdexec -> internal/risk
internal/trading/dcdexec -> internal/trading/okxexec
# O-99840：dcdexec exec.open_freeze 闸消费 config.ParseStringList
# 名单解析单源（池直读 app_config 不引 Client 快照面——同
# execution/okxgrid->config 先例）。
internal/trading/dcdexec -> internal/platform/config
# O-70530：订单归因落账——posreason 归因码词表/载荷装配纯叶包
# （math/json 零回指；guard 平仓判据码归一+execution/dcdexec 开仓
# 信号族码装配三面同消费禁第二副本漂移，同 decision 单源先例形）。
internal/guard -> internal/platform/posreason
internal/trading/execution -> internal/platform/posreason
internal/trading/dcdexec -> internal/platform/posreason
internal/trading/mt5sim -> internal/gen/mtapi/mt5
internal/trading/simdrill -> internal/platform/excell
internal/trading/simdrill -> internal/trading/dcdexec
internal/trading/simdrill -> internal/trading/mt5sim
internal/trading/simdrill -> internal/trading/mtexec
# O-41383：simdrill CFD 演习腿 venue=名册活户求解（ActiveCfdVenue 同真源）。
internal/trading/simdrill -> internal/mt5
# O-41383：演习腿键形判 -SWAP 尾收编 legset.IsSwapInst。
internal/trading/simdrill -> internal/platform/legset
# O-41370 grid_spot bot 全径演习（okxgrid=venue 原生 bot 适配器产线
# 同缝——simgrid 仿真 venue 同包注入，演习径=产线 Adapter 五端点同码）。
internal/trading/simdrill -> internal/trading/okxgrid
# 工单#22873 writefail 拍败/写败自报公共件（platform 层——ops_event
# 升件 esc_class='写败' 24h 同窗去重；events 事件脊 fn 包自报+
# research 定时臂拍败点同消费，方向=platform/research→platform 下行）。
internal/platform/events -> internal/platform/writefail
internal/research/analyst -> internal/platform/writefail
internal/research/ctx -> internal/platform/writefail
internal/research/dirmom -> internal/platform/writefail
internal/research/dirtrend -> internal/platform/writefail
internal/research/gridcfd -> internal/platform/writefail
internal/research/gridfit -> internal/platform/writefail
internal/research/ossfam -> internal/platform/writefail
internal/research/qtywatch -> internal/platform/writefail
internal/research/regime -> internal/platform/writefail
internal/research/scout -> internal/platform/writefail
internal/research/sigdist -> internal/platform/writefail
# O-60810：venue 新品普查探针升件同 escpost 唯一 Go 写径（mktstruct 同例）。
internal/research/instcensus -> internal/platform/escpost
# O-60730：市场结构探针升件走 escpost 唯一 Go 写径（工单#47357
# 钦定单源——research/* 裸 INSERT 先例皆前规旧件，新件照新径）。
internal/research/mktstruct -> internal/platform/escpost
# O-60840：防御新闻探针黑天鹅升件走 escpost 唯一 Go 写径（同上钦定单源）。
internal/research/newsguard -> internal/platform/escpost
# O-60840 容量裁定：两探针信息档走 probe_info 专用表写径件（信息档不入
# ops_event 事实账——同键幂等 upsert+60d 保留窗，平台层单源）。
internal/research/eventcal -> internal/platform/probeinfo
internal/research/newsguard -> internal/platform/probeinfo
# O-70700：币量守成观测臂——venue快照vs账本{ccy:qty}对拍+成本缺失币
# 异动告警。escpost 唯一升件写径（mktstruct/newsguard 同钦定单源）；
# ledger 边=ReconSets 三组件（parked/dcdBase/nativeBase）同源消费
# 禁第二副本漂移——反向枚举观测面读账不改账，非钱径环入。
internal/research/qtywatch -> internal/platform/config
internal/research/qtywatch -> internal/platform/notify
internal/research/qtywatch -> internal/platform/rejects
internal/research/qtywatch -> internal/platform/roster
internal/research/qtywatch -> internal/platform/escpost
internal/research/qtywatch -> internal/platform/legset
internal/research/qtywatch -> internal/ledger
internal/data/mdsnap -> internal/platform/rejects
internal/data/mdsnap -> internal/platform/writefail
EOF
)

RAW=$(go list -f '{{.ImportPath}}|{{join .Imports " "}}' ./internal/... 2>/dev/null)
ACTUAL=$(printf '%s\n' "$RAW" | awk -F'|' -v mod="$MOD" '{split($2,a," "); for(i in a) if(a[i] ~ "^"mod"/internal/") print $1" -> "a[i]}' | sed "s|^${MOD}/||; s| -> ${MOD}/| -> |" | sort -u)

VIOL=""
while IFS= read -r e; do
	[ -z "$e" ] && continue
	# 禁 grep -q：pipefail 下 -q 命中即退→builtin printf 续写吃 SIGPIPE(rc=141)
	# →管线判败→白名单边被误报违例（随机假红~1.6%/边，strace 降速即消——
	# 工单#11368 施工期产线实证）。无 -q 读全流至 EOF，printf 恒完工。
	if ! printf '%s\n' "$ALLOWED" | grep -xF "$e" >/dev/null; then
		VIOL="$VIOL$e\n"
	fi
done <<< "$ACTUAL"

if [ -n "$VIOL" ]; then
	echo "FAIL: 新增跨包 import 方向违例（D-514 分层白名单）——确需引入先评审方向并更新 scripts/check_import_direction.sh 白名单：" >&2
	printf '%b' "$VIOL" >&2
	exit 1
fi
echo "OK: import direction gate（$(printf '%s\n' "$ACTUAL" | grep -c .)/$(printf '%s\n' "$ALLOWED" | grep -c .) 边）"

# 三条独立性红线（架构约束 §2，白名单之外加判，空壳期零报）：
#   风控独立于投资/交易：internal/risk 不 import trading|research|portfolio
#   账本独立于交易：internal/ledger 不 import trading
#   研究独立于执行：internal/research 不 import trading
RED=""
while IFS= read -r e; do
	src="${e%% -> *}"; dst="${e##* -> }"
	case "$src" in
		internal/risk*)
			case "$dst" in internal/trading*|internal/research*|internal/portfolio*) RED="$RED$e\n";; esac;;
		internal/ledger*)
			case "$dst" in internal/trading*) RED="$RED$e\n";; esac;;
		internal/research*)
			case "$dst" in internal/trading*) RED="$RED$e\n";; esac;;
	esac
done <<< "$ACTUAL"
if [ -n "$RED" ]; then
	echo "FAIL: 独立性红线违例（risk↛trading/research/portfolio；ledger/research↛trading）：" >&2
	printf '%b' "$RED" >&2
	exit 1
fi
