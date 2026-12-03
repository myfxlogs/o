# 研究触发链审计正本（research-intake-audit）

工单 O-60480 / 波次二 E1。研究员席四触发「信号在案→唤起→收口产物」
闭环的机读判据矩阵 + shadow 审计拍契约。本件=canon：判据改动先改本件，
`scripts/cognition/research_audit.sh` 是本件的机检实现（细胞件，
`dispatch_research.sh` 每拍同宿主调用——只审计不唤起、不改研究行为）。

## 一、四触发机读矩阵（协议/事实面——全部经生产实证非文档断言）

| 触发（spec 四类） | 信号源（机读谓词） | 去重键 | 唤起径 | 结果账 | 死信/重试/抑制语义 |
|---|---|---|---|---|---|
| ① intake_dry | `ops_event` `event='升件'` `esc_scope='intake_dry'`（探测席落，append-only 永存；`ops_esc_pending` 是其 7d 视图） | `esc#<ops_event.id>` | `研究机/唤起` note `trigger=` 段 | `研究席/会话收口` note `unit=`+`触发=`+`产出=`；`研究席/处置` 源普查行；`fin_opp_hypothesis` 窄门卡 | 销件=处置/恢复行引 `升件#<id>`；视图 7d 窗外=dispatch 永不再扫（esc_view_expired） |
| ② breed_dry | 同上 `esc_scope='breed_dry'`（育种序前置——变异器非枚举器） | `esc#<id>` | 同上 | 同上 | 同上 |
| ③ venue新品 | **无机检面**——SKILL 钦定人工注入口：`ops_ticket_desk` OPEN 票 `note~'^研究席[:：]'`（决策席/CEO 手动代发同类事件同径） | `tk#<ticket.id>` | 同上 | `研究席/工单`+`升件`（ticket=<tkid>）销票径 | 票 `closed=true` 未唤=被他径收走（ticket_closed）；OPEN 超宽限未唤=unclaimed_open |
| ④ 求知票 | `ops_ticket_desk` `note~'^求知[:：]'`（muse/处置会话立票） | `tk#<id>` | 同上 | 同上 | 同上 |
| （附）T-0300 venue 达阈 | `fin_venue_candidate` `state='recommended'`——SKILL 触发①注册清单的机检面，spec「venue新品」的近亲机器径 | `venue=<name>`（`last_request_at` 后新唤起才算新 fire） | 同上 | 注册清单交付走会话收口/升件 | state 无历史表——审计只见当前 recommended 快照，迁出态不可回溯（盲区见 §四） |

**唤起链实证**（`scripts/cognition/dispatch_research.sh`）：
信号扫→源键去重（`ops_event seat='研究机' event='唤起'` note `trigger=` 段）
→空扫簇退避（2h 唤起≥3∧研究产出=0 本拍退）→单飞闸（active
`o-research-*.service` 退）→`budget_gate.sh research`→advisory lock 7973
跨机单飞+30min 在飞判据→`systemd-run o-research-<ts>`（COG_ROLE=research，
RuntimeMaxSec=7200）。唤起行载 `unit=`+`trigger=` 全键表。

**结果账实证**：会话尾 `研究席/会话收口` note=`unit=<unit> 触发=<键表>
产出=<摘要>`——`触发=` 段逐键列出本会话认领的触发键，是逐键归因的
唯一权威面；`研究机/唤起果`（rc/reason/dur）与 `唤起败` 记会话生死。

## 二、trigger_audit 判定契约（审计拍输出语义）

每信号一行分类（stdout `AUDIT sig=… outcome=… reason=…`）+ 条件落账
一行 `ops_event seat='探测席' event='量表' ticket='research_trigger_audit'`。

**outcome 闭集**（spec 四值为骨架，扩展值显式登记）：

| outcome | 判据 | reason 枚举 |
|---|---|---|
| `researched` | 有唤起∧会话收口 `触发=` 段含本键前缀 | `closeout_reported`（artifact_ref=收口行 id） |
| `unreported` | 有唤起∧收口在案但 `触发=` 不含本键 | `key_absent_in_closeout` |
| `empty` | 有唤起∧唤起果在案∧零会话收口 | `no_research_closeout` |
| `error` | 唤起败在案∨唤起超 3h 无收口无唤起果 | `spawn_failed`/`missing_closeout` |
| `suppressed` | 未唤起∧有可审计收走理由 | `esc_disposed`（处置/恢复引升件#id 晚于信号）/`ticket_closed` |
| `missing` | 未唤起∧无收走理由∧超宽限 | `unclaimed_pending`/`unclaimed_open`/`unclaimed_recommended`/`esc_view_expired` |
| `pending` | 未唤起∧age≤宽限（2h）或在飞会话未收口 | `awaiting_grace`/`in_flight` |

**量表行字段**：`win=<窗>d sig=<信号数> claimed=<已唤数> res/unrep/
empty/supp/miss/err/dup/pend=<分类计数> lat_avg_s/lat_max_s=<唤起延迟>
kinds=<kind:d/c/r/u/e/s/m/er/dp;…> miss_refs=/err_refs=/dup_refs=`
（kind 桶序=det/claimed/res/unrep/empty/supp/miss/err/dup；refs=异常信号
key 清单截 8——missing≠success 的可查面）。

**落账判据**（差分契同 unit_watch——常态静默零写防账洪）：
异常集指纹 `anom_key`=miss/err/unrep/dup refs 排序去重 md5 前 8——
首报∧异集变更∧末行>24h 三态才落一行 `量表/research_trigger_audit`；
同异常集持续=首报已在案不重写（恒漏信号不刷账洪），超 24h 基线刷新
保覆盖率可答。零异常仅每日基线/从无补写。`AUDIT_DRY=1`/`RES_DRY=1`=只打印不落账。

## 三、审计实现要点（与 dispatch 语义的分歧——发现件非缺陷修复）

- **键匹配=token 前缀全等**：唤起 note `trigger=` 尾段按空格分词，
  token 以 `esc#<id>:`/`tk#<id>:`/`venue=<name>:` 前缀命中。dispatch
  去重正则 `trigger=<key>([^0-9]|$)` 只锚 `trigger=` 后**首键**——
  同拍多信号唤起的第二键起 NOT EXISTS 不认、会重唤（dup 审计面会实证）。
  审计按 token 语义判「真被取走」——宁可与 dispatch 去重面分歧于
  audited 侧，不向 dispatch 语义妥协（妥协=把 bug 固化成判据）。
- **逐键归因**：多键唤起共 `unit=`——结局归 unit 后以收口 `触发=` 段
  token 前缀判本键是否被会话认领（`unreported`=唤起带走但收口不认=
  可疑面）。
- **tk 键含空格/注记**：`tk#<id>:` 前缀匹配天然免疫 `left(note,40)`
  注记里的空格/正则元字符——不用全键等值不引方言坑。
- **宽限常量**：`AUDIT_GRACE_S=7200`（拍距 15min×8）、
  `AUDIT_CLOSEOUT_S=10800`（RuntimeMaxSec 7200+余量）、
  `AUDIT_WINDOW_DAYS=7`（esc 视图同界）。

## 四、审计盲区（诚实登记——判读量表时必读）

1. **venue state 无历史**：`fin_venue_candidate` 只存当前态——
   recommended→迁出不可回溯，迁出前的漏唤已不可见；审计 venue_rec
   桶只覆盖「当前仍 recommended」的信号。
2. **dispatch 瞬态抑制无痕**：空扫簇退避/单飞闸/budget_gate/主机钉位
   的跳过不落行（钉位拒唤落 `唤起败` 例外）。超宽限未唤一律记
   `missing`——退避本义「下一拍再验」，持续 missing=真漏。
3. **esc 视图 7d 窗**：`ops_esc_pending` 只扫近 7d 升件——更老未唤
   信号 dispatch 物理不可见，审计记 `esc_view_expired`（missing 子类）。
4. **产出强度不判**：`researched`=收口自报认领（会话说了算）——
   「交付质量/净正收益实例」是研究员考核面非本审计面（SKILL 考核=
   净正收益实例数，归 `tools/hypo metrics` 账）。
5. **跨机时钟**：唤起/收口 ts 全为 PG `now()` 服务器时——单时基无漂移面。

## 五、接线与运行

- 调用点：`dispatch_research.sh` 主机钉位闸后、触发扫前（每拍必经——
  含零触发拍/退避拍，漏检面不缺席）。`|| true` tolerate 锚在案。
- 手跑：`REPORT_ENV_FILE=/opt/o-research/env scripts/cognition/research_audit.sh`
  （`AUDIT_DRY=1` 干跑）。
- 桩测：`scripts/cognition/research_audit_test.sh`（stub psql 词面分派）。
