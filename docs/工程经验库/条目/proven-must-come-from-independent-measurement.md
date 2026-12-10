---
id: proven-must-come-from-independent-measurement
title: proven 只能由独立量测对拍产生——调用方声明只是待验输入，开环减法无闭环不变量=假精确
kind: pit
date: 2026-12-10
source: O-99995 perfnav Earn 本金重建（CTO 六轮阻断+COS FIX.md 闭环设计——fab95442a 复审驳回轮）
---

# 「已核/已验证」声明≠已证——开环减法必须配独立量测闭环（perfnav earnrecon 实证）

**坑形**：`EpochPrincipalQty = inventory − Σearnings − caller_flows`
是**开环减法**——`PrincipalQtyProven=true` 只意味着「非空字符串
过了黑名单检查」，不意味着数对。COS 探针 P1–P10 全部缺陷输入
（错锚 inventory/零流谎报/漏流/双腿重复/方向反/数额错/尾行缺/
inventory 错配/负 earnings）在旧实现下**全部 proven=true 且
错数**——窗过滤+去重+canonical sort 全是「验形不验完」的黑名单
补丁，补不完。

**根因**：proven 的产出者是**调用方声明**（ZeroFlowVerified/
Flows 明细），声明错了没有任何机制兜底——声明与事实之间没有
独立证据链。

**修法（FIX 闭环设计）**：
1. **找独立量测锚**：R1=借出小时 [epoch,epoch+1h) 的结算行
   （ts∈(epoch+1h,epoch+2h) 唯一行），其 amt=epoch 整点撮合后
   全部在册余额=epoch 余额的**独立直接量测**——不经过本次
   重建的任何中间量。
2. **恒等式对拍**：`|P_back − R1.Amt| ≤ tol`，
   `tol=(扣减行数+流条数+1)×1e-8`（展示值 8dp 截断严格上界）。
   ties→proven；break→unproven 且 `EpochPrincipalQty=nil`
   （禁精确值落账）。
3. **声明降级为输入**：ZeroFlowVerified/Flows/NetPrincipalFlow
   从此只是待验声明——错声明由闭环兜底判 unproven，不再由
   声明自身产出 proven。
4. **判定顺序**：连续性→流声明→P_back→负值降级→闭环→proven
   （结构性证据缺口先于数值对拍；负值降级先于闭环保留更具体
   原因串）。
5. **unproven 也留痕**：ForwardAnchorTS/Amt、ClosureDiff、
   ClosureTol 随 earn_recon jsonb+snapshot_hash 落账——错数
   可回放诊断。

**判读**：凡「proven/verified/validated」标志位，先问——
①谁产出这个标志？②产出者与被证对象之间有没有**不经过被证
计算路径的独立量测**？③声明错了谁兜底？三问缺一=声明即
真相的开环结构，P1–P10 型探针必穿。
