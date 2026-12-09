---
schema_version: 2
id: ffcal-utc-feed-et-assumption-daypk-overwrite
kind: pitfall
risk: high
status: verified
keywords: [ffcal, ff_calendar, macro_event, timezone, UTC, ET, event_date, FOMC, md_macro_event_ts, O-99178]
scope: [internal/research/ctx/collect.go, internal/research/ctx/macroshadow.go, migrations/md_1120_macro_event_ts.sql, md_macro_event, macroEventGate]
mech: [粒度失真, 时区误判, 主键覆盖]
immune_layer: [机制防呆]
summary: 宏观爆点闸事实粒度失真三层病灶——md_macro_event event_date PK 使同日多场 High 事件互覆；ffDate 按 ET 解 FF feed 时刻而 feed 实测发 UTC（七锚实证：CPI 1:30pm=8:30am ET、FOMC 7:00/7:30pm=14:00/14:30 ET、BOC 2:45pm=9:45am ET、RBA 3:30am=2:30pm 悉尼、JPY GDP 11:50pm=8:50am JST 次日）致 19:00Z 事件落 UTC 次日幻影 event_date=12-10；修法=加法式精确事实层 md_macro_event_ts（src 原文+UTC event_ts+无时刻 NULL 不伪造）+影子窗审计 md_macro_window_audit（现行全天窗 vs ±30/60/120min 候选窗分钟级量化 upsert），现行闸/桥/镜像零改
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [宏观爆点闸, ffcal采集, FOMC日历, 时区转换, 影子审计]
evidence_refs:
  - type: ticket
    ref: O-99178
  - type: doc
    ref: 生产md_macro_event实读——2026-12-09 seed FOMC + 2026-12-10 ffcal FOMC Press Conference（四场互覆剩一）
---

## 机理

**病灶①主键覆盖**：`md_macro_event(event_date PRIMARY KEY)`——FOMC 日四场 High 事件（Rate/Projections/Statement 同 19:00Z、Presser 19:30Z）ffDate 全落 event_date=12-10，ON CONFLICT DO UPDATE 逐行覆写，生产实证只剩 'FOMC Press Conference' 一行。同日起多场结构性互覆。

**病灶②时区误判**：FF `ff_calendar_thisweek.xml` 时刻实测=**UTC** 非 ET——锚族七证全一致 UTC 零一致 ET（CPI 1:30pm=8:30am ET 发布、FOMC 7:00/7:30pm=14:00/14:30 ET、BOC 2:45pm=9:45am ET、RBA 3:30am=2:30pm 悉尼 AEDT、JPY GDP 11:50pm=8:50am JST 次日、USD Budget 7:00pm=14:00 ET、SNB 8:30am=9:30 Zurich CET）。现行 `ffDate` 按 `America/New_York` 解→+5h(EST)→19:00Z 事件落 12-10 00:00Z=event_date 12-10 幻影行，真爆点 12-09 只剩种子行在册；probe #288659/#288755 被「宏观爆点日」全天延开实证。

**病灶③粒度盲**：event_date 截 date 无时刻——即便时区对，日粒度也无法表达「爆点后 N 分钟」精确窗；闸语义=全天延开是日粒度下的保守正确，本票不动闸只建影子对照。

## 修法锚

- `md_macro_event_ts`（md_1120 加法层）：event_key PK 稳定键（`ffcal|slug|src_date|src_time`——slug 空退 title 归一）、kind/title/ccy/impact、src_date/src_time **原文**、src_tz='UTC'（feed 实证）、event_ts timestamptz（无时刻=NULL 禁伪造）、source、received_ts；存量 md_macro_event 行以 `day|<event_date>` 键如实入层 event_ts=NULL 共存不互夺。
- `writeMacroEventTS`：ffcal High+macroKind 径双写——md_macro_event 现行 ET 口径**逐字不动**（闸语义冻结），精确层按 UTC 真源记；写败 rej+log 不连坐。
- `macroShadowAudit`（TickOnce 末拍）：窗内 event_ts 非空事件×{30,60,120}min upsert `md_macro_window_audit`——legacy_date=ffDate ET 口径原样复算、day_blocked=md_macro_event 实有行实证、overlap/spill/freed 分钟级量化（freed 仅 day_blocked 时非零）；ops_event `research/ctx|量表` 摘要行（escPool 挂时）。
- 时区教训：**读外部 feed 先锚时区再写解析**——FF 公开资料互有 ET/UTC 讹传（Chrome 扩展文档称 ET、2016 论坛称 GMT），裁定只能靠多事件交叉锚（发布时刻公知值反推）。

## 验证锚

- check: `TestFFCalPreciseLayerMultiEvent`——同日四场共存/UTC event_ts/src 原文/All Day+Tentative NULL/现行径仍落 12-10/重拍幂等/种子共存
- check: `TestMacroShadowAuditWindows`——FOMC 溢出日 overlap=0 freed=1440 spill=2b、CPI 同日 overlap=2b freed=1440-2b、upsert 幂等（相对日防时锚）
- check: `TestMacroEventTSSeedCoexist`——day| 键数=md_macro_event 行数、ffcal 后 NULL 行零丢失
- check: gradgate_test macroEventGate 锚（爆点日拦/无事件日放）回归绿——闸零改
- ref: O-99178（lane=direct）

## 反证条件

- check: FF feed 时区若改版（如改发 ET）——src_tz 字段与 ffEventTSUTC UTC 解析须同步重锚，event_ts 全错=精确层变精确错误
- check: md_macro_event_ts 出现 event_ts 非 NULL 但 src_time 为 All Day/Tentative（伪造时刻）
- falsifies_when: 宏观闸升级消费精确层（spec 明禁本票切换——届时本层转正需另票评审）

## 适用边界

精确层只覆盖 ffcal High+macroKind 事件（fomc/cpi/nfp 词族——macroKind 不查 ccy，CNY CPI 理论同命中=现行闸既有口径本层如实记录 ccy 列备查）；Medium/Low 事件本已走 md_ctx_fact payload 全字段（Date/T 原文在内）不重复入层。ffDate ET 误读是**现行冻结语义**非本票修正对象——影子审计量化其偏差，闸切换归后续票。种子行（官方历 date 粒度）永无 event_ts——精确窗对照只对 ffcal 喂入事件成立。

## 伴生量表（T-0332 强制）

- gauge_name: macro_shadow_freed_min_day
- class: 谱系待归
- query: SELECT sum(freed_min) FROM md_macro_window_audit WHERE buf_min=60 AND day_blocked AND run_ts>now()-interval '7 days'
- threshold: 指示性（现行日粒度相对候选 ±60min 精确窗的过封分钟合计——非零=日粒度粗糙度量化在案；口径=近 7d 审计 run 最新行聚合）
