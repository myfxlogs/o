---
schema_version: 2
id: eval-pulse-stale-caliber-ledger
kind: runbook
status: verified
risk: medium
source: 工单O-99890 取证定案——md_eval_pulse 长龄行≠stale：enabled 连接+双戳活性判据下候选/退役/未册全合法静默；生产 enabled=8 超龄=0
keywords: [eval_pulse_stale, md_eval_pulse, last_scan_ts, last_eval_ts, fin_opp_template, enabled判据, 指纹闸冻结, 族沉默, pulse_gate, 评估臂活性]
---

## 事实/症状

md_eval_pulse 表内长龄行触目（lending_spread/earn_term_spread
~23d、surface-gap/quarter_basis_short ~43d、vol_sell_* ~30d、
hypcard:* 5-12d、gold_donchian eval 面 ~8d）——初判「eval 断流
成片」；实为**合法静默**，闸判据面无病灶。

## 根因或策略解释（口径账——判 stale 前必读）

`cmd/core/pulse_gate.go` pulseGateScan 判据三层：

1. **全集=md_eval_pulse 行 ∩ fin_opp_template enabled**——
   `state='enabled' AND enabled` EXISTS 对拍（_/- 归一）。
   candidate/disabled/未册模板结构性出闸=「未启用静默合法」
   （designed，非漏报）。lending_spread/earn_term_spread 册态
   =candidate+disabled_reason「未收养候选——非钦定禁用」实证。
2. **活性=双戳分读**：last_scan_ts（md_eval_beat 桥=臂本拍在
   评估真信号）鲜=活，不论 eval 冻多久；scan 缺席回退
   last_eval_ts 保守阈（warn 12h/dead 24h scan；36h/72h eval，
   app_config research.pulse.*_stale_hours 热调）。
3. **eval 冻结≠死**：evalgate 指纹闸下 last_eval_ts=版本史插
   入新鲜度合法冻结（判词未迁零 INSERT，~25h 乃至数日皆合法）
   ——O-55100/O-54603 病根件，scan_ts 即为此设。

## 处置/判读法

- **stale 判定只看 enabled 模板的 scan_ts**（或 scan 缺席时
  eval_ts）——eval_n_24h=0 不构成 stale 证据（产出与活性分离）。
- 长龄 pulse 行先查 fin_opp_template 册态：candidate/disabled
  =合法静默不用管；enabled+scan 鲜=活；enabled+scan 陈=才真疑。
- hypcard:* 行=假想卡面非模板册成员，永出闸。
- 历史 eval_pulse_stale 仅 gold_donchian×2（12-06/12-07 scan 面
  超龄，escEdgeUV 复绿自闭）——真阳性已自愈。

## 残余边界（在案未修——无当前实例）

enabled 模板若**终身零 fin_opp_eval 行**→无 md_eval_pulse 行
（uEvalPulse 只 INSERT 有 eval 组）→beat 桥 UPDATE-only 亦无法
挂接→闸对该模板结构性失明。当前 8 enabled 全有脉冲行覆盖
（EXCEPT 实证零缺席）；新 enabled+零 eval 史模板注册时才激活
此盲区。修向候选=gate 改 fin_opp_template 驱动 LEFT JOIN+
NULL 脉冲行定级（需 enabled_at 锚防新册误报——fin_opp_template
无该列，另票裁量）。

## 证据

- check: `pulseGateScan` SQL+`fin_opp_template` 册态对拍+ops_event
  eval_pulse_stale 全史（仅 gold_donchian×2 复绿自闭）
- result: heartbeat `enabled=8 超龄=0`（2026-12-10 03:31Z 量表行）
- ref: 工单O-99890；O-54603 pulse_gate 建件；fin_0148/fin_0308 桥

## 反证条件

- check: enabled 模板 last_scan_ts>24h 且无 eval_pulse_stale 升件
- falsifies_when: escEdgeUV 去重窗（24h 指纹）压住真死——复绿
  自闭径在案，持续死会以新指纹再报

## 适用边界

凡「表内陈旧行」类告警取证：**先分读判据列再判死活**——本案
last_eval_ts 陈≠臂死（scan_ts 才是活性判据）；再查消费方册态
过滤（enabled join）——非 enabled 行在表里是合法化石非病灶。

## 伴生量表

- gauge_name: pulse_gate 量表心跳（ticket='pulse_gate' 6h 拍）
- class: n/a
- query: `SELECT note FROM ops_event WHERE ticket='pulse_gate' ORDER BY id DESC LIMIT 1`
- threshold: `超龄=0` 为稳态；超龄>0 名单载明模板
