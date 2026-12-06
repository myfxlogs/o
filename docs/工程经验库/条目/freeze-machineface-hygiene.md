---
schema_version: 2
id: freeze-machineface-hygiene
kind: pitfall
risk: medium
status: verified
keywords: [deploypipe, 尸体单元, timer 死 service 活, 半尸态, budget_block, autonomy_off, episode 降噪, usage_unreadable, usage_degraded, export 空档, 行缺 vs 畸形, 冻结期, O-70230]
scope: [deploy/, docs/resident_units.txt, scripts/cognition/budget_gate.sh, scripts/cognition/run.sh, scripts/cognition/worker_runbook.md]
summary: autonomy 冻结期机器面三残骸——①deploypipe timer 死 service 静态件半尸态（引用面=worker_runbook/规约模板仍指其为接力）退役=单元件除仓+登记册除名+文档断引用，脚本正本留仓；②budget_block autonomy_off 每 dispatcher 拍一行刷屏→episode 闸（自上次 admit 以来在案即静默，开闸 admit 行恢复自可观测）；③usage_unreadable 对 export 空档+db 零行（死单元无可测痕）升件刷屏→行缺降级 usage_degraded 24h 量表行+禁续标照落，行在但畸形仍升件
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: []
---

## 症状（O-70230 三件同源=冻结期机器面残骸噪音）

- **deploypipe 半尸态**：#74423 disable--now o-deploypipe.timer 后
  service 静态件仍在仓在册——timer 死≠链死的同族病（land-queue 同型
  见 landq-lane-blind-merge-race 条）；且 worker_runbook §③a/工单规约
  pipe 模板仍把 deploypipe 写成活接力径——引用面不清=尸体有据可依。
- **budget_block 刷屏**：autonomy=false 冻结期六类 dispatcher 每拍
  过闸→block() 落量表行；10min 全局节流对 ~15min 拍距形同虚设——
  #75194/#75150/#75123 等实证 5role 行持续灌 ops_event。
- **usage_unreadable 刷屏**：#63796/#66683——export 空档（单元亡/
  异步未落）+sessions.db 兜底零行=无可测痕，旧码一律升件+禁续标，
  死单元每场一件。

## 根修（O-70230）

- **deploypipe 退役**：deploy/o-deploypipe.{service,timer} 除仓+
  resident_units.txt 两行除名（oci单元+定时脚本）+worker_runbook
  §③/③a 与工单规约 pipe 模板/工程纪律 §4.5 断引用改写现行法
  （直部署律会话径）；scripts/deploypipe.sh 正本留仓仅历史参照
  （ban 钦定）；desklife_landing.go 注释同步。runtime 面：timer
  本已 disabled，service 静态件随 deploy 同步自然消亡。
- **episode 降噪**（budget_gate.sh block()）：reason=autonomy_off
  走 episode 探测——自上次 budget_admit 以来已有 autonomy_off 块
  在案→静默 rc1 零行；首块落行载 `episode=first_since_admit`；
  开闸=admit 行自然恢复（状态翻转自可观测），再冻=新 episode
  首块再落。他因（tripped/cfg_unreadable/count_unreadable）维持
  10min 全局节流不动。episode 探测读败=空=按无在案落行（噪音
  方向非漏报方向）。
- **行缺降级**（run.sh usage 尾段）：`[ -s TRANSCRIPT_FILE ]`
  分界——export 在场但解析败=真解析败→usage_unreadable 升件
  +禁续标照旧；export 空档（单元亡/未落）+db 兜底零行=行缺→
  usage_degraded 量表行 24h/role 节流+USAGE_MARKER 照落（防续烧
  盲档）+零 fin_llm_usage 虚构行。RC=0∨CAP_FLAG 触发面不变。

## 判读纪律

- 「不升件」只收**行缺**面——行在但畸形=真解析败仍升件（账有迹
  可究）；降级≠消账，usage_degraded 量表行保账页留痕。
- episode 闸锚 `budget_admit` 翻转非时钟——冻结时长任意，开闸/
  再冻各落一块，刷屏止于态未变期。
- 单元退役三件套缺一即半尸：unit 文件除仓+登记册除名+引用面断
  言——只删文件留 runbook 指引=新会话照死径走。

## 桩测锚

- budget_gate_test.sh：episode 首块落行/在案静默零 INSERT/他因
  10min 节流不动（+4 断言，顺带修 systemd-run 普查 --include='*.sh'
  误伤 .md 文档件的存量 bug）。
- run_usage_test.sh ⑧：export none+db 零行→升件消隐+禁续标照落+
  usage_degraded 留痕+零虚构行（+4 断言）。
- run_inflight_test.sh ④：帽停双缺场期望改 usage_degraded（旧
  usage_unreadable 断言=降级前语义）。
