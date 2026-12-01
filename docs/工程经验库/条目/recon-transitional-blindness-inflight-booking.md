---
id: recon-transitional-blindness-inflight-booking
title: 对账「过渡期失明」=每结算周期假差风暴——venue 可查在途态须簿过渡腿，禁豁免挂名
kind: pit
date: 2026-12-01
source: 工单O-53334（升件#48334 $512.27 假差实证——Earn 阶梯赎回在飞 $301+$150 台阶+应计息 $13.87，全 venue 可查）
---

# venue 侧钱已动、账本未落=对账假差——在途态是簿记面非豁免面

**坑形**：Earn/DCD 结算生命周期有 venue 侧已动、对家桶未落的过渡
窗（OKX earn→funding→trading 阶梯赎回每段 venue 桶显即时动、对家
迟到分钟级）。桶镜像守恒闸（O-53018：孤差=真钱差嫌疑让位告警）对
在飞段同样拒→孤差留差→ledger_diff 升件。生产实证：每个结算周期
~$512 假差（earn 降读 $301.05+台阶 $150.75+应计息 $13.87 等），
处置席只能逐段挂 fin_known_residual 在飞豁免（#66-#72 五连）——
恰是桶镜像钦定律所禁的「venue 可见的差挂豁免名」。这不是漏账，
是对账把 venue 可查的过渡态当未释差。

**修法（三件）**：①守恒闸拒的孤差组先查在途证据——fin_risk_
decision reason='transfer' 留痕（earn 赎回/划转/DCD 结算发起同径）
intent->>'venue'/'ccy' 24h 窗内 Σamt 作额度，|孤差|≤额度+容差即
镜像当拍簿 acct_transfer 过渡腿（venue 真值簿记非方向推断——对家
桶到位拍净额自抵零）；额度外孤差仍让位告警（在途名不吞真钱差）。
②过期自动复报=证据窗失效自然律：transfer 留痕陈>24h 即无盖→孤差
走 ledger_diff 升件（fin_known_residual expires_at 同律已在案）；
显形两件——brief 载「24h内到期豁免复现=N件」，transitStuckCheck
按 acct_transfer 同 venue+ccy Σ≠0 且最老腿过 24h 升 transit_stuck。
③费尘分级：|残差|≤ledger.fee_dust_usd（缺省 $2）且可归因费粒度
（残差≤24h fin_venue_bill 同 feeCcy 费腿Σ折 USD+容差）→ops_event
量表行（ticket=ledger_fee_dust，1h 去重）不升件；>$2 或不可归因
（费腿Σ不足/无价币/读败）照旧升件。

**判别**：「venue 读的出但系统没发起」的差若伴随着 venue 可查的
在途凭据（transfer 留痕/结算单）=过渡态簿记缺位，修在簿记面不在
豁免面。豁免唯一活口仍是 venue 不可见残差——在途态 venue 可见，
名分永远归腿不归豁。鉴别真伪在途=额度扣减（Σamt 限额）+时间窗
（24h 截止），缺任一=豁免后门。

**推广**：凡「发起有凭据、完成有延时」的钱动（划转/赎回/结算/提币）
都是过渡态族——对账同源改法：凭据额度窗内簿过渡腿+凭据过期自动
回报。费尘族同理：金额级噪声分级靠可归因界（venue bill 费腿Σ），
不靠固定容差静默——阈上照旧升件保哨兵结构。
