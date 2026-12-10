# O-99997 transit stuck 存量核销事实包——intent #35/#41 全链取证

取证时点：2026-12-10（生产 psql + fin_venue_bill + fin_recon_component +
fin_cashflow + ops_event 五源交叉）。结论先行：**两笔 450U 资金未丢失、
未重复敞口失控——venue 侧申赎/划转链完整闭环，stuck=簿记归因
错配孤儿（bill 证据被同额 intent 互抢冻结），资本影响=零调整**。

## 一、逐笔事实包

### intent #35（decision_id=36116，initiated 2026-12-08 05:30:42.893Z）

| 环节 | 证据 | 值 |
|---|---|---|
| intent | fin_transit_intent #35 | earn_deposit 449.99999999758086 USDT okx:funding→okx:earn，deadline 05:45:42，state=stuck，escalated=t |
| src 侧 bill | fin_venue_bill id=23354929 / ab-105917677335 | type=75（Simple Earn subscription）bal_chg=−449.99999999 @05:30:43（intent 后 1s） |
| dst 侧 bill | 同 23354929（type75 一账同证两侧——funding→earn 申购形） | +450 计入 dst_settled=449.99999999 |
| 赎回链 | bill id→ab-105917680578/80/81/613 族 @05:32:15-17 | type76 +452.24999999（赎回）→type131 −452.25→type1/12 −449.99→type130 +449.99 划转链 |
| cashflow | #13885-13890 | acct_transfer −449.99@okx:funding(05:30:43)、earn −2.25/trading +2.25(05:31:15 md_account_events)、funding ±452.25/±450(05:32:15-17) |
| 账户向量 | fin_recon_component okx:earn | venue_total 05:30:42=8077.89275469 → 05:47:16=7975.14275471（−102.75=−2.25 buffer 残腿−100.5两笔50.25赎回腿） |
| 判读 | src_settled=419.42640532（净桶部分额——funding 侧被同期 ±50.25 划转对冲污染）dst_settled=449.99999999；evidence={"src":[],"dst":[]} **空集** |

### intent #41（decision_id=36129，initiated 2026-12-08 05:57:50.688Z）

| 环节 | 证据 | 值 |
|---|---|---|
| intent | fin_transit_intent #41 | earn_deposit 同额同向，deadline 06:12:50，state=stuck，escalated=t |
| src 侧 bill | fin_venue_bill id=23365785 / ab-105917751274 | type=75 −449.99999999 @05:57:51（intent 后 1s） |
| 赎回链 | ab-105917888200/319/979 族 @06:07:42-43 | type76 +452.24999999→type131 −452.25→type130 +450→type1/12 −450 |
| 伴生 intent（非重复敞口——各有主） | #39 deposit 107.45757848 trading→earn @05:57:54 closed；#42 deposit 41.85000575 @05:58 closed | 对应 bill 23365783/84（−107.46/+107.46）、23365983/84（±41.85）——同窗多 intent 并行各自闭环 |
| cashflow | #13916-13936 | funding −449.99(05:57:51)、−107.46/+107.46、±50.25、±41.85、earn −3.69/trading +3.69(05:58:57) |
| 账户向量 | fin_recon_component okx:earn | venue_total 05:47=7975.14275471 → 06:22:47=7971.46628015（−3.67=息扫同步双边，ledger 同降——归因一致） |
| 判读 | src_settled=0 dst_settled=0，evidence={} **全空**——连旧净桶额都未结算 |

## 二、spec 六问裁定

**Q1 两笔 450U 最终资金位置与账户路径**：
资金→OKX funding −450（type75 申购）→earn 产品 +450；同期 earn→trading
赎回息扫链（type76 +452.25 含息→funding/trading 划转 type130/131）。
期末 okx:earn venue_total=7971.47 USDT（06:22Z 在案），okx:trading
venue≈1710 USDT——**两户实数齐备无缺口**，450 本金已在 earn 产品
簿内被后续赎回/申购循环正常进出（后续 intent #46/#47/#48 07:11-07:23
同额链全部 venue_bill_evidence 闭环）。

**Q2 每轮多出 ~2.25U 是什么**：**50bps redeem buffer
（450×1.005=452.25）——COS 2026-12-10 补证钦定口径，非 Earn 利息、
非既有余额赎回、非重复本金**。type76 赎回额恒=本金×1.005：
452.25=450×1.005、257.80≈256.4×1.005、450.76≈448.3×1.005（#47/#48
同形佐证）。buffer 属账户分桶残留（COS 初步资本裁定：不据此调
capital base）。注：05:31:15/05:58:57 md_account_events earn→trading
小额划转（−2.25/−3.69）为同期独立账户shuffle流，非 buffer 本体。

**Q3 是否重复发起/短窗重复敞口**：**否——无资金层重复敞回**。
#35/#41 各有独立 venue bill（23354929@05:30:43、23365785@05:57:51）
各自 1s 内落地，属 earn_deprice 再平衡循环的正常重复申购（#31/#33/
#46 同额 intent 全部正常闭环——该循环本身高频设计内）。但**簿记层
存在证据互抢**（见 Q4）——同额同型 bill 跨 intent 误归因。

**Q4 #35/#41 如何机器可审计核销**：
根因=**bill 证据跨 intent 互抢冻结**（transit_venue_evidence.go 全局
贪心+closed intent 证据冻结锁定）：
- #31（04:31，closed）dst 证据集=[23330805, **23348293**]——23348293=
  **#33 自己的申购 bill @05:14:59** 被 #31 锁走；
- #33（05:14，closed）src=[**23354929**]（=#35 bill）、dst=[23354929,
  **23365785**]（=#41 bill）——#33 自身 bill 被 #31 拿走后向后抢
  #35/#41 的；
- #35/#41 rightful bills 被 closed intent 冻结 → evidence 空集永不可
  重归因（72h 窗内仍参证但无 bill 可配）→ 永久 stuck。
- last_evidence_at 实证：#31=05:14:59（=#33 bill ts）、#33=05:57:51
  （=#41 bill ts）——抢证时间线吻合。
**正确 bill→intent 映射（COS 补证钦定）**：
23330805→#31 / 23348293→#33 / 23354929→#35 / 23365785→#41 /
23395499→#46——五笔 type75 同额 bill 与五 intent 一一对应，
#31/#33 证据集各含一笔"隔壁"的 bill=互抢实锤。

**证据-金额一致性缺陷**：#35 dst_settled=449.99999999 非零但
evidence={"src":[],"dst":[]} 空集——settled 额是旧净桶径写入的
残迹，新归因零凭据却不回冲金额=账实自相矛盾，核销必须连金额
一致性一起修（不得只补 evidence 留假 settled）。

核销径（禁手工 SQL 抹平）：需代码级「证据让渡」——对 closed intent
重开证据仲裁或人工裁定函：将 23348293 归还 #33、23354929 归还 #35、
23365785 归还 #41 后重跑归因闭环（同步校正 settled↔evidence 一致
性）；或裁定「资金事实已由 venue bill+recon 双源证毕」直接置
closed+completion_ref=人工裁定引用。

**Q5 未来 Earn subscription/redemption/account transfer 往返链自动归并**：
根修方向=transitEvidenceTypes/allocate 加**因果窗约束**——bill.ts 必须
∈ [intent.initiated_at, intent.deadline+grace]（#31 的 dst 抢 #33 bill
@05:14:59 距其 deadline 04:46 已超 28min——窗外证据本不该参赛）；
同额同型 bill 增 **decision_id/clientId 级联锤**（intent.decision_id
→fin_risk_decision→venue 请求链）优先于时距贪心；closed intent 证据
冻结前应过「 rightful-owner 校验」（bill.ts 距 owner intent 发起
时点最近者优先权）。

**Q5b capital base 是否需调整**：**不需要**。NAV 读 venue 实数
（okx:earn≈7971、trading≈1710、funding 实读在案），intent 行是
簿记态非资金态；两笔 stuck 不产生资金敞口（venue 侧链已闭环）。
资本影响=零——但 performance NAV 转正前须核销这两行消除「stuck
阻塞 capital base 转正」的簿记闸（spec 背景所述阻塞点）。

## 三、生产验收面

- state='stuck' 现存量=**恰 #35/#41 两行**（open=0，12-08 07:11 后
  19 笔 intent 全 venue_bill_evidence/conservation_pair 闭环——
  系统自愈面在产）。
- 资金链全复查径：intent→fin_venue_bill(bill_id)→fin_cashflow
  (source_ref=bill id)→fin_recon_component(account_id 粒度) 四跳
  机器可达，本事实包已按此链逐笔锚定。
- 回归测试面（建设议）：subscription+redemption+trading/funding 混合
  链——同额多 intent 并发+互抢场景（#31-#33-#35-#41-#46 真实序列
  可作 fixture），断言因果窗外 bill 不得参赛+rightful-owner 优先+
  settled↔evidence 一致性（空证据集不得留非零 settled 残迹）。

## 四、移交项

1. **核销执行**归 Land/具权席：证据让渡代码径或裁定函径二选一
   （本席禁手工抹平——spec 硬约束）。
2. **根修票**：transit matcher 因果窗（bill.ts∈[initiated,deadline+grace]）
   +rightful-owner 仲裁+settled↔evidence 一致性回冲——建议独立小票
   承接（体量=allocate/matchTransitExact 约束加固+回归测）。
3. O-81783（12-08 判词「伪滞留真归因缺口」）与本事实包互证——
   该票根修方向应并案。

## 五、根修设计备忘（CTO 2026-12-10 裁定收窄面——供续作施工）

**裁定**：核销=证据让渡/仲裁代码件（禁裁定函直closed——会留
#35 settled非零↔evidence空病灶）；根修收窄=legacy closed evidence
仲裁/让渡+settled↔evidence 回冲+#31/#33/#35/#41 真实序列回归夹具；
**不得预断 deadline+grace 因果窗**（O-71140 已有 initiated+24h 窗
且后续 19 笔自愈——改窗须 fast-follow 另证）。

**机制面（transit_venue_evidence.go + transit_evidence_alloc.go 实读）**：
- same 型 intent（funding→earn）阶段一产 side=2 对——一 bill 双归
  src+dst；阶段二 allocate 对 dst 侧独立再扫 bill 池（used 集排除
  已配）——dst 侧可越过本 intent 窗口再向未来 24h 内同额 bill 伸手。
- `locked` 图=非 eligible（closed/超龄/op外）intent evidence 内
  bill id 硬排除——错配一旦被 closed intent 冻结即永久锁死，
  eligible intent 再无 bill 可配→evidence 空集+settled 残迹
  （math.Max 保旧额不回冲）= #35/#41 终态。
- 互抢链：#31.dst 抓 #33 bill(23348293)→#33.src 抢 #35 bill
  (23354929)+#33.dst 抢 #41 bill(23365785)→#35/#41 双零饿死；
  #46 因时序靠后恰好自证闭环。

**建议修法（仲裁/让渡径，机器可审计）**：
1. settle 尾段加 `arbitrateLockedEvidence`：对 evidence 空集/缺侧
   的 eligible intent，扫 locked bill——rightful-owner 判据=
   「bill.ts 之前 initiated_at 最新且 spec 匹配的 intent」（五笔
   type75 实证此规则 100% 正确归位）；holder=closed intent 让渡
   条件=让渡后其各侧 evidence 和仍≥amt−tol（同额 type75 双归
   冗余可释一笔不伤 settled）；双边 evidence+settled 同事务重写
   +auditTransitReattr 落审计行。
2. settled↔evidence 回冲：重归因后若 evidence 集空而 settled>tol
   →settled 归零（旧 math.Max 残迹不再保——空证据非结算事实）。
3. 回归夹具：#31-#33-#35-#41-#46 真实序列（5 intent+5 type75
   bill+时序）断言 rightful-owner 归位+#35/#41 闭环+closed 侧
   settled 不破。
