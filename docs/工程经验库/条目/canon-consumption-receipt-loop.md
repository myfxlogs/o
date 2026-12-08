---
schema_version: 2
id: canon-consumption-receipt-loop
diff_kind: observation
kind: pattern
risk: low
status: verified
keywords: [canon消费, 教训落库, 场景键, scenes, canon_lookup, canon_receipt, canon_hit_stat, 零命中清单, 死知识, O-70790, fin_eng_lesson, ops_event canon消费]
scope: [scripts/canon_lib.sh, scripts/canon_lookup.sh, scripts/canon_receipt.sh, scripts/canon_hit_stat.sh, internal/portfolio/hunger/miner_draft.go, internal/portfolio/hunger/replay.go, deploy/o-canonhit, docs/工单规约.md]
scenes: [canon消费]
immune_layer: [观测面]
summary: O-70790 闭环件——教训落库≠被用的死知识风险根治（观测先行）：fin_eng_lesson numbers.scenes 落库带场景键（签名机械抽取零臆测），canon_lookup/canon_receipt 给决策径同场景消费点+ops_event 回执写径，canon_hit_stat 周级三径（回执/否决/git 隐式引用）聚合命中率出零命中 30d 清单+环比升件；v1 只记录不拦截，命中率领衔出清单
first_seen: 2026-12-16
last_seen: 2026-12-16
evidence_refs:
  - type: ticket
    ref: O-70790
  - type: commit
    ref: pending
  - type: server_fact
    source: postgres
    query: SELECT id,seat,event,note FROM ops_event WHERE ticket IN ('canon_hit','canon') ORDER BY id DESC LIMIT 2
    observed_at: 2026-12-16T00:00:00Z
    response_hash: ""
---

## 事实/症状

教训生产链（hunger 矿工→fin_eng_lesson→裁定→KB canon）只解决「产」，
不解决「用」——7 条/24h 产出下应用零度量=死知识风险：canon 条目
落库后无任何机制知道它有没有被决策径消费过，零命中条目无限期占
索引位。

## 根因或策略解释

消费行为散在各会话决策径（读条目/不读条目/读了不用），无统一
观测面；canon 条目也无场景键可与「当下决策场景」对拍——教训侧
签名（升件:类:域/手感:slug/订单归因:code/replay:*）本身就是现成
场景词表，canon 侧缺对称键。

## 处置

三件闭环（观测先行不硬闸——初版只记录不拦截）：

- **①场景键落库**：`sigScenes()` 纯函数从签名机械抽取
  （升件→esc_class、手感→slug、订单归因→`订单归因:<code>`、
  replay→`replay`，其余签名形=nil 归「未分类」不硬塞票号）；
  `minerPayload.Scenes`+replay 载荷同键落 `fin_eng_lesson.numbers`；
  KB 模板加可选 `scenes:` frontmatter（双库同 schema，flow/block
  双形，canon_lib.sh awk 解析——存量畸形 fm 档三实证修复在案）。
- **②消费点+回执**：`canon_lookup.sh <scene>` 双库场景键查询
  （零命中 exit 1 显式 MISS）；`canon_receipt.sh <id|-> <scene>
  <应用|否决|参考> [ctx]` 写 ops_event `event='canon消费'`
  （矩阵外事件直通 sem_gate 实证）；约定入 `docs/工单规约.md` §F。
- **③命中率统计**：`canon_hit_stat.sh` 周级（o-canonhit.timer
  Mon 09:00）——三径聚合：回执 verdict 计数+git log 提交体
  canon id 词边界隐式引用；量表行 seat='canonstat' 恒落+
  `/opt/o-research/share/canon_hit_zero.json` 全量清单+
  zero_hit 环比上升才 ops_esc（持平不吵；receipts_ok=0 读败
  抑升——虚高零命中禁吵）。

## 证据

- check: `bash scripts/canon_hit_stat_test.sh`（26 案：解析三形/
  lookup 两态/三径聚合/grace 分桶/环比两态/读败抑升）
- result: PASS=26 FAIL=0；live 首跑 entries=705 implicit=319
  zero_hit=386（exposed=373 new=13）量表#86756+升件#86757 落账，
  回执实写#86764
- ref: O-70790；internal/portfolio/hunger/miner_draft.go sigScenes；
  scripts/canon_{lib,lookup,receipt,hit_stat}.sh

## 反证条件

- check: 若 canon 消费实际发生但三径皆不可见（如会话内读条目不留
  任何痕迹）→ zero_hit 仍虚高；隐式引用径（git 提交体点名 id）
  是当前唯一被动捕获面，覆盖度有限——v2 可考虑决策径模板内嵌
  lookup 调用强制点（届时升硬闸需另票裁定）。
- 注记：fin_econ_lesson（经济流 kind+entity_ref 形）未带 scenes——
  其 kind 是教训类型非决策场景键，词表不通；经济库条目侧 scenes:
  frontmatter 照常可用，消费对拍不受损。
