---
id: recon-locked-position-caliber
title: 对账分母漏 finance 锁仓=假差告警族——锁仓面独立采集+成分行三分解+口径闸（O-60940）
kind: pit
date: 2026-12-06
source: 工单O-60940 ledger_diff_okx_BTC 0.0192 误报破案——ordId11448262 LIVE 双币锁仓 0.0207BTC 被口径排除在外
---

# 「活钱读面」≠「账户全部资产」——finance 锁仓部位必须显式入分母

**病灶**：`ledger_diff_okx_BTC` 账实差 0.0192BTC≈$898 告警——
venue 交易所活钱 0.00076 vs 账本 0.02。钱没丢：0.0207BTC 锁在
OKX 双币赢（dcd）LIVE 单 ordId11448262。豁免链撤役后此类差持续
报警=狼来了病（真警报被淹没）。根因=对账分母只读「活钱」面
（trading cashBal+stgyEq/funding bal/savings amt），finance 锁仓
（dcd 在持名义/Earn 持仓）无独立成分账——锁仓漏计与真差不可分。

**修法（三件齐）**：
- **锁仓面采集**：`fin_locked_snap` 现状表（venue/scope/ccy/
  source/ref_id 主键 upsert）——`snapLockedPositions` 挂
  fundSaveBalances 读面尾段，dcd 在持单（live/pending_*）名义+
  earn 持仓小时级幂等刷新（55min 新鲜窗闸），settled/redeemed
  出锁仓面自然老化。慢拍不追实时——锁仓变动粒度=申购/结算日级。
- **成分行口径账**：`fin_recon_component`——over 闸每键落
  venue/ledger 活钱+锁仓四分量+豁免+差额，恒等式
  cash_diff+locked_diff=eq−net，dominant=|分量|大者定性
  （cash/locked/balanced——真差归唤知分诊不机判）。
- **recon 分量捕获**：reconRow 增 vLocked（venue dcd:* 分量名族
  合计）/lLocked（dcdBase 归户额）——分量读面缺席 vLocked=0
  不虚构、账本侧照计（读面缺≠锁仓无）。

**判据钉**：分母=活钱+finance 锁仓是**口径声明**非读面细节——
venue 侧各账户桶（trading/funding/earn/dcd）本就分账，缺的不是
数据是**成分归名**：哪块钱是锁着的必须能从分量名/基线凭据
逐件归出。凡「venue 实读总额 vs 账本净额」对拍，先问分母各
成分的锁定属性再谈差。

**机械闸**：`recon_locked_caliber_test.go` 三桩——阳性夹具
（ordId11448262 同构 0.0207BTC 两侧同计零误报）+分量缺席不虚构
+成分行分解 dominant 定性。**口径漂移再犯=桩红=check_all 闸红**
——有人把 dcd:* 分量族或 dcdBase 归户从 reconRows 摘掉，测试
当场红，非升件轮回（O-60940 前身=豁免链撤役后误报靠人肉定性
轮回三轮才立案）。

**推广一（快照≠判据）**：锁仓快照表是**口径账**不是对拍输入——
recon 仍走 venue 现读（60s 缓存新鲜度），快照供审计/分解/漂移
检测。拿慢拍快照喂实时判据=陈旧窗内结算/申购造假差（反向坑）。

**推广二（成分名即口径）**：venue 分量名（BalPart.Name）是
锁定属性的载体——`dcd`/`dcd:<productId>` 前缀=锁仓族；新增
finance 产品面（新 sfp 族/Earn 新品）入 venue 读面时必须同步
定分量名族归属，否则锁仓漏计静默复发。新分量名默认=活钱面，
锁仓属性须显式声明。

**反证条件**：venue 侧 finance 锁仓面整体退役（dcd 产品下线+
savings 并入活期）→ 锁仓分量恒零，表/闸可简化；或对拍改
NAV 口径（市值含浮盈）→ 本现金基分解不适用需重设。

## 证据

- check: `go test ./internal/ledger -run 'TestReconRow|TestWriteReconComponent'`
- result: 3 桩全绿——阳性夹具两侧同计、分量缺席不虚构、成分行 dominant 定性正确
- ref: migrations/fin_0345_locked_snap.sql、cmd/core/fundsave.go snapLockedPositions、internal/ledger/recon_acct.go reconRow.vLocked/lLocked

## 适用边界

- OKX finance 产品面（sfp/dcd、simple earn）——其它 venue 锁仓
  面（如 binance DCI）同法但需各自 venue 读件+scope 键。

## 伴生量表（T-0332）

- gauge_name: fin_recon_component dominant 分布
- class: 对账口径成分
- query: SELECT dominant,count(*) FROM fin_recon_component WHERE ts>now()-interval '7 days' GROUP BY 1
- threshold: locked 占比>50%=锁仓口径仍是差主因（修后应趋零——真差/活钱差为主）
