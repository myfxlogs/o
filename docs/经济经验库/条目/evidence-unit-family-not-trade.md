---
schema_version: 3
id: evidence-unit-family-not-trade
kind: case
risk: high
status: observed
keywords: [dir_perp_mom, 证据单位, 日聚类, R倍数, 多重检验]
ea_link: EA-06
summary: 族 edge 判读把相关仓位当独立样本——dir_perp_mom 纸簿裸加总 +1589 被记「唯一 edge 轨迹族」，按日聚类 N=18 t=0.51 等于没有证据；有效样本=独立日数，真账须 R 倍数口径。
first_seen: 2026-12-01
last_verified: 2026-12-01
evidence_refs:
  - {type: ops_event, id: "ops_event#46064"}
  - {type: ops_event, id: "ops_event#25524"}
  - {type: code, id: "cmd/core/famedge_beat.go"}
  - {type: code, id: "internal/platform/evstat/evstat.go"}
---

# 证据单位=族非单笔（2026-12-01 · O-52776 量表 family_edge 落成）

## 情境

O 判断「一个赚钱法有没有效」时证据单位取错，两处同病：
① 毕业闸 confGate 对每个策略（=一个标的一个方向的一笔仓）的
4 小时盯市增量做 t 检验——只能答「这一笔走得顺不顺」，答不了
「这条规则有没有期望」；
② 会话自算族 edge 时把所有纸面策略 pnl 裸加总——高度相关的
同向仓位被当独立样本。dir_perp_mom 纸簿合计 +1589 被记为
「唯一有 edge 轨迹族」（ops_event#46064 唤知席策略 edge 账），
实为 482/497 件 short_perp 同注空山寨 beta 的聚合假象。
业主 2026-11-19 已裁「12-14 后三证对拍，有效样本按日尺度」
（工单#25524），但机器侧无按该口径出数的量表——到期对拍无
机读证据。本票立量表 family_edge（读数源）+入典判据。

## 实数

- dir_perp_mom 纸面 kind='pnl' 按 UTC 日合计（11-14→12-01 共
  18 日，USD）：167.4, -180.1, 80.1, 27.2, -1.8, 1557.3, -45.8,
  3.2, 59.8, -126.4, 2008.7, -913.9, -1146.0, -3.6, 687.3,
  -253.8, 13.0, -343.6——合计 +1589.0；日聚类 mean=88.3
  sd=736.2 t=0.51；最大两日合计 +3566.0（头2日占比≈224%）。
- fin_strategy：dir_perp_mom short_perp 482 / long_perp 15；
  mt5_dir_mom short 105 / long 73，其纸面 pnl +265.5 中加密
  CFD 空头 37 件占 +193.8。
- 纸面名义中途变更：invest.paper.notional_usd 现值 50，存量
  策略多为 250——日美元合计跨日不可比，须按在册名义归一
  （r_d=pnl_d/n_d）。
- 真钱：dir_perp_mom 已平 5 笔净 -15.0（-7.49/-7.12/+7.27/
  -7.71/+0.04，名义各 $50，止损 15%=每笔风险额 $7.5，R 倍数
  -1.00/-0.95/+0.97/-1.03/+0.01，ΣR=-2.00），入场日 2 个
  （11-27 四笔、11-28 一笔——日聚类均R≈-0.64）。
- paper→probe 晋升 11 件 ≈ 491×2.5%=12.3——零 edge 下逐件
  单侧 2.5% 检验的期望过关数，过关数不超期望=闸未识别出 edge。
- 已验尸 221 具 dir 策略净 -50.9。

## 根因

证据单位取错，三重叠加：
- **相关仓位当独立样本**：同一天、同一因子方向的 N 个仓=1 个
  样本。有效样本数≈独立日数——按日聚类后再算均值/sd/t。
- **状态型信号当事件**：dir_perp_mom 信号是状态持续非事件触发，
  flap 重复提案被当独立赌注计数（姊妹案 dir-mom-short-flap-
  regime 的「拦截链有效」判读同受此误——flap 根因=信号为状态
  非事件，正解是上游单次入场律，见 O-52777）。
- **随机结果当病灶**：单笔亏损是样本不是教训，N=1 不得产生
  永久禁令；裸加总 pnl 又把名义变更期的美元序列跨日相加。

## 判据挂接

**判据挂接**：EA-06（持续性窗/统计面非瞬时值——有效样本按日聚类
=窗统计量非单笔瞬时值；样本独立性=簇内相关不计独立度）。
量表 `family_edge`（cmd/core/famedge_beat.go，20h 拍）为读数
源：纸簿 30 UTC 日窗 r_d 归一聚类、真簿 90 日窗 R 倍数按入场
日聚类、判读词=证据不足/真簿下界>0/真簿上界<0/未分胜负——
**证据标签非判据，禁接任何开仓/毕业/退役/熔断闸**（canon 硬
停止条 kill 扳机数学化=越权继续有效）。工单#25524「12-14 三证
对拍」证(a)读面=本量表。统计纯函数件=internal/platform/
evstat（零 DB 零 IO——MeanSD/TQ975/ClusterStat/BinomLB/
NeedN/Pearson/FisherZ）。

**回改点**：semantic:family-edge-day-cluster
  # 语义类——「族 edge 证据单位=日聚类」已入典（skill⑤+本案），
  # 回改面=凡消费族级 edge 判读的闸/报告改读 family_edge 量表
  # 末行，不再自算裸加总；机械断言随语义修订票立。

**证据**：ops_event#46064（裸加总记 edge 实例）、#25524（业主
日尺度裁定）、#52776（本票）；fin_paper_fill/fin_position/
fin_cashflow/fin_strategy_transition 生产实拍（scripts/fin_ro.sh
--sg 复核）；18 日序列经 evstat.ClusterStat 复算 mean=88.3
sd=736.2 t=0.51 一致。
