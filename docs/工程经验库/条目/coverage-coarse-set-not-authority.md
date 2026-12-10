---
id: coverage-coarse-set-not-authority
title: 符号粗筛集不得作成员权威——覆盖判定须逐腿证据 fail-closed
kind: pit
date: 2026-12-10
source: O-99995 perfnav bridge（CTO 裁定转达 COS 审计③）
---

# 粗筛集当权威（perfnav ResidualBridge 实证）

**坑形**：判「某腿是否被某向量/集合覆盖」时，用 asset 符号集
（`shadowBaseAssets[asset]`）直接产出成员标志 `InShadowBase`——
集合命中=成员成立。COS 审计实锤：shadow 向量消费链是盲区链
（NFT 存款机器漏消费、BTT/SHIB 账本幻影、DOGE/ETH/FIL rebase
对销归零），**同 asset 内部分腿被消费、部分漏消费**是常态而非
例外——符号集粗筛对「腿级归属」天然失真，且双向都错：粗集内
腿可能未被消费（漏报 uncovered）、粗集外腿可能实证被消费
（误报 uncovered）。

**判别**：凡「X∈集合」被当作「X 的某子项/某实例被处理过」的
证据——集合粒度比判定粒度粗时必假。问一句：同 asset 第二条腿
会得出同一结论吗？会=判定没到腿级。

**修法**（CTO 裁定钉死）：
- 成员标志权威=逐腿证据字段（`InputLeg.ShadowBaseProven`，
  collector 重建原消费径产证，键=venue/account/asset/
  source_type/leg_key 或等价逐腿声明）；
- 无腿级证据 **fail-closed**=false，reason 必须显式分
  `asset_symbol_coarse_hit_leg_unproven`（粗集命中但腿未证）
  vs 纯 `residual_not_in_shadow_base`（粗集本就不含）——
  两类缺证原因不许混写；
- 禁按 asset 符号或比例分摊直觉赋值；旧系统只有聚合量时，
  collector 要么重建原消费径逐腿证据，要么标 unproven；
- 符号集降级为**仅喂 reason 分类**的粗筛输入，不得进权威判定。

**验收锚**：同 asset（USDT）两腿一 covered 一 uncovered 且符号
粗集同命中——covered=true/reason 空，uncovered=false/reason 精确；
粗集外资产腿级实证 proven→InShadowBase=true（证据双向权威）。

**推广**：枚举/覆盖/归属类判定先问「证据粒度=判定粒度吗」。
聚合面证据（余额/集合/总量）回答不了实例级问题；fail-closed
方向永远朝「未证明=未覆盖/未计入」，reason 分类保留粗筛信息
供审计分流。
