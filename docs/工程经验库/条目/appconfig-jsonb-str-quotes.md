---
schema_version: 2
id: appconfig-jsonb-str-quotes
kind: pitfall
risk: high
status: verified
keywords: [app_config, jsonb, 迁移种键, 22P02, hedge.inst_id, O-41030]
scope: [迁移, 配置面, app_config]
summary: app_config.value=jsonb——串值种键须 JSON 引号（'"X"' 合法，
  'X' 裸串=22P02 炸迁移链）；数值裸值恰是合法 JSON number 故数值键
  先例永不暴露此坑（O-41030 首个串值键实证）。
date: 2026-11-30
source: 工单O-41030（hedge.* 键 fin_0292 迁移种子——inst_id 串值裸写炸链实证）
---

# app_config.value=jsonb——串值种键必带 JSON 引号

## 病灶形

`app_config.value` 列型=jsonb。迁移 `INSERT INTO app_config(key,value)`
时：

| 写法 | value 内容 | jsonb 解析 | 结果 |
|---|---|---|---|
| `'1'` / `'1.0'` | `1` | 合法 JSON number | ✅（所有历史数值键都走这径） |
| `'BTC-USDT-SWAP'` | `BTC-USDT-SWAP` | 非合法 JSON（裸串无引号） | ❌ SQLSTATE 22P02 整迁移失败 |
| `'"BTC-USDT-SWAP"'` | `"BTC-USDT-SWAP"` | 合法 JSON string | ✅ |

## 为什么数值键先例掩埋此坑

存量种键几乎全是数值/布尔——`'1'`、`'360'`、`'0.001'` 在 jsonb 下
全部合法，**从未有迁移写过裸字符串值**。O-41030 `hedge.inst_id` 是
首个字符串种键，迁移链直接炸：`invalid input syntax for type json`。
Go 侧 `GetString`/`GetFloat` 对 jsonb 值的反序列化两侧都认——坑只
在写入面。

## 判据

- 迁移种 app_config **字符串值一律 `value='"..."'`**（jsonb string）；
  数值/布尔裸值可直写但建议同形 `'"..."'` 显式化防混。
- 迁移跑挂先看 SQLSTATE：22P02+json=值形问题非键冲突。
- 测试库 migrate 全链跑过才算迁移合法——单测桩库不跑迁移测不出。
