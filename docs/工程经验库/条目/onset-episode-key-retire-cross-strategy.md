---
id: onset-episode-key-retire-cross-strategy
title: 单次入场律按 strategy_ref 计数——退役重铸同键穿透第二仓
kind: pit
date: 2026-12-09
source: 升件#91460（O-70860；产线 BREV/CSCO 22h 三连 dd_30d 杀仓重入实证）
---

# 入场权不随信号键继承（onsetRetireIfClosed 穿透）

**坑形**：O-52777 单次入场律「一个信号期只开一仓，仓平即止」原按
`strategy_ref` 数 closed 仓——仓史绑在策略名下不随信号键走。信号
存续期内 S1 平仓退役（dd_30d 杀）→ commitMint 部分唯一索引
`WHERE state<>'retired'` 对 retired 行失效 → 同键新铸 S2 零仓史 →
一仓律判定放行 → 同信号期第二仓。产线实证：BREV/CSCO-USDT-SWAP
22h 内三连入场，每连 dd_30d 杀仓，烧 fee+实现亏。

**判别**：同一 (venue,inst,template,direction) 键在短窗内出现
「退役→新铸→再开仓→再退役」链，且 fin_opp_eval 同键 verdict 连续
proposed（信号未熄灭）=入场权被跨策略名义二次消费。区分于合法再入：
信号熄灭重初现（eval signal_age_bars 归 1）时新铸策略开仓=新
episode，非穿透。

**修法**：入场权消费判据上 episode 键级——`onsetEpisodeStart` 以
最新 fin_opp_eval 行 ts 为证据时基（锚 eval.ts 非 now，同棒内
「前驱开-平-重铸」链仍被窗内捕获），
episode_start=eval.ts-(signal_age_bars-1)*24h（全 onset 族 bar='1D'）；
同键 closed 仓 opened_at 落窗内=入场权已消费→retire，reason 取前驱
fin_guard_close.trigger_kind 原词。strategy_ref 自身 closed 仓老语义
恒抑；龄不可证（无 eval 行/known=false/NULL）回落旧径 fail-open。

**推广**：「状态/权利按实体 ID 计数」的律在「实体会死而信号键不死」
的场景必穿透——凡 retire+同键重铸链路，消费判据须锚信号 episode
（证据时基×连续棒数）而非策略行。姊妹面：guardKillCooldownOK 同按
strategy_ref 数杀史——跨策略重铸同样绕过 8h 冷却（episode 律修后
同 episode 面已被本闸覆盖，新 episode 面仍存，候另案）。
