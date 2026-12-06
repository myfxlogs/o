---
schema_version: 2
id: shell-empty-override-colon-default
kind: pitfall
risk: high
status: verified
keywords: [shell参数展开, 显式空值, 测试隔离, DSN, 桩测污染, ops_event]
scope: [脚本测试, 部署reconcile, 事实账写径]
summary: 'shell `${VAR:-default}` 把「显式设为空」也当缺省——测试用 `O_PW_DSN=` 想禁写库却回落读真 DSN，桩测把假动作写进 ops_event 真账。测试缝若允许显式空，必须用 `${VAR-default}`（无冒号）区分 unset 与 empty。'
first_seen: 2026-12-06
last_verified: 2026-12-06
skills: []
evidence_refs:
  - type: code
    ref: scripts/pipewatch_reconcile.sh（O_PW_DSN 显式空语义）
  - type: ops_event
    ref: 外席值守冲正行——pipewatch-sync #74517-#74519/#74531-#74534/#74590-#74593 为桩测污染非真实部署
---

# shell 显式空覆盖被 `:-` 吞掉——桩测写进真账

## 坑形

shell 参数展开：

```bash
${VAR:-default}   # unset 或 empty 都用 default
${VAR-default}    # 只有 unset 才用 default；empty 保持 empty
```

测试缝常见写法是「默认读真 env，显式给空表示禁外部副作用」。若实现误用
`:-`，调用方传 `O_PW_DSN=` 仍会读 `/opt/o-research/env` 真 DSN——
桩测物理件全隔离了，最后却在簿记段把假动作写进 `ops_event` 真账。

## 实案

O-70100 `pipewatch_reconcile_test` 以 `O_PW_DSN=` 意图禁写库；实现用
`${O_PW_DSN:-...}`，空值被当缺省，fixture 中 runtime/unit/start/show 假动作
陆续落成 `pipewatch-sync:*` 真 `ops_event` 行。append-only 不可删，
只能补冲正说明行。

## 正解

- 测试缝语义先声明：`unset=走默认`、`empty=显式禁用`。
- 需要区分两者时一律用无冒号 `${VAR-default}`。
- 桩测放 psql 桩并断言零调用，不能只看输出 rc。
- 若真账已污染：append-only 禁删，落冲正说明行载受影响 id 集。
