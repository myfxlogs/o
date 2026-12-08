---
id: ledger-spot-mtm-bill-doublecount
title: 现货腿簿记双计——bill 原生币 cashflow 与 open 仓 mtm 镜像同币量两进
kind: pit
date: 2026-12-08
source: 升件#82021→O-70640（exec1739 OKB-USDT 幻影 0.319254→0.638508 恰 2x）
---

# 现货腿双账源（账实差每 20s 刷屏实证）

**坑形**：OKX 现货成交的基币量有**两条独立入账径**——
①venue bill 每币独立行→`spotNative` **无条件**落
`fin_cashflow`（spot_buy/spot_sell，O 自执行单不判别）；
②`mtmReader` 对 open 仓非 SWAP 腿把 `qty_base` 原币量作
venue×ccy 偏移**再加一次**。仓平 mtm 归零差自愈=间歇性幻影，
最迷惑的是「venue 实态正确、ledger=2x」看着像双写/双成交，
取证排除成交面后才定位到对账装配层双源。

**判别**：账实差恰为某腿量值整数倍（2x）且**只在仓 open 窗内
存在**——closed 后自愈=镜像型双计非持久行双写。三源对拍：
`fin_venue_bill`（venue 真值）/`fin_cashflow`（bill 已入账）/
`fin_order_leg`（O 腿）逐件数，谁多出一份谁就是幻影源。

**修法**（O-70640 落地）：mtmReader 腿循环前置 bill 覆盖集——
`fin_venue_bill.raw->>'clOrdId'`↔`fin_order_leg.cl_ord_id`+
基币 ccy 键，且须有 `fin_cashflow(source_table='fin_venue_bill')`
实证行才算覆盖（bill 在册未入账不算）。覆盖腿 mtm 让位=币量
单账；bill 未落地窗内无覆盖=mtm 照计=无缝切换不错账。
spotQuote 计价币侧 clOrdId 去重是同式先例——**双币账单两侧
判别不对称**（quote 有 dedup/native 无）正是本坑温床。

**推广**：同币量多径入账面（bill cashflow/腿镜像/基线武装）
改任一径前先列全消费方——`armNativeBaselines`/`reconRows`/
diff_brief 三处共吃同一 mtm 图，读件单源修=全消费面同愈。
懒取覆盖集：无非 SWAP 腿候选拍免全表扫（fin_venue_bill
jsonb 提取是 seq scan）。
