---
schema_version: 2
id: llm-wake-no-budget-gate
kind: pitfall
risk: high
status: observed
keywords: [自主LLM唤起, 预算闸, 续会话上下文膨胀, 97唤起, 19.34M prompt, disable timers 冻结, O-59240, cognition-economics]
scope: [唤知面, 五类 dispatcher, 用量账]
summary: 自主 LLM 唤起无统一预算闸——24h 97 次唤起+续会话上下文膨胀至 19.34M prompt tokens（16.85M cached 反复继承），仅靠人工 disable timers 冻结缺持久化 trip；修法=P0 三件：fin_llm_usage 用量账（export 水印 delta，压缩重置 delta=cur 禁负，重复 total 不双计）+budget_gate.sh 五 dispatcher 唯一判径（autonomy/tripped/日 sessions/日 prompt 四判 fail-closed）+破限机械置 tripped=true 只停不复（复机=业主显式复位，LLM 会话自复位结构性绝根）
first_seen: 2026-12-03
last_verified: 2026-12-03
skills: []
evidence_refs:
  - type: doc
    ref: /opt/o-research/designs/cognition-economics.md
  - type: code
    ref: scripts/cognition/budget_gate.sh
  - type: ops_event
    ref: llm-freeze-budget-rootfix
---

## 病灶

24h 后台唤起 97 次（cognition 86/worker 11），79 场收口里 38 场零处置/面净；
续会话 export 累计 19.34M prompt/193 steps（16.85M cached——成本主源是反复
继承上下文非答案生成）。无统一预算闸：autonomy 无总开关、无用量账、无 trip
持久化——唯一止血=人工 disable timers，无业主复位分离、无账本。

## 根修形（P0）

- 唤起面任何 spawn 前过统一闸：五 dispatcher 同一 `budget_gate.sh`，
  四判 autonomy.enabled∧tripped=false∧日 sessions∧日 prompt_delta，
  读败/缺键=block fail-closed，禁第二套判径。
- 停机权/复机权分离：破限=机械置 tripped=true+参数调整行；闸只停不复，
  LLM 会话不得自清 trip。
- 用量账先立后判：export final_metrics→水印 delta 落 fin_llm_usage；
  export 坏=usage_unreadable 升件+禁续标（不虚构零成本）。
- block 走量表非升件（10min 节流）——升件自喂唤结构性绝根。

## 免疫点

- 冻结期 autonomy.enabled=false 种子不变——施工不得解冻；
  dry-run 同过闸报判词（观测面不 spawn）。
- 机械件（探测/采集/部署/账）不经此闸——armed 条件单零影响。
- 测试禁真烧：stub devin+stub psql 全谱，block 时 devin spawn 恒 0。
