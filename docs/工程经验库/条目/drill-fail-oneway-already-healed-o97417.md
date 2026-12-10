---
schema_version: 2
id: drill-fail-oneway-already-healed-o97417
kind: runbook
status: verified
risk: low
source: 工单O-99920——父票O-99820簇拆分复核：audit_lifecycle_drill_fail_oneway（升件#91461）是否仍单向终态黑洞；取证定案=O-97417已根修部署，本票交付=销案建议非重修
keywords: [fin_exec_drill, drill_fail_oneway, O-97417, drillFeedCandidates, fail冷却, probe→live毕业闸, execDrillPass, simdrill, VenueForInst, 销案]
---

## 取证定案（2026-12-10 Dev2）

**audit_lifecycle_drill_fail_oneway 已愈——O-97417 根修在产，
本票销案建议。** 证据链：

### 修复件

- commit `c1dc54331`（分支 fix/o97417-drillgate），merge
  `c0821352c`，landpipe deploy=ok image=`o-core:c0821352cbd6`，
  2026-12-09 02:41Z 上线（ops_event #97661/#97665 部署生效行）。
- 两径同缺同修：①`drillFeedCandidates` 窗内任意 drill 行永封
  →改 pass 永封门/fail 仅冷却期封门（`lifecycle.drill_fail_
  cooldown_h` 缺省 24h，app_config 未设=缺省生效）；②单钻
  legged/dir/cfd 三径 Gate.Check 拒径原 return error 无凭据
  →改 verdict=fail+detail 载拒词落账（matrix 同事件语义）。

### 生产实证（验收①②④）

- **fail 凭据落账+机读拒因**：#288659/#288755（原升件#91461
  实证的同两策略）12-09 02:40Z 落 fail 行 detail=「演习开仓
  被闸拒（death_gradient）」、09:28Z 第二 fail「（kill_switch）」
  ——修复前同策略每 30min 循钻拒但零凭据（#97417 票面实证）。
- **终态黑洞消除**：#288659 fail×2→**pass**（12-09 12:10Z
  #305 全径绿）→毕业闸自解；#288755→**state=live**
  （entered_at 12-09 21:34Z）——fail→重钻→pass→晋级全链
  生产走通。
- **真钱径零污染（验收④）**：`VenueForInst` 恒返
  `*simvenue.SimVenue`（matrix_venue.go:126），FeedDrill equity
  桩 1e9——演习凭据只服务 execDrillPass 毕业闸消费，结构上
  不触真单。
- **回归测试在册（验收③）**：`TestDrillFeedCandidates` 锚
  pass 永封/fail 冷却封门/陈 fail（>25h）放行重钻三案 +
  单钻闸拒落账案（drillfeed_test.go、drill_*_test.go）。

### 残余观察（非本票病灶——入档防误读）

09:28/12:10 两次重钻间隔（6.8h/2.7h）短于名义 24h 冷却——
候选判定在**入队时**（drillFeedKick→drillFeedCandidates），
执行在**出队时**（单工人串行 drillFeedWorker）：深队列滞留
期内入队的旧 job 不复检冷却即可执行；亦可能系验证席手工
`simdrill -strategy=`（CLI 同表写径绕候选闸）。两者皆有界
无害（fail 凭据廉价、闸仍 fail-closed、pass 行仍永封），
但「冷却窗」语义实=入队判定非执行判定——后续若要严格冷却
须在 worker 出队处复检。

## 销案判据回指

| 验收项 | 结论 |
|---|---|
| ① fail 仍单向黑洞？ | 否——O-97417 已愈，产线实证恢复链全通 |
| ② 机读失败因+恢复/退役径 | detail 载拒词机读；恢复=冷却重钻，pass 永免 |
| ③ fail 凭据回归测试 | 已在册（O-97417 同 commit 三案+单钻闸拒案） |
| ④ 演习失败误计真钱径 | 否——SimVenue+equity 桩结构性隔离 |
| ⑤ check_all | master 全链绿（本票 docs-only scoped 绿戳） |
