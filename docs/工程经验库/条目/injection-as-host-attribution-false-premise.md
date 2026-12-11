---
schema_version: 2
id: injection-as-host-attribution-false-premise
kind: pitfall
risk: high
status: verified
keywords: [宿主归属判据, 注入面误用, 假前提, T1Surface, restGet, 42P01, 批毒连坐, O-100021, SG瘦件, 双判闸]
scope: [采集面, 装配层, 写面闸, 批写]
summary: 依赖注入（restGet/AttachX）证明的是「读件可用」不是「本宿主是该写面归属」——拿注入面当宿主归属判据=假前提；宿主归属须显式标记（装配层置位）+目标表存在实证双判，缺一面闲。
first_seen: 2026-12-11
last_verified: 2026-12-11
evidence_refs:
  - type: ops_event
    ref: "O-100021 急案背景（2026-12-11 02:11-02:15Z insertBatch 42P01 连丢批）"
---

# 注入面≠宿主归属：restGet 在册不等于 T1 写域在册

**坑形**：`okxws.NewCollector` 被 cmd/collector（OCI 全量）与 cmd/core
（SG 瘦件）共用。O-100007 设计时假定「SG 不注 restGet→T1 订阅/回填
双臂以 restGet==nil 归零」——但 #13065③ 给 SG 装配层加了
`attachLocalWritePred→AttachRestGet`（日K史面回填读件），假前提
静默失效：restGet!=nil 不再能区分宿主。cohort 册（app_config
md.t0.cohort）是 fin→PG-md projector 镜像，SG 侧同样在册非空→
SG 订 candle1m/5m+跑回填臂→写 md_klines_1m/md_t1_backfill 等
md_1122 四表——SG 库无此四表→insertBatch 42P01，pgx Batch 隐式
事务一句坏全批弃，ticks/funding 连带饿死（2026-12-11 实证）。

**判据**：
- 宿主归属判据必须**显式声明**（装配层置位，如 `T1Surface`/`FullSub`
  同型），禁拿「某依赖恰好注入/恰好缺席」当归属代理——注入面会为
  别的功能（此处日K回填）而存在，代理判据随功能演化静默腐化；
- 写面闸=宿主标记∧**目标表存在实证**（to_regclass 同 search_path
  解析与 INSERT 同径）双条件——表缺席=部署错位/域不属，臂闲不
  虚构（迁移在途窗自复，60s 缓存长拍重试不装死）；
- 批写面防御副件：pgx Batch=隐式事务「一句坏全批弃」——混合桶批
  必须有隔离兜底（批败→逐句 Exec，败句弃计闸+返 err 触发既有
  重试径），否则任一新表/新句型上线即成全场毒。

**对照既有**：`deployed-not-running-behavioral-verify-gap` 管部署
验收深度（deployed≠running）；本条管**运行时面归属判据**——同一
「壳活魂死/面在域错」病族的判据层根因。

**修法向（O-100021 已落）**：`t1WriteGate`=T1Surface∧restGet∧
t1TablesReady（md_klines_1m/5m+md_t1_backfill+md_oi_hist 四表）；
cmd/collector 置 T1Surface=true，cmd/core 天然缺席；insertBatch
批Stmt 两阶段（快径单批+隔离兜底逐句）。
