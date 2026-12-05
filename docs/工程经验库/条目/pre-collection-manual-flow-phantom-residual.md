---
id: pre-collection-manual-flow-phantom-residual
title: 采集史窗外手工资金流=永久幻影残差——守恒闭合值补腿，勿猜额
kind: pit
date: 2026-12-05
source: 工单O-68301/升件#63955复读链（#68443/#68492/#68541）
---

# 采集史窗外手工资金流幻影残差（O-68301 DCD funding BTC +0.02 实证）

**坑形**：venue 侧真实资金移动发生在账簿采集覆盖窗之前（手工操作+
采集未上线/留存已过期）→ cashflow 永缺腿 → 对账残差恒定复读升件。
O-68301 实证：2026-10-21 业主手工购 DCD（ordId=11448262，fin_0115
归 owner 域）funding 户 BTC 扣款 0.02——彼时 fin_venue_bill 未采集
（~10-24 起）、/account/bills-archive 留存下限=10-24、/asset/bills
仅留存近期，venue bill 三面全不可考；对侧 okx:dcd dcd_out 腿在账、
funding 出账腿缺位 → okx:funding BTC 账本净 0.02076249 vs venue
0.00076249，残差恰=deposit 全额。

**判别**：升件称「某日平仓回款未消化」而 venue order-history 显示
该仓仍 LIVE、bills 无对应金额行——**先查 venue 订单实态再信口述/
升件叙述**（业主证词≠venue 真账，AGENTS §2 事实优先级同律）。
残差额=某笔已知 deposit/transfer 全额时，优先怀疑「配对腿缺位」
而非「金额算错」。

**修法**：守恒闭合值补腿——venue 方程净流出=残差额（本案 -0.02），
kind 取 bills 同型（acct_transfer）、occurred_at 对齐对侧腿、
source_ref 挂归因凭据软锚（dcd_baseline id=165）、NOT EXISTS 幂等。
**禁猜额**：notionalSz=0.0207 与守恒差 0.02 差 0.0007——bill 史窗
外不可考部分按 venue 实读闭合值入账，不以产品名义量硬凑。

**推广**：凡「venue 实读动了、账簿没动」且事件早于采集覆盖——
代码无病可修，修法=append-only 补腿迁移；同类**未来**事件已由
/account/bills+/asset/bills type 谱自动消化（DCD 160-163 实证），
勿为史窗缺口加投机性代码路径（双计风险大于收益）。
