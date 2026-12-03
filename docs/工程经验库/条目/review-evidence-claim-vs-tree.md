---
schema_version: 2
id: review-evidence-claim-vs-tree
kind: procedure
risk: high
status: verified
keywords: [复审, review-evidence, 证据链, 测试存在性, 回执, oracle, landq, 复审拒]
scope: [ops_event, scripts/land_queue.sh, scripts/check_all.sh]
summary: 复审不得把施工回执的「测绿/已修」当证据——先在复审对象同一 sha 的树上核
  宣称产物真实存在（测试函数体/迁移/配置键/命令输出），再复跑或等价核验。宣称绿而
  树上只有注释或空壳=证据链断，复审拒打回并载返修点。
first_seen: 2026-12-02
last_verified: 2026-12-03
evidence_refs:
  - type: probe
    ref: "ops_event#58145/#58210：fix/53748-57799 回执宣称验收测绿，支上 TestDeskOrphanClaimInflightExcluded 仅注释无函数体，复审拒打回"
---

# 复审先核「宣称的产物在树上真实存在」

## 病灶形

施工回执写「验收测试已绿」，但复审若只读散文不核树，可能把未落地修复放行进
落地队列。实证：`fix/53748-57799` 回执宣称 `TestDeskOrphanClaimInflightExcluded`
测绿，支上该名只见注释、无测试函数体——宣称与树不一致，oracle 不成立。

## 判据/免疫

复审三步不可省：

1. **同 sha 核物证**：在候审 sha 树上 `git grep`/读文件确认测试函数体、迁移、
   配置键、样本夹具等宣称产物真实存在；
2. **同 sha 核行为**：能跑则复跑目标测试/最小 oracle；不能跑则写明替代核验
   （merge-tree/静态断言/生产实读）与理由；
3. **复审行载三维**：内部一致、oracle 对拍、边界语义；缺一不得写「复审过」。

回执/候审行是索引不是证据。树上不存在、输出不可复现、sha 与回执不一致，
任一命中=复审拒打回，返修点必须具体到文件/测试/断言。

## 防点

- 测试命名：宣称的 `TestX` 必须有函数体并被 `go test -run` 命中；
- 迁移命名：宣称的迁移文件必须存在于迁移链且号唯一；
- 部署命名：销票引「修复已上线」必须满足 `git merge-base --is-ancestor
  <修复sha> <部署sha>`，部署 rc=0 本身不是修复证据。
