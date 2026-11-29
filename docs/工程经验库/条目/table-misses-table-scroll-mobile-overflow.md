---
schema_version: 2
id: table-misses-table-scroll-mobile-overflow
kind: pitfall
risk: medium
status: verified
keywords: [裸 table, table-scroll 缺裹, 移动端溢出, 表格出卡, nowrap, min-content, 自适应]
scope: [web, 表格组件, React, 移动端]
summary: 新增 table.rows 不包 .table-scroll 裹层=移动端裸表——nowrap 单元格 auto-layout min-content>窄卡宽即渲染出卡（桌面目测合卡掩盖假绿）；两例实证（在持表 O-46304 补裹、策略盈亏榜+armed 折表本支补裹）；修法=table 一律裹 .table-scroll
first_seen: 2026-11-29
last_verified: 2026-11-29
skills: []
evidence_refs:
  - type: commit
    ref: 1e0aab8fde87
  - type: doc
    ref: web/src/react/styles/03-table-chip.css
  - type: doc
    ref: web/src/react/components/StrategyPnlCard.tsx
---

## 事实/症状

业主报障：桌面表格与瓦片对齐，移动版表格仍渲在瓦片外。取证：在持主表
O-46304 已裹 `.table-scroll`（overflow-x:auto 必然剪裁，CSS 上无逃逸径），
真凶=同页 `StrategyPnlCard` 7 列 nowrap 裸表+`openpositions` armed 折表
同裸——auto-layout 表宽=min-content 上界，窄卡（~350px）容不下即越界渲；
桌面卡宽 500~1080 常容下，目测合卡=假绿掩盖。

## 根因或策略解释

`table.rows td/th` 全局 `white-space:nowrap`（03-table-chip.css）——auto
布局表列宽=单元格 min-content 合，不随容器收缩；无裹层时表框>卡内容盒
即直接画出卡外（`.card` 无 overflow:hidden 不裁）。

`.table-scroll` 为既成约定件：`overflow-x:auto` 裁+滚，≤600px 档
`position:relative`+`::after` 右缘渐隐可滚提示+`td:first-child` 首列粘性
——裹层即全享，零新 CSS。

## 处置

裸表逐件补 `<div className="table-scroll">` 裹层（本支修 Home 页两件；
普查余裸表 9 件在非本诉页，留后续巡扫件逐页销）。
正:`<div className="table-scroll"><table className="rows">…`
负:`<table className="rows">` 裸置卡内（含折行内副表 armed/sub）。
普查式:`grep -c '<table className="rows'` vs `grep -c 'table-scroll'` 逐件对拍。
禁径:`table{display:block;overflow}`——毁 table 盒语义。

## 证据

- check: `cd web && npm run typecheck && npm test && npm run build`
- result: typecheck 净+全 domtest PASS+build 出包（table-scroll 入 bundle）
- ref: fix/mobile-bare-tables 支 + O-46304 收口 commit 1e0aab8fde87

## 反证条件

- check: 移动端窄窗（≤600px）渲策略盈亏榜，量表框 vs 卡内容盒宽
- falsifies_when: 若未裹层之表在窄窗不出卡（列少文短 min-content≤卡宽），
  证溢出非恒发——为容量相关非必然，裹层仍为防件非修件

## 适用边界

一切新增/既有 `table.rows|table.matrix` 置卡内（`.card`/`v2-panel`）之件；
桌面无恙窄窗现形是本坑标志。`tile-table`（tile-scroll 裹）异族已覆。
新表默认裹层为施工自检件。

## 伴生量表

- gauge_name: n/a（CSS 静态阱非运行时量表域——无适配 gauges.tsv 表；
  复发防=逐件普查+施工自检纪律在案）
- class: n/a
- query: n/a
- threshold: n/a
