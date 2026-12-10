---
schema_version: 2
id: hash-serialization-lossless-canonical
kind: pitfall
status: verified
risk: high
keywords: [snapshot_hash, 幂等哈希, RFC3339Nano, Unix秒截断, canonical sort, 无序集合, phantoms]
scope: [internal/ledger/perfnav, 幂等判据, input_snapshot_hash]
immune_layer: [机制防呆]
summary: 幂等哈希序列化两问——时间精度无损（Unix()秒粒度碰撞→RFC3339Nano）+无序集合 canonical sort（换序异 hash 污染重放判据）。
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: doc
    ref: internal/ledger/perfnav/snapshot.go
source: O-99995 perfnav snapshotHash（CTO 四轮补②——bea87285 驳回轮）
---

# 哈希序列化埋精度与顺序两颗雷（perfnav input_snapshot_hash 实证）

**坑形**：snapshot_hash 用 `SourceTS.Unix()`（秒粒度）入哈希
——同秒不同毫秒的腿快照 hash 相同=输入事实变了判据却说没变；
`phantoms`/`accruedItems` 按入参序直写——同一语义集合换序
产出异 hash=重放判据被序噪声污染（幂等重放误判、official→
rejected 态机闸失灵）。

**修法（序列化面三问）**：
1. **时间无损**：`Unix()`/`UnixMilli()` 都有粒度上限——用
   `RFC3339Nano`（或 UnixNano 限定 1678–2262 域）保全
   ns 级；注意 UnixNano 对零值/越界时间回绕，RFC3339Nano
   全时域安全。
2. **无序集合 canonical**：凡"语义上是集合"的入参
   （声明列表/核销行/未决项），hash 前必须排序到唯一
   次序——排序键=序列化行同字段序，禁依赖调用方输入序。
3. **格式动词对齐**：改序列化类型忘改 fmt 动词（%d→%s）
   =编译期 vet 抓，别留给运行时。

**判读**：凡"同输入同输出"的哈希/幂等设计，问两件——序列
化丢了多少精度？集合次序可控吗？哈希的"同"必须=语义的"同"
非字节的"同"。
