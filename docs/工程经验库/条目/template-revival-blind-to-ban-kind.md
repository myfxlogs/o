---
id: template-revival-blind-to-ban-kind
title: 模板复活步不读 ban_premise_kind——owner_order 退役裁定可被 proposed 证据翻案
kind: pit
date: 2026-12-10
source: 工单O-100005（COS CN-004 funding-hedge 退役后复活器仍可能拉回 enabled）
---

# 复活步治理盲——禁因三件套写了没人读（O-100005）

## 案情

2026-12-10 COS CN-004 裁定 funding-hedge 结构性负期望退役：
`fin_opp_template` 落 `enabled=false/state=retired/
ban_premise_kind=owner_order`。但 `hunger.stepTemplateRevival`
（O-33393 引入，同 commit 立禁因三件套 `ban_premise_kind/
ban_premise/disabled_reason`）复活查询只认
`enabled=false OR state<>'enabled'` + 窗内 `verdict='proposed'`
评估计数——**禁因字段全程不在 SELECT 里**。funding-hedge 恰有
窗内 proposed eval，下一拍饥饿响应即可把 owner/COS 退役模板
UPDATE 回 `enabled=true/state='enabled'`，`fin_econ_rule#5`
硬禁新开仓也拦不住模板状态本身被违反。

## 判据要点（修法=治理豁免闸）

- 复活步只管**无主禁用的休眠族**。跳过因三式（任一命中即跳，
  不查证据不 UPDATE）：
  1. `ban_premise_kind` 非空且非 `'none'`——owner_order（业主令
     不机核）/venue_capability/apr_regime（banrecheck 判词件径）
     及一切未知类 fail-closed 同挡；
  2. `ban_premise` 非空——复核环治理面在案；
  3. `disabled_reason` 载「待业主复审」——dirTrip 熔断
     kind='none' 但 dirline.go:226-231 钦定「机器触发非 venue
     前提，复核拍不重核归业主复审径」，机核翻案=越权。
- `'none'`+无前提+无待审=未收养候选等原休眠语义**照旧可复活**
  ——spec②取证定案：kind 词表 COMMENT 钦定 none=非禁用，
  生产 12 行 candidate/none「未收养候选——非钦定禁用」实证。
  禁借机改义：state='retired' 本身不挡（原设计休眠态含
  retired，既有锚测 sleep_family retired→enabled 复活在案）。
- 跳过行 `template@venue[因]` 计数列名落本步 Note→logStep→
  ops_event「饥饿响应」行——不静默（生产现存豁免面：
  funding-hedge owner_order+retired、dcd_*/vol_sell_*
  venue_capability+premise 在案）。

## 教训

**治理字段立完不等于被消费**——fin_0234 立禁因三件套时
banrecheck/dirline 都在写，唯独复活步这个「反向写径」没读。
凡「禁用/退役」语义有多写方时，逐消费面核对：谁读谁不读，
不读的面就是越权复活面。同型先例：grant-not-in-migration-
silent-dead（授权写了消费角色不对）、display-string-as-
machine-gate（判据字段缺时拿展示串凑）。

## 测试锚

`TestTemplateRevivalGovernanceGate`（hunger_test.go）：
owner_order+retired/apr_regime/venue_capability+premise/
none+待业主复审 四族带窗内 proposed 证据仍不复活且逐名列账；
candidate+none 同证据照常复活；豁免计数+名单落 ops_event。
