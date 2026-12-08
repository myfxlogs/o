---
schema_version: 2
id: unit-removal-dependents-blind-spot
kind: pitfall
risk: high
status: verified
keywords: [systemd, timer, 单元退役, 改制令, landpipe, digest, 合并链, 会话命, resident_units, unit_registry, 单点依赖]
scope: [deploy/*.service, deploy/*.timer, docs/resident_units.txt, app_config ops.unit_registry, scripts/landpipe.sh]
mech: [名册盲]
immune_layer: [机制防呆]
summary: 改制令删单元件只对账「件本身该不该退」不对账「下游谁靠它活」——O-70550 建的 landpipe --digest 自动消化拍码件一直在产，O-70720 除编删单元件+冻结令停 timer 后，lane=direct 合并链全系 Land 会话手动跑=部署咽喉系在会话寿命上；退役/删除任何拍壳件必须三向对账：下游依赖链（timer→service→ExecStart脚本）+canon 注册表（ops.unit_registry）+登记表（resident_units.txt），缺一即留暗坑
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
evidence_refs:
  - type: ticket
    ref: O-70830
  - type: doc
    ref: docs/decisions/D-70220-落地通道lane分区裁定.md
  - type: position
    ref: ops_event#84586 业主令冻结三timer停 / #84610 改制令 / journal o-landpipe-digest 18:25停
---

## 事实/症状

O-70550（5763aab79）建成直部署径自动消化：`landpipe.sh --digest` 码件
+`deploy/o-landpipe-digest.{service,timer}` 单元件+resident_units 登记
+`ops.unit_registry` 期望——收口行 lane=direct 落账后 5min 拍机械消化，
「收口无人接力自转」验收当时在案（LPDIG 拍讫行实证）。

O-70720（ff5815688「pipewatch除编改制死人」）按业主改制令删
`deploy/o-landpipe-digest.*`+resident_units 两行，随后业主冻结令
（ops_event#84586）停 `o-land-queue/o-landpipe-digest/o-mirror-push`
三 timer。改制令复工后 timer 未复跳、单元件未回仓——**码件在产、
驱动件全灭**：今夜全部 merge 由 Land 会话手动跑 landpipe.sh，
合并链单点系在会话存活上。spec O-70830 实证锚：
`o-landpipe-digest.timer` systemctl not-found+unit_state_drift#74801。

## 根因

退役判据只问「这个件该不该存在」，没问「谁的活靠它转」。
digest 拍壳是合并链的机械心脏——删它=把「收口→合并→部署」从
机器拍降级为会话接力，而会话是有寿命的（死/漂移/上下文压缩=停摆）。
同类盲区：canon 注册表（ops.unit_registry）与 resident_units 登记
是两份独立账，删单元件时三簿（仓内 deploy/、登记表、运行时注册表）
只同步了一份。

## 纪律（机制防呆）

1. **删/退任何 systemd 拍壳件前三向对账**：①下游依赖——谁 ExecStart
   它/谁靠它的产出节拍活（landpipe digest=lane=direct 合并泵）；
   ②canon 注册表 `ops.unit_registry` 期望值同步（迁移 fin_0379
   先例——期望=钦定态，墓碑 not-found 防静默复活再漂移）；
   ③`docs/resident_units.txt` 登记行同 commit 销账。
2. **会话道 vs 机器道分账**：会话只做裁决（复审/语义例外），
   泵的转动（扫描/预检/合并/推/簿记/部署）必须有 timer/常驻件
   兜底——「会话手动跑」不是架构是欠账。
3. **冻结/改制令复工后 timer 复跳清单要落账**：三 timer 停于
   #84586，复工令只点 worker/cognition/review 三件，
   land-queue/digest/mirror-push 属合并链漏复——停启清单与
   复工清单须同粒度对账。
