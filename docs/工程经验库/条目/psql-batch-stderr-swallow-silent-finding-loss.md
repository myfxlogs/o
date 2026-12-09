---
schema_version: 2
id: psql-batch-stderr-swallow-silent-finding-loss
kind: pitfall
status: verified
keywords: [psql, stderr, 静默吞, concat_ws, text拼接, 类型错, 批查, finding断供, cos_scan]
risk: high
source: 工单O-99600——cos_scan INTAKE 门铃实证：open=99/prio1=1 仍零 finding
---

# psql 批查 stderr 吞掉 + 拼接串单竖线 typo = finding 整族无声断供

## 判式

批量 SQL（多 SELECT 一次 psql 会话）里**任一语句错**时：无
`ON_ERROR_STOP` → psql 继续跑余下语句、rc=0、stdout 只缺该行；
若调用侧再 `2>/dev/null` → **错误面全灭=静默缺行**。下游按行存在性
驱动 finding/告警时，该类 finding 永久静默缺席，且无任何报错面。

## 实证（O-99600）

`cos_scan.sh` PGSQL 批查 INTAKE 行拼接写成 `open_n|'|'||p1`——
字段间**少一个 `|`**（`|`+`'|'` 字面量被解析成单竖线操作符
`bigint | unknown`），PG 报 `operator does not exist: text | unknown`；
`ssh ... psql 2>/dev/null` 把 ERROR 吞光 → `ops_cto_intake` 积压
open=99/prio1=1 全程零 `intake:backlog` finding，门铃设计落地即哑。

## 修法（spec 钦定最小径）

- 行拼接用 `concat_ws('|',k,a,b,c)`——异型列（bigint/int/text）
  免逐字段 `::text`，且结构上无「漏一个操作符」病灶面；
- psql stderr **不吞**——直通脚本 stderr（cron 落日志、手动跑即见
  `ERROR:` 行）；`ON_ERROR_STOP` **勿加**——批查一语句错不应杀全批
  （宁缺一行不缺全表，resilience 优于 fail-fast 于此场景）。

## 推广

- 任何「SQL 批查→逐行驱动告警/finding」的壳件：stderr 吞掉=把
  「查无此行」和「查询本身错了」压成同态——必留错面；
- 行级键值拼接一律 concat_ws 或显式 `::text` 链——手写 `||` 链在
  混型列上靠运气，漏操作符不报语法错只报类型错，更难肉眼发现；
- 验收锚：拿真库手工跑该 SQL 一次（不经壳），ERROR 当场现形。
