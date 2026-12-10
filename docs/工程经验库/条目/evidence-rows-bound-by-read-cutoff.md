---
schema_version: 2
id: evidence-rows-bound-by-read-cutoff
kind: pitfall
status: verified
risk: high
keywords: [inventory_cutoff, 行证据边界, 越界行, 连续性判据, EarnRecon, 90min硬上限]
scope: [internal/ledger/perfnav, OKX Earn, lending-history]
immune_layer: [机制防呆]
summary: 行证据必须以读取时点 cutoff 为界——读数后结算行计入=本金系统性低估；覆盖窗 pre锚点→post→cutoff 全链连续性判完整，阈值 90min 硬上限 fail-closed。
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: doc
    ref: internal/ledger/perfnav/earnrecon.go
source: O-99995 perfnav EarnRecon（CTO 裁定②+补证——f6a105738 驳回轮）
---

# 用「拉取时全量行」当「读取时点证据」（perfnav Earn epoch 重建实证）

**坑形**：外部 API 拉取的时序行（lending-history 逐小时结算）
包含**读取时点之后才发生的结算**——forensics 实证：inventory
读数 cutoff=06:35:19Z，07:11Z 拉取的 rows 含 07:02 结算行。
collector 若把拉取全量直传重建函数，函数会把 inventory 读数
之后滚入的利息也从本金面扣除→epoch 本金系统性低估。

**修法（契约三件）**：
1. **cutoff 显式承载**：函数签名必填 `inventory_ts`（读取时点
   证据锚）；零值=无 cutoff 不得计算精确值→显式拒。
2. **越界行 fail-closed**：`row.ts > cutoff` 显式拒绝（或须
   机器可读过滤证据）——collector 先按 cutoff 过滤并留证据，
   禁函数内静默混用。
3. **覆盖窗连续性**：证据窗=[pre-epoch 锚点, post rows,
   cutoff] 全链（head/mid/tail），相邻行间隔与尾段
   （cutoff−末行）不得超阈；缺段/零行/无锚点=未证明
   完整→降级 unproven 不输出精确值。**阈值=硬上限
   fail-closed**（实证 90min）——~~用 `max(下限,k×间隔
   中位数)` 自数据推导~~（CTO 三轮阻断勘正：median 取自
   嫌疑窗口本身=循环证据，隔行缺失会把阈值推高自我放宽；
   详见 suspect-window-no-self-certify 条目）。

**判读**：「API 给了什么就用什么」在时序证据面是错的——
证据的有效边界是**数据产生时点与消费读取时点的交集**，
不是拉取窗口。凡从快照/历史端点取数再回推某时点状态，
先问：这个数是哪一刻的？晚于它的行算不算数？
