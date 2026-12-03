---
schema_version: 2
id: cmc-warmup-probe-real-fill
kind: pitfall
risk: high
status: verified
keywords: [cmcweb, warmup, 探针, orders POST, 真成交]
scope: [cmcweb, write/probe, 钱径, 探针语义]
summary: warmup:true 被误当官方零成本/零仓位探针——生产同源请求 O2-G7-C93CF8 于 2026-12-02 12:04 真成交 Sell 2500 X-AFQUL 并留仓；qty=1 未复现只是 LessThanMinimum 拒单的偶然，拒单阈值不是安全边界；活性探针必须纯只读，零 orders POST
first_seen: 2026-12-02
last_seen: 2026-12-03
evidence_refs:
  - type: ticket
    ref: O-59182
  - type: ops_event
    ref: "ops_event#56117（L1 warmup 202 Filled O2-G7-C93CF8）"
  - type: ops_event
    ref: "ops_event#58987（归因更正：机器残仓非业主仓）"
---

# warmup:true 不是零成本探针——生产同源请求真成交

## 坑形

`/write/probe` 曾向 `/v3/accounts/*/orders` 发 `warmup:true` Market Sell，
设计口径称「官方零成本探针/零账户变动」。实证推翻：

- 2026-12-02 12:04，请求体含 `warmup:true` 的 `O2-G7-C93CF8` 返回 202
  `Filled`，`fin_cmc_history` 记 SELL_TRADE，`fin_cmc_positions` 记
  X-AFQUL Sell 2500——真成交并留仓（ops_event#56117；归因更正#58987）。
- 当前 `/write/probe` 的 `quantity:"1"` 可能因 LessThanMinimum 被拒而未
  复现成交——**但拒单阈值不是安全边界**，不能作为「探针不会成交」的依据。

## 修法

- `/write/probe` 改纯只读：保留活性三闸+throttle 的安全读面，外呼只剩
  positions GET 活性证据；任何路径零 orders POST。
- health/活性/读面失败一律 fail-closed 回执，**禁为「探活」降级到写径**。
- 回归测试双层计数：mock 层证明全路径 `postFn` 调用恒 0；browser 层
  `PageFetchPost` 计数恒 0（含 positions 读败、health 败径）。
- 全仓口径翻案：历史「warmup=零成本」表述保留处必须标注已证真成交；
  `l1` 类 warmup 写径物理拒发。

## 教训

- 「官方字段/小数量所以不会成交」是推测，不是安全保证；钱径探针的
  安全边界=**请求不进入写端点**，不是「期望被拒」。
- 探针语义与写径语义必须结构分离（只读传输缝 vs 写传输缝），
  否则一次「补活性」的修改就可能把探针变回实弹。
