---
id: scan-signature-adjudication-blind
title: 扫描签名不消费裁决=已裁票重复上板+去重键不穿日界+ISO时点解析盲
date: 2026-12-11
source: 工单O-100013（O-99995 #103221终检后仍重报/O-99980/O-100001三例+O-100003延期裁逐拍重报+newsguard同URL跨日复升三火#74453/#77936/#81949+CN-015挂起ISO手感实证）
---

# 扫描签名不消费裁决=已裁票重复上板（O-100013）

- **案情**：cos_scan cosreq 签名=24h deployed 全集 hash+triage CSV 静态分类——
  不消费 ops_event 裁决行/transitions 延期转移。O-99995(#103221 COS终检后仍
  重报)/O-99980/O-100001 三例同案；O-100003 带解禁时点延期裁在账仍逐拍
  building 超时重报（12-10 两番实证）。
- **判据**：派生视图/聚合签名的去重键若只含「对象集合+时间窗」，必须补
  「裁决消费」维——台账内裁决行（event='裁决'∨裁决席note载票号）epoch
  晚于对象入集时点→出签名归 track_only 计数面；延期裁=末次转移为
  CTO/COS 席+延期/解禁词面→压超时件，解禁时点 ISO/Nh/Nd 可解照时点，
  不可解压 24h 陈旧帽防永久静默。
- **同族**：newsguard 黑天鹅升件 dedup 只有族键 24h 窗——同 URL 跨日复升
  三火（#74453/#77936/#81949）；真升件须记 canonical URL 已见键
  （probeinfo 30d）穿日界，被族窗 dedup 拦下者不记（补火面不吞）。
- **时间戳**：挂起期限=<N>h 数字形是唯一解析面——ISO-8601 绝对时点须折算
  (deadline−act_ts)/3600h 落 susp_hours 同列（fin_0400），消费面零改。
- **测试锚**：cos_scan_test 案15/16、newsguard_test
  TestEmitBlackSwanURLDedupCrossDay。
