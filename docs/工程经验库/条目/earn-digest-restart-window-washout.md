---
schema_version: 2
id: earn-digest-restart-window-washout
title: earn digest 内存窗跨重启蒸发——聚合窗须持久化防高频重启洗证据链
kind: pitfall
risk: medium
status: verified
keywords: [earn, digest, econWin, checkpoint, 重启恢复, census, 功能活性]
scope: [internal/earn/digest.go, internal/earn/digest_checkpoint.go, internal/earn/worker.go]
source: 工单O-70990（孤儿支 fix/batch-81044-81410-78593@cd435faf8 净补丁回收；原工单#81410）
---

## 事实/症状

`econWin` 聚合窗纯内存（dgMu 保护）——进程重启窗归零：
beats/moves/attempts/skips 全失。合法高频重启（部署/崩溃自愈/
滚动升级）下 digest 行长期缺席或窗界反复重置→census func
判据消费面把「窗在重建」误读为「功能证据链断=starved 假死」。

## 根因或策略解释

窗状态是机制态不是事实账——设计初衷只落 ≥1h 聚合行防噪，
未考虑重启语义：窗界（start）与计数同灭，恢复无从谈起。
rej 差分原在 flush 时一次性算——崩溃在窗内=差分原料随进程死。

## 处置

`fin_econ_digest_state` 单行 UPSERT 检查点（organ,ticket 主键，
fin 域——机制态非事实账，surface_lifecycle 登记 accumulates=false）：

- `dgFoldRejLocked`：rej 快照差分**随拍折叠**入窗（dgBeat/
  dgFlush 两入口）——崩溃只丢 ≤30s 折叠粒度非整窗；rejBase
  每拍更新防重折。
- `dgCheckpoint`：dgBeat 每 ≥30s + dgFlush 尾各一 UPSERT——
  写频钉死有界，锁外执行（dgMu 内只快照），写败仅 log 不 panic
  （增强件非判据）。
- `dgRestore`：Run 启动读回窗（beats/moves/attempts/skips/
  idle/fund/thr/start 全量；rejBase=新进程快照——重启后差分
  不双计）；`dgBootFlush=!restore`——无 checkpoint 首启首拍
  冲刷产新鲜行防 census 判陈；恢复成功窗 start 保留原值，
  已到期窗首拍即 due 冲刷=重启前积存量如期落行。
- `defer dgFlush`：优雅退出冲刷部分窗——重启链路窗不丢。

## 证据

- check: TestDigestCheckpointRestore（落库→新 Worker 恢复
  start/beats/skips/attempts→冲刷行 verdict=action_fail window≥2500s）；
  TestDigestPartialWindowFlush（<1h 窗优雅冲刷产行）；
  TestDigestCheckpointAbsentAndNilPool（无行 restore=false+nil pool
  双径不 panic）。
- ref: fix/o70990-digestcp；迁移 fin_0382（mig_alloc 取号——
  孤儿 fin_0372 撞号规约重取，depends_on 改指 fin_0254 实依赖）。

## 反证条件

- check: 若 digest 窗被设计为「仅当前进程生命周期语义」（重启
  即新窗为正确语义），本持久化反而掩盖重启事实——现行 census
  判据消费面按跨重启连续窗解读，语义以件③契约为准。
- falsifies_when: census/func 判据改为按进程代际（boot id）分窗。

## 适用边界

- 仅 earn digest 一器官一窗；他经济器官接入同构时复用
  fin_econ_digest_state（organ,ticket 复合主键已留位）。
- checkpoint 是判据增强件非钱径——写败让位不阻 sweep 主径。
