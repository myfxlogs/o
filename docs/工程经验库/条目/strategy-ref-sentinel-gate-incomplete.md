---
id: strategy-ref-sentinel-gate-incomplete
title: 身份键哨兵/幻影值——闸契约 intent_incomplete 恒拒+账表 JOIN 隐身双伤
kind: pit
date: 2026-12-07
source: O-70470 复审驳回#80033——tier2 开仓缝 StrategyRef=0 哨兵设计生产恒拒实证
---

# 策略身份键哨兵值的双伤坑

**坑形**：给绕开 lifecycle 的钱径件配 `strategy_ref` 时，用
`0`/哨兵值「显式隔离」看似干净，实则双伤：

1. **闸契约硬拒**——`risk.Gate.Check` 明文
   `StrategyRef==0 → deny intent_incomplete`（check.go），
   生产开仓径**恒拒**，桩测全绿照样上线即死；
2. **账表 JOIN 隐身**——敞口统计（venue 集中度/总敞口）
   `JOIN fin_strategy` 按 id 取 template 判产线口径，幻影/不存在
   的 ref=仓位对风险闸**隐身**，等于开了条不计敞口的暗仓径。

**实证**：O-70470 tier2 收益层——earn 桩测只 Attach fake opener
验到 spec 层，`wireEarnTier2→dcdexec.Open→Gate.Check` 生产接缝
零覆盖；复审席按「验收 oracle 未实证」驳回。教训=**钱径接缝
桩测必须打到真 Gate**，fake 到 spec 层为止=没测到被拒的那层。

**修法**：身份键落**真实体行**——fin_0358 伞策略行
（template_ref='earn_tier2'、state='retired' 使 lifecycle 环
openLive/paper/probe 迭代面天然跳过不误管；非 simdrill 前缀
=ProdStratSQL 产线敞口口径正常计入）。运行期按 template_ref
解析真 id 注入 spec（bigserial 不钉死值），缺席=
config_missing fail-closed 不部署。另附闸帽夹：clip 有效值
=min(配置, risk.max_notional_usd)——单笔超闸帽=notional_cap
白拒，同类「参数对不上闸契约」坑同族。

**推广**：凡给既有风控/账本体系「借道」的件，身份/外键/枚举值
先查**消费方契约**（闸判据+JOIN 口径+迭代面过滤谓词），再定
哨兵还是实体；「看起来不冲突」的隔离值常是契约明文拒绝面。
