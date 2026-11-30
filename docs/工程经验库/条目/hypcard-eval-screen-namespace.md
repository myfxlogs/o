---
schema_version: 2
id: hypcard-eval-screen-namespace
kind: pitfall
risk: medium
status: verified
keywords: [假想卡, fin_opp_eval, hypcard, hyp_screen, 族枚举, 覆盖判定, breed_stall, 探针键域, unevaluable, O-49322]
scope: [internal/research/ossfam hypsweep, fin_opp_hypothesis→fin_opp_eval 覆盖链, 探针计数键域]
summary: 假想卡 family 是粗类目≠eval template 键——覆盖判定须 family∪surface∪剥'_template'尾缀多键归一；筛查行用 hypcard:*+hyp_screen 命名空间与真臂产出键域分域，否则探针会把「评不了」行误食为臂产出或反向把真覆盖判成无覆盖。
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: []
evidence_refs:
  - type: task
    ref: O-49322（candidate→eval 断流泛化根修——21 parked+3 proposed 卡覆盖筛查臂）
  - type: code
    ref: internal/research/ossfam/hypsweep.go（cardKeys/normKey/screen）
---

# 假想卡筛查行命名空间分域（O-49322）

## 坑

`fin_opp_hypothesis.family` 是**粗类目**（basis/carry/directional/stake_carry…），
`fin_opp_eval.template` 是**具体模板键**（lending_spread/perp-trend-daily/
trend_mech…）——两键域不全等。按 family 单键判覆盖会双向说谎：

- **假阴性**：trend_follow 卡 surface='perp-trend-daily' 有 4512 行真评，
  family='trend_follow' 却零 eval——family 键判=无覆盖→误落 unevaluable；
- **假阳性**：'vol-sell' family vs 'vol_sell_single_call/strangle' 模板——
  prefix 模糊配会把无卡面覆盖的族错认已覆盖。

老卡 surface 带 '_template' 尾缀（'lending_spread_template' vs 模板
'lending_spread'）——不剥尾缀同面真评也判不出。

## 判据（已落码）

- 覆盖键=归一（lower+_→-）{family, surface, 双者剥 '_template'/'-template'}
  全等匹配 `fin_opp_eval.template`，鲜度窗=app_config
  `research.hyp_sweep.coverage_fresh_d`（7d——真臂静默超窗视同无覆盖）。
- 筛行命名空间=`template='hypcard:<family>'`+`direction='hyp_screen'`
  +`inst_id='HYP-<hypothesis_id>'`——与真臂产出键域**天然不相交**：
  breed_stall/pulse/族沉默探针计数键只认真臂 template，筛行不喂活性面
  也不解除「族卡→臂无主转换」真病灶视野（spec「两键不一致→以真相为准」
  的正解=诚实分域，非强行对齐）。
- verdict='unevaluable'+net_apr=NULL——「评不了也是评」；evalgate 指纹闸
  NULL↔NULL 同指纹=每卡一版史不刷屏。

## 对照面

- 真臂产出仍走原 template（funding-extreme-fade 等）——hypcard:* 行不进
  SG fin_opp_eval 镜像（qEvalFresh 谓词天然滤），只进 md_eval_pulse
  'hypcard:*' 键（deriveKinds 空→族沉默探针出域）。
- direction 词表扩 'hyp_screen' 两链同改（fin_0288/md_1114）——筛查行
  专用词不混真臂方向语义。
