# O-99880 bill projection gap 残口复核取证定案——零复发，按已愈销案

日期：2026-12-10（UTC）· 席：Dev · 父票：O-99820 拆分件 · 锚：#85597/#97203/#97405

## 裁定

**零复发，已愈销案**——O-70850 黑洞根修（merge=`ff1039f30bfa`，
12-09 01:13 UTC deploy=ok）部署后 bill 投影缺口**零新增黑洞伤、
零写败**；现存未投影源行全部=分派判零写合法空（划转排除/他源
覆盖/闭集外），非缺口。本票按 spec③交付=连续窗口证据+销案建议，
不重复已修黑洞、不批量重投影。

## 时间线

| 时点 (UTC) | 事件 |
|---|---|
| 12-08 13:53 | #85597 升件：源行占幂等键+投影写败=永久黑洞（P1） |
| 12-09 00:08 | #97202 日对账（部署前末拍）：scanned=379 healed=211 failed=0——重投影自愈历史伤 |
| 12-09 01:13 | O-70850 verdict=landed deploy=ok——腿组事务化+冲突径重投影+advisory 锁互斥在产 |
| 12-09 01:20 | #97405 销 #85597——根因封死，残差清零归 #82049 |
| 12-09 03:06 | #97747 销 #82049——ledger_diff OKB/SATS 自 12-09 00:00 跨多拍零复火 |
| 12-09 04:40 | **部署后首日拍 #97986**：scanned=73 healed=0 empty=73 failed=0 |
| 12-10 04:40 | **部署后次日拍 #101629**：scanned=81 healed=0 empty=81 failed=0——连续两拍全空 |

## 复发判据三面核证

**① 日对账心跳行**（`event='对账' ticket='O-70820'`——每日本拍
必落，healed/failed>0 另升件）：

- 部署后两连拍全空：#97986 `scanned=73 healed=0 empty=73 failed=0`、
  #101629 `scanned=81 healed=0 empty=81 failed=0`（byCcy 全 empty：
  USDT:empty 68→76、asset 3、BTC:empty 2）——窗内无一行可愈/可败，
  未投影源行全判合法空
- `bill_projection_gap` 升件全史仅 #97203 一笔（部署前）——
  部署后 ~27h+ **零升件**

**② 缺口谓词直查**（与 ReprojectMissing 同 SQL 形）：

| 域 | 72h 未投影源行 | all-time 未投影 |
|---|---|---|
| acct（bill_id !~ 'ab-%'） | 78 | 310 |
| asset（bill_id ~ 'ab-%'） | 3 | 6 |

raw 计数≠缺口——「无 cashflow 子行」含合法空行；分派律裁定
healed/failed=0 即全空。抽样行级实证（type=2 计价币腿 24 行
主力）：

- bill `24302041`（SATS-USDT type2/sub2 USDT 计价腿
  bal_chg=−24.966，12-09 21:34:38）同刻 `fin_cashflow` 已有
  `spot_buy|USDT|−24.9415|fin_order_leg|1045`——**O 自执行单
  legCash 已记，bill 侧按设计跳过防双计**=合法空实锤；
  基币腿（SATS）由姊妹 bill `24302042` 正常投影
  `spot_buy|SATS|…|fin_venue_bill`——双腿分源记账形正确
- type=1 sub=11/12（52 行）=划转/奖励族排除域；type=160（3 行）
  =asset 域申赎；type=12 sub=200/202（2 行）=空投族——
  与 empty=73 分解吻合

**③ 生产面**：o-core `d259b412dd74` healthy（⊃ ff1039f30bfa
祖先链，O-70850 修复在产）。

## 结论与销案建议

- O-99880 → closed（已愈复核交付：本档）
- 父票 O-99820 证据链簇 bill 面 → 本面销账
- 监控面保持：billrecon 日拍继续跑，healed/failed>0 自动升件
  ——复发会自现，无需新增闸
