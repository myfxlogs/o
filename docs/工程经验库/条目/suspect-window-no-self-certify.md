---
schema_version: 2
id: suspect-window-no-self-certify
kind: pitfall
status: verified
risk: high
keywords: [连续性阈值, median自适应, 循环证据, head_gap, pre-epoch锚点, EarnRecon, 缺段]
scope: [internal/ledger/perfnav, OKX Earn, lending-history]
immune_layer: [机制防呆]
summary: 嫌疑窗口不得自证——连续性阈值若从同批嫌疑行算 median，系统性隔行缺失会把阈值推高自我放宽；须 90min 硬上限+pre-epoch 锚点/head_gap 全链闸。
first_seen: 2026-12-10
last_verified: 2026-12-10
skills: []
evidence_refs:
  - type: doc
    ref: internal/ledger/perfnav/earnrecon_continuity.go
source: O-99995 perfnav EarnRecon（CTO 三轮阻断#102642——aff59baa 驳回轮）
---

# 用待证数据自身的统计量当完整性阈值（perfnav Earn 连续性判据实证）

**坑形**：连续性判据写成 `阈值=max(90min, 1.5×间隔中位数)`——
中位数从**同一批嫌疑行**算出。系统性隔行缺失时，相邻间隔
从 ~60min 变 ~120min，median≈120min→阈值≈180min→所有缺段
反而全判"完整"。**证据缺口会伪造放宽自己的判据**——循环证据
病：用待证窗口给自己发通行证。

**第二坑形（head 盲区）**：覆盖窗只从"首个 post-epoch 行"
起算——epoch 后前几行缺失时，首个实为迟到行会被误当 epoch
边界应计行（accrued 语义错），且漏扣前序滚入。本金照样出
"精确值"但全错。

**修法（契约三件）**：
1. **阈值独立于嫌疑窗口**：硬上限 fail-closed（实证 cadence
   硬界 90min——真行间隔 54.4–66.6min，>90min 缺段=0）；未来
   cadence 证据不同须用**独立 venue/cadence 证据或已证完整
   参考窗**，不得用待证窗口自证。
2. **head 锚点闸**：rows 必须含 epoch 前锚点行（最后
   `ts≤epoch`），判 `first_post−last_pre` 全链
   head/mid/tail 任一超阈=unproven。无锚点=unproven——
   不得用 `first_post−epoch` 间隔替代锚点（单行缺失时该
   间隔可能仍 <90min）。
3. **边界语义随证据可信度走**：head 未证时首行 earnings
   不得充 epoch accrued 证据面（置 nil）——mid/tail 缺段
   不影响首行 epoch 边界身份，accrued 证据保留。

**判读**：「数据说它自己没问题」在缺段检测里是最危险的证
词——凡完整性/阈值判据，先问：这个阈值是独立证据给的，还
是嫌疑数据自己算的？后者=循环论证，一律 fail-closed。
