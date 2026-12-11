---
schema_version: 2
id: deployed-not-running-behavioral-verify-gap
kind: pitfall
risk: high
status: verified
keywords: [deployed-but-dark, 部署验收深度, 行为验证, 容器活功能死, 零产, 拓扑错配, 执行位, O-100006, O-100009, deployed不等于running]
scope: [部署管道, 终检, unit_registry, 生产取证]
summary: deploy 闸验的是「镜像换代+容器 healthy」不是「功能真在产」—— deployed≠running 一晚三例（裁定机执行位 644 暗死/票态负闸虚设/O-100006 拓扑错配零产）；任何 deployed 终检必须带行为证据（首拍产出/首火留链/功能探针读数），无行为证据不终检。
first_seen: 2026-12-10
last_verified: 2026-12-10
evidence_refs:
  - type: ops_event
    ref: "103974"
  - type: ops_event
    ref: "103867"
---

# deployed≠running：部署验收必须到行为层，容器 healthy 只是入场券

**坑形**：部署链的「成功」语义止于容器活着——image 换代、healthy 绿、
StartedAt 新。但功能可能从未运行过一次：文件无执行位、拓扑错配订不上
数据面、触发器路由死信。**容器是壳，功能是魂**；壳活魂死的件在账面上
全部显示「deployed」，且可以暗死数日无人知。

**一晚三例（2026-12-10 实证簇）**：
1. **裁定机执行位**：`dispatch_verdict.sh` 以 100644 部署——machine dark
   自部署起，econ lesson 积压 22 件/最老 73.5h 无人知；chmod 救急后
   首火即清账。容器/部署链全程「正常」。
2. **票态负闸虚设**：拦 deploy 步拦不住 master 合并即激活的物理事实——
   闸以为自己有保护价值，实际承重墙是 verify-auto-grade（见 cos 校正链）。
3. **O-100006 拓扑错配**：SG 瘦件无 ctv 读件不订 books5——deployed 零产，
   T1 cohort 空册连锁。部署验收全绿，功能从未活过。

**判据（终检纪律）**：
- 「deployed」三证（image 祖先/StartedAt/healthy）只是**入场券**——
  终检还必须带**行为证据**：首拍产出、首火 ops_event 留链、功能探针
  读数、真实数据落账，四择一适配该件；
- 无行为证据不终检（CTO 对 T0/T1 暂扣 cto_final=COS 对 O-100005 附
  行为回填条件——同规两席互证）；
- 行为证据可以是「负等待」：功能本身低频（如 6h hunger 拍）则终检
  注明条件+挂守望，禁把「未到拍」当「已验证」。

**对照既有**：`deployed-inert-claim-verify-running-image-first` 管
「在产不生效」断言的诊断第一步（核镜像防误诊）；本条管**验收侧**——
部署链验收深度的结构性缺口。一诊一验，互为补集。

**修法向**：部署验收面加行为探针层（功能心跳/首火留链硬闸）；
unit_registry+unit_watch 差分是 unit 层雏形（O-100009 fin_0397 先例）；
会话层/功能层行为账归 O-100012 后继面。
