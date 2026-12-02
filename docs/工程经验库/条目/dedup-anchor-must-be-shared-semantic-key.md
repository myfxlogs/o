---
schema_version: 2
id: dedup-anchor-must-be-shared-semantic-key
kind: pitfall
risk: medium
status: verified
keywords: [dedup, 去重锚, evalInst, oppCensus, 升件, 双升件, 共享实体, 行级键, 工单54471]
scope: [internal/portfolio/hunger, 升件去重写径, 派生行去重判据]
summary: 多行派生自同一逻辑实体时，去重键取行级锚（行 inst）而非
  共享语义锚（evalInst/执行腿）=同一实体按行数重复触发——oppCensus
  现货行+perp行同指一收租腿却双升件占 escMax 槽。去重键设计先问
  「触发对象的最小语义实体是什么」，键必须锚到该实体非便利行键。
first_seen: 2026-12-02
last_verified: 2026-12-02
skills: []
evidence_refs:
  - type: ticket
    ref: "工单#54471"
  - type: commit
    ref: fix/54471-54473-54472-audit-hunger
---

## 事实/症状

oppCensus funding 机会评估：universe 内 `ZZZ-USDT`（现货行）与
`ZZZ-USDT-SWAP`（perp 行）各自产出 funding 行，二者 `evalInst` 同指
`ZZZ-USDT-SWAP`（收租执行腿=同一逻辑机会）。escalate 去重 scope 取
`cd.inst`（行键）——两行 scope 各异互不可见，同一机会双升件：
占 escMax 槽位+唤知面噪声翻倍。`evalInst` 字段本为「防双升」设计
存在（eval 臂已评抑制径已按 evalInst 判），dedup 径却未同一锚——
设计意图被实现口径架空。

## 根因

去重键取「手头便利键」（行级 inst）而非「触发对象语义键」。
派生行场景行键天然分裂（同一实体 N 行 N 键），唯共享锚能聚合。

## 判据/免疫

- 写去重/幂等键前先问：触发对象的**最小语义实体**是什么——
  机会/策略/腿/请求？键必须锚到该实体的标识。
- 多行派生同一实体时（现货行/perp 行/双腿行），行键**永不**够格
  做去重锚；找派生链上的共享字段（evalInst/执行腿/请求 id）。
- 同对象的多条判据径（eval 已评抑制 vs dedup 抑复）须**同一锚**——
  两径锚不一致=设计意图架空面，审计核锚一致性非只核单径对错。

## 实证

修前 RED：TestAuditCensusDedupSharedOpportunity n=2 双升件；
修后 n=1 且 scope 归 `ZZZ-USDT-SWAP:funding` evalInst 面。
旧测 TestCensusIdempotentAndGate 曾把双升钉成期望（esc=2）——
病灶行为入测=修正语义须同步更正钉（防「测试即病灶护身符」）。
