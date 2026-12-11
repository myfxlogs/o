---
id: recon-component-row-presence-is-open-diff
title: fin_recon_component 行在=差未出阈——行集即未闭合键集，零行=闭合
kind: canon
date: 2026-12-11
source: O-100022（official strike 前置闸机读化——②负残闭合双证据判据）
---

# recon_component 行存在性语义（O-100022 闸判据锚）

**事实**：`fin_recon_component`（fin_0345）**只在 recon 判 over
（差>容差+豁免）时落行**——`alertLedgerDiff` 函数首行 `if !over
{return}` 先于 `writeReconComponent`。故表非全键矩阵：

- 行在+ts 新鲜（recon 对 over 键 ~15s/拍续写）=该键**当前未闭合**；
- 行止>静默窗=该键已出阈（调零径 recon_adjust / 豁免径
  fin_known_residual 吸收后 over=false 不再落行）；
- 无行=该键当前无超阈差（**不是**「没对账」——over 键必有行）。

**判据形**：闭合检查=窗内（30min）artifact 币种行集为空 ∧
签键行在案。**禁**读行内 diff 数值判零——行内数值是落行时点快照，
判据在「行还在不在写」不在「数值多大」。

**双证据闸**（O-100022 钦定）：机读面（recon 行集清零）∧签键面
（ops_event seat=COS note 含 `cos_final` 标记，7d 滚动窗）——
调零径走机读面、豁免文档径走签键面，缺一即挂 official。
「记得挂」型断尾根修：闸在 scheduler 拍件内每 15min 重估，
闭合证据齐=自动放行零人工。

**边界诚实**：recon 停摆>窗时 over 键行止→机读面假闭合——
签键面（cos_final 7d 有期）+升件在案兜底；币集覆写键
`perfnav.strike_gate.ccys`（owner 域）收窄闸面防误伤。
