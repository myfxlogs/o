---
schema_version: 2
id: readside-caliber-vs-ledger-truth
kind: invariant
risk: medium
status: verified
keywords: [fin_opp_eval, proposed, 陈尸, 积压虚高, fin_known_residual, 作废判词, superseded, 豁免册, 聚合计径, 读面口径]
scope: [ledger, panelv2, reconview, earn, fin_opp_eval, fin_known_residual]
summary: 读面聚合口径必须与簿记语义分层——proposed 评估行是「过闸供给」非「待消化积压」（龄>14d=陈尸不入计），豁免册作废行须 state='superseded' 机读态出聚合计径（禁靠 reason 文案键、禁删=O-33206 跟踪义务）
first_seen: 2026-11-29
last_seen: 2026-11-29
evidence_refs:
  - type: doc
    ref: migrations/fin_0281_residual_state.sql
  - type: doc
    ref: cmd/core/panelv2_face.go:41
  - type: doc
    ref: internal/ledger/residual_tracked.go:57
  - type: doc
    ref: internal/ledger/rebase.go:139
---

## 读面口径与簿记真值分层——两件账面清洁语义（O-46777）

**病灶共性**：簿记面如实记全量事实（append-only/跟踪保留），读面若把
「全量」当「活值」聚合，头条虚高且随时间单调恶化——两处实证：

- **fin_opp_eval verdict='proposed'**：评估行是「过闸判词」历史事实，
  无 TTL 永不翻态（消费径在 fin_proposal 的 armed TTL 另链）。242 行
  proposed 中 18 行龄>7d（最陈 33d）——Act 漏斗把它们计入「待消化」
  口径，业主读数=历史累计非活供给。**口径钉死**：proposed 供给数
  =`verdict='proposed' AND ts>now()-interval '14 days'`（panelv2
  GetFunnel eval 层 open_n）；陈尸数另列 note（`陈尸 %d`）不入计——
  选读面谓词径不翻历史 verdict（禁裸 UPDATE 史判词）。
- **fin_known_residual 作废行**：O-33206/O-36327/O-36422/O-37868 四代
  「作废判词」退役行（reason 尾缀记号）与活残差同表——66 行合计
  $41,865.93 中 $37,752.45 是跟踪保留尸，活残真值 $3,881.84（虚高
  ~20×）。**语义钉死**：`state` 列两态 active/superseded（fin_0281
  回填 `reason LIKE '%作废判词%'`）；有效豁免行统一谓词
  `state='active' AND expires_at>now()`——superseded=判词死刑永不
  复活，与 expires_at 自然寿元正交（expired-active=到期待复燃可再入）。
  supersede 写径（rebase.go⑦）落 `state='superseded'` 显式态不再只
  靠文案记号；**作废行禁删**（O-33206 钦定跟踪义务，可查不入聚合）。

**读面清单**（state='active' 已铺）：trackedExempt/qtyExempt
（豁免额判据喂数）、diff_brief 豁免计数、reconview 豁免列、
earn residualExempted/exemptResidual 双 EXISTS 闸。
account_state 零引用核**故意不滤**——软引用行全量计（删户安全闸，
作废行仍是引用事实）。

**反模式**：①读面 sum/count 不带 state/expires_at 谓词=把簿记全量
当活值；②用 reason 文案键做运行时过滤=脆（判词文案会演化，机读态
必须独立成列）；③给历史行 UPDATE verdict/state 顶替读面口径=
改史不改读，append-only 纪律破口。
