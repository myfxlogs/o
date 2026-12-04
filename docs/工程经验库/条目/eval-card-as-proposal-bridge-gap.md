---
schema_version: 2
id: eval-card-as-proposal-bridge-gap
kind: pitfall
risk: high
status: observed
keywords: [fin_opp_eval, 投影谓词, fin_proposal, proposal_path, binance_exec_direct, OCI, SG, 镜像, 两池架构, 单池桩测, O-52778, O-50205]
scope: [internal/projector, internal/research, cmd/core, md正本/SG镜像双池, 评估卡直消费链]
mech: [mech#双源脱链]
summary: 「评估卡即提案载体」类不走 fin_proposal 的直消费设计，必须同步核投影谓词——md 正本/SG 镜像两池下投影臂只认提案引用/在册策略键，直消费卡结构性永不到消费池，单池桩测全绿链却从未通过
first_seen: 2026-12-01
last_verified: 2026-12-01
skills: []
evidence_refs:
  - type: doc
    ref: internal/projector/mirror.go
  - type: doc
    ref: internal/research/dcd/eval_persist.go
  - type: doc
    ref: cmd/core/binance_dci_exec.go
  - type: doc
    ref: /opt/o-research/prompts/O-52778-binance-dci-card-bridge.md
---

## 事实/症状

O-50205 设计「币安 DCI 评估卡即提案载体」：研究臂把 proposed 卡写在
OCI md 池 fin_opp_eval（evidence.proposal_path='binance_exec_direct'，
不起 fin_proposal——bnd-dci- inst 形过 legset 构型闸=提案死信），SG 的
binance_dci_exec 执行件直读 SG 池同名表消费。上线起执行件零卡可执：

- OCI md 池近 12h：dcd_put|proposed|venue=binance 1535 行在产；
- SG 池近 3 日 template∈(dcd_call,dcd_put) 评估行 0；SG o-core 日志
  零 `[binance-dci-exec]` 行（无卡=无日志，静默断链无告警）；
- 根因=投影臂谓词 qEvalFresh 只认两臂：fin_proposal.eval_id 引用行
  ∪在册策略自然键行——执行卡两者皆无，结构性永不投影。

单池桩测全绿（研究臂写卡测/执行件消费测各自闭环），跨池链从未通过——
「评估卡即提案」把提案语义从 fin_proposal 挪进了 fin_opp_eval 行内，
但投影谓词仍按旧语义（提案引用=可见性充要条件）过滤。

## 根因或策略解释

两池架构下「哪些行应在消费池可见」是显式谓词面，不是数据本身的属性。
凡新增「不走 fin_proposal 的消费径」（评估卡直消费/旁路载体/信号行
直读），必须同步核投影谓词是否有对应臂——谓词是白名单语义，新增
生产者不登记=结构性失明，且失明形态是「零行零日志」静默断链，
比报错更难发现。验收只做单池桩测（写侧绿+读侧绿）时，跨池缝天然
不在测试面内。

## 处置

- 投影谓词补臂（O-52778）：qEvalFresh 增 A 臂（proposed∧
  proposal_path='binance_exec_direct'=执行卡本体）+B 臂（同自然键
  近 7 日内存在 exec_direct 版本行=卡转拒后 SG 单行镜像同步翻拒，
  陈旧 proposed 不得残留喂执行件）；谓词抽 evalFreshArms 单源，
  增量镜像（projectEvals）与对账补漏（repairForwardGap）共吃禁抄
  第二份。
- 授权范围钉回业主裁：exec_templates owner 键（缺省 ["dcd_call"]）
  双消费面同判定（persistEval 路由标记+执行件取卡/执行前双验）。
- 验收含跨池端到端例：projector 桩测种 exec_direct 卡→断言 SG 侧
  出现且转拒版覆写（TestEvalBinanceExecCardBridge）。

## 证据

- check: `go test ./internal/projector/ -run TestEvalBinanceExecCardBridge`
- result: PASS（旧码下 a 不出现=红锚——exec_direct 卡/转拒覆写/
  无关卡零投影三断言全过）
- ref: 工单 O-52778（/opt/o-research/prompts/O-52778-binance-dci-card-bridge.md）；
  ops_event#52778（业主令原行）；ops_event#51029（处置裁定）

## 反证条件

- check: 若投影谓词改为「全量镜像 fin_opp_eval」或消费件改读 md 正本
  直连 → 本条目投影臂根修失效（但全量镜像被 ban——SG 评估表是多方
  读面，灌无消费者行=下游误读源；直连破坏写权矩阵）。
- falsifies_when: 出现第二例「不走 fin_proposal 的消费径」且投影谓词
  无对应臂仍全链绿——则「谓词=白名单须登记」判词有漏。

## 适用边界

- 只覆盖「评估卡即提案载体」类直消费设计的投影缝；fin_proposal 引用
  链/在册策略键链本就有臂，不在本条。
- B 臂 7 日血缘窗是有界取舍：exec_direct 版本行龄>7d 后转拒的卡，
  增量/对账径结构性漏翻（与指纹闸 ts 冻结叠加=鲜度饿死面，见
  O-52778 收口如实报）。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a（豁免由：复发闸已钉在桩测侧——projector
  TestEvalBinanceExecCardBridge 随 check_all 定向谱跑，投影谓词
  回退/臂丢失即红；gauge 面=SG fin_opp_eval 行数对账属值守部署后
  复核项非产线新表，超本返修票面窄域另立）
