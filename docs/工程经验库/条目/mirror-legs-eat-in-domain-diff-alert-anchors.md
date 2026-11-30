---
id: mirror-legs-eat-in-domain-diff-alert-anchors
title: venue实读镜像腿落地后——域内差告警锚测须移域外+豁免族同commit退役
kind: pit
date: 2026-11-30
source: 工单O-49025（OKX三桶搬移腿发起时簿记+in-flight豁免族撤档——ledger全包5锚破实证）
---

# 镜像簿记域内的告警锚与豁免死重

**坑形**：recon 对拍环新增「差即簿」镜像段（O-49025 bucket_mirror——
venue 实读 eq−账净 net>tol 即当拍落 acct_transfer 腿并回写 rs.net）
后，凡在镜像域（okx:earn/funding/trading×USDT）内造差断言
`diff_alert` 的既有锚测**集体静默变义**——腿落→net=eq→diff≈0→
告警永不响，测试不是报错而是「差被吃掉」。O-49025 实证
`internal/ledger` 全包 5 锚同破（TestReconcileDiffAlert/
MultiSubAccountAggregated/DebounceWindows/MTMOffset/OffLedgerExempt）。

**判别**：「差即簿/镜像腿」类机制=把域内 diff 从告警/豁免径改道
簿记径——落地同 commit 必须全仓搜域内差消费面：①告警锚测（造差
断言）②豁免册 fin_known_residual（域内差豁免行成死重，不撤=账面
挂名与业主簿记正确律冲突）③diff_brief/人话段成分。域内外判据=
机制作用键集（本案 venue=okx∧ccy=USDT∧sub_type∈三桶）。

**修法**：①告警机制锚测造差移**域外账户**（okx:dcd 同 venue 异
sub_type、exness/xmglobal main 户——镜像域外照判照报，语义锚不丢）；
②豁免族撤档=迁移逐行读 reason 判（spec 禁整表清）——venue 可见差
族 state→superseded+expires_at 归零+reason 追加作废判词
（fin_0281 先例）；venue 不可见残差（费基尘/qty 尘/异 venue/异币）
逐行保留。③镜像腿幂等=收敛式自证（腿落后 net=eq→次拍 delta≈0
零重复），无需快照表——md_account_events 帧行 upsert=读值锚兼
source_ref 真源。

**推广**：「差即簿」与「差即警」是同一对拍环的两种终态——机制
切换时旧终态的全部下游消费面（告警计数/豁免册/简报成分）必须
同 commit 重钉，否则死重挂名或锚测假绿。对拍净公式组件
（parked/dcdBase/nativeBase/mtm）先入 net 再镜像——delta=eq−net
只剩未解释残差，组件漂移由 venue 实读同源吸收不另簿。

**关联**：earn_in/out net 排除面（T-0060）使 earn_* kind 不可作
搬移腿——统一 acct_transfer（class=transfer counted，O-46391
fin_0280 在册）；accrual 应计 vs amt 读面构性时基差（#13/#19 族）
会被镜像腿周期性对消=spec 钦定取舍（腿=账=venue 实读镜像，
interest kind 本体不动 P&L 口径不染）。
