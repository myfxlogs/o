---
schema_version: 2
id: gnu-cut-c-multibyte-invalid-utf8
kind: pitfall
risk: high
status: verified
keywords: [GNU cut, cut -c, UTF-8, 多字节, awk substr, PG invalid byte sequence, digest 截断]
scope: [shell, logging, ops_event, deployment tooling]
summary: GNU cut -c 即使 LC_ALL=C.utf8 也按字节截而非按字符截；截到多字节字符中段会产非法 UTF-8，PG text 插入整句拒掉——日志digest/事实账截断须用 UTF-8 locale 下 gawk substr 等真字符界工具并回归验证
first_seen: 2026-12-01
last_verified: 2026-12-01
skills: []
evidence_refs:
  - type: doc
    ref: scripts/land_queue.sh
  - type: server_fact
    ref: "2026-12-01 实证 printf '❌abcdef' | LC_ALL=C.utf8 cut -c1-2 只输出 e2 9d；psql 报 invalid byte sequence for encoding UTF8"
---

# GNU cut -c 不是 UTF-8 字符界截断器

## 病灶

`cut -c` 的字面选项像 characters，但 GNU coreutils 9.4 实证：

```bash
printf '❌abcdef' | LC_ALL=C.utf8 cut -c1-2 | xxd
# e2 9d —— ❌ 的前两个字节，非法 UTF-8 半成品
```

即使显式 `LC_ALL=C.utf8` 也仍按字节切。把这种截断器用于日志 digest、
ops_event note、SQL 文本，多字节字符（中文/❌/⏎）落在边界即产非法
UTF-8；PG server encoding=UTF8 会整句报：

```text
ERROR: invalid byte sequence for encoding "UTF8"
```

结果不是少一个字符，而是**整行事实账/失败账写不进去**，最需要诊断的
失败路径反而失明。

## 判据

- 截断入 PG text 的日志/ digest 必须按字符界，不得按字节界；
- 不得凭 `cut -c` 选项名或 locale 注释假设多字节安全——用 emoji 边界
  实证；
- 可用形态：目标机已验 `gawk` 时
  `LC_ALL=C.utf8 awk -v n="$n" 'NR==1{print substr($0,1,n)}'`；
- 回归测试必须把多字节字符精确放到截断边界，并对 digest 做 UTF-8
  合法性校验（如 iconv 往返）。

## 修法在案

`land_queue.sh` `lq_fail_digest` 截断从 `cut -c` 改 `lq_cut_chars`
（gawk substr）；`land_queue_test.sh` 用「❌ 恰落第 220 字符」桩回归，
断言完整 emoji 在 digest 内且 digest iconv UTF-8 往返合法。
