---
schema_version: 2
id: venue-namespaced-key-vs-bare-sym-consumer
kind: pitfall
risk: high
status: verified
keywords: [mt5_swap, venue前缀, key命名空间, 裸sym, xvenue.map, carry_diff, 静默缺席, O-49278, fin_0257, O-37448]
scope: [internal/mt5, internal/research/sigdist, internal/portfolio/lifecycle, md_signal键域]
summary: 生产端给键加 venue 命名空间（exness 裸锚+他户 venue:sym）后，
  持裸 sym 的消费端 key=$1 直查结构性 miss→行静默缺席无告警；修法=
  消费侧统一 SwapKeyOK 双形解析（裸键精确优先+右段全键），禁各处
  平行第二套。
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: []
evidence_refs:
  - type: commit
    ref: O-49278
  - type: doc
    ref: internal/mt5/swapkey.go
  - type: server_fact
    source: postgres
    query: "SELECT key FROM md_signal WHERE kind='mt5_swap' AND key LIKE '%:%'"
    observed_at: 2026-11-30T09:00:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

`md_signal kind='mt5_swap'` 写径 fin_0257/O-37448 户命名空间：
exness=裸 sym 存量键（BTCUSDm），他户=`venue:sym` 前缀
（xmglobal:BTCUSD#——217/586 键实证）。而 `bridge.xvenue.map`
值与下游注册表持**裸 sym**（BTCUSD#）——sigdist writeCarry/
mt5Mid、lifecycle swap 快照/摊提共 5 处 `key=$1` 直查全部 miss
→ carry_diff 行静默不产（单边缺席如实径把 miss 吞成"正常缺席"，
零告警零升件，蒸馏域饿死实证=升件#49211）。

## 根因

**键域演进只改了生产端**：O-37448 给非 exness 户加前缀保跨户同名
不互踩（正确决定），但消费端五处查询按"键=sym"旧假设写死——
命名空间是写侧的消歧手段，读侧拿不到 venue 上下文时必须解析
而非直查。"缺席如实"fail-closed 语义把结构性 miss 和真缺席
混为一谈——没有任何面能区分"键不存在"与"键形不匹配"。

## 修法

`internal/mt5.SwapKeyOK` 单实现双形解析：
`key=$1 OR right(key,length($1)+1)=':'||$1`——裸键精确优先
（exness 存量语义不动），右段全键次之（right() 定长比对，
LIKE 万能符注入面零）；多 venue 同名符 `ts DESC` 决胜定序。
五处消费点统一走它，meta 载荷仍记裸 sym（消费键域不变）。

## 判例

bridge-predicate 判例族同型第三发变体——「写侧键域演进，读侧
谓词域未跟」：凡给存储键加命名空间/前缀的变更，必须同 commit
审计全部 `key=` 消费点；"缺席如实"径要能区分真缺席与键形错配
（本案教训：miss 被当正常缺席静默吞了整个蒸馏族）。

## 残留盲区（进言在案）

`mt5.MatchSymbol` 对 `venue:sym` 前缀键不剥前缀——影子臂 catalog
匹配对 XM 符结构性不可见（提名层盲，非本票 scope）。
