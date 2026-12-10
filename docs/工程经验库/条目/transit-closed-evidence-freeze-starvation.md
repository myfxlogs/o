---
id: transit-closed-evidence-freeze-starvation
title: transit venue凭据——closed intent 冻结证据互抢致 eligible 永久饿死
kind: pit
date: 2026-12-10
source: O-99997 生产实证（intent #31/#33/#35/#41 互抢链+bill 23348293/23354929/23365785 锁死）
---

# closed 证据冻结互抢饿死（O-99997 根修实证）

**坑形**：`settleTransitVenueEvidence` 的 locked 图把非 eligible
（closed/超龄/op 外）intent 的已存证据硬排除参竞——错配一旦被
closed intent 冻结即永久锁死。实证链：#31.dst 抓 #33 bill→#33 抢
#35/#41 bill→#35/#41 evidence 空集永不可重归因+math.Max 保旧
settled 不回冲=stuck 终态（资金未丢=归因链锁死）。

**判据**：
- 核销=代码级证据仲裁让渡（rightful-owner=bill.ts 窗∧精确额∧
  spec 匹配中 initiated_at 最新；让方各侧剩余证据和≥amt−tol
  覆盖闸；双边同事务重写+transit_reattr 审计）——禁裁定函直
  closed（留空证据↔非零 settled 病灶且不可机器审计）。
- settled↔evidence 回冲：settled=非凭据残量（conservation 等）
  +当前证据凭据和——空证据非结算事实，旧 math.Max 残迹不保。
- 部分额凭据归属歧义不仲裁（只仲裁 |bal_chg|≈amt 精确类）。
- 不预断因果窗：O-71140 已有 initiated+24h 窗且后续自愈——改窗
  须 fast-follow 另证。
