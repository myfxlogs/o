---
id: digest-positive-only-negative-state-blind
title: 自动消化链只认正面要件——tickets.db 负态/轮次序必须同拍核+不可逆步前三重复核
kind: pit
date: 2026-12-10
source: 工单O-100002（O-99995 aff59baa 实证——CTO 阻断落 ops_event 后 landpipe --digest 仍 spawn 同 sha，verify 中 Land 签 rejected 靠人工杀停）
---

# 自动消化链负态盲（O-100002）

`landpipe.sh --digest` 原判据=「ops_event 最新收口行 + 旧
`复审过 sha=` 祖先在案 + 支尖绑定 + 绿戳」——**全是正面要件**。
负面要件（tickets.db 当前票态=rejected/返工/非待审、收口后
rejected 转移无新一轮恢复链）完全不读。O-99995 实证：CTO 08:27:39
落阻断裁定，08:31:09 digest 仍 spawn aff59baa，08:31:39 Land 才签
rejected——幸人工杀在 verify 前，若拖过 push 即 rejected 码上 master。

## 修法形态（landpipe.sh 落地版）

权威面=`/opt/o-research/share/tickets.db`（seat_ticket 台账，
`O_LP_TDB` 可覆写）：待消化态=`closed|reviewing`，其余全拒；
库缺席/sqlite3 缺/查询败/无票行=fail-closed 禁默认放行。

四层闸：

1. **digest 拍级可达闸**——lp_tdb_ok 败=本拍让位（负闸全盲不消化）。
2. **扫描期预检⓪**——state 非 closed|reviewing 跳过不烧 spawn 预算；
   轮次序=收口行 epoch 后存在 rejected 转移且无其后
   closed|reviewing|landed|deployed 恢复链→旧复审过不得消化本 sha
   （新一轮收口自带新 cid/ets+恢复转移双保险，不永久黑名单）。
3. **bind 后 ticketgate 步**——手动径早死不建树不烧验证。
4. **push 前 + deploy 前权威复核**——verify/resync/push 窗口内票态
   可再转负（竞态案）；push 前负闸=零推送零簿记，deploy 前负闸=
   merged 码面留人工裁决不外溢。

## 判据沉淀

- **自动消化/自动续链类机制，正面要件（谁批准了）与负面要件
  （谁否决了/现在什么态）必须同拍核**——只查「有绿戳+复审过」
  等于默认「没有人反对」，竞态窗口里反对者签名总比消化链慢。
- **不可逆/外溢步前必复核权威态**——bind 时态≠push 时态，
  复核点要贴着不可逆步（push 前、deploy 前各一闸），不是只在
  入口查一次。
- **台账不可达=fail-closed**——负闸依赖的权威面读不出时，
  「查不到反对」不等于「没有反对」。
- ops_event 阻断裁定（CTO 三件套）是叙述面非机读负闸——
  tickets.db transitions 才是状态机权威；两者时滞正是竞态缝。
