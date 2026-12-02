---
schema_version: 2
id: sql-booland-null-skip-exemption
kind: pitfall
risk: high
status: verified
keywords: [SQL, bool_and, bool_or, 聚合跳过NULL, LEFT JOIN, 豁免缝, 三值逻辑, PostgreSQL, 工单58205]
scope: [PostgreSQL 聚合谓词设计, 复合判多行裁决, LEFT JOIN 可选证据, fail-closed 探针]
summary: bool_and/bool_or 聚合跳过 NULL 输入行——复合判中某行 expr 因 LEFT JOIN 无匹配/列缺为 NULL 时该行不参与裁决，余行全 true 即整体 true=NULL 行被无声豁免（工单#58205 D2 混合仓态当场捕获：持仓 open=1 venue 因无 boot 帧被免役永不升件）。正形=聚合输入逐行 COALESCE(expr,false) 确定性，NULL 行归 false fail-closed 不得裸奔。与 sql-not-null-comparison-filter 同族异相（彼为 WHERE 行滤此为聚合输入豁免）。
first_seen: 2026-12-03
last_verified: 2026-12-03
skills: []
evidence_refs:
  - type: task
    ref: 工单#58205（mt5-profit-flat-recon）
  - type: doc
    ref: cmd/core/ops_face_healthcomps.go flatQuery（COALESCE 正形在案）
  - type: doc
    ref: cmd/core/feed_esc_test.go TestFeedEscMT5ProfitFlat D2 案
---

## 事实/症状

flatQuery 复合判（工单#58205）：

```sql
SELECT COALESCE(bool_and(
  pf.open = 0
  OR (bt.ts > pf.ts AND abs(bt.eq - bt.avail) < 0.01)
),false) FROM pf LEFT JOIN bt ON bt.venue = pf.venue
```

D2 混合仓态测案（xmglobal open=0 + exness open=1 双陈）应升件
却得 flat=true 不升——exness 无 boot 帧，LEFT JOIN 后 bt.* 全
NULL→`false OR NULL`=NULL→**bool_and 跳过 NULL 输入行**（SQL
聚合通例），exness 行根本不参与裁决；xmglobal 一行 true 即整体
true。持仓 venue 被无声豁免=探针 fail-open 倒置。

## 根因

SQL 聚合对 NULL 的默认语义是「跳过」而非「参与」——设计意图是
统计免污染，但用在**逐行裁决**语境（每行=一个 venue/实体的是非
判）时，NULL 行的业务语义通常是「证据不足应 fail-closed」，聚合
却把它当作「不存在」。直觉 `bool_and` 越加条件越严，实际行级
NULL 越多越松——逆向安全边际。

## 处置/正形

聚合输入必须逐行确定性：

```sql
bool_and(COALESCE(
  pf.open = 0 OR (bt.ts > pf.ts AND abs(bt.eq - bt.avail) < 0.01)
, false))
```

内层 COALESCE 把 NULL 行钉成 false（fail-closed：证据不足视同
未平仓照升件）；外层 COALESCE 只兜全空集。bool_or 同理逐行
COALESCE(expr,false)（NULL 行不算 true 票）。凡写 bool_and/
bool_or 包 LEFT JOIN 复合判先自问：每行 expr 可不可能 NULL？
可能即逐行钉死。

## 证据

- check: TestFeedEscMT5ProfitFlat D2 案（xmglobal open=0+exness open=1 双陈应升）
- result: 裸奔版 n=0 不升（豁免缝复现）→逐行 COALESCE 后 n=1 照升全绿
- ref: 工单#58205 commit（同 commit 条目入库）

## 反证条件

- check: PostgreSQL 文档/版本变更 bool_and 对 NULL 语义
- falsifies_when: 聚合改为 NULL 输入行参与裁决（按 SQL 标准不太可能）

## 适用边界

逐行裁决语境（每行代表一个实体的是非判）。纯统计语境（均值/计数
免污染）NULL 跳过是 feature 非坑。同族 sql-not-null-comparison-filter
为 WHERE 行滤相位，本条为聚合输入相位——三值逻辑一族两相。

## 伴生量表

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a

豁免由：SQL 语义层静态坑，测试夹具（D2 混合仓态案）即永久闸，
无运行期量表可挂——量表态无法区分「真平仓」与「豁免缝假平仓」，
机分键只在测试钉层。
