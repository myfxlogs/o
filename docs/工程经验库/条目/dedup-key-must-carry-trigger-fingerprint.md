---
schema_version: 2
id: dedup-key-must-carry-trigger-fingerprint
kind: pitfall
risk: medium
status: verified
keywords: [regime_digest, 去重键, fp, dedup, 白唤, regime_due, regime_score, 样本饿, O-47126, ops_event量表]
scope: [scripts/cognition, ops_event量表写径, 唤起-产出闭环]
summary: 去重键只含「产出签名」不含「唤起指纹」=稳态指纹漂移下
  永不产出——唤起闸每拍复火白唤+下游对拍样本饿；键须扩三元
  （签名+置信+fp），指纹变=新读数可落。
first_seen: 2026-11-29
last_verified: 2026-11-29
skills: []
evidence_refs:
  - type: commit
    ref: O-47126
  - type: doc
    ref: scripts/cognition/regime_prompt.md
  - type: doc
    ref: scripts/cognition/regimedigest.sh
  - type: server_fact
    source: postgres
    query: "SELECT id,ticket,note FROM ops_event WHERE ticket IN ('regime_digest','regime_due') ORDER BY id DESC"
    observed_at: 2026-11-29T14:50:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

工单#47126：`regime_due` 到期闸（fp 变∧末读数龄>2h）每拍唤起
唤知会话，但 `regime_digest` 产出契去重键只有（标签,置信）——
稳态期 `liq_ease+risk_off conf=high` 签不变而 fp（md5 行情指纹）
持续漂移→新读数被 24h 去重窗抑下→digest 不落→末读数续陈→
到期闸条件恒真=**每拍复火白唤**，且 `regime_score` 对拍段无新
样本可评分（样本饿）。实证：due#46451(fp=1510330a,11-29 03:46)
唤起后末 digest 仍 #46153(fp=b12b55af,01:44)，零产出。

## 根因

去重键建模错：把「读数签名」（标签+置信）当全集，漏了「唤起
指纹」fp。fp 变=新市场状态证据=对拍段需要的新样本——签同
≠读数同。闭环语义断在：唤起侧以 fp 异为到期判据，产出侧却以
签同为抑制判据，两判据不同域=结构性死循环。

## 判据/修法

- **去重键=签名+唤起指纹三元**（本案=标签,置信,fp）：任一变
  =新读数可落；全同窗内=抑。产出契 `WHERE NOT EXISTS` 加
  `note LIKE '%fp:<本fp前8位>;%'`（`;` 右界防 hex 前缀误中）。
- **设计律**：凡「唤起因→产出→下游消费」闭环，产出侧去重键
  必须覆盖唤起侧判据的全部变量——唤起判据变而产出判据不变
  =白唤环。写产出契时先问：唤起闸看什么？键里有没有它？
- **验收对拍**：fp 新+签同→谓词 EXISTS=f 可落；fp 同+签同→
  EXISTS=t 抑不双落（生产库实测三断言全过）。
