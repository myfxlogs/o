---
schema_version: 2
id: eventcal-fomc-30d-window-timebomb
kind: pitfall
risk: low
status: verified
keywords: [eventcal, FOMC, 验收锚, 时间炸弹, 日历间隔空窗, check_all 阻塞, O-99590]
scope: [internal/research/eventcal/eventcal_test.go, internal/research/eventcal/eventcal_src.go]
mech: []
immune_layer: [机制防呆]
summary: TestFOMC30dCoverage 断言「未来30d须有FOMC在册」——FOMC 年约8次天然间隔可达49d（2026-12-09→2027-01-27 实证），会议间空窗期断言结构性误红阻塞全链 check_all；验收锚本意=日历前瞻在册，正确断言界=与函数实际装载窗（-40d/+400d）同界。
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
scenes: [日历数据, 测试断言, 时间依赖, 验收锚]
evidence_refs:
  - type: ticket
    ref: O-99590
  - type: doc
    ref: internal/research/eventcal/eventcal_src.go
---

## 事实/症状

`TestFOMC30dCoverage`（eventcal_test.go）断言 `now` 起 30 天内
`fomcEvents` 必有事件。FOMC 年约 8 次会议，相邻间隔天然可超
30 天——2026-12-09 决议后下一场 2027-01-27（49 天空窗）。
2026-12-09 19:00 UTC 决议时刻过后断言转红，`check_all
--fast` merge-scoped go test 全链 FAIL（O-99590 施工实证），
且将持续误红至 ~12-28（Jan 27 进入 30d 窗）——任何在此期间
收口的票全部被阻。

## 根因

验收锚断言的窗口（30d）与数据现实（FOMC 间隔中位~35d、最大
~49d）不匹配——断言的是「恰好有会议」而非「日历前瞻在册」。
写锚时（12-05）恰逢 12-09 FOMC 在 30d 内故绿，属侥幸通过的
时间炸弹。

## 修法

断言界改为与 `fomcEvents` 实际装载窗同界（-40d/+400d）：未来
400d 内须有在册 FOMC——钉值表（静态表列至 2027-11-17）耗尽
前恒真，空窗期不再误伤；`fomc-2026-12-09` 钉值断言原样保留
（注：该钉值自身 ~2027-01 中旬出 -40d 窗后亦会老化，届时需
随表更新——已知残余面）。

## 教训

- **日历类验收锚禁固定窗断言**：「未来 N 天须有 X」类断言须先
  核 X 的真实间隔分布——间隔可超 N 的数据源上该断言是定时炸弹。
- **断言界与函数契约同界**：测「装载面」就断言装载窗覆盖，
  不测「恰好近期有数据」——后者随时间衰减必炸。
- **侥幸绿≠锚成立**：写锚当日数据恰好满足窗口≠断言恒真，
  时间依赖断言须人工推演全周期（至少一个完整间隔周期）。
