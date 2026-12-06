---
id: dcd-cashleg-wrong-account-doublecount
title: DCD 现金腿错落 dcd 户+bill 侧同笔双计——账户级对账假差源
kind: pit
date: 2026-12-07
source: 工单#68901（升件#68889 复火实证：ledger_diff_okx_BTC≈0.02BTC 反复）
---

# DCD 现金腿归户语义错（fin_cashflow account_id 层）

**坑形**：OKX 双币赢（DCD）申购扣款/结算回款现金腿被簿记进
`okx:dcd`/`okx:earn` 户，而 venue 真实现金落账在资金来源/回款户
`okx:funding`；同时 `/asset/bills` type160-163 产品腿又产
`acct_transfer` 现金行——**同一笔现金移动双计**。后果链：
funding 户台账缺申购扣款→历史 deposit 在 funding 侧重显→
账户级 recon `ledger_diff_okx_BTC`≈0.02BTC 反复升件（#68889
复火实证），且 `okx:dcd` 户现金净额≠0 与「dcd 户只持锁仓基线」
语义冲突。

**判别**：账户级 recon 差值≈某笔已知结构性产品本金量级、且
venue 三分量（funding/dcd/trading）拆开后单组件对平——先查
现金腿 `account_id` 归户与 bill→cashflow 双产线，不是余额真差。

**修法**（fin_0347 先例）：①写径显式 `account_id='okx:funding'`
（触发器 CASE 兜底同语义——dcd_out/dcd_in→funding）；②bill
侧 type160-163 退役入账面改源行留档（`dcdBillTypes`），现金腿
唯一产生径=订单凭据配对；③史账错户腿 append-only 插反向
acct_transfer 配对退役（指纹闸+NOT EXISTS 幂等）——禁
recon_adjust/豁免裸冲销（业主裁「须给正确的账」）。

**推广**：结构性产品（DCD/理财/锁仓）的「锁仓资产分量」与
「现金移动分量」必须分属不同账户语义——锁仓归产品户（intent
域基线），现金归真实收付户；凡 venue bill 面与订单凭据面都可能
产现金行的域，先证唯一产生径再放行，双产线=双计必发。
