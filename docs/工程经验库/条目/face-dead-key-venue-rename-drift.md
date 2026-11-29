---
id: face-dead-key-venue-rename-drift
title: 面查询 venue 死键——改名迁移后查询谓词未随迁成恒死盲面
kind: pit
date: 2026-11-29
source: 工单#47405（fin_0257 venue='mt5'→exness/xmglobal 改名后 ops_face 查询未随迁，部署 flap 升件×6）
---

# 面查询死键漂移（O-47405）

**坑形**：数据面 venue 键改名/细分后，消费面查询谓词不随迁——
fin_0257 把 md_ticks venue='mt5' 改写为桥户 token（exness/
xmglobal…），ops_face「MT5 桥行情」仍查 venue='mt5' → 恒 NULL
恒死，部署重连窗超 dead 阈每部署必升一件（6 发 flap 实证）；
同文件「行情 ticks(OKX)」面 venue<>'mt5' 反向吞真域 MT5 户行
→桥真死时 OKX 面仍绿=盲叠盲。

**修法**：死键查询改「真域枚举」非写死名单——MT5 桥行情
`venue IN (SELECT venue FROM fin_venue_roster WHERE proto='cfd'
AND state NOT IN ('disabled','removed'))`（与 mt5RosterAccounts
同口径，新经纪商插行自动入面）；OKX 面收窄 `venue='okx'`
（coalesce 保 NULL 旧行语义）。写侧注释/fact 文案同步修。

**判别**：venue/域键改名迁移（fin_0257 族）是「写面改、读面
谓词忘迁」高发窗——凡迁移 UPDATE 了 venue 值，必须全仓对拍
消费面 `venue='旧键'`/`<>'旧键'` 谓词；面活性测试夹具也要用
真域键（venue='mt5' fixture 在改名后测的是死面非活面）。
