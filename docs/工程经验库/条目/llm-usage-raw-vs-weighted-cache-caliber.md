---
schema_version: 2
id: llm-usage-raw-vs-weighted-cache-caliber
kind: pitfall
risk: medium
status: verified
keywords: [prompt_delta, cached_delta, cache_discount, weighted口径, 巨烧判据误报]
scope: [唤知面, cognition 预算闸, LLM 用量账, breaker_heal 事故判]
summary: LLM 用量两口径不可混——raw prompt_delta 含 cache-read（实测占 94-96%），raw 阈值判烧=常态误报；帽制/事故判必用 weighted=(prompt−cached)+cached×cache_discount（run.sh L1 成本加权钦定口径）。12-05 实证：全员 raw 7-9.6M 而单场 weighted 峰值仅 1.47M，raw>5M 判据会把正常日全判事故型
evidence_refs:
  - type: doc
    ref: scripts/cognition/breaker_heal.sh
  - type: doc
    ref: scripts/cognition/run.sh
  - type: doc
    ref: /opt/o-research/prompts/O-70020-breaker-selfheal.md
  - type: server_fact
    source: postgres
    query: SELECT session_id, sum(GREATEST(prompt_delta-LEAST(cached_delta,prompt_delta),0)+LEAST(cached_delta,prompt_delta)*0.1) FROM fin_llm_usage WHERE ts>='2026-12-05' AND ts<'2026-12-06' GROUP BY session_id ORDER BY 2 DESC LIMIT 1
    observed_at: 2026-12-06T00:50:00Z
    server_revision: ""
    response_hash: ""
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: []
---

## 事实/症状

`fin_llm_usage.prompt_delta` 是**含 cache-read 的 raw 口径**——单场
prompt_delta 7-9.6M 在 12-05 是常态（cache 命中占 94-96%，fresh 仅
0.1-0.5M）。凡拿 raw prompt_delta 对阈值判「烧钱/巨烧」，必然把
正常运行日全判事故。

## 根因或策略解释

LLM 计费/成本语义=未命中部分全价+命中部分折扣价。raw prompt_delta
把 cache-read 按全价计入，与真实成本背离一个数量级。系统内钦定的
加权口径（run.sh 在飞帽 L1 判例、`cognition.inflight.cache_discount`
折扣键，缺省 0.1）：

```
weighted = (prompt_delta − min(cached_delta, prompt_delta))
         + min(cached_delta, prompt_delta) × cache_discount
```

事故判/帽制判/成本核算一律走 weighted；raw 只用于「上下文总量」
类观测（context_input_tokens 语义），禁作钱径判据。

## 处置

- 判烧/判事故/判帽杀一律 weighted 口径（breaker_heal.sh 事故型②
  单场巨烧判例：置位日 session_id 维 sum(weighted)>5M；折扣键缺省
  0.1 钉值、键坏=1.0 全价维现状——事故判宁严勿宽）。
- 折扣键 `cognition.inflight.cache_discount` 读败/缺席=0.1；坏值
  （非 [0,1] 数）=1.0 保守全价。
- raw prompt_delta 可继续用于量表观测面（cognition_daily prompt=行
  即 raw 口径——观测非判据，读者须知其含 cache）。

## 证据

- check: 2026-12-05 fin_llm_usage 单场 weighted 峰值实测
- result: max(w)=1,469,112 tok（远低于 raw 表观 7-9.6M 与 5M 判据线）；
  raw>5M 判据下当日全员会误判事故型
- ref: ops_event#73572（cognition_daily 量表行 prompt=108148814 raw
  口径在案）；breaker_heal.sh weighted SQL 段；O-70020 案情档

## 反证条件

- check: cache_discount 调至 1.0（cache 全价化）后重测同日数据
- falsifies_when: venue/模型面改为 cache 不计入 prompt_delta，或
  cache_discount 常态≈1——此时 raw≈weighted 本条目失效退役

## 适用边界

- 仅 LLM token 用量面（fin_llm_usage/sessions.db metrics）；
  非 token 计费维度（steps/wallclock/USD 直计）不在此口径。
- weighted 公式钉死 min(cached,prompt) 防 cached>prompt 异常行
  负 fresh；session_id 维聚合=单场口径，多场累计须另行声明。

## 伴生量表（T-0332）

- gauge_name: cognition_daily（ops_event 量表行——prompt=raw 口径
  在案，判读须配 weighted 复算）
- class: n/a
- query: SELECT note FROM ops_event WHERE event='量表' AND
  ticket='cognition_daily' ORDER BY id DESC LIMIT 1
- threshold: n/a（观测面非阈值闸——weighted 复算判据在 breaker_heal
  事故型②，>5M 升件）
