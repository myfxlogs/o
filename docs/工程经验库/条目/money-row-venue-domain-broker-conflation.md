---
schema_version: 2
id: money-row-venue-domain-broker-conflation
kind: pitfall
risk: medium
status: verified
keywords: [钱在哪, MoneyRow, venue, CFD, Exness, XM, section, VENUE_CN, MoneyTree, 三层语义, roster token]
scope: [cmd/core/money_card.go, cmd/core/nav_live.go, web/src/react/components/labels.ts, MoneyTree 域树]
mech: [口径随消费]
immune_layer: [canon]
summary: MoneyRow.venue 字段被双语义复用——既作资产域键（okx/binance）又塞券商名（exness），MoneyTree VENUE_CN 查无此键域位错配。通用律：venue=域、section=子域/券商、label=实例三层各归其位；roster venue token（exness/xmglobal/mt5）是券商实例键非域键，进 venue 前必须先映射域（cfd），显示名经映射表不直塞 token。
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
evidence_refs:
  - type: ticket
    ref: O-70760（业主点单——钱卡 venue 列显 Exness 应显 CFD、展开行应显券商名+账户）
  - type: doc
    ref: cmd/core/money_card.go:58（cfdBrokerCN 映射件）
  - type: doc
    ref: web/src/react/components/labels.ts VENUE_CN.cfd
---

## 坑

O-70760 业主实拍钱卡两处错：venue 列显「Exness」（券商名占了
域位——MT5 系全归 CFD 域，VENUE_CN 无 exness 键落裸显）；展开行
section=「户」桶级泛词+label=「户 <login>」券商名/account 语义
错位。根因=`money_card.go` MT5 腿 `Venue:"exness"` 把 roster
venue token（券商实例键）直塞 venue 字段——该字段在 MoneyTree
消费端是**域键**（okx/binance 同层分组），双语义复用即错配。

## 判读

- 字段语义分层：venue=资产域（cfd/okx/binance）、section=域内
  子级（券商名/账户类型）、label=实例（户 login/币种）。三层
  混用任一层=显示面系统性错配，非单点文案问题。
- roster token≠域：`fin_venue_roster` 的 venue token 是券商实例
  键（exness/xmglobal 同属 cfd 域），token→域映射须显式表
  （cfdBrokerCN 先例），禁 token 直通 venue 位。
- miss 腿同律：读件缺行 Section 也要落平台级「MT5」非桶级「户」，
  navBy 缺腿闸文案随 section 名走（venue_dead_test 断言同步）。

## 处置

`nav_live.go` mt5Acct 加 `Venue` 字段（roster token 随读件透传，
空=老桩件平台级回退）；`money_card.go` MT5 腿改
`venue="cfd"`+`section=cfdBrokerCN(a.Venue)`（exness→Exness/
xmglobal→XM/mt5→MT5/未知 token 原样显不猜名）；miss 腿
`cfd/MT5`；`labels.ts` VENUE_CN 补 `cfd:"CFD"`。msStamp/msDay
随 nav_live 棘轮顶线迁 money_card（纯搬移）。测试锚：main_test
三层断言+venue_dead_test 夹具断言同步。
