---
schema_version: 2
id: appconfig-numeric-switch-getfloat-not-getbool
kind: pitfall
risk: medium
status: verified
keywords: [app_config, GetBool, GetFloat, 开关键, 数字形开关, 静默失效, O-49732]
scope: [配置面, research 臂, 判据键]
summary: app_config 数值型开关（'1'/'0'）用 GetBool 读=双向皆败——
  '1'/'0' 皆非 JSON bool/string-true，GetBool 报错走 err 分支；
  「err==nil && !en」形使置 0 关不掉、置 1 靠错误路径侥幸在岗。
  数值开关一律 GetFloat 判 ==0（btc_disp.enabled 先例）；布尔语义键
  才配 'true'/'false' 串形配 GetBool。
date: 2026-11-30
source: 工单O-49732（oppsurface 臂 enabled 闸自审——初版 GetBool 读
  '1' 落 err 分支，置 0 亦无法生效=开关形同虚设险些带病入仓）
---

## 坑型

`app_config.value` 存 JSON——迁移播种 `'1'`/`'0'` 是**数字**非布尔。
`config.Client.GetBool` 只认 `true/false` JSON bool 或 `"true"` 串；
读 `'1'`/`'0'` 双双返回 error。

消费侧两种错法都静默：
- `if en,err:=GetBool(k); err==nil && !en { skip }`——err!=nil 时
  条件假=**永远在岗**，置 0 关不掉（最危险形：以为有关实际没有）；
- `GetBool` 直接当 enabled 用——'1' 报错被当 false=**永远缺席**。

## 判据

开关键先看迁移播种形：数字 '1'/'0' → `GetFloat` + `v==0` 判停
（`btc_disp.enabled`/`dcd.enabled` 先例）；`"true"/"false"` 串 →
`GetBool`。两形不可混——同键换形=静默语义翻转。
