---
schema_version: 2
id: recon-basis-must-match-both-sides
kind: pitfall
risk: high
status: verified
keywords: [ledger_diff, 对账, equity, balance, mtm, 浮盈, cfd, mt5, xmglobal, 现金基, 工单54944, 假差]
scope: [internal/ledger, cmd/core/venue_readers, mtmReader, 对账喂数链]
mech: [mech#同名不同券]
summary: 对账两侧基准不一致=结构性假差——venue 侧读 Equity（含浮盈）
  而台账侧 mtm 镜像对 cfd 品种全盲（GOLD#/BTCUSD# 非 -SWAP 命名裂口），
  浮盈全额成假差且随行情呼吸（xm$0.57→$9.48 实证）。不变量=两侧同基：
  现金基（balance⇔cashflow+realized）或权益基（equity⇔+mtm 全谱镜像），
  混基必假差；镜像覆盖不全时现金基是唯一稳健解。
first_seen: 2026-12-02
last_verified: 2026-12-02
skills: [mt5-orders-streams]
evidence_refs:
  - type: ticket
    ref: "工单#54944"
  - type: probe
    ref: "2026-12-02 xm AccountSummary 实读 balance=1000.0000 credit=0 equity=1009.48"
---

## 事实/症状

ledger_diff_xmglobal_USD 升件 $0.57「账实差」——认知面初判「credit
账外增生采集缺口」。venue 实探翻案：AccountSummary balance=1000.0000
**恰平账**、credit=0.0000 零赠金线、equity=1009.48 差=O 实验仓
（o54600-swapaudit GOLD# 0.01 手）**浮盈**。120d OrderHistory 全窗
唯 1 行（$1000 初始入金）——credit 增生从未存在。

## 根因链三环

1. venue_readers 对 mt5 户对拍喂 `a.Equity`（含浮盈）；
2. mtmReader 对 cfd 品种结构性零偏移——非 -SWAP 尾走现货支，
   `SplitN(inst,"-",2)` 对 GOLD# 类无连字符名=1 段直接 skip；
3. 两侧差=浮盈全幅，随行情呼吸——容差 $0.50 必破。

## 判据/免疫

- 对账/对拍两侧喂数先问「同基否」——基准词（cash/equity/含浮盈否）
  必须逐侧显式，混基=结构性假差非噪声。
- 镜像式设计（venue 含 X 则台账+mirror(X)）的镜像覆盖面必须**全谱**——
  任一品种/账户裂口即破；覆盖不全时选**无镜像基**（现金基），
  不要半套镜像。
- 命名归一裂口高发：跨 venue 品种命名方言（-SWAP vs GOLD# vs BTCUSDm）
  凡以字符串后缀判型的代码=隐性 venue 假设，新 venue 入册即裂。
- 定性「venue 增生/采集缺口」类诊断前**必先 venue 实读三分量**
  （balance/credit/equity）——工单定性凭据缺此步=空中楼阁。

## 修法实证（工单#54944）

venue 侧 mt5 改喂 Balance（现金基）+EnsureOpening 锚同基化+
reconRows 对 cfd proto 户剔 mtm——现金基不变量两侧闭合；
钉 TestReconcileCfdCashBasisNoMTM（mtm 非零不入净+真现金差照报）。
