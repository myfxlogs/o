---
schema_version: 2
id: plpgsql-param-column-ambiguous-failopen
title: plpgsql 函数内列名撞参数名=ambiguous 静默吞——EXCEPTION fail-open 块把闸判据整段埋掉
kind: pitfall
risk: high
status: verified
keywords: [plpgsql, ambiguous, fail-open, EXCEPTION, ops_esc, 经济闸, 静默失效]
scope: [migrations/fin_*.sql, internal/platform/escpost/escpost.go]
source: 工单O-99540——恢复 fin_0336 经济闸时实测预算闸从不生效；根修 fin_0336 原生同病灶（生产自落地起预算闸即死）
---

# plpgsql 参数名撞列名 → ambiguous → EXCEPTION 静默吞 = 闸假死

## 判式

PL/pgSQL 函数体内 SQL 语句引用的名字同时命中**列**与**函数参数/
变量**时，报 `column reference "X" is ambiguous`。若该语句包在
`BEGIN...EXCEPTION WHEN OTHERS THEN NULL` fail-open 块里，错误被
吞、闸静默失效——**配置在案、闸从不触发**，比闸缺席更危险：
账面以为有闸，实际没有。

排查三步：

1. 闸「配置了却不生效」先怀疑块内 SQL 报错被 EXCEPTION 吞——
   临时把 `EXCEPTION WHEN OTHERS THEN NULL` 改 `RAISE` 让真错
   现形（一行改动即定位）；
2. 函数参数名（含 `esc_class/esc_scope/prefix` 等裸名参数）与
   表列同名时，查询内**必须表别名限定**（`e.esc_class=v_cls`），
   裸写 `esc_class=v_cls` 即 ambiguous；
3. VALUES/表达式上下文无列解析歧义（参数直引安全），只有
   FROM 子查询的 WHERE/SELECT 列引用面有此坑。

## 实证（O-99540 / fin_0385）

- fin_0336 `ops_esc()` 预算闸 `SELECT count(*) ... WHERE
  event='升件' AND esc_class=v_cls`——`esc_class` 同名参数，
  ambiguous 恒抛 → EXCEPTION→NULL → **生产预算闸自 fin_0336
  落地起从未生效**（cooldown 块用了 `e.esc_class` 别名限定故
  活着——同函数内两闸一死一活，假象=「预算键没配」）；
- 测试先红后绿实证：修前第二报穿透预算闸落行，`RAISE` 调试
  一行即见 `column reference "esc_class" is ambiguous`；
- 根修=别名限定 `ops_event e ... e.esc_class/e.event/e.ts`；
  Go 侧 `escpost.EscGate` 用 `$1` 绑参无此坑——SQL/Go 判据
  面对齐时此差异须载明。

## 推广

凡 `EXCEPTION WHEN OTHERS THEN NULL/继续` 的「读败放行」块，
其内 SQL 出错=闸静默死。新写经济/安全闸时：别名限定全部列
引用 + 测试必须有「闸真触发」断言（光测放行路径测不出闸死）。
