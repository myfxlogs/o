---
id: earn-sweep-single-destination-yield-blackhole
title: Earn 扫资单终点——备付金泊 1% 活期永不参评高收益面（分层缺口）
kind: pit
date: 2026-12-07
source: O-70470 业主令实证——$8356 USDT 泊活期 ~1%（83.6% 本金），系统自有 DCD 面 13–72% APR 在架
---

# Earn 停泊单终点收益黑洞

**坑形**：闲资停泊环（earn sweepIdle/funding 直购）只有**一个终点**
——Simple Earn 活期 ~1%。没有任何分层评估环节：tier0 保证金缓冲/
tier1 T+0 备付/tier2 收益层的语义在 lifecycle/晋级面不存在，扫资
判据只管「多少闲钱该泊」，不管「泊在哪个收益层」。结果=备付金
本金的 83.6% 长期趴 1%，而 venue 自有 DCD 双币赢面 13–72% APR
日采日评却与备付金绝缘——同额年差 $585–1000 的「白捡不捡」。

**诊断纪律**（O-70470 四假说法，值得复用）：动手前先逐个实证——
①结构缺口（本案实锤）；②阈闸过严/市道无货（**证伪**：评估臂活、
判词分布要看 canonical 库非镜像面——SG fin_opp_eval 受
`evalFreshArms` 谓词限，OKX 侧「零评估」是镜像假象非臂死）；
③口径缺位（实锤辅因）；④复位径误伤（证伪：让位判据 floor+cover+
intent exempt 工作正常，缺的是向上收益径非扫资过保）。
**附证**：venue `avail`/coins 读面只见未泊余额——泊资在
savings/earn 产品内，DCD notional 闸对泊资系统性「饿死」（实测
avail≈26.9 vs 泊资 $8356）。

**修法**：分层停泊模型落 earn 域——tier0=交易户保证金缓冲（既有
量扣截量零改）、tier1=活期备付保底（T+0 应战硬约束）、tier2=
收益层（DCD-P 锁 USDT 卖 put，锁仓≤30d、cap/clip 上限、单 uly
方向不叠、dist/apr 前置闸）。执行径**复用既有开仓全链**
（dcdexec.Open：quote→riskcap+Gate→摆渡→trade→order-status→
position 同事务）不自造下单码；`strategy_ref`=fin_strategy 伞行
（template_ref='earn_tier2' state='retired'——lifecycle 环天然
跳过；**复审驳回实证：哨兵 0=Gate.Check intent_incomplete 恒拒
+敞口 JOIN 隐身，身份键必须落真实体行**，详见
strategy-ref-sentinel-gate-incomplete 条目）；结算靠既有 venue
级对账拍自愈。

**推广**：凡「钱进一个产品就再也不出来参评」的停泊/归集环，必须
问一句——**超出保底的部分有没有向上迁移径**？收益面枚举再全，
资本不可达=能力为零。诊断先行四问（结构/阈闸/口径/复位）防照方
抓药改错层。
