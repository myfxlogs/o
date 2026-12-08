---
schema_version: 2
id: transit-netbucket-attribution-blind
kind: pitfall
risk: critical
status: canon
keywords: [transit intent, 归因盲, 净额互抵, earn redeem, venue bill, 双零, stuck, 部分到账, 异步赎回]
scope: [fin_transit_intent, bucket_mirror, earn mover, fin_venue_bill]
summary: 净持仓镜像在 earn→funding→trading 与 trading→funding→earn 往返环互抵成双零——transit intent 只见净差不见逐腿，双侧结清证据全缺=假 stuck 批量升件；根修=venue bill 原生凭据（type75/76/130/131）逐腿归因 intent 结清，与净额守恒径互补不互替
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: []
evidence_refs:
  - type: incident
    ref: ops_event #82027/#82029/#82174/#83351 升件链——stuck intent 批量误报；prod 实测 26 stuck/Σ6493 USD（2026-12-08 11:47）
  - type: incident
    ref: 2026-12-08 10:58 intent#54/#55 earn_deposit 84.98+66.52 trading→earn 双 stuck（#84956/#84955）
---

## 病灶（净额桶归因盲）

fin_transit_intent 的结清证据原只来自**净持仓镜像**：
mirrorBucketTransfers 按 venue 实读 eq−账净 net 的差分组守恒配对，
落 acct_transfer 腿→settleTransitLeg 按账户+符号+额核销 intent
src/dst_settled。**往返环互抵**：earn_redeem（earn→funding→trading）
与 earn_deposit/sweep（trading→funding→earn）同窗并发时，各桶净差
恰好归零（earn −450+450=0、trading +450−450=0）→守恒组无成员→
零腿→intent 双侧结清恒 0→deadline 到期 stuck 批量升件。
钱实际走完全程，账却说「没到」——归因断点=**结清证据绑定净额
差分而非逐腿事件**。

venue 侧逐腿实证一直在：fin_venue_bill 的 type75/76/130/131
（O-70690 已定案映射）每笔划转/申购/赎回一行原生凭据——净额互抵
对它结构性免疫。

## 根修（两层）

**①ledger venue 凭据归因**（transit_venue_evidence.go）：
每拍对 open/partial/stuck intent 扫 fin_venue_bill 未消费凭据，
按 op→(type,符号) 分配 src/dst 两侧：
- earn_redeem：src=76 正额（earn 付出=funding 视角到账）、
  dst=131 负额（funding 付出=trading 到账）
- earn_deposit trading→earn 两跳：src=130 正额、dst=75 负额
- earn_deposit funding→earn 直购：75 负额**一账同证两侧**
  （srcPos 翻负——75 恒负额，源=funding 自身付出与普通 dst
  同号；same 合并 dst 继承 src 凭据集）
防线三件：bill 跨 intent `used` 独占（凭据不复用）；每 intent
时窗双界 [initiatedAt−2min, +24h]（防最老 intent 向未来抢新
intent 的 bill 顶名）；stuck 参证窗 72h（超龄 stuck 不参证——
窗龄钉死防 fin_venue_bill 全表龄扫描每拍空转）。结清写
`max(旧值,凭据和)` 绝对值不累加——与守恒径互不双计（同一物理
到账只会被一侧先记，另一侧 need=0 跳过）。stuck 不吃守恒腿
（remaining 吞预算空耗防线）。

**②earn mover 异步赎回**（mover.go）：OKX SavingsRedeem 异步分批
到账——旧径赎回受理即按发起额盲转 funding→trading，到账未至
=划转败/误动。新径：赎回受理后 moveRedeemedBatches 轮询双证据
（savings 余额降额∧funding 可动增量取小=min 防 funding 既有资金
误当赎回款），实到才实转、分批到账分批划转；partial 留痕
intent JSON（amt=请求额/moved_amt=实动/partial=true）；
redeemInFlight 闸禁在途重发防双动；划转歧义态禁补偿（钱可能
已在途，补偿=双动险 T-0059 分型律同判）；sweepIntentExempt
对 open/partial earn_redeem intent 豁免防扫回在途款。

## 存量处置（重锚不纠偏）

存量 26 stuck intent（earn_redeem 16/earn_deposit 10，Σ≈6493 USD）
**不手工改状态**——证据分配器对 stuck 同权参证（closeTransitIntents
含 stuck），有 bill 实证的首拍自动闭环 completion_ref=
'venue_bill_evidence'，无 bill 的保持 stuck 等人工定性。选重锚
弃纠偏：幻影不在行数据而在结清证据源——重锚 venue 凭据后真账
自行归位，手工 UPDATE state 是把假账换个写法。

## 验收锚

- TestTransitVenueEvidencePartialThenClose：452.25 分批 2.25+450
  凭据→partial 推进→deadline 过不假 stuck→余量到齐闭环
- TestTransitVenueEvidenceZeroStillStuck：零凭据到期仍 stuck 升件
- TestTransitVenueEvidenceFundingDirectDeposit：75 负额一账双证闭环
  （same-case srcPos 翻负回归钉——初版 src 恒正额=永远匹配不到
  75 负额行的隐性死路）
- TestTransitVenueEvidenceTradingDepositTwoHop：130+/75− 双跳各证
- TestRedeemAsyncPartialBatchesNoResubmit：异步分批只发一次赎回、
  按实可动分批划转
- TestRedeemAsyncPartialTimeoutLeavesEvidence：超时 partial 证据落账
