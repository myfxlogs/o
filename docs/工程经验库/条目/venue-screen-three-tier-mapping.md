---
schema_version: 2
id: venue-screen-three-tier-mapping
kind: lesson
risk: low
status: verified
keywords: [venue_inst_new, 机筛, 研究评估, 三档裁定, 可提案, 观察, 丢弃, O-99690, 卡#642460, 卡#642461]
scope: [venue新品机筛, 研究评估轨, ops_event机筛注, 族提案]
mech: []
immune_layer: [机制防呆]
summary: venue_inst_new 机筛净面逐卡评估的三档映射规则——既有评估器覆盖且本拍阴性=观察（机器继续扫不立新族卡）；产新族卡=可提案（proposed 态回 COS/业主裁，禁自动激活）；零本地覆盖+量额亚阈=丢弃（覆盖落地可重筛）；机筛「高波动+成交额」本身不是 alpha，量×费错配（JCT 量最大费率最高仍阈未过）说明瓶颈在成本/极端阈非信号缺失
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [venue新品机筛, 研究评估轨, 族提案裁定, 新资产类准入]
evidence_refs:
  - type: ticket
    ref: O-99690
  - type: doc
    ref: docs/O-99690-venue-inst-new-22-eval-2026-12-09.md
---

# venue_inst_new 机筛净面三档映射规则

## 适用面

机筛注（判据 vol≥$100k∧range≥1%∧live）产净面后，研究/评估轨逐卡
补六字段（venue/资产类/流动性/深度/资金费或基差/可执行容量/净收益
公式）并落三档——O-99690 22 件实证定型。

## 三档判据（按序适用）

1. **可提案**：产新族卡（卡号 proposed 态）——四字段全有据+容量
   可算。**激活权属 COS/业主，评估席永不自裁**（spec⑥红线）。
   容量短板须在卡面分级（O-99690：卡#642461 的 JITOSOL 腿
   ~$1k/1%日量≈零——卡可立腿分级读）。
2. **观察**：既有评估器（funding/grid/dir/trend 自动扫
   md_funding/md_klines 全量 inst）已覆盖且本拍判词阴性
   （net薄/band_blown/阈未过/no_spot_leg 等）——不立新族卡，
   机器继续扫。阴性=阈未过非盲区。
3. **丢弃**：零本地覆盖（md_klines≈占位行）+无 perp 腿+量额
   亚阈（<$400k 档）——「无 depth 持久史下不可假设容量」是
   结构性判据；覆盖落地是唯一重审条件。

## 判读警戒

- **量×费错配**：高量×高费率≠可收（JCT $2.2B×+17.19%/7d 仍阈未过）
  ——成本/极端阈是瓶颈，先查阈再谈信号。
- **负费率天然不利**：carry 族先看 funding 均值符号（POL $31M 量
  但 −4.70%/yr=方向即死）。
- **lst/goldtoken 腿容量分级**：质押 APR 高（JitoSOL 5.7%）但现货
  腿薄（$104k 量）——carry 收益上限被现货腿容量锁死，卡面须分腿
  计容量非取整卡容量。
