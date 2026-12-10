---
schema_version: 2
id: intake-open-total-conflation
kind: pitfall
risk: low
status: verified
keywords: [ctointake, cos_scan, ops_cto_intake, 五段口径, open_untriaged, 积压口径, O-99670]
scope: [tools/opstool/ctointake.sh, tools/opstool/cos_scan.sh, ops_cto_intake, cto_intake_backlog]
mech: [mech#名册盲]
immune_layer: [机制防呆]
summary: intake 聚合把「未处理」与「在途」混进单一 open 计数——cos_scan INTAKE 行 open_n 实为非终态总数（含 triaged/waiting_cos/waiting_owner/blocked）却标 open，metrics 亦只有 open/actionable 粗两档；修法=五段规格名 open_untriaged/triaged/waiting_cos/promoted/closed 单源 SEG_SQL，metrics/top/cos_scan 同引，waiting_owner/blocked 如实名不藏
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [ctointake metrics, cos_scan 门铃, intake 分诊队列, 口径治理]
evidence_refs:
  - type: ticket
    ref: O-99670
  - type: doc
    ref: migrations/fin_0385_cto_intake.sql
---

# intake「open」单名双义——未处理与在途混计口径坑

## 现象

`ops_cto_intake.state` 七态（open/triaged/waiting_cos/waiting_owner/
blocked/promoted/closed，派生 CASE 见 fin_0385）在聚合面被压成
「open」单计数——cos_scan INTAKE 行 `open_n=count(state NOT IN
('closed','promoted'))` 实为**非终态总数**（未处理+全部在途），
emit 文案却写「积压 open=N」；metrics 侧 `open|` 与 `actionable|`
两档都不足以区分「还没人看」与「已分诊在途」。

## 危害

- 门铃/量表读者把在途量当积压量——waiting_cos 件本就等 COS，
  混入 untriaged 口径会高估「无人处理」面，也可能把「全在途零
  未处理」误读成「积压严重」。
- 排序/优先级决策吃错分母（top 已按 prio 排，但头部无分桶全貌）。

## 修法（O-99670 落地形态）

- **五段规格名**：`open_untriaged`（state='open'=无分诊 act）/
  `triaged`/`waiting_cos`/`promoted`/`closed`；`waiting_owner`/
  `blocked` 如实名保留不藏——规格五段是最小必拆非封闭集。
- **单源 SQL**：`SEG_SQL` 常量（ctointake.sh）——metrics_rows 尾部
  追加 + cmd_top segline + cos_scan INTAKE 列同一映射 CASE。
- **cos_scan INTAKE 行**：`untr|tri|wcos|wown|blk|prom|closed|p1|tmo|
  maxage_h` 十段；可动作面=非终态五段和（untr+tri+wcos+wown+blk），
  prio1/超时/阻塞任一>0 才响；maxage_h 补 FILTER 非终态（原实现
  对全表含 closed 取 max=同型混计）。
- **量表 note**：`--write` 落 `open_untriaged=N ... | seg:
  open_untriaged:N triaged:N ...` 五段键值。

## 判读锚

- `state='open'` ≠「所有未终态」——它只是「无 triage act ∨ 未识别
  triage」的未分诊桶；在途件各有专属 state。
- 写新聚合先问：这个 count 的 WHERE 覆盖的是「未处理」还是「未终态」
  还是「全表」——三者口径不同，标签必须说清是哪一个。
