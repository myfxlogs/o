# O-69200 升件经济学——7d 类×源解剖报告（件①底座）

> 工单：`/opt/o-research/prompts/O-69200-escalation-economics.md`
> 取证时点：2026-12-05（prod FIN_PG_DSN 实拍）
> 复算径：`tools/escanatomy`（迁移后日拍快照进 `fin_esc_anatomy`）；
> 本报告数字=同 SQL ad-hoc 实跑值。

## 0. 宪章（件②治理面——升件经济学法理）

升件=稀缺注意力的申请制非事实倾倒：

1. **写径唯一**：Go=escpost.Insert、.sh=ops_esc() 两轨同闸（fin_0332
   对拍）——任何新探针升件必须走此二径，禁裸 INSERT（writepath 闸在案）。
2. **类级日预算**：`esc.budget.<class>` app_config 键控——今日同 class
   升件数≥预算→自动降「观测」档（信息不丢、待决队列不占）。未配键
   的类不受闸=crit 信号火力零触碰（spec 非目标钦定）。
3. **复火冷却**：`esc.cooldown_seconds.<class>` 键控——同 class+scope
   未销升件窗内复火→降观测；已销复发=新事证放行（未销判据同
   UndamagedExists）。`esc_scope='*'`=类级聚合档约定，冷却闸豁免
   （聚合行本身即合并产物）。
4. **聚合优先于逐条**：同质事件族（mktstruct 非持仓面/instcensus
   新品帧）一律 digest 化类级单升+实例清单——升件表达「有事发生
   的类」而非「每个实例各报一遍」。
5. **valence 对齐决策价值**：惧值=唤醒优先级权重，须随证据再锚
   （venue_inst_newclass 80→55 实证：直送径不读 valence，80 的真实
   效果=直唤复读机）。
6. **消费闭环可观测**：selfstate `升件经济=` 段投影 24h 处置率/复火率/
   队列深度——治理效果机器自报，不靠人工巡检。

## 1. 病灶定量（spec 前提复核）

24h 升件 N≈2955/日量级、复火率 98%、自处置率 1%——解剖证实且定位到
两个结构性污染源（下表 7d 窗）：

| esc_class | producer | n24h | n7d | scopes7d | pending | 滞留龄h | 预算 |
|---|---|---|---|---|---|---|---|
| market_structure | mktstruct | ~430 | 3021 | 262 | 0 | — | 80 |
| venue_inst_newclass | instcensus | ~40 | 280 | 280 | **160** | 0.7 | 12 |
| 部署 | deploy_watch | ~22 | 151 | 33 | 4 | 1.2 | — |
| market_structure_pos | mktstruct | ~10 | 73 | 9 | 1 | 0.3 | 8 |
| 对账 | diff_brief | ~5 | 37 | 4 | 0 | — | 12 |
| 断流 | deploy_watch | ~4 | 31 | 4 | 0 | — | 12 |
| 票桌孤儿 | dispatch | ~3 | 23 | 12 | 2 | **19.0** | — |
| 派发 | land_queue | ~3 | 19 | 1 | 0 | — | — |
| 其余长尾 | various | <2/类 | <15/类 | — | 零散 | — | — |

（producer=note 首词机读簇：mkts→mktstruct、vcen→instcensus、
ledger_diff/账实差→diff_brief、deploy/部署/CI→deploy_watch、
landq/落地→land_queue、dispatch/派发/desk_orphan→dispatch、
newsguard/黑天鹅→newsguard、余→other）

## 2. 三个结构性发现（预算/聚合的事实底座）

**① market_structure=mktstruct=量王但非队列主谋**：3021/7d≈432/日，
262 scopes——逐条升件把 ops_event 打成刷屏管。pending=0 的原因=
`scripts/cognition/esccompact.py` 已在消费侧做零 LLM 预压（4h 窗
digest 化），但**行量与唤醒触发仍在源头发生**——压实只能治 pending
不能治写入。→ 件③聚合 digest 从源头收编：非持仓面事件合一类级
升件（30min 窗/25 实例上限，scope='*'），预计日升件 432→≤48
（30min 节拍上限），实际按事件密度 ~10-30/日。

**② venue_inst_newclass=instcensus=队列一号污染源**：280/7d≈40/日
且 **scopes=280=零复火**（每 base 一帧天然唯一）——复火率 98% 的
账不能记在它头上，但 **pending=160/280=57% 未决率**是实证：每帧
=一条永久 pending 行（研究席日闸聚合唤起但行不销）。valence 80
使 pending MAXV 恒≥80→dispatch.sh VAL_HI 直唤不等龄=唤知复读机
根因之一。→ 件③ digest 化（拍级≤2 行）+valence 80→55 再锚
（直送径 vcenclass 日闸按 esc_class 在场不读 valence，降档不伤
研究席触发）+日预算 12 熔断。

**③ 余下族量小质稳**：对账 37/7d（4 scopes，dedupWindow=24h 已兜
未销抑幅——复火治理=预算 12/日即可，冷却键判冗余不配）；断流/
票桌孤儿/派发各 <40/7d——冷却键（2-6h 未销同 scope）+无预算或
宽预算覆盖复火尾。**crit 信号族（账链断/唤知/资金闸等）不配任何
键=火力零触碰**（spec 非目标钦定）。

## 3. 预算初值推导（非拍脑袋——解剖反推）

预算=「聚合后合理上界×安全余量」的熔断值，非目标值：

| 键 | 7d 日均 | 聚合后预期 | 配额 | 依据 |
|---|---|---|---|---|
| esc.budget.market_structure | 432 | ~10-48 | 80 | digest 30min 节拍理论顶 48/日，80=爆发余量 |
| esc.budget.venue_inst_newclass | 40 | ~1-5 | 12 | 新上市真实频率低，12=熔断非常态 |
| esc.budget.market_structure_pos | 10 | ~10（不聚合） | 8 | 持仓面高值不降火力，预算只防异常爆发 |
| esc.budget.对账 | 5 | ~5 | 12 | 钱径真相不降火力，12=2×+余量 |
| esc.budget.断流 | 6 | ~6 | 12 | 同上 |

冷却键（esc.cooldown_seconds.*，未销同 class+scope 窗内复火→
降观测）：market_structure 6h、断流 2h、票桌孤儿 6h、派发 2h。
对账不配（24h dedupWindow 已覆盖）；market_structure_pos 不配
（同 inst 异 kind=不同条件，冷却合并降 crit 火力）。

## 4. 验收线对照（spec 目标→本票机读面）

- 队≤20：venue_inst_newclass digest 化后 pending 贡献 160→~个位/
  beat；存量 160 行由唤知会话自然处置消化（本票不代处置——
  消费语义非目标）。
- 复火≤20%：EscGate 冷却+预算双闸（Go escpost.Insert + .sh
  ops_esc() 两轨同语义，fin_0332 函件对拍）。
- 处置时滞中位≤2h：件④ selfstate `升件经济=` 段投影 24h 处置率/
  复火率/队列深度三率进冷启动账页——消费闭环可观测化，处置行为
  本身归唤知会话（非目标不越权）。

## 5. 复算/续账

```bash
DB_DSN=<fin pg> go run ./tools/escanatomy   # 日拍快照→fin_esc_anatomy
```

`fin_esc_anatomy`（anatomy_date×esc_class×producer 快照 upsert）=
预算调参的滚动证据底座——预算值应随解剖漂移复审（建议每月或
异常升件潮后人工/唤知对照本表调 esc.budget.* 键）。
