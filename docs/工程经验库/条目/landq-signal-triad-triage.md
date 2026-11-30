---
schema_version: 2
id: landq-signal-triad-triage
kind: method
risk: medium
status: verified
keywords: [land_queue, landq_starved, landq_merge_red, oci-route, 瞬断, 复审过, 落地队列, check_bridge_registry]
scope: [scripts/land_queue.sh, scripts/check_bridge_registry.sh, 落地链处置]
summary: land_queue 两信号族（starved/merge_red）判序三问——要件差∨瞬断签名∨支病；
  merge_red 尾 [oci-route] SSH 断=瞬断非支病（独立重跑桥审绿=销），cooldown 非噬
  自动重列勿手合；starved=要件缺补要件非病灶。
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: []
evidence_refs:
  - type: esc
    ref: "升件#49187,#49484 merge_red瞬断销"
  - type: esc
    ref: "升件#49469 starved补复审过销"
  - type: lesson
    ref: "fin_eng_lesson#127 signature=升件:部署:landq_starved cluster_n=8"
---

## 事实/症状

land_queue 探针两族信号高复发（同窗 12h starved×8 + merge_red×2）：
- `landq_starved`：支滞留——戳缺/戳陈或复审过行缺或扫描面外或迁移依赖未合；
- `landq_merge_red`：列车合并点 check_all 红——尾段 `[oci-route]` SSH 断。

## 判序（三问，勿跳第三问）

① **要件差否**——starved 读 note 要件清单：缺复审过→唤知三维审落行（消费位
   即此席）；缺戳→施工席补戳；面外→改名入面/判废清支。要件齐队列自落，
   **勿手工合 master**（land_queue 单写者）。
② **瞬断签名否**——merge_red 尾含 `[oci-route]`/SSH 断字样=疑瞬断：
   独立重跑 `scripts/check_bridge_registry.sh`（四列全绿 RC=0=瞬断销——
   #49187/#49484 两案同判词），oci-route 直连探活。若绿=支无病。
③ **支病实否**——瞬断排除后才查支内：合并点红因（冲突/测试红/迁移依赖）。

## 关键机制

`recent_fail()` 在 scripts/land_queue.sh 按 **40 位全 sha** grep note，而
列车 merge-fail note 只载 9 位 tip——**24h cooldown 实际不咬**：
瞬断红后队列下拍自重列同支，勿手动 merge 勿重复立并支票。

## 判例

- #49187（fix/49025）与 #49484（fix/49278）同一 `[oci-route]` 尾，
  独立桥审复跑四列全绿→销；两案间隔 ~1h 内同签名=路由抖动期。
- starved 类：复审过行缺=最高频要件缺（唤知=复审消费位，勿当工单积压看）。
