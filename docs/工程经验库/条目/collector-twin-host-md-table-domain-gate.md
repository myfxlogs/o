---
id: collector-twin-host-md-table-domain-gate
title: 采集器双宿主同码异库——新写表域选择+restGet 闸归零
kind: pit
date: 2026-12-10
source: O-100007 T1 数据面施工（cmd/collector@OCI→PG-md 与 cmd/core@SG 同跑 okxws.NewCollector）
---

# 双宿主同码异库的表域判据（O-100007 实证）

**坑形**：`okxws.NewCollector` 同码双宿主——cmd/collector@OCI 写 PG-md、
cmd/core@SG 写 PG-fin。凡 collector 写新表，若只登 md 链域表，SG 侧
同码路径照样会 INSERT→fin 库缺表→write_err 批丢（fin_0268 已实证
同型：md_open_interest/md_liquidation 缺 SG 双生致 3 天间歇失血）。

**判据三选**：
- `dual` 域=两链各建各的同名表（md_1105/fin_0268 先例）——两侧都要采；
- `bridge`/`bridge-reverse`=跨链镜像（md_klines 先例）——正本+副本；
- `md` 单链+**消费面闸归零**——仅一侧该采时，须给另一侧的写径/订阅径
  物理断供，不能只靠「那边碰巧不跑」。

**本案解**：T1=PG-md 专属面——SG cmd/core 不注 `AttachRestGet`（restGet
=nil），故 t1Sync 订阅面与 t1BackfillLoop 回填面同以 `restGet==nil` 为闸
归零：SG 零 candle1m/5m 订阅→零 queue 行→零 INSERT，md 单链表成立。
「注入与否」=宿主角色的机器可判标志，比 env/域名探测干净。

**判别**：动 okxws/collector 写面加表时先问——这表 SG 侧该不该有？
该→dual 迁移双生；不该→找该侧独有的缺席标志（restGet/cfg 键/单元
部署差）把消费面闸死，并在代码注释+数据流文档写明「为何另一侧零写」。

**测试锚**：`t1_test.go` cohort/回填/史页桩（O_TEST_PG_DSN 面）；
SG 侧零写由 restGet 闸结构保证（无桩——部署面事实）。
