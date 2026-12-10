# O-99860 probe 证据通道 fin_paper_fill 取证定案——已愈，不补码

日期：2026-12-10（UTC）· 席：Dev · 父票：O-99820 拆分件① · 锚：#78147 / O-70360

## 裁定

**已愈**——原案「probe 态策略零 fin_paper_fill 证据通道」由
**O-70410**（commit `2e2ec4a0f19f6d121b859bc024ed6c5951aa5ae6`，
标题含「+probe证据通道」）根修并部署，生产 16/16 个部署后 probe
进入者 fill 全覆盖、零缺口。本票按 spec④交付=修复票据/sha+当前
生产证据+销案建议，**不补无用码**。

## 时间线对拍

| 时点 (UTC) | 事件 |
|---|---|
| 12-07 06:27 | #78147 升件：全部记账臂只扫 `state='paper'`，probe 零 fill |
| 12-07 08:46 | O-70410 commit `2e2ec4a0f`（各臂 `state IN ('paper','probe')`） |
| 12-07 10:29 | landpipe `verdict=landed merge=aaa51de7 deploy=ok`（#78899/#78900）——**修复生效线** |

## 修复面核证（当前 master 逐臂实读）

| 记账臂 | 策略扫描谓词 | probe 覆盖 |
|---|---|---|
| dirpaper.go:61 | `state IN ('paper','probe')` ∧ template∈PaperOnlyList ∧ dir∈(short,long)_perp | ✓（dir_perp_mom/mt5_dir_mom/perp-trend-daily/gold_donchian 等全册） |
| basis.go:52 | `state IN ('paper','probe')` | ✓ |
| dcd_paper.go:27 | `state IN ('paper','probe')` ∧ dcd 模板集 | ✓ |
| stakecarry_paper.go:23 | `state IN ('paper','probe')` ∧ stake-carry | ✓ |
| gridpaper.go:206 | `state IN ('paper','probe')` ∧ grid_spot | ✓ |
| xvenueswap.go:24 | `state IN ('paper','probe')` ∧ xvenue-carry | ✓ |
| paper.go:22 | `state IN ('paper','probe')`（通用结算样本臂） | ✓ |
| paper.go:82 | `state='paper'` | **正确单态**——paper→live 晋升评估，probe 有独立臂 :167 |
| xvenuepair/friction | 事件驱动按 strategy_id 落 fill | 无状态扫描盲 |

`git log -S "IN ('paper','probe')"` 逐文件回溯：dirpaper/basis/
dcd_paper/stakecarry_paper 全归 `2e2ec4a0f` 单源根修。

## 生产覆盖矩阵（probe 进入时点 > 部署线 12-07 10:29Z）

| strategy | template | 现态 | probe 进入 | 入 probe 后 fill 数 |
|---|---|---|---|---|
| 288864 | dir_perp_mom | retired | 12-07 12:06 | 2 |
| 288867/870/875 | dir_perp_mom | retired | 12-07 16:06 | 6/8/8 |
| 288727 | stake-carry | **probe** | 12-07 22:47 | 4（末行 12-09 23:00 仍在产） |
| 288659 | funding-hedge | **probe** | 12-08 05:42 | 6（末行 12-10 08:00 仍在产） |
| 288755 | funding-hedge | live | 12-08 05:42 | 11 |
| 288921/922/923 | dir_perp_mom | retired | 12-08 09:32 | 2/2/2 |
| 288954/955/956 | dir_perp_mom | retired | 12-08 13:53 | 5/10/8 |
| 289045/048/049 | dir_perp_mom | retired | 12-09 17:04 | 6/6/6（O-99830 事故三仓——probe 期 fill 照常产） |

**16/16 = 100% 覆盖，零缺口。** spec 点名 probe 288727/288659
双双在产 fill（stake-carry 24h=2、funding-hedge 24h=4）。

## 零 fill 旧案归因（非缺口）

| strategy | probe 窗 | fills | 归因 |
|---|---|---|---|
| 288725 | 12-04 19:21→12-06 09:57（~38h） | 0 | **部署线前**——修复未生效期，原案病灶实证 |
| 288731 | 12-04 23:21→12-05 15:23（~16h） | 0 | 同上 |
| 288841/288860 | probe→retired 各 ~1min | 0 | 快进快出结构性零窗+部署线前 |

## 语义核查（不伪造成交）

dirpaper 臂产出三类 fill：`open`（首见锚入场价 amount=0）、
`pnl`（markIv=240min 节距价差摊提）、`close`（四路出场）——
均为 MTM 记账事实非成交伪造；probe=实盘小仓（O-41014），其
PnL 另落 fin_position.settled_amount，fill 通道补的是**证据/
晋升统计面**（confGate 序列/净额/回撤），分工不重叠不虚构。

## 销案建议

- O-99860 → closed（已愈交付件：本档+O-70410 sha+生产矩阵）
- #78147 原升件病灶 → 可核销（修复票 O-70410 在案部署三日）
- 父票 O-99820 证据链簇 → 本面销账
