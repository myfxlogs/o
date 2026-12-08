---
id: reflex-arc-drill-leg-falsekill
title: 反射弧判据吞演习腿——simdrill 试探重试波周期性误触 kill_switch
kind: pit
date: 2026-12-08
source: 升件#84893 误触发/#84923 判复（O-70710 P0 插单）
---

# 判据面混域（错单撒弧实证）

**坑形**：`fin_reflex_arc` 册行 trigger_sql 是**数据判据**——
错单撒弧原口径 `fin_order_leg failed/ambiguous 15min≥5` 全量
计数，不分腿的来源族。lifecycle 演习腿（`fin_strategy.
template_ref='simdrill%'` 系——state=absent 凭据未落的 venue
试探重试，设计内 30min 重试波）failed 成批≥5 → 反射弧每波
误触 `risk.kill_switch`=新开仓全拦。判复实证：真单径 SWAP
三 filled 健康，零真失控。

**判别**：反射触发但同期**真单执行面健康**（filled 正常/无
venue 错误簇）=判据口径混域非真失控。先分「腿的来源族」
（strategy.template_ref/execution 链）再看计数——演习失败
是设计内常态不是失血信号。

**修法**（O-70710 落地）：trigger_sql 经
`fin_order_leg→fin_execution→fin_strategy` LEFT JOIN 链排
`simdrill%` 模板族；strategy/execution 缺席=template_ref
NULL=判不出=**默认当真单计**（宁可误报不可漏报失控——
过滤只许排演习不许排真失败）。7d 普查 failed/ambiguous
全为 simdrill 79 行=过滤面精确零附带伤。

**推广**：枚举表驱动判据（fin_reflex_arc 族）的 trigger_sql
改=迁移面 UPDATE 非码面——判据本体在册，测试须**直取册行
SQL 求值**断言迁移后真行（hunger/reflexarc_test.go
TestReflexArcDrillLegsExcluded 先例）；凡「计数≥N 触发停件」
判据先问计数域是否混了设计内失败源（演习/重试/探活）。
