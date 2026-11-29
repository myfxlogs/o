---
id: venue-opening-balance-first-read-owner-in
title: 新开 venue 户开张余额无立账机制——首读 equity 落 owner_in 幂等件
kind: pit
date: 2026-11-29
source: 工单#47356（xmglobal $1000 业主注资接入前入账，账0 vs venue实存1000，ledger_diff 周期复火）
---

# 开张余额立账缺口（O-47356）

**坑形**：CFD/经纪商户（mt5-proto 逐户实读面）接入前的存量资金在
fin_cashflow 零簿记——对账面每拍 eq=实存 vs net=0 → ledger_diff
幻影差周期复火，只能靠人工 recon_adjust/豁免册逐案止血。
xmglobal 实证：业主 11-23 注资 $1000（接入前），11-25 连发 8 发
ledger_diff_xmglobal_USD 升件后人工补 recon_adjust#2451 止血。

**修法**：`ledger.EnsureOpening`——账户**零 fin_cashflow 行**且
首读 equity>0 时落 `kind=owner_in` 一次性行（source_ref=同落
ops_event 审计锚 id，owner_out/recon_adjust 同径惯例）。挂点=
venue_readers.go mt5 逐户实读环（「激活拍首读」即对账 bal 读面
首次成功读 equity 的时点）。

**幂等/边界判据**（防自动吞既有差）：
- 幂等锚=账户零簿记行才落——**有腿户**的未释差仍归对账告警径
  人工定性，本件只补全新户缺口；
- equity≤0/空 account_id 不落（负值开账=owner_out 语义非本件）；
- 写败=err 上抛调用侧记日志，不拖垮对账读面。

**连带坑**：fin_known_residual 豁免册 `account_id` 列 NULL=死行——
`coalesce(account_id,'')=$3` 永不命中任何账户（fail-safe 不静默吞差
但也永不生效）。xmglobal 案 #57 漏填 account_id 成死行、#58 勘误行
又先到期——残差已被 recon_adjust 簿记覆盖后，活豁免行必须**退役**
（expires_at=now()）而非补锚：补锚=给已消残差续 $1000 静态豁免额，
会吞未来真差。
