---
id: domtest-dead-anchor-on-page-rename
title: 页面改名/删除时 domtest 源锚静默烂——锚件清单必须随票全扫
kind: pit
date: 2026-11-28
source: 工单 O-46130（前端 IA 重构 10→6 页——Cockpit/Review/Decision/
  Overview/Profit/Floor 整族改名或删除）
---

# domtest 锚件死链：npm test 只盖 scripts/，__tests/ 桩测静默烂（O-46130）

**坑形**：`web/scripts/*-domtest.mjs`（npm test 链）与
`web/src/react/pages/__tests__/*.mjs`（**不在任何链**，手动桩测）
都以 `readFileSync` 源锚断言页面/组件存在。页面改名或删除时：

- 链内件当场红（ENOENT）——好发现；
- **链外 `__tests__/` 件静默烂**——没人跑，锚着已删件继续「绿」
  的假象留在仓里（first_paint/cockpit_degrade 锚 Cockpit.tsx，
  页面早在更早重构中就已不含其断言的 headless/money 模式——
  两测在 master 上本就已是死锚）。

**判别式**（动页面文件树前的强制动作）：

1. `grep -rn 'pages/\|components/' web/scripts web/src/react/pages/__tests__`
   全扫 readFileSync 锚——改名=改锚不是删测（语义件存活则锚新
   持件：sec/SecBoundary 随 Cockpit→Act，money 缺段随
   Overview→Home）；
2. 被测件真删→测件同票删+链除名（metaseats-domtest 先例）；
3. 路由表抽单源（routes.tsx）后，断言「路由注册」的测件改读
   路由表而非 main.tsx——入口件只剩挂载薄壳。

**收口实证**：O-46130 续作拍——链内两测（brokerboard→Review.tsx、
quoteboard→Cockpit.tsx）ENOENT 当场红已修；链外两桩测改锚
Act.tsx/Home.tsx/store.ts 全绿；新增 navtabs-domtest 渲染断言
6 tab 定案（Shell+ROUTES 同吃 routes.tsx 单源）。
