---
schema_version: 2
id: decomp-rent-branch-domain-gate
kind: pitfall
risk: medium
status: verified
keywords: [decomp, 分解件, 租金正支, template_ref, 命题族, 白名单, 域外邻火, funding-hedge, dir_perp_mom, O-49296]
scope: [internal/portfolio/hunger, fin_paper_fill, fin_strategy.template_ref, decomp_pos_fragment]
mech: [mech#同名不同券]
summary: 分解判据「租金件正∧价差件负」只对「命题=收租」族成立语义——
  域外族（方向/DCD）fill 内 funding 类噪声被同形判据误吞成分解升件；
  修法=第一支限域 template_ref 租命题白名单，第二支保全局。
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: []
evidence_refs:
  - type: commit
    ref: O-49296
  - type: doc
    ref: internal/portfolio/hunger/decomp.go
  - type: server_fact
    source: postgres
    query: "SELECT template_ref,count(*) FROM fin_strategy GROUP BY 1"
    observed_at: 2026-11-30T04:00:00Z
    server_revision: ""
    response_hash: ""
---

## 事实/症状

`decompPaper`（hunger/decomp.go）paper 面双向判：租金件
（funding/swap/swap_snapshot）正 ∧ 价差件（pnl/close）负且吞噬比超阈
→ `decomp_pos_fragment` 升件。判据对**所有** strategy_id 无差别适用。

实证：dir_perp_mom 类方向策略 paper fill 里也会落 funding 类分量
（对冲腿结算噪声），出现「租金微正+价差大负」同形聚合 → 升件
#49222 域外邻火——方向族的命题是方向不是收租，「租金被价差吞」
对它不成立语义，升件是误报。

## 根因或策略解释

fin_opp_template 无命题键（kind 列不存在），判据无法从模板表读
「该族命题是否=收租」。分量名（funding/pnl）是记账粒度不是命题
语义——同名分量在不同命题族里角色不同。双支判据里「价差正∧
租金负」支不受此病（价差正是普适好事形），只有「租金正被吞」
支需要命题域限定。

## 处置

`decompPaper` SQL join fin_strategy 取 template_ref，第一支前加
`rentFamily()` 白名单闸：funding-hedge / quarter_basis_* /
perp_quarter_spread / lending_spread / earn_term_spread /
stake_carry（grid 族走 bot 面不入 paper 判据）。名归一复用
silence.go `normName`（-↔_ 折叠——'stake-carry'/'stake_carry'
双向方言同认），simdrill:cell:\<族\>@… 嵌套形剥壳取族段。
第二支（价差正∧租金负）保全局不变。

取舍=窄口径白名单：新租族漏入=漏警非误警；方向族恒不触第一支。

## 证据

- commit O-49296（本批支 fix/batch-49296-49404-49710）
- internal/portfolio/hunger/decomp.go rentFamily + decompPaper JOIN
- internal/portfolio/hunger/decomp_test.go TestDecompPaperDomainLimit
  （dir_perp_mom 同形不升、funding-hedge 对照仍升）

## 反证条件

若某域外族被证明其「租金正∧价差负」形也是有效分解吞噬信号
（即命题虽非收租但分解语义同构），白名单应扩而非判据回退；
或 fin_opp_template 增列命题键后可改读声明列替代白名单。

## 适用边界

只管 decompPaper 第一支；bot 面（fin_bot_equity_snap）与第二支
不受影响。白名单外新租族上线时需同步扩 rentFamily——漏警方向
安全但要意识到静默期。
