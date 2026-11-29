---
schema_version: 2
id: assetbills-baseline-rebase-anchor-blind
kind: pitfall
risk: high
status: verified
keywords: [asset_bills, baseline守卫, rebase_owner_decree, O-33206重锚, 双计, 回补, fin_cashflow, acct_transfer, okx:funding]
scope: [internal/ledger/funding, 一切账基线截止谓词, 回补/补扫类采集件]
summary: 回补类采集件的账基线若只取 min(occurred_at)=创始龄，不认 O-33206 类业主令重锚锚行时点——重锚后旧账时代终结，锚前 venue 史腿已被 recon_adjust 锚差吸收，回补再逐腿簿=双计；根修=baseline 抬到 max(创始龄, 最新 rebase_owner_decree 锚行 occurred_at)
first_seen: 2026-11-29
last_verified: 2026-11-29
evidence_refs:
  - type: ticket
    ref: O-47224（assetbills-rebase-baseline——升件#47177 scope=ledger_diff_okx_USDT）
  - type: server_fact
    ref: fin_cashflow okx:funding acct_transfer USDT occurred<2026-11-25 10:30:59(rebase锚) 27腿净+1511.17757566——簿记锚 ops_event#47221「64腿净+1511.17757566被锚行吸收后又逐腿复簿=账面虚胖」
  - type: server_fact
    ref: fin_known_residual#74 豁行（定性=assetbills回补双计，expires 2026-12-11）
repro_or_symptom: 采集件首跑/回补把 occurred_at 早于重锚锚时点的 venue 史腿逐笔落 fin_cashflow——这些腿的现金效应已含在 rebaseDecree 的 recon_adjust 锚差内，账面=venue+双计额；occurred>=锚的新腿簿记正确（33腿净0.0000 实证）
root_cause: asset_bills.go Ingest baseline=COALESCE(min(occurred_at),now()) 全局创始龄——「账本最早行」与「账本时代边界」是两个概念；O-33206 重锚（rebase_owner_decree source_table 行，occurred_at=锚时点）把旧账作废立新基线后，创始龄基线仍放行锚前史腿。同类风险面=一切以 min/max(occurred_at) 或首行时点做截止谓词的回补/补扫径（deposit.go T-0149 范式镜像族）
fix: baseline=GREATEST(COALESCE(min(occurred_at),now()), COALESCE(max(occurred_at) WHERE source_table='rebase_owner_decree','-infinity'))——重锚系一次性全簿 decree，锚前史=旧账时代流量不入账不留 bill；无锚行=-infinity 不抬存量语义零变；锚测 TestAssetBillsRebaseAnchorSkip（锚前腿跳/锚后腿照簿）
---

# 回补基线须认账本时代边界——rebase 锚行时点是第二道基线

## 病灶

`internal/ledger/funding/asset_bills.go` Ingest 的账基线截止谓词镜像
deposit.go T-0149 范式：`min(occurred_at) FROM fin_cashflow` = 基金创始龄。
该谓词的语义是「账本诞生前的 venue 史不是本基金流量」——但它隐含假设
**账本时代只有一个**。

O-33206 业主令重锚（`internal/ledger/rebase.go`，armed→done 单次）把
「以前的旧账都不要了，以昨天的账为基点」落成 `recon_adjust` 行
（source_table='rebase_owner_decree'，occurred_at=锚时点≈2026-11-25
10:30:59）。重锚后旧账时代终结：锚前 venue 史腿的现金效应已被锚差行
整体吸收，再逐腿入账=同一笔钱计两次。

实证（O-47224）：asset_bills 采集件首跑回补把 occurred<锚的
/asset/bills 划转腿复簿——okx:funding USDT 净 +1511.17757566 虚胖
（簿记锚 ops_event#47221；occurred≥锚的 33 腿净 0.0000 证明采集件
本体工作正确，病灶纯在基线谓词）。

## 判法

- 账基线谓词问的是「这行 occurred_at 属于哪个账本时代」——创始龄只答
  第一个时代；rebase_owner_decree 锚行 occurred_at 才是时代分界。
- 排查同类：grep 一切 `min(occurred_at)`/`max(occurred_at)`/首行时点
  截止谓词，问「重锚/迁移/口径切换后该谓词还成立吗」。
- 更正腿口径：append-only recon_adjust 一笔冲平（source_ref=簿记锚
  ops_event 行），配套 fin_known_residual 豁行 expires_at=now() 退役
  （rebase.go ⑦同式）。
