---
schema_version: 2
id: binance-dci-surface-dialect
kind: pitfall
risk: medium
status: verified
keywords: [binance, DCI, dual-investment, dci/product/list, optionType, exercisedCoin, investCoin, apr百分数, canPurchase, bnd-dci, PartnerPayable, applyTime方言, IP白名单, O-49818]
scope: [internal/trading/binanceexec dci/capital, cmd/research binance_dci, internal/research/dcd venue分派]
mech: [mech#同名不同券]
summary: Binance DCI 目录面=/sapi/v1/dci/product/list（签名只读，须 optionType+exercisedCoin+investCoin 三参+pageIndex 翻页至 total——参名勘误在案：本档先记 optType 系照抄病灶码，实探 -1102，详 binance-dci-optiontype-dialect）——apr=百分数串须÷100 对齐 OKX annualizedYield 小数口径、optionType=CALL/PUT 全称映 C/P、canPurchase=false 滤出、inst_id 须 bnd-dci- 前缀防与 OKX productId 撞 fin_opp_eval.inst_id；avail=Account 全额−fin_partner_payable（复用 legfunding.PartnerPayable 不重算）；applyTime 是 string|number 双态（int64 钉死=withdraw 史连败应付虚高）；签名 API IP 白名单=sg+OCI 通、dev -2015。
first_seen: 2026-12-01
last_verified: 2026-12-01
skills: []
evidence_refs:
  - type: task
    ref: O-49818（binance DCI 面+owner-share avail 读件——BTC 挖矿收益臂扫货源）
  - type: probe
    ref: OCI 实拉 /sapi/v1/dci/product/list total=443(CALL)/434(PUT) BTC-USDT 对；account BTC=0.09565109
---

# Binance DCI 面方言与 avail 口径（O-49818）

## 端点与参数（生产实证）

- `GET /sapi/v1/dci/product/list`——**签名** SAPI 只读（api_key 读权限即可，
  不需 trade 权限）。必参三元组：**`optionType`**(CALL|PUT)+`exercisedCoin`+
  `investCoin`（勘误：本档先版记 `optType`——系照抄 O-49818 病灶码非实探；
  O-52057 复探 `optType`=-1102 Mandatory parameter 'optionType'，
  `optionType`=200 双谱在案）；分页 `pageSize≤100`+`pageIndex` 从 1 起，
  翻至 `total` 收齐（BTC-USDT 对实测 total≈500+ 档）。
- 方向语义（swagger+实证）：CALL 高卖=exercisedCoin=quote(USDT)/
  investCoin=base(BTC) 锁基币；PUT 低买=exercisedCoin=base/investCoin=
  quote 锁计价币。投影 `Uly=base-quote`、`QuoteCcy=quote` 使
  `lockedCcyOf` 两向归位。
- 响应方言：`id`/`apr`/`minAmount`/`maxAmount`/`strikePrice`=string；
  `apr`=**百分数**（"2.8853"=2.8853%）——与 positions 行「年化小数」
  注记**不同口径**，消费侧 ÷100 对齐 OKX `annualizedYield` 小数；
  `optionType`=CALL/PUT 全称（OKX 是 C/P）；`canPurchase`=bool 实时旗，
  false=不可申购不入评估宇宙；`settleDate`=产品寿元终点（期限闸用），
  `purchaseEndTime` 兜底。

## 键域与分派

- `ProductID="bnd-dci-<id>"` 前缀——`fin_opp_eval`/`fin_proposal` 无 venue
  列，inst_id 是唯一判别键，不前缀会与 OKX productId 数字撞键混史。
- `md_dcd_product` PK=(venue,product_id) 原生分域零改表。
- Coins 读件按 venue 分派：`binance=Account()全额−PartnerPayable`（spec
  钦定业主 1/3 可动份额——`fin_partner_payable` 是 fin 域表须 finPool；
  负应付钳 0 同 money_card 先例；余额−应付<0 钳 0）。`Account()`=
  free+locked 总额——自持 DCI 锁仓币仍计入（spec「全额余额」口径，
  非 free-only；超支风险由 min_size 闸+业主域 condreq 兜）。
- `Runner.scan` 分源隔离：单面败不连坐他 venue（首个败因上抛、全灭才
  判臂败）——binance 凭据缺席不饿死 okx 枚举。
- 模板册 venue='binance' surface='dci' candidate 影子态：目录+评估卡
  产出、fin_proposal 零起；BTC-C 锁基币=OwnerDomain→condreq（业主域
  分流在模板态闸前，proposal_path=condition_gap_owner_domain 优先于
  template_disabled 标记）。

## IP 白名单（凭据面实证）

- 签名 API 源 IP 白名单：**sg✓ OCI✓ dev✗(-2015)**——o-research 在 OCI
  可达；dev 机探针必 -2015 须 ssh oci 跑。凭据解算=roster cred_ns→
  `finCfg.Secret`（finPool=FIN_PG_DSN 隧道）boot 一次性，key 轮换=重启。
- `readcred` 只服务 `<venue>_read.*` 钥族且 binance 无 read 键——不走
  readcred 径，走 roster cred_ns 主钥径（cmd/core binanceCreds 同径复用）。

## applyTime 双态坑（顺带根修）

- `/sapi/v1/capital/withdraw/history` 的 `applyTime`=**string**（hisrec
  `insertTime`=number——同族不同态）；`WithdrawRow.ApplyTime int64` 钉死
  =解析连败→roster degraded→settle 行断账→`fin_partner_payable` 虚高
  →avail 链输入失真。修法=自定义 UnmarshalJSON flexNum 归一回填 int64，
  cmd/core `time.UnixMilli(r.ApplyTime)` 消费面零改。
