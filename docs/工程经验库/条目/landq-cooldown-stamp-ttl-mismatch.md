---
schema_version: 2
id: landq-cooldown-stamp-ttl-mismatch
kind: pitfall
risk: medium
status: observed
keywords: [land_queue, 绿戳, check-green, 6h戳窗, 24h败冷却, 死亡螺旋, 列车入列, 戳龄冻结, 快径, merge_red, O-54606]
scope: [部署管道, land_queue 列车, 落地队列要件闸]
summary: 24h 同尖败冷却 × 6h 戳窗失配=每个落地败支出冷必戳陈——冷却期内戳必死，出冷后必重烧全谱盖戳；修法=「列车入列」入队快照冻结戳龄（排队不计龄），快径跳验径仍要鲜戳
first_seen: 2026-12-02
last_verified: 2026-12-02
skills: []
evidence_refs:
  - type: doc
    ref: scripts/land_queue.sh
  - type: doc
    ref: scripts/land_queue_test.sh
  - type: doc
    ref: ops_event#55257
---

# land_queue 冷却×戳窗失配——排队中戳老化语义病

## 现象

支落地败（merge_red/冲突）→ `recent_fail` 同尖冷却 24h；戳窗只有 6h。
冷却期远长于戳窗 ⇒ **任何**进冷却的支出冷时戳必陈（6h<24h 恒成立），
`stamp_ok` 跳「戳缺/戳陈」→ 须等会话重跑 check_all 盖戳（15-25min 谱锁）
→ 再等复审/排队。实证：fix/53394-53413-landq-noise 冷却毕即戳陈连跳
（journalctl 22:05-23:00+），feat/54600-gold-trend-probe 冷却中戳已死。

## 测绘定量（O-54606，近4-7天 ops_event+journalctl）

- 收口→落地 p50=0.59h / p90=1.77h / max=10.5h；落地时戳龄 ≤2h，落地集
  戳过期率≈0%——螺旋不在落地集显形，在**冷却-出冷**环节显形
- 列车批次：多数单支（44 快径1支+96×1+16×2+3×3+5×5 支行口径）——
  批次逻辑无误拆，瓶颈是合并点 check_all≈29min/列单写者串行
- #55257「12散票超龄」=dispatch_starved 票→worker 队列上游独立根
  （#55211 已判结构性收支逆差），非落地链同源——定性分案不并修

## 根因

戳龄语义错位：支尖戳证明的是「该 sha 过过 check_all」——sha 不变则码
不变，谱果不随时间蒸发；6h 窗本意是 pre-push「绿才推」的新鲜度保证。
land_queue 借同一文件当**入队资格**用，却让排队时间消耗资格——而合并点
check_all 本来就是最终闸（钱径全谱不议价），支尖戳只值「曾绿」一个
入场券。资格因排队蒸发=语义病非安全设计。

## 修法（O-54606 落地）

- `stamp_ok`：鲜戳≤6h 直接过；陈戳回落查 ops_event「列车入列」事实行
  （三件齐入队时落账，seat=落地件/event=落地，note 载支名+尖全sha+
  戳龄）——7d 候选窗内=戳龄冻结于入队时。戳文件仍须在场（撤戳=资格
  不成立）；复审/净合/迁移依赖/同尖冷却各闸每拍照查不受豁免
- 快径补闸：合并树≡末支尖树跳验=支尖戳是唯一实证 ⇒ 末支尖须鲜戳
  ≤6h，陈戳退合并点全验不裸迁（入列豁免只放行「谱照跑」径）
- 残余面：列车满员（TRAIN_MAX=5）截断的支不入列无快照，仍按鲜戳律

## 教训

- 两个时钟常数配对时先验大小关系：冷却 24h > 戳窗 6h ⇒ 冷却支必然
  死戳——「罕见病灶」其实是「每败必然」的确定性税
- 降级安全不等于降级验证：入队资格与最终验证是两层，修资格层语义
  不动验证层谱级（钱径合并点全谱原样）
