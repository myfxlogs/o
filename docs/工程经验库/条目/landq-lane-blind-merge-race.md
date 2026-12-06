---
schema_version: 2
id: landq-lane-blind-merge-race
kind: pitfall
risk: high
status: verified
keywords: [land_queue, wakebus, 直部署律, lane, 候审回执, 机械合入, 抢跑, 70150, 双轨落地, systemctl start, timer 死 service 活]
scope: [scripts/land_queue.sh, tools/wakebus/batch.go, docs/工单规约.md, docs/decisions/D-70220-落地通道lane分区裁定.md]
summary: wakebus 踹 o-land-queue.service 不看 timer 死活（静态件 systemctl start 仍活）——landq 候选环无 lane 过滤，lane=direct 支复审过即被机械合入=直部署律越权（70150 实案冗余 merge）；根修=D-70220 lane 分区闸 lane_of() 仅 lane=train 显式声明支入机械合评估，direct∨未声明入口出列
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: []
---

## 症状

70150 实案（ops_event#74904/#74907/#74913）：施工会话候审回执落账→
wakebus 批窗聚「复审过 sha=」行→`systemctl --user start
--no-block o-land-queue.service` 踹醒→land_queue 三件齐评→
`--no-ff` 机械合入 master——与人工合并赛跑，人工扑空+冗余 merge
commit 013ec4dd（值守席事后清理）。

## 根因（三层叠加）

1. **timer 死 service 活**：业主令 #74423 `disable --now
   o-land-queue.timer` 只杀了周期径；`o-land-queue.service` 是
   静态 oneshot 件，wakebus `systemctl start` 事件径照样唤起——
   「timer 不在跑」≠「链不在跑」，unit 实态必须 `is-enabled/
   is-active`+`list-unit-files` 三面对拍不凭配置文件猜。
2. **wakebus 路由无 lane 感知**：batch.go 复审过行→踹 landq 是
   事件总线职责（唤起扫描），踹不踹都不该直接等于「该合」——
   但 landq 收到踹后把所有候选一视同仁评三件齐。
3. **landq 候选环无 lane 过滤**（#73873 早已发现未修）：规约
   `lane=direct|train` 值域存在但 landq 不消费——direct 支被
   机械合=越权径；train 值域从未被使用=列车道形同虚设。

## 判读纪律

- 「机器不得自动接力」（#74423）边界=**机械合入面**非唤起面——
  wakebus 踹 landq 扫描/滞留告警合法，要件是 landq 内部把
  direct 支挡在合并评估外。
- fail-closed 方向：lane 未声明=归会话道（机械合 opt-in 非
  opt-out）——宁可会话多合一笔不机器抢合一笔。
- 出列支不入 STRANDED 滞留集——会话道在途非滞留，否则
  landq_starved 对每个在途 direct 支假报警。

## 根修（D-70220）

`scripts/land_queue.sh`：`lane_of()` 取支最新回执行
`lane=` 值（substring 正则提取，DSN/查询败=空=未声明向）；
候选环入口判 `!= train → continue`（在 recent_fail/BGFL/戳/
复审评估之前）。桩测 `land_queue_test.sh` +7 断言：
direct 三件齐不落+无列车入列、未声明不落、train 落成、
direct 不入滞留集；run_lq 桩默认 T_LANE=train 保旧谱语义。

## 关联

- 裁定档：`docs/decisions/D-70220-落地通道lane分区裁定.md`（三问
  全裁定+选项取舍）
- 规约：`docs/工单规约.md` lane_sem 行（direct=会话道/train=
  列车道/未声明=fail-closed）
- 实案：ops_event#74904/#74907/#74913、#74423、#74109、#73873
