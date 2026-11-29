---
id: gocache-orphan-outpace-mtime-sweep
title: gocache 分家缓存孤儿目收速<wt吞吐——keep集反查即收补盲
kind: pit
date: 2026-11-29
source: 工单#47344（dev盒盘100%三连merge红——/tmp/gocache-*孤儿目300个237GB）
---

# gocache 孤儿堆积（O-47344）

**坑形**：check_all GOCACHE=/tmp/gocache-<sha256(pwd -P)[:16]> 按
checkout 分家（T-0466 防并发互逐），但唯一收尸径=mtime>7d find——
wt 删除后目录成孤儿永不复用，周 worktree 吞吐~300个×0.8-1.8GB
远超 7d 收速，237GB 无声涨到盘 100% 才以「合并点 check_all 写败」
间接爆发；且 dev 本机盘位无探针面。

**修法**：尸清谓词加「孤儿即收」——keep 集=`git worktree list
--porcelain` 全活 checkout 的 TOPKEY（与 GOCACHE 命名同式反查，
权威源非路径 glob），集外目录立删不等 7d。防竞态双闸：
mtime<1h 豁免（go build 写中）+fuser 活占用不删；7d 旧律保留兜底
（冷活 wt 缓存照收）。尽力件 tolerate 不 fail check_all。

**判别**：分家/分桶类缓存（key=路径哈希）配「按龄收尸」必然孤儿
堆积——收尸判据应反查「主件是否还活着」（worktree/checkout/
登记面），龄界只作兜底不作主判据。
