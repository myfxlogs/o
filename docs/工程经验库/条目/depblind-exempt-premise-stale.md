---
schema_version: 2
id: depblind-exempt-premise-stale
title: 豁免理由键编码动态前提须绑时效判定——静态册条在前提灭失后照压真失明
kind: pitfall
risk: high
status: verified
keywords: [depBlindWhitelist, depblind, 豁免, 前提时效, xvenue_open_gate, exec.xvenue_open, 观测盲, 静态册, 动态前提]
scope: [internal/portfolio/hunger/depblind.go, depBlindWhitelist, 注册式豁免面通用]
source: 工单O-99620 审计RED③——xvenue_open_gate 四对静态豁免在 exec.xvenue_open=true 已开后每拍照压，xvenue-carry 评估全史3行止于10-30真失明被吞（升件#97253-56 豁免留账在案）
---

# 豁免理由键编码动态前提——前提灭失=豁免失效，须逐拍实判

## 病灶（O-99620 审计实证）

`depBlindWhitelist` 四条 `signal:*→xvenue-carry` 豁免的理由键
`xvenue_open_gate` 钦定前提=「exec.xvenue_open 暗发闸关（默认
false）=零产预期态」（2026-11-09 注册时成立）。产线后翻闸
`exec.xvenue_open=true` 已开，而静态册条**无时效机制**——
每拍照压：四信号产者全活（carry_diff/xvenue_spread/mt5_swap/
depth5 近7d有行）而 xvenue-carry 评估全史仅 3 行止于 2026-10-30，
真失明被豁免行 #97253-56 持续吞账。

## 判式

凡「注册式豁免/白名单」的**理由键编码了动态前提**（闸态/开关/
在役状态——会随时间翻转的事实），豁免有效性=前提∧册条双条件：

- **前提逐拍实判非注册时快照**——`depExemptPremiseDead(reason)`
  按理由键分派到对应活值读点（本案=cfg.GetBool("exec.xvenue_open")）；
- **读败口径随消费面同式**——exec 面 GetBool 败=fail-closed 未开
  （cmd/core/xvenue.go 同律），观测面读败=前提仍立豁免维持，
  禁观测面自创第三种口径；
- **前提灭失非删册**——闸态可再关（灰度回退），豁免条目保留、
  失效随闸态自动恢复——删条=把动态前提误当静态事实。

## 与同族坑的分层

- `residual-static-exemption-drift-tracked-resolver`：豁免**额**
  对活值残差滞后→resolver 现算（量纲漂移面）。
- `exempt-whitelist-shape-drift`：豁免册∩能力册非空（注册面漂移）。
- **本条**：豁免**前提**灭失（时态漂移）——三者同族异层：
  额/册/前提各自要活值锚。

## 落点

- 件：`internal/portfolio/hunger/depblind.go`——depExemptPremiseDead
  理由键→前提判定+probeDep 豁免支路挂前提闸；桩锚
  `TestAuditGateOpenExemptionStale`（audit_1209_gateexempt_test.go，
  AUDIT_RED=1 显跑——闸开+产者活+消费死同形桩景断言失明升件在）。
- 对拍语义：闸关/键缺席/读败=前提仍立豁免照旧（存量行为零回归）；
  仅闸开=豁免失效失明照报。
