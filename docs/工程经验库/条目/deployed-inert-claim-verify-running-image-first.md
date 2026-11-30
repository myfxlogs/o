---
schema_version: 2
id: deployed-inert-claim-verify-running-image-first
kind: pitfall
risk: medium
status: verified
keywords: [部署核验, image tag, StartedAt, merge parent, 在产不生效, O-49338, docker inspect, 误诊]
scope: [部署管道, 生产取证, 工单诊断]
summary: 「已部署但不生效」断言第一步=核运行中容器 image tag+
  StartedAt+merge 祖先链——spec 记的部署 sha 可能是 merge 父提交
  非镜像实跑件；O-49338 实证 spec 前提过期（镜像 01:54:41Z 才含
  修复，首拍即产腿），照单查码面早退=纯浪费。
date: 2026-11-30
source: 工单O-49338（O-49025 桶镜像「部署后零腿」误诊案——spec 前提过期实证）
---

# 「在产不生效」诊断第一步=核运行中镜像，不是核 merge/部署记录

**坑形**：工单 spec 断言「X 已合并且在产（部署 sha≈HH:MM），但功能零产
出」——施工接手若照单全收去查代码早退点，会把**部署时滞/sha 张冠李戴**
误诊成码面 bug。O-49338 实证：spec 称 O-49025 镜像「部署
00ec611c3444≈01:09Z 告警仍发」——实查 `00ec611c3` 是 merge commit
`8f57deb83` 的**第一父（合前主线）**，非部署件；真正在跑的容器
`o-core` image=`o-core:711b0228bddb` StartedAt=**01:54:41Z**
（`git merge-base --is-ancestor c24825691 711b0228b`=真），
镜像腿 5 秒后 01:54:46Z 即产——**零早退点命中，纯部署时滞**。

**判据链（「在产」三证缺一不可）**：
1. `docker inspect <ctr> --format '{{.Config.Image}} {{.State.StartedAt}}'`
   ——image tag 内嵌 commit sha=真部署锚；StartedAt=代码生效时刻
   （重启前跑的还是旧镜像，merge 在库≠在产）。
2. `git merge-base --is-ancestor <修复sha> <image-sha>` ——image sha
   真包含修复提交（防 tag 与内容漂移）。
3. 部署记录里的 sha 须对拍 image tag——land_queue/deploy_watch 行
   记的可能是 merge commit 或其父，不等于容器实际拉起的镜像。

**实证后果**：O-49338 若按 spec 诊断径会去查 mirrorBucketTransfers
三处早退——实际三处全过、首拍即中。真因=spec 观察窗（01:09-01:38Z）
早于真部署（01:54:41Z）约 45 分钟；告警 01:38:32Z 发自**旧二进制**，
非镜像失效。

**对照**：反向同样成立——「已部署」也要核：容器 StartedAt 早于 merge
时刻=旧码在跑，spec 断言的「在产」是假的。
