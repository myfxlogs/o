---
schema_version: 2
id: direct-deploy-five-pits-20261207
kind: pitfall
risk: high
status: verified
keywords: [直部署, 五坑, 簿记行顶牛, merge冲突, pkill自杀, bootstrap漏跑, master尖龄, 免疫层]
scope: [scripts, docs, 工单规约, deploypipe, 施工会话]
immune_layer: [canon, runbook, 行为修正]   # O-70520 元教训落地——免疫层标注钦定字段：canon知→机制防呆→行为修正 递升，未达顶层须明写「未免疫会再犯」
summary: 2026-12-07 直部署一日五坑全谱——簿记行顶牛白烧验证窗/同文件冲突/ pkill -f 自杀/bootstrap 漏跑/SG 误构建；消费环②层=工程纪律§4.5 旁七步 runbook 钦定序，坑①③④免疫未完成态如实账
first_seen: 2026-12-07
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: ticket
    ref: O-70520
  - type: ticket
    ref: O-70490
  - type: ticket
    ref: O-70460
  - type: ticket
    ref: O-70500
  - type: doc
    ref: docs/工程纪律.md
---

## 事实/症状

2026-12-07 直部署一日五票连踩五坑（O-70490/70460/70500 当日实证）：

- **坑① master 簿记行顶牛**：merge 合点建成→check_all ~20min→push 时
  master 已被簿记行（自我席态势页 ~30min/拍）推进→非 ff 拒→重定基
  重跑全谱。概率账：验证窗 20min vs 簿记拍 30min——每票约 40-60%
  概率白烧一轮。
- **坑② 同票域并发冲突**：70460×70490 同改 pipewatch.py——裁决范式
  实证=语义归属新架构方向者胜（投影单源），旧方向件弃侧。
- **坑③ pkill -f 自杀（连踩两次）**：`pkill -f "X"` pattern 含在自身
  命令行→先杀自己。记账未免疫实证——二踩后入 canon。
- **坑④ bootstrap 漏跑**：worktree add 后直接 check_all→gen 件缺席
  即炸。属纪律执行漏洞非知识空白。
- **坑⑤ SG 误构建**：误在 SG 跑 deploy_at_sha 连撞三坑（go 不在
  PATH/ dist 快照缺/ load 压出 10+）——拓扑正本另条
  `deploy-topology-build-on-dev`。

## 根因

直部署链每步都有已知坑但无执行序钦定——「记账≠免疫」：ops_event
记账=知识存在，执行者不翻账=坑照踩。五坑里①③④只到 canon 层或以下
——免疫未完成态如实账。

## 处置（O-70520——消费环②层建置）

消费流程非消费记忆：散坑转写为「执行者必查位置的 runbook 步骤」——
`docs/工程纪律.md` §4.5 旁增「直部署 runbook」七步钦定序
（worktree→bootstrap 禁拆→merge 前查 master 尖龄<5min 立即合/>25min
等簿记拍顶完再合→冲突裁决=架构方向胜→check_all→push 从 /opt/o 且
pgrep 列 PID 再杀禁 pkill -f 直词→部署本地起 SG 永禁构建），每步
括注坑号回链本条目。

**免疫层标注约定（元教训入条——业主令「不光记下还须消费」）**：
真免疫三层递升=①canon 条目（知）→②脚本/闸防呆（机制）→③行为修正
（肌肉）。坑记录自此须带 `immune_layer:` frontmatter 标注；只到
第一层的条目须在正文明写「未免疫会再犯」。本谱五坑免疫态：
⑤=①②（拓扑纪律+SG 无工具链物理防呆）；②=①（裁决范式入 runbook
步骤④）；①=①+runbook 步骤③时序规避（机制层合并令牌被否——并发
密度未到预建过度，缓解以尖龄步骤承载，烧够证据再议）；③=①+③
（行为修正——pgrep 先列 PID 再杀入 runbook 步骤⑥）；④=①+③
（bootstrap 禁拆入 runbook 步骤②）。**坑①机制层未建=未免疫会再犯**
——簿记拍与验证窗时序未变前，非 ff 拒仍会烧验证窗，runbook 步骤③
时序规避只是概率缓解非根除；再烧两轮即够格立合并令牌票。

## 证据

- check: `docs/工程纪律.md` §4.5 直部署 runbook 节七步钦定序在案
- result: 坑谱→执行序转写完成，kb-pending 两物料转 canon 正式入库
- ref: O-70520；物料源=/opt/o-research/kb-pending/merge-deploy-pitfalls-20261207.md
  +deploy-topology-build-on-dev.md；案发链=O-70490/70460/70500 当日五坑

## 反证条件

- falsifies_when: runbook 七步执行后同类坑复发且非新形态——说明
  「流程纪律代偿」失效，机制层（合并令牌/防呆闸）立项证据+1；
  或簿记拍频/验证窗时长结构性变化使尖龄阈值（5min/25min）失准——
  阈值随拍距滚动校。

## 适用边界

直部署径（工程票 docs/管道/探测/脚本/监控/簿记面）专用；钱径面票
不走本 runbook 仍走 check_all 全谱+戳+merge 免疫链无快道。簿记拍
距/验证窗时长为 2026-12-07 实测值，结构变化时步骤③阈值须重钉。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a（豁免由：流程纪律坑非产线数据面——复发闸=runbook
  步骤本身+反证条件；簿记顶牛概率账属时序形态无单行 SQL 可巡检，
  gauges.tsv 新表属产线数据面增编超本票窄域）
