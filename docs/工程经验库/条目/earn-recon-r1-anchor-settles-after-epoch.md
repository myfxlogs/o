---
schema_version: 2
id: earn-recon-r1-anchor-settles-after-epoch
kind: pitfall
risk: medium
status: verified
keywords: [earn recon, R1前向锚, official窗内重试, epoch结算行, anchor_chain_absent, lending-history, rejected_incomplete, O-100003, B2]
scope: [internal/ledger/perfnav earn epoch recon, cmd/core perfnav strike scheduler]
mech: [名册盲]
immune_layer: [机制防呆]
summary: Earn epoch recon 的前向闭环锚 R1=借出小时[epoch,epoch+1h)的结算行，ts∈(epoch+1h,epoch+2h)——晚于 UTC 日界 1-2h 才结算落账；official strike 首拍（UTC00:0x）必然 anchor_chain_absent→unproven→rejected_incomplete，若 scheduler 只试一次则当日 official 永久拒收。修法=official 窗内 15min 节流重试至 official 落账或窗尽（rejected→official 态机放行覆写），窗尽仍 rejected=诚实终态
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
scenes: []
evidence_refs:
  - type: ticket
    ref: O-100003 B2（2026-12-10 spec——FIX/FIX2 三形态显式处理）
  - type: code
    ref: internal/ledger/perfnav/earnrecon_closure.go finishPrincipal 锚链窗定义
  - type: code
    ref: cmd/core/perfnav_strike.go perfnavOfficialRetryEvery=15min
---

## 坑

O-99995 八轮 FIX2 闭环把 proven 收紧到「双步锚链+R1 前向闭环」后，
proven 的时间前提变成：epoch 前后各两小时四锚行全部已结算落账。
其中 R1（借出小时 [epoch,epoch+1h) 的结算行）ts∈(epoch+1h,
epoch+2h)——OKX lending-history 行 ts≈小时末后 0.3–10.7min，
即 R1 最早 ~epoch+1h0m、最迟 ~epoch+2h11m 才出现。

official strike 在 UTC 00:00 日界产——无论窗多宽，00:0x 首拍
R1 必缺席 → `anchor_chain_absent:r1` → unproven →
`earn_principal_flow_unproven` → rejected_incomplete。
旧 scheduler 设计 `officialTried` 每日只试一次——首拍拒后全天
不再试，等于 official NAV 被自家时序永久锁死。

## 处置（O-100003 B2 落地形态）

- official 窗内（UTC00:00–01:30）每 15min 节流重试：
  `perfnavOfficialRetryEvery`；重试间 `GetStrike` 终态预查——
  已 official 短路（official→official 重写须 restrike_evidence，
  白费 venue 读面且必败）。
- rejected→official 由 store 态机放行覆写（旧态非 official 任意
  态放行）——前次 rejected_incomplete 行被后续 official 自然
  取代，证据链（rejected 行 input 快照）仍在账可溯。
- 窗尽仍 rejected=诚实终态不硬凑；intraday shadow 面不受影响
  （earnReconGates 对 intraday 豁免，继续产 earn_bal 裸库存腿）。

## 判读锚

- 若某日 official 反复 rejected 且 missing 含
  `earn_principal_flow_unproven:anchor_chain_absent:r1`——
  查 lending-history R1 行是否真未结算（venue 延迟）还是
  collector cutoff 过滤过早（inventoryTS 早于 R1.ts 被滤掉）。
- cutoff=库存读数时点语义：lending 行 ts>cutoff 的结算不入本
  快照（读数后发生的事不归本快照扣）——过滤计数进 evidenceRef。
