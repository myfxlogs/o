---
schema_version: 2
id: ops-act-trigger-word-quoting
kind: pitfall
risk: medium
status: verified
keywords: [ops_event_act, 触发词, 挂起条件, 挂起解, 引述触发, suspend投影, 处置行措辞, regex无豁免, 工单53748, 簿记事故]
scope: [ops_event 处置行措辞纪律, ops_act_parse 触发词面, suspend/resume 投影, 簿记纠偏]
summary: ops_act_parse 纯 regex 触发无引述豁免——处置行引述/讨论「挂起条件=」词面本身即触发 suspend 投影。实证工单#53748 簿记事故：接续行误用挂起措辞→suspend；纠偏行引述原词面解释→再触 suspend 两连；净行（挂起解= 且不含挂起条件字面）才 resume 成功。处置行提述触发词须拆字/代称，禁字面引述。
first_seen: 2026-12-02
last_verified: 2026-12-02
skills: []
evidence_refs:
  - type: task
    ref: 工单#53748（ledger-mtm-upl-staleness-alignment——簿记事故在案）
  - type: doc
    ref: migrations/fin_0191_ops_event_act_table.sql（ops_act_parse WHEN 序）
---

## 事实/症状

工单#53748 接续锚行措辞含「挂起条件=工期不敷」→ops_act_parse
regex `p_note ~ '挂起条件='` 命中→act=suspend 投影，P2 逾期票
被踢出 workable 池。发现后写纠偏行，文中引述「前行挂起条件
措辞误」——**字面再现触发词**→第二发 suspend。两连后方悟：
写不含触发字面的净行「挂起解=复办——（不引原词）」才 resume。

## 根因

ops_act_parse 是 append-only 流上的纯 regex 投影器（fin_0191）：
只看词面不看语义、无引述/转义/否定豁免，WHEN 序优先匹配
suspend 先于 resume。这是机制钦定形（机读键文化同 证=/级=P），
不是 bug——但意味着**词面即扳机**，凡触发键在行文任何位置
出现（含引述、含解释、含否定「不要写挂起条件=」）都发射。

## 正形/纪律

- 处置行需要**提述**触发词面时拆字或代称：「挂起x条件」「该
  键面」「前置键」——禁 `挂起条件=`/`挂起解=`/`销——` 等字面
  完整再现（unless 有意触发）。
- 写 suspend/resume/销 类簿记行前默念 WHEN 序：挂起条件先于
  挂起解匹配——同行两含=suspend 胜。
- 纠偏 suspend 事故的净行形制：只含 `挂起解=` 触发词+成因
  代称叙述，全文 grep 一遍其他触发键面再插。
- 同类键面清单（fin_0191 WHEN 链）：挂起条件=/挂起解=/接续/
  销——/回执——写簿记行等价于编程，词面即代码。
