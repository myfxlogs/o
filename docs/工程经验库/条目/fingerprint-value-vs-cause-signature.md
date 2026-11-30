---
schema_version: 2
id: fingerprint-value-vs-cause-signature
kind: pitfall
risk: medium
status: verified
keywords: [指纹, fingerprint, escEdgeUV, 复火抑, nav_residual, 腿差签名, legDiff, 残差漂移, 量指纹, O-49404]
scope: [cmd/core, ops_event升件指纹, escEdgeUV, md_equity_curve]
summary: 计量类升件指纹取「量值」（残差原值）在窗滑动下每拍漂移破纹
  复火——同一因（腿集差签名）被量值噪声拆成 N 件同因升件；修法=
  指纹改因签名（legDiff 集差串），量指纹只留 gauge 量表面。
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: []
evidence_refs:
  - type: commit
    ref: O-49404
  - type: doc
    ref: cmd/core/books_beat.go
  - type: server_fact
    source: postgres
    query: "SELECT id,left(note,80) FROM ops_event WHERE esc_scope='nav_residual' ORDER BY id DESC LIMIT 6"
    observed_at: 2026-11-30T04:00:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

`nav_residual` 升件（对账类）指纹=残差原值 `v=<resid>`。binance 类
一次性腿入 20h 对账窗后，resid 随窗滑动慢漂（实测 v=1010→1012→
516→-503→5782→5762 六连发，同腿差签名 `-ledger/VVV` 不变）——
每拍指纹异=「新现实」→ 复火。窗尾 ~19h 内预期 ~20 件同因件。

## 根因或策略解释

指纹语义是「同值已阅不火，异值=新现实重火」——前提是指纹量
稳定。resid 是**窗口函数**（ΔNAV−流−盈），窗每滑一格分量进出，
量值漂移是正常噪声不是新因。同因的真签名是 residLens 的腿集差
（md_equity_curve venue/ccy 腿 w/p 集差）——腿集没变=因没变，
resid 变只是窗滑噪声。「因签名 vs 量值」：量指纹对慢变系统
（窗函数/累计量/含噪采样）结构性不适用。

## 处置

booksBeat 升件 fp 改 `legs:<legDiff>`（residLens 返回腿差原串）；
legDiff 空（纯未载类因）回落量指纹原状——未载类串含金额同样
漂移不可作签名，宁回落不硬拼。量表面 gaugeDue 指纹 `delta|resid`
不动（量表行=事实账 churn 可接受，升件=事件面须稳）。

## 证据

- commit O-49404（本批支 fix/batch-49296-49404-49710）
- cmd/core/books_beat.go escFP 分支 + residLens 双返回
- cmd/core/books_beat_test.go TestBooksEscFingerprintLegDiff
  （PoolIsolated 三拍：同签异 resid 抑火、异签火）
- 升件#49215/#49380 同签异值实读（腿差[-ledger/VVV] 恒定）

## 反证条件

若腿集差签名本身也随窗滑动频繁翻转（腿进出节奏快于升件抑复窗），
则因签名同样破纹——需再找更粗粒度因（如腿差+未载类 kind 集）。
或 nav_residual 鬼因确实应按残差量分档告警时回退量指纹。

## 适用边界

只管 escEdgeUV 计量类指纹选材——凡「读数是窗函数/累计/含采样噪」
的探针，指纹候选先问「量稳不稳」，不稳则找因签名。事件类探针
（escEdgeU 空 fp）不受影响。
