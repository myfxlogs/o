---
schema_version: 2
id: deploy-topology-build-on-dev
kind: invariant
risk: high
status: verified
keywords: [部署拓扑, SG, deploy_at_sha, 构建归属, OCI, dev机, 工具链]
scope: [deploy, scripts, SG, OCI, dev机]
immune_layer: [canon, 物理防呆]   # O-70520 标注——SG 无工具链本身即物理防呆层（机制层内禀），叠加 canon 知层；误构建已难再踩
summary: 构建全归 dev 机、SG 纯 OCI 运行时禁构建——deploy_at_sha 是构建侧脚本（worktree+bootstrap+镜像产出）归 dev，SG 侧只是镜像接收+oci 运行+同步树（无 .git 非仓库）；2026-12-07 误在 SG 跑连撞三坑实证
first_seen: 2026-12-07
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: ticket
    ref: O-70520
  - type: ticket
    ref: O-70490
  - type: ops_event
    ref: "#79709"
---

## 事实/症状

2026-12-07 O-70490 直部署实坑：误在 SG（部署目标机）跑
`deploy_at_sha`，连撞三坑——go 不在 PATH（SG 本无工具链）/
dist 快照缺（bootstrap 快照源在 dev 主树）/ load 压出 10+
（SG 物理资源受限）。业主当场纠正：部署形态钦定=dev 构建镜像
→送 SG OCI 运行，SG 永不承载构建。

## 根因

把「部署」误读为「在部署目标机上执行构建」——`deploy_at_sha`
是构建侧脚本（worktree+bootstrap+镜像产出），归属 dev 机；
SG 侧只是 OCI 运行时+同步树。修法候选=SG 装工具链补齐环境；
被否——逆拓扑而行，SG 资源受限装构建链是浪费且扩攻击面。

## 处置

拓扑纪律入 canon+runbook 步骤⑦钉死（`docs/工程纪律.md` §4.5
直部署 runbook）：「部署本地起——SG 永禁构建」。deploy_at_sha
只在 dev 机跑；SG 侧动作=镜像接收+oci 运行+同步树拉取。
物理防呆层=SG 无 go 无 dist 工具链本身——即便纪律失守构建
也起不来（load/缺件三连实证即此防呆在工作）。

## 证据

- check: O-70490 直部署当日 SG 侧三坑实录（go 缺席/dist 缺/
  load 压出）；业主当场纠正令在案
- result: 拓扑纪律转 canon+runbook 步骤⑦；物料源
  /opt/o-research/kb-pending/deploy-topology-build-on-dev.md
- ref: O-70520；ops_event #79709 同旨；O-70490 案发票

## 反证条件

- falsifies_when: SG 被赋予构建职责的合法新拓扑（如分布式构建
  架构裁定）——届时本条目转 disputed 重估；或 SG 实际已具备
  工具链且承载构建无事故——物理防呆层失效须复核。

## 适用边界

O 部署拓扑专用（dev=构建/SG=运行时两机分工）；他 venue/他仓
拓扑不类推。deploy_at_sha 归属以 scripts/deploy_oci.sh
（OCI 二进制面）谱系正本 deploy/deploy-faces.tsv 为准。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a（豁免由：拓扑纪律件非产线数据面——复发闸=
  物理防呆（SG 无工具链构建即败）+runbook 步骤⑦；巡检无单行
  SQL 可钉，gauge 属产线数据面增编超本票窄域）
