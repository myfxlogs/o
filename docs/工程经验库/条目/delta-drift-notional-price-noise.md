---
schema_version: 2
id: delta-drift-notional-price-noise
kind: pitfall
risk: critical
status: canon
keywords: [guard, delta_drift, 腿量失衡, 名义现价, 基差噪声, 误杀, 死亡循环, 对冲]
scope: [guard 判据链, 腿量口径, 漂移度量]
summary: delta_drift 旧口径=两腿 USD 名义**现价**差——价格/基差噪声直接入漂移量，收租仓出生即超标逻辑必杀（#293-295 <15min 三连处决）；真漂移=腿量失衡（venue 现读 vs 台账期望），价/基差结构性零入量
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: []
evidence_refs:
  - type: incident
    ref: position#293-295 收租长子三连 delta_drift 处决——imb 41.5bps>band 20bps 但两腿开仓价差天生 21bps=出生即死刑；270 尸检 36 例 delta_drift 杀近全收租族
---

## 病灶

`imb=(n1−n2)/avg×1e4`，n=腿 USD 名义**现价**（qty×tick 现价）——对真
delta 中性仓（现货+线性永续同资产），价格/基差移动**不破中性**（两腿
线性同涨同跌），名义现价差却把基差波动当漂移：OKB 两腿开仓价差
spot76.71/perp76.55 天生 ~21bps>band 20bps——出生即超标，15min 内
市场正常呼吸必触杀。且 fin_order_leg 腿量是开仓静态记录——旧指标对
「成交/清扫/漏单」真漂移结构性失明（量不变、价动即报失衡=假阳性
满格、真失衡盲区）。

## 修法（O-70650 落地件）

① 真漂移=腿量基量差分：book=全体在仓腿账面符号化 base 量Σ
（fin_order_leg 实填量），venue=sizer 现读取符号化 base 量Σ
（ContractPosDir×ctVal / SpotAvailBal）；relLoss=1−venue/book 带号比
clamp[0,1]，diffBps=|relLossA−relLossB|——价格/基差零入量；
② 判死链四闸：幼仓宽赦（<30min 整段跳判不播种——开仓瞬时量不对称
不入基线）→基线播种（drift_open_bps 宽赦后首拍落列零杀）→
band_eff=max(hedge_band, mult×|基线|) 罩持续残差→滞回确认
（diff>band 须持续 300s=不可逆证据，同 79253 误杀止血哲学）；
③ 死亡循环闸：策略名下最近 guard 杀仓后冷却窗（缺省 8h=一结算窗）
内禁重开——防空转烧费（每轮开平 ~$0.07，10 轮≈仓本金 10%）。

## 判读纪律

- **度量选型先问「变量进不进量」**：名义/现价口径把价格面当量——凡
  「两腿同资产线性」结构，价差/基差是噪声非信号；腿量（张数/币量）
  才是对冲破缺的真载体。
- **band 必须>出生摩擦实测**：固定阈值对照「两腿开仓价差+滑点」——
  开仓基线播种（宽赦后稳态值）入列，band_eff 动态覆写=残差域自罩。
- **guard 杀仓=不可逆证据门槛**：单拍毛刺/venue 读抖/外部瞬时态不杀
  ——滞回确认窗跨拍才算数；venue 读面缺席=不可判跳判不估（禁估不杀）。
- **现货腿 venue 读=钱包总余额非仓位归属**：外部持币掩盖现货腿部分
  损=漏判向（非误杀向）——合约腿 ContractPosDir 精确、现货腿近似，
  venue 面结构性上限在案。
- **簿记期望=池级合并**：同 driftKey 多仓共享 venue 净额——venue 无法
  逐仓归属，池失衡时同池仓同判同杀（净额语义下正确）。
