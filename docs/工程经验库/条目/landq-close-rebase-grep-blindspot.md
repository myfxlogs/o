---
schema_version: 2
id: landq-close-rebase-grep-blindspot
title: landq结案rebase盲区——sha祖先判物理闭不了，票号考古第二判径（O-70460）
kind: pitfall
risk: medium
status: verified
keywords: [land_queue, landed_closed, 结案祖先判, O-70390, rebase,
  换sha, 票号考古, git log --grep, origin/master, pipewatch,
  landed_sha_ancestor, 未配对滞留, landq_starved, O-70460,
  O-60940, O-70280, O-70310]
scope: [land_queue结案判径, git祖先/票号grep判面, landq rebase
  落地契形, 支名票号提取]
summary: O-70390 landed_closed 祖先判封「交付sha字面在master」
  类，但 landq rebase/手工 ff 落地令交付行 sha 永不入 master
  （原 sha 换新 sha 上 master）=祖先判物理闭不了——pipe尸行
  60940/70280挂起（70310对照组交付行载落地后sha祖先判自闭）；
  根修=祖先判不证即落后fallback票号考古 git log
  --extended-regexp --grep='O-<tid>([^0-9]|$)' origin/master
  命中即结案（票号入commit-msg=落地链钦定形），词边界防邻号
  误中/exec败fail-closed/返修护栏照旧；pipewatch
  landed_sha_ancestor 同判据延展同补（屏显未配对账同源盲），
  deploypipe 绑定sha祖先判留界——cleanup_branch 删支毁灭性
  后果面无返修护栏等价闸，票号径须另设新推守卫另案
first_seen: 2026-12-07
---

# 结案祖先判盲区——rebase换sha令交付sha永不入master，fallback=origin/master票号grep

**病灶**：O-70390 给 `landed_closed()`（scripts/land_queue.sh）
补了结案祖先判——支名提票号tid→票面最新交付行（落成簿记∪
完工/候审/施工收口回执）提 `尖=|尖末=|sha=|merge=` 40hex 集，
任一系 origin/master 祖先=已落地跳支（配对要件纠察让位祖先
实证）。但 **rebase/手工 ff 落地**时交付行载的 sha 是合前支尖/
收口 sha——rebase 换 sha 后新 sha 上 master，原 sha **永不入
master**，祖先判物理闭不了。实证=pipe 尸行三案（2026-12-07
spec 取证）：

- O-60940：内容在 master（e95ea7573 载票号），收口 sha=90ea74d8
  `merge-base --is-ancestor` 实证非祖先；
- O-70280：同形（5bdc43ef3 在 master，f57220ae 非祖先）；
- O-70310 对照组：候审回执行载落地后 sha=cbc6eba91 字面在
  master——祖先判自闭（「下一 beat 自消」spec 判词实证成立）。

尸行后果链：结案判返 1→支留候选→复审要件对旧支名/旧 sha 永
失明→落地拒+滞留+starve 假阳性连环（70390 修的就是这族，
rebase 面是其残余盲区）。

**根修（三面同判据族——O-70390 延展先例照走）**：

1. `scripts/land_queue.sh landed_closed()`：sha 祖先判不证即落
   （含无 sha 指纹面——票号词不依 sha 在场）→fallback 票号考古
   `git log --extended-regexp --format=%H -1 --grep="O-${tid}([^0-9]|\$)"
   origin/master` 命中=内容实落同效。判面=origin/master 真态
   （每拍 `git fetch --prune` 保鲜）；词边界防 O-7035 撞
   O-70350（**git log --grep 默认 BRE 不认 (|) 组——须显式
   --extended-regexp**）；exec 败/零命中=fail-closed。返修护栏
   （支尖 committerdate≤交付行 ts）与 tip 解析照旧。
2. `tools/pipewatch/pipewatch.py landed_sha_ancestor()`：同判据
   Python 镜像——sha 循环不证后同走票号 grep（单引号包裹 ERE
   形，tid 已 `\d+` 全数字无注入面），命中后照走 tip/cts 返修
   护栏才返 True——屏显「落地拒未配对×N」账对 rebase 落地票
   同源失明根修（spec 实证锚「屏显复审过20h56m」即出自此帧）。
3. **deploypipe.sh 绑定 sha 祖先判留界不动**：其判据守的是
   `cleanup_branch`（删远端+本地支+worktree 毁灭性后果）——
   票号 grep 无 landed_closed 式返修护栏（支尖新于交付行不结
   案）等价闸，同票多支续建形（fix/N-part2 未并、part1 已落
   票号在 master）会误删在飞支。票号径进毁灭性面须先补「绑定
   行 ts vs 支尖 committerdate」新推守卫——另案立项，本件不
   夹带。

**机理判读**：票号入 commit-msg=落地链钦定形（landpipe merge
件 subject、施工收口行、部署件全载 `O-N`——70330/70340/70360/
70410 全遵此形）——master log 票号词命中=该票工作已落仓，sha
换不换形无关。同族对照：O-70330 dangling 闸 `deskTicketLanded`
用「候选→文件集交叠≥0.6」重判据防假闭环（判「产物蒸发否」）；
本径用票号词轻判据（判「已交付票支尸不尸」）——语境不同：此处
支名 tid 已钉死票号、交付行已证交付在案、候选支已证未并，
票号命中即足结案。

**验收**：`land_queue_test.sh` 案⑦-⑨——⑦rebase 落地模型
（支尖 sha 非祖先+master commit 载 O-99008）→跳支结案 say 载
「祖先∥票号考古命中」零落地拒零滞留；⑧票号不在 master→照拒
（真未落地不误销）；⑨邻号边界（master 载 O-99010、支票号
9901）→词边界不撞照拒。全桩 159ok/0fail；pipewatch
step/reconcile 测零回归（landed_sha_ancestor 无专属桩——同
改前惯例，判据本体由 landq 桩面实证）。真仓实证：
`--grep='O-60940|70280|70310'` 各命中落地 commit、
`O-9901` 零命中=词边界实证。

**勘误注记**：spec 修法向写「desklifebeat祖先拍」——实测
pipe 尸行是 landq 支候选非 desk 票，承载祖先判的函数=
`landed_closed()`（O-70390 件，land_queue.sh 本体每拍候选环
首判，先于一切要件闸）；desklifebeat 桩的 ticketLandState
祖先判是 desk 票销径另一系统（且其收据谓词以行 id 配
O-号——O 代 O号≠行id 下本就够不着新代票，属另一族盲区
另案）。「desklifebeat祖先拍」按语境解作 landq 拍内祖先判。
