---
schema_version: 2
id: eval-activity-liveness-must-read-pulse-not-mirror-rows
kind: pitfall
risk: high
status: verified
keywords: [md_eval_pulse, fin_opp_eval, evalFreshArms, 指纹闸, SameFingerprint, depblind, 观测盲, 消费者活性, 镜像谓词, xvenue-carry]
scope: [依赖对探针, eval 活性判据, fin_opp_eval 消费面, 谓词镜像]
summary: SG fin_opp_eval 是 evalFreshArms 四臂谓词镜像（提案引用/在册策略/binance_exec_direct）非全量账——rejected-only 族结构性恒零；evalgate 指纹闸下判词未迁不产新版。凡以「fin_opp_eval SG 行数」作 eval 消费活性判据的探针都会对活跃消费者误报观测盲。canon 判式（fin_0148 T-0485 已钦定）：eval 活性判据唯一新鲜度源=md_eval_pulse.last_eval_ts（+fin_0308 last_scan_ts 臂扫描心跳）——depblind depCounts 是漏网消费面，O-99740 补脉搏臂根修。
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: task
    ref: O-99740（esc:100371 signal:depth5→xvenue-carry 观测盲——产者行=11 消费者行=0；xvenue-carry OCI 正本 2.8万行/7d 活跃、SG 镜像恒零、md_eval_pulse 在册实证）
  - type: migration
    ref: fin_0148_eval_pulse.sql（T-0485——「fin_opp_eval 镜像行数不再作 eval 活性判据」canon 原文）
  - type: code
    ref: internal/projector/mirror.go evalFreshArms（SG 可见谓词四臂单源）
  - type: code
    ref: internal/research/evalgate/evalgate.go SameFingerprint（指纹未迁跳 INSERT 复用行 id）
---

## 病灶形状

三层各自正确、合成即假盲：

1. **写侧**：research 臂评估→fin_opp_eval 落 OCI md 正本（xvenue-carry 全 rejected 判词，7d 28,646 行）→evalgate SameFingerprint 指纹闸（verdict+net_apr 未迁跳 INSERT）。
2. **桥侧**：projector qEvalFresh 谓词臂=fin_proposal 引用∪在册策略自然键∪binance_exec_direct——rejected-only 无提案无策略族**结构性永不到 SG**（uEval 自然键单行 upsert，非版本史镜像）。
3. **测侧**：depblind depCounts signal 族 consN=`fin_opp_eval SG count(7d)`=0 → 产者活（depth5=11/xvenue_spread=3/mt5_swap=228/carry_diff=3）而消费者零视野 → 观测盲升件 esc:100371 同窗四对齐发。

讽刺点：exec.xvenue_open=true 已于 12-07 翻转→O-99620 动态前提豁免正确失效→探针「该报」——但报的对象是观测域错位非真失明（T-0485 同型病灶第三次复发：族沉默探针/eval_zero 量表已改读脉搏，depblind 枚举面漏网）。

## 判式

- **凡「eval 消费活性」判据**：读 `md_eval_pulse`（last_eval_ts=md 正本 eval max(ts) 活性唯一新鲜度源；last_scan_ts=臂扫描心跳——指纹闸插入冻结臂照活，GREATEST 双戳并取）。**禁**读 SG fin_opp_eval 镜像行数作活性判据——谓词城外的活跃族恒零。
- **consN=-2 哨兵约定**（depcount.go）：脉搏窗内新鲜=消费在册——非行数非缺席（-1），盲判 `consN==0` 不触；留账行/升件注字面不渲染哨兵。
- **活性无实证不虚构豁免**：脉搏缺席∧陈旧=照判盲——探针只报不修语义不动。
- **排查顺序锚**（本案实证链）：ops_event 升件→depCounts 两侧行数→md_eval_pulse 活性→OCI md 正本 fin_opp_eval count→evalFreshArms 谓词臂——三层各验一遍再归因，勿在单侧下结论。
