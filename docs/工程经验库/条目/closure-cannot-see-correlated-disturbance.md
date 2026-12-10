---
id: closure-cannot-see-correlated-disturbance
title: 闭环对拍拍不出同源扰动——独立量测双方同幅移动时恒等式假闭合，须双步锚链逐步验恒等式+身份按组绑定非键前缀
date: 2026-12-10
source: O-99995 perfnav earnrecon 八轮 FIX2（CTO 七轮阻断——首小时未申报赎回假闭合+recon 成对绑定不足，a2b4a2664 禁落轮）
---

# 「P_back=R1.Amt」只证两数相等——不证中间链没被同一只手动过（perfnav earnrecon 实证）

**坑形**：单点闭环 `|P_back − R1.Amt| ≤ tol` 验的是「重建值
vs 独立量测」相等，但 epoch→R1 窗口内的**未申报赎回**会让
P_back 与 R1.Amt **同幅下移**——两边一起错，差值照样≈0，
闭环假闭合 proven。等额申购/漏报赎回的巧合形态随机搜索无
新解，属结构性盲区非样本运气。

**根因**：闭环只有一个对拍点，扰动发生在被测区间**内部**时
两侧共模——单点恒等式对「链内每步守恒」零分辨力。同理，
「挂了 recon 的腿」用 LegKey 前缀兜底配对，前缀不匹配/
异资产 recon/无 recon 腿仍可混进 official——身份绑定按
键形不按语义组。

**修法（FIX2）**：
1. **双步锚链**：R₋₂∈(E−2h,E−1h]、R₋₁∈(E−1h,E]、
   R0∈(E,E+1h)、R1∈(E+1h,E+2h) 各取唯一行（窗内多行/
   缺席=anchor_chain_absent），逐步验
   `ρ0=amt(R0)−amt(R₋₁)−earnings(R₋₂)`、
   `ρ1=amt(R1)−amt(R0)−earnings(R₋₁)`，
   `|ρ|≤1e-8` 才许进主闭环——扰动落在任一步即
   `anchor_chain_disturbed`（ρ0/ρ1 留痕入 hash）。
2. **成对绑定按语义组**：同 (venue,account,asset) 组内
   非应计腿恰一条带 recon、应计腿按需携带**逐字节相同**
   recon（canonical JSON 相等），组级违例=
   `earn_position_pairing_broken:<detail>`；recon 自带
   Asset+EpochTS，official 时 recon.EpochTS≠StrikeTS=
   `earn_recon_epoch_mismatch`（跨日 recon 禁复挂）。
3. **声明即证据**：空流声明（declared=false）=
   `flow_declaration_absent` unproven——「没申报」本身
   就是未证，不是默认零流。

**判读**：验「A=B」之前先问——B 的测量路径与 A 的计算
路径之间，**区间内每一步**是否各自守恒？单点对拍只覆盖
端点，中间被同一扰动源污染时端点差照样为零。凡身份/配对
判定，键前缀是形状证据不是语义证据——按组（venue/
account/asset/epoch）绑定，跨组复用即破。
