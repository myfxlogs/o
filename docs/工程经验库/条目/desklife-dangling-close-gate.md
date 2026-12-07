---
schema_version: 2
id: desklife-dangling-close-gate
title: 销票≠落地——dangling 交付拒销闸（O-62622 假闭环根修）
kind: pitfall
risk: high
status: verified
keywords: [desklife, 销票, dangling, 祖先链, patch等价, 票锚等价,
  内容等价, git cherry, merge-base, 假闭环, 交付物蒸发,
  ops_event_act, reopen, O-70330, O-62622, desklifebeat]
scope: [desklife销票闭环, ops_event据行契形, git祖先/patch/票锚/内容
  等价判面, 升件惧值面]
summary: 票生命周期终态=产物落 master 非事件行闭合——施工收口 sha
  在 git 在账但 dangling（四径皆否）时销票=假闭环，产物蒸发
  （O-62622 实证 292 行 digest 未落仓仍销案）；根修=销票闸
  （closed+dangling→复开拒销+假闭环升件惧值90）+在飞探（open 陈旧
  >24h→升件）+自愈径（merge-tree 判 cherry-pick 干净度）+非交付
  判词豁免（留种/误诊/判废销票本不主张 git 交付）
first_seen: 2026-12-07
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: doc
    ref: internal/portfolio/hunger/desklife_dangling.go
  - type: doc
    ref: internal/portfolio/hunger/desklife_danglegit.go
  - type: doc
    ref: migrations/fin_0352_dangling_gate.sql
  - type: ops_event
    ref: "O-70330/O-62622 假闭环实证#77131-77133+落地修复#77899"
---

## 实证（O-62622 假闭环）

施工收口 sha=4a6f3b61 在 git 在账（支已推远端）但 dangling 在 master
祖先链外——处置席销案 #77133 后 desk.closed=true，产物 292 行
digest 从未落仓。**commit dangling=会话蒸发**（私有记忆禁单存铁律
同构）。靠业主问「谁在飞」人肉暴露，无 probe 发现。

讽刺的对照：产物后经人工 cherry-pick 重提交 275f0bdcd 落仓——
原 sha 仍 dangling 但 `git cherry` 判 patch 等价上游=`-`。**落地
判不能只验祖先链**——「产物其实已落、换了 sha」会被误判成假闭环
（本票验收=全账零假阳性，62622 本席即反例）。

## 全账迭代实证（O-70330 落成面——13→0 三层假阳剥离）

首版双径（祖先∥patch）全账 dry-run 命中 13 张已闭票。逐案取证剥出
三层假阳根因，判据面最终四径：

1. **非交付判词豁免**（desklife_dangleclose.go）：销——首句判
   留种/误诊/判废/幻票重立/已被覆盖/零交回清零等=销票按裁定本
   不主张 git 交付落 master——检出免检（O-35179 判废支/O-25524
   留种/O-46775 幻票重立/O-7604x 清零批全账实证）。判词取末次
   销——note 首句（——/；/;/| 前段）。
2. **票锚等价**（deskTicketLanded——全账 9/9 实证主补径）：收口
   sha 的主流形=**合前支尖**——landq 重并/直部署落地件同票异 sha
   上 master，patch-id 因 rebase 上下文漂移失明、祖先判结构性
   不可达。判据=claim commit subject 票号（O-N∥工单#N 契形全谱）
   →`git log base --extended-regexp --grep` 候选→候选落面文件集
   （merge 取 first-parent 口径=全支净贡献）与 claim 净 diff
   （merge-base..sha 全支面）交叠 ≥0.6=同件落地。实证九案全中：
   O-27914→faf40b644、O-52777→fa03fea、O-38820→e0834e2d、
   O-52778→c3e5bace、O-59182→fb8ab6c1、O-28958→c5da498e、
   O-53498→32a605ea9（直部署）、O-52386→077dcd17、O-53394→
   3a78c87b（经 53413 票号）。共享计数器（kbgen maxLines）/
   生成索引（kbgen 索引.md）/退役文件（migrate_table.go 被
   O-41367 目录派生取代）的逐字节判全是假阴源——文件集判天然免疫。
3. **内容等价**（deskContentLanded——票锚失配的兜底面）：
   post-image blob ∈ master 史对象集 ∥ distinctive 行覆盖
   （git grep -E 空白容忍式+归一化全等——rebase/gofmt 对齐漂移
   容忍；A 档≥0.6 跳号改名面、M 档增删行≥0.9 严面、D 档缺席判）。

## 机理（O-70330 落成面）

`desklife_dangling*.go` 五件拆件（check-lines 300 棘轮），宿主拍
`tools/desklifebeat`（land_queue 每拍 fetch 保鲜 origin/master）：

1. **销票闸**：closed 票取最新含 sha 据行（据行谓词与
   ticketLandState 逐字同源）→非交付判词豁免→sha 集逐枚四径
   落地主判，全不在 master→`工单#N 复开`（seat=自我——落地件×
   处置矩阵只放行「工单#% 销——%」形）+`dangling_fakeclose`
   升件（惧值90）。拒销窗=末次 close act 72h 内才自动复开，
   旧账归升件交裁（防陈年票洪泛回桌）。
2. **在飞探**：open 票据 sha 不在 master 且据行>24h→
   `dangling_inflight` 升件（惧值55）——新鲜在飞=正常 landq
   管道窗不报不烧 git 判。
3. **自愈径**：检出时 `git merge-tree --write-tree --merge-base=
   <sha>^ <base> <sha>` 判 cherry-pick 干净度写进升件 note
   （62622 人工修复路径机械化——干净=外席一键修，有冲突=人工）。

判读纪律：**latest-claim 语义**——逐票只取最新含 sha 据行作主张
（旧尝试 dangling 不抵新主张落地）；sha 不在仓对象库=provable
dangling（land_queue 每拍 fetch 全 ref 面已覆）；tip 键 sha=
/支尖=/尖末=/尖= 优先、check-green- 戳兜底——防戳面旧 sha 充数
掩盖尖 dangling。

## 戒律

- **销票≠落地**：任何「票已闭」判读先问产物在不在 master——
  事件行闭合（act='close'）只是簿记态，终态=产物落仓。
- 落地判四径缺一不可：只 `is-ancestor` 会把 cherry-pick/rebase
  移位的已落产物误杀；只 patch 等价会被 rebase 上下文漂移盲；
  只内容行面会被共享计数器/生成索引/退役文件假阴——**收口 sha
  的常态=合前支尖，landq 重并后同票异 sha 上 master=主流形**，
  票锚文件集交叠是覆盖最广的判据。
- 销票判词先分「交付主张 vs 裁定不交付」——留种/误诊/判废类
  销票检出 dangling=结构性假阳性，须判词豁免前置。
- git 面缺席（o-core 容器）整扫秒回零回归——闸/probe 只在宿主
  拍生效，容器内嵌径不烧据面 SQL。
- 复开 act 写 seat=自我——sem_gate 矩阵（fin_0154）对
  seat×event×note_like 三要件 hard 闸，落地件×处置只放行销——形。
