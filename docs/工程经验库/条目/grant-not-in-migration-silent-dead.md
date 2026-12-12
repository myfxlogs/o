---
schema_version: 2
id: grant-not-in-migration-silent-dead
kind: pitfall
risk: high
status: verified
keywords: [GRANT, permission denied, 迁移, roster_rw, projector_rw, 静默哑死, "|| echo 0", fin_econ_lesson, md_regime, fin_partner_payable, md_account_events, review_rw, fin_llm_usage, qtywatch, fin_0394, fin_hypothesis_recall_mark, fin_0395, md_margin_borrow]
scope: [migrations, internal/projector, scripts/meta, SG/OCI 消费凭据面]
summary: 新表迁移只 CREATE 不 GRANT——消费角色（projector_rw/roster_rw）零权，读径 error 被兜底吞成「零行/skip」静默哑死，fin_0100/fin_0102 三犯实证；fin_0284×review_rw 2026-12-01 再犯；fin_0316×roster_rw 2026-12-03 五犯（只授审计角漏实际读写角色）；fin_0394×review_rw 2026-12-10 六犯（同表异消费角色——fin_0170 授 reconview 两角漏 qtywatch 实际消费角）；fin_0395×projector_rw 2026-12-10 七犯（fin-domain 表漏桥域对账面——fin_0314 只授 o_fin_ro 漏 ghost 拍消费角，投影断流假死于进程活）；md_margin_borrow×review_rw 2026-12-12 八犯（fin_0261 建表零应用角授权——funding 研究臂跨池接对后仍 permission denied，升件#98482/fin_0405 补最小 SELECT）
first_seen: 2026-11-03
last_verified: 2026-12-12
skills: [生产取证, 协议面取证]
evidence_refs:
  - type: doc
    ref: migrations/fin_0100_regime_mirror.sql（漏 projector_rw 四权——T-0312 第一刀返修①补）
  - type: server_fact
    ref: fin_0102 fin_econ_lesson 漏 roster_rw SELECT/UPDATE——verdict_tick 闸询「|| echo 0」吞成 pending=0 永 skip；手工 GRANT 解锁（2026-11-03）
  - type: server_fact
    ref: fin_0284 fin_partner_payable 漏 review_rw SELECT——OCI o-research 实连 permission denied，Binance DCI 545 件全列 coins_absent；md_account_events 流缓存读面同漏权（2026-12-01）
  - type: server_fact
    ref: fin_0316 fin_llm_usage 只授 o_fin_ro 漏 roster_rw SELECT/INSERT+fin_llm_usage_id_seq USAGE——FIN_PG_DSN 实际读写角色零权，run.sh 水印读败/budget_gate 日计数读败/INSERT permission denied rc=3，认知恢复被阻断（2026-12-03，fin_0320 补授）
  - type: server_fact
    ref: qtywatch 臂 recon 链五表漏 review_rw SELECT（fin_account/fin_order_leg/fin_risk_decision/fin_known_residual/fin_transit_hold）——fin_0170 授 roster_rw/o_fin_ro=reconview 消费面，OCI o-research FIN_PG_DSN=review_rw 实消费角零权，ReconSets 读败 permission denied 自 2026-12-08 连刷两日、roster heartbeat 在案=进程活≠扫描成观测盲区（2026-12-10，fin_0394 补最小五对+scanFail writefail 自报根修）
  - type: server_fact
    ref: fin_hypothesis_recall_mark 漏 projector_rw SELECT——fin_0314 建表只授 o_fin_ro，projectGhostTables() 首步 applyHypothesisRecallMarks() permission denied 即 return，hypothesis/template upsert 永不执行：PG-md 正本 max(id)=642461 vs SG 镜像 641758 四卡断流（2026-12-10，fin_0395 补 SELECT-only；桥对账面只钉 bridge 域表=fin 域消费表在册外盲区，GRANTCOV-DYN 迁移声明全谱对拍兜回潮）
  - type: server_fact
    ref: md_margin_borrow 漏 review_rw SELECT——fin_0261 建表未授任何应用角色；SG 实库 has_table_privilege 对拍 review_rw/roster_rw/research_rw/o_fin_ro 全 false，FIN_PG_RO_DSN 直查 permission denied，SG 正本 115 行且 2026-12-11T23:52Z 新鲜但 OCI PG-md relation absent（2026-12-12，升件#98482，fin_0405 补 review_rw SELECT）
---

## 情境

新消费面表迁移件只写 CREATE TABLE 不写 GRANT——生产者角色（o-core
本体池）能写，但消费角色（projector_rw 投影凭据/roster_rw 席位隧道凭据）
零权。

## 实数

- fin_0100 regime 镜像（T-0312 第一刀）：projector_rw 四权漏→部署即
  permission denied，返修①补条件 GRANT 块；
- fin_0102 fin_econ_lesson（T-0314/第三刀）：roster_rw 零 SELECT/UPDATE
  →`verdict_tick.sh` 闸询 `|| echo 0` 把 error 吞成 pending=0→裁定席
  永不烧——链看着活实际哑死；
- 更早 fin_0098/0099 同款前科在案（票据记）；
- fin_0284 fin_partner_payable（2026-12-01）：review_rw 零 SELECT
  →`binanceCoins` 返 err→545 件 bnd-dci 全列 `coins_absent`；同案
  md_account_events 流缓存读面也漏权——消费凭据真连直查即显形；
- fin_0316 fin_llm_usage（2026-12-03）：只授 o_fin_ro 审计角、漏
  roster_rw 实际读写角色 SELECT/INSERT+序列 USAGE——新变体：
  授权给了「看得见的角色」漏了「干活的角色」，fail-closed 链
  （usage_unreadable/usage_write_failed/budget_gate 读败）把漏权
  放大成认知恢复全阻断；fin_0320 补最小三件。
- fin_0394 qtywatch recon 面五表（2026-12-10）：fin_0170 已把
  fin_risk_decision/fin_cashflow 授给 roster_rw+o_fin_ro——但那是
  reconview 消费面；qtywatch 臂同五表经 FIN_PG_DSN=review_rw 消费
  （ReconSets→FundCcy/AccountRows/ParkedAmt/DcdBaselineAmt/
  NativeBaselineAmt+costReplay+ledgerQty+venueQty）零权。
  **同表异消费角色=「授过」不等于「授对」**——迁移审「这表授了
  谁」必须枚举**全部**消费 DSN 角色面，不只首个登记消费角；
  且 roster heartbeat 在案把「进程活」误当「扫描成」放大盲区
  两日（观测臂拍败须 writefail 自报，heartbeat 非成功证据）。
- fin_0395 fin_hypothesis_recall_mark（2026-12-10）：fin-domain
  表（非 bridge——不在桥对账授权列册）漏 projector_rw SELECT——
  fin_0314 建表只授 o_fin_ro 审计角，projector ghost 拍消费角
  零权。**新变体=「域外表」盲区**：桥 registry 授权列只钉
  domain.tsv bridge/bridge-reverse 表，fin 域表被跨角色消费时
  对账面天然不覆盖——防线=GRANTCOV-DYN 迁移 GRANT 声明全谱
  对拍（声明在而实机无=红）+消费方拍败须 loud 留痕不静默吞。

- md_margin_borrow×review_rw（2026-12-12）：同律第八犯——表归
  fin 域且由 o-core 采集面正当写 SG，但 funding 研究臂跨池读面
  需要 FIN_PG_DSN=review_rw；fin_0261 只建表零授权，跨池接对
  只是把 `relation does not exist` 换成 `permission denied`。
  跨池修法=双池接对+迁移链最小 SELECT 成对落地，缺一仍是哑。

## 根因

消费角色授权是「迁移外知识」——DDL 写者盯着表结构不盯着凭据面；
上层兜底（`|| echo 0`/`|| true`/降级静默）把 permission denied 转成
「零数据」语义，故障不炸只哑，最难自查的一类病。

## 判据挂接

迁移自审必查：DDL 块写完即问「**谁在 o 超户以外角色读写这表**」——
每枚消费角色同迁移条件 GRANT 块列权（SELECT/INSERT/UPDATE/DELETE
按件需）；部署验收须用**消费凭据真连真查**（o 超户查过不算过）。

## 配套纪律

手工补权=解锁术不是正本——须立 fin_NNNN 迁移把 GRANT 写回
canonical 链（不入链=下回全新部署又哑）。
