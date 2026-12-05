---
schema_version: 2
id: orphan-dataset-no-freshness-census
kind: method
status: verified
keywords: [孤儿数据集, 鲜度普查, 表级监控, 组件级盲区, md_dcd_product, 双因分立, 自指防御]
scope: [采集面监控工单, 数据集断流取证, 新探针立项判据]
summary: 采集表无表级鲜度普查=孤儿数据集免疫缺位——组件级健康面（healthComps）只覆在册组件，表级孤儿（md_dcd_product 覆盖止于 11-10 死一个月零感知、md_funding 股票永续零星）永远不在判面；根修=注册表全量普扫+escLoop 同拍距普查细胞+数据鲜度/产单元心跳双层分因+自身心跳独立径防自指。
first_seen: 2026-12-04
last_verified: 2026-12-04
evidence_refs:
  - type: ticket
    source: 工单#O-60910（数据集鲜度普查——孤儿数据集免疫根修）
  - type: code
    source: cmd/core/dsfresh_registry.go + cmd/core/dsfresh_esc.go（注册表 56 表+普查细胞+双因分立+expectDecls 独立径）
  - type: incident
    source: md_dcd_product 覆盖止于 2026-11-10 一月余零感知（DCD call 候选面静默死亡）
---

## 判例

**组件级健康面 ≠ 表级覆盖**。`healthComps` 13 组件判态是「在册
组件死活」口径——组件活而其名下某表断流（或组件从未登记的表）
不在判面。孤儿数据集病型=「有人写、没人看鲜度」：写径活着、
下游消费静默饿死、无任何探针问过 max(ts)。

**双因分立才可处置**。数据断流只有两层因：产单元死（roster
心跳陈）vs 下游堵（心跳活数据停=方言/解析/写径坑）。合并报=唤知
会话每次都要重查一遍归因——分因载 fp+note 一次判清。心跳面缺
（席位未登记）与心跳不可考（席位缺/NULL 拍/读败）必须与单元死
分开——fail-safe 方向=宁可「分因不可得」不假死误升。

**普查细胞自身也是孤儿候选**。stuck_esc×77 前车=元探针自指环；
本细胞防御=量表心跳帧（gaugeDue fp 闸）+expectDecls 断供登记
走独立径监督——普查者的死活不由普查自己判。

## 方法（下次同型直用）

- **注册表种子=全量普扫非挑拣**：先 `CREATE TABLE` 全谱对名，
  再逐表裁 watch=true/false——watch=false 也要落册+note 钉边界
  （事件驱动/静态日历/他探已覆/本池不可见/禁表），覆盖率才有
  分母可对拍。
- **鲜度锚列选 recv_ts 优先于业务 ts**：结算/事件戳可未来化
  （md_funding ts=下次结算拍）或陈旧语义不一——recv_ts=落库时刻
  才是「链路活着」的地真。
- **TTL 按采集节奏×裕**：连续流=拍距×10、日频=26h、稀疏事件流
  不入 watch（时有时无=设计静默非断流）。
- **cmd/ 禁表名先查 lint**：D-0008-A 快照禁表（名单三件）在
  cmd/ 任何新增行引用即拒——注册表也不例外，边界注记用类名
  不点名。
