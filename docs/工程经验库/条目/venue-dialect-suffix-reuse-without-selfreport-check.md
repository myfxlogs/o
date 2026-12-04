---
id: venue-dialect-suffix-reuse-without-selfreport-check
title: 跨 venue 配置值沿用单 venue 方言先例——m尾/#尾错配被 map 闸 fail-closed 拦下
kind: pit
date: 2026-11-29
source: 工单O-47396（xmglobal map闸方言错值——fin_0024 Exness m尾沿用至 XM）
mech: [mech#同名不同券]
---

# venue 符号方言尾缀沿用坑（xmglobal map 闸案）

**坑形**：`bridge.xvenue.map` 三值 BTCUSDm/ETHUSDm/SOLUSDm 系
fin_0024 为 **Exness 单户**所写（m 尾方言），xmglobal 上桌后被
原样沿用——XM broker 自报表方言=**# 尾**（BTCUSD#/ETHUSD#/SOLUSD#，
bridge.xmglobal.symbols 177 符种子在册）。map 闸每拍
fail-closed「落闸值越自报表」——钱在场（fin_venue_roster
active{collect,execute}）无器（策略 0 行）。

**判别**：venue 符号映射配置值（xvenue.map/cfd_map/dialect 类）凡
「上一个 venue 写过的值直接复用」——先问**目标 venue 自报表方言**
是否同尾缀。Exness=m 尾、XM=# 尾、OKX=canonical 原样——三 venue
三方言，尾缀不通用。闸 fail-closed 是对的（拦下了错值），坑在
**写值时未对目标 venue 自报表核**。

**修法**：迁移携值前必对目标 venue broker 自报表（symbols 种子/
SymbolParams 活读）核尾缀与全集成员关系；同 venue 多账户注意
`bridge.xvenue.map.<login>` 子键优先于平铺键（gateHits 双查序）。
姊妹键 `exec.cfd_map.*` 消费面取证后定去留——生产执行径全走
fin_symbol_dialect+VenueSymbol 时旧键=零活读者废键，Exness 复启
仍须原值**勿一刀切改**。

**推广**：「值抄上一个 venue」是跨 venue 配置第一大坑——凡
venue×symbol 映射面，新 venue 接入第一动作=拉自报表核方言，
禁凭记忆/先例写值。验收=落闸值∈自报表∧==草案对（mapgate
硬校验双条件本就是为此设计）。
