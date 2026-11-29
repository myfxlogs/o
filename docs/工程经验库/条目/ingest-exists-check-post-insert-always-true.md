---
id: ingest-exists-check-post-insert-always-true
title: 翻页止判 EXISTS 查在 record 后——刚插入的行使检查恒真，深层史永久盲
kind: pit
date: 2026-11-29
source: 工单O-46391（/asset/bills 采集件施工——镜像 ingest.go 形制时实证）
---

# 翻页止判查在写后（ingest.go 惰性缺陷）

**坑形**：`internal/ledger/funding/ingest.go` `ingestType` 分页环——
处理完整页后查 `EXISTS(fin_venue_bill.bill_id=页末 oldest)`，exists 即止。
但 `record()` 已把本页全部 billId 插入 `fin_venue_bill`——**检查对象
必已存在**，exists 恒真→循环永不翻第二页。后果：每次 Ingest 只及
最新 100 行（maxPages=5 成死代码），更早的未录史因 `after` 游标
每次从空串重拉而**永久不可达**——首跑超 100 条的长尾盲域静默成立。

**判别**：镜像「增量游标+已入库止」形制的采集件，先问「止判查的行
在查时是否已被本轮写入」——写后查自己写的键=自证恒真。对拍法：
构 >100 条两页夹具跑首拉，断言次页 billId 落库；恒真缺陷下次页
零行而首拉「成功」返回，无报错无告警。

**修法**（asset_bills.go 落定形）：不查 EXISTS 改数**本页新落源行**
——`pageNew==0`（整页皆已录/全基线前）即止翻页；bill 源行插入为
覆盖信号（type 排除腿源行亦计 fresh），cashflow 行数不作信号。
时序单调（新→旧）下「整页零新」蕴含更旧页同域，止判完备；
crash-mid-page 留洞边界与旧形制同暴露面，不劣化。

**推广**：「幂等切面+游标翻页」件的止判信号必须取**写入前状态**或
**本轮新增量**，禁取写后可见态；凡「查已入库否」的 EXISTS 都要先
问这行是不是我刚插的。
