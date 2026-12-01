---
schema_version: 2
id: deploy-face-piggyback-stale-reconcile
kind: pitfall
risk: medium
status: verified
keywords: [deploy, tree-sync, reconcile, desired-state, 早退径, 滞留, 水位, nondeploy, 搭便车]
scope: [deployment, tooling]
summary: 部署管道多面（source tree/image/OCI）而某面无自身 desired-state reconcile loop、只搭他面尾步/便车时——他面任一早退径（窗外排队/锁持/CI待闸/部署败/证空跳）都令本面静默滞留且零信号；修法=每面独立 reconcile 先于一切早退判+水位幂等+败退避，补丁式「某出口补跑一次」恒 partial
first_seen: 2026-11-30
last_verified: 2026-11-30
skills: []
evidence_refs:
  - type: ops_event
    ref: "51896"
  - type: commit
    ref: 358faa4491c6134940d3ed2096ae98f7ab83590e
---

# 部署面搭便车=早退径静默滞留

## 病灶（工单O-51896 复审判词，2026-11-30）

deploy-faces.tsv 将 scripts/* 等钉为 nondeploy「检出即生效」——件靠 rsync
同步到 SG synced 树生效，但该同步面没有自己的 desired-state reconcile
loop，只搭两条便车：deploy_image 尾步⑧ 与 358faa449 补的 clean 分支。
凡 mixed diff 窗外排队、部署锁持让位、CI 待闸、deploy_image 失败，
nondeploy 件即滞留 SG /opt/o 且零信号（8fe99692 合入后 dispatch 滞版
实证）。358faa449 只把「证空」一个出口补上，同类滞留四条径原样复现。

## 判据（可复用）

- 面 A 的生效依赖面 B 的尾步/某分支出口 = A 无 reconcile 权；
- 面 B 每多一条 early-exit 径，面 A 就多一条滞留径——补丁式「出口补跑」
  枚举不完，恒 partial；
- 正确形=每面独立 reconcile：收敛点后先于一切早退判对账，水位幂等
  （同 desired 零重复）+败退避（密集唤起源不放大流量）+败升件显形
  不翻他面判据。

## 修法在案

deploy_tree_sync.sh=tree 面唯一实现（git archive HEAD 精确内容防脏树
泄漏+o-tree-sync:<sha> ops_event 水位+同 HEAD 300s 退避戳）；
deploy_watch 在 master ff 收敛后、一切早退判前调用；deploy_image 尾步
归并同件幂等；deploy_sync.sh 收编为兼容壳。
