---
schema_version: 2
id: chronic-esc-cluster-vs-steady-leak
kind: method
status: verified
keywords: [慢性升件, 族聚类, 事件簇残留, 稳态泄漏, stuck_esc, ledger_diff, grid_scale_fail, 定性先行]
scope: [升件族根修工单, ops_event 30d 聚类取证, 对账残差定性]
summary: 慢性升件族×N 定性法——30d 计数大≠慢性病：先按日切片分「事件簇残留 vs 稳态泄漏」，簇残留等根修落地自然拐头、稳态泄漏才是探针/链路真病灶；元探针自指环（监视探针自身升件）与 venue 参数域误用（tag=归属码）是两类独立病型，均已实证根修。
first_seen: 2026-12-04
last_verified: 2026-12-04
evidence_refs:
  - type: ticket
    source: 工单#O-60850（O-60820 分段收口余三族——ledger_diff_okx_USDT×185/stuck_esc×77/grid_scale_fail×68）
  - type: code
    source: internal/ledger/diff_brief.go（noiseFloor 滞回+dedupWindow=24h+feeDust 降级三件套已在）
  - type: doc
    source: docs/工程经验库/条目/okx-order-tag-broker-domain-51000.md、recon-okx-equity-components-cashbal-stgyeq.md、earn-accrual-vs-venue-read-residual.md
---

# 慢性升件族定性——「×N/30d」是量账不是病灶，先切事件簇再谈根修

**判例背景**：O-60820 母票五族慢性升件（30d 聚类数百次未根治），
O-60850 收口余三族。三族定性全为**已愈或簇残留**，零新增码面修：

1. **对账@ledger_diff_okx_USDT ×185**——真钱差非口径噪声，但量被
   **事件簇灌大**：11-24 单日 72 发系 assetbills 双计事故（$1511
   recon_adjust 更正 #47177）+Earn 阶梯搬移链（#43408-43579 族）+
   豁免链 #67-75 按业主簿记正确律 11-29 撤役的尾声。残差轨迹
   11-27~29 峰值 $452-43837→12-01 修后 $0.5-1.5→12-03 $101.68
   新发=**cashBal 口径回归**（O-58664 部署后 venue 读改 cashBal，
   差=upl+stgyEq 分量，#59435 批销+canon 化）。探针三件套
   （滞回/24h 去重/降级）行为正确——未决残差持续升件是设计本意，
   定性归唤知会话 reconview 径。
2. **唤知@stuck_esc ×77**——元问题自指：75/77 系 stuck_esc 探针
   **自身升件销后复燃**（判词宣称已修而条件复发=探针监视探针）。
   业主令#20930（11-16）C 批撤编元探针升件面，降级路径=seat_kpi
   误销复燃%日拍量表。11-15 后零发=已愈。
3. **钱径@grid_scale_fail ×68**——OKX tag 参=经纪商归属码域非自由
   标签，"okxgrid-verdict" 连字符串 51000 连拒×50+赎回簇烧钱
   （KB `okx-order-tag-broker-domain-51000` 在案）；tag 键全摘根修
   f484beae+止血/复臂闭环，11-27 后零发=已愈。

**方法**（下次同型工单直用）：

- **切片定性**：`SELECT ts::date,count(*)` 按日切——尖峰日对事故
  时间线（部署/更正/搬移链），平峰段才是稳态泄漏嫌疑；×N 大数
  多由事件簇灌大，簇根修落地后计数自然拐头，**不必为簇量再修探针**。
- **差额分量分解**：账实差类先看 note 自带分解段（72h 簿记构成/
  净额构成/豁免在账），再对 fin_known_residual 残账状态（superseded
  链=豁免已按律撤役非漏管）；同值复燃=未决残差按设计续火，非新病。
- **元探针自指检查**：唤知/解决环类升件先问「它监视的对象含不含
  探针自身升件」——自指环=业主令级撤编案非调参案。
- **venue 参数域误用**：第三方 API 可选参先查语义域（归属码/枚举/
  自由串）再塞值——51000 连拒×N 的教训已入 KB。
