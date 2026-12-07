---
schema_version: 2
id: utf8-bytecut-invalid-sequence
kind: pitfall
risk: high
status: verified
keywords: [UTF-8, cut, 截断, invalid byte sequence, ops_esc, deploy_watch]
scope: [scripts/deploy_watch.sh 升件note尾串截断, shell文本管道, PG UTF-8写径]
summary: GNU cut -c 对中文/emoji日志实按字节截，尾端可留半个UTF-8字符；半截字节进psql/PG即invalid byte sequence，ops_esc主/兜底同串双写败并形成「esc写径断」假相。文本截断必须按UTF-8字符保界。
first_seen: 2026-12-06
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: ops_event
    ref: "#76168 deploy_esc_missing——态=部署败但deploy_blocked无未销行；同拍心跳载 esc缺 esc写败"
  - type: ops_event
    ref: "#76198 deploy_blocked——不含长中文败尾的简化note同窗口写入成功，排除DSN/ops_esc函件全断"
  - type: code
    ref: scripts/deploy_watch.sh——deploy_image/oci_arm 失败尾串截断统一改utf8_clip保界
---

# UTF-8 半截字节会让升件写径「假断」

## 病灶

`deploy_watch` 把部署失败尾串塞进升件 note 前用 `cut -c1-120`
截断。GNU cut 的 `-c` 在该运行面实按字节截；中文/emoji 混合日志
在第 120 字节处可切开一个 UTF-8 字符，留下孤立的 leading byte。
该字节序列经 `psql -v` 送入 PG 后触发 `invalid byte sequence for
encoding UTF8`，主径 `ops_esc()` 与兜底 `escalate.sh` 携带同一坏串，
因此双径同败。

关键误判点：心跳 INSERT 不带这条坏尾串，所以同一拍心跳能落账；
`deploy_esc_missing` 自审看到的是「终态已判但升件缺失」，容易误判成
`ops_esc()` 主写径断裂。实际断的是**文本前处理**，不是函件/数据库/网络。

## 判据

凡 shell 管道把外部日志、中文路径、venue 错误文本截入 SQL/note：

- 禁用 `cut -c` 当 UTF-8 字符截断器；它可能按字节切。
- 截断器必须先按 UTF-8 解码、丢弃非法字节，再按字符数截断；
  输出必须全程可重新编码为合法 UTF-8。
- 验证要拿真实混合脚本/emoji 失败尾串做先红后绿，不只测 ASCII。

## 本案实证

重放串：

```text
❌ [deploy_image] 工作树脏（git status 非空）——commit/stash 后再部署
[deploy_image] 完工投件败（回执缺，不影响部署 rc=1）
```

修前 `deploy_watch_test.sh` 重放：`PASS=101 FAIL=1`，失败项为
「utf8尾串仍esc写败」；修后同案 `PASS=102 FAIL=0`。

## 边界

- 这不是「禁截断」——note 防爆面仍要有长度上限；错的是字节级半字截断。
- 对纯 hash/ASCII token 的 `cut` 不受此案约束；对自由文本、路径、
  外部错误输出一律按 UTF-8 保界处理。
- 同类管道即使今天碰巧能写，也不能以成功个例否证：是否失败取决于
  截点是否落在多字节字符中间。
