---
schema_version: 2
id: unit-reconcile-ownership-gap
kind: pitfall
risk: medium
status: verified
keywords: ["systemd", "timer", "reconcile", "登记不等于安装", "o-canonhit", "resident_units", "deploy_watch"]
scope: [ops, systemd, deploy, 建制单元, reconcile]
summary: 常驻单元「仓内 deploy 件+resident_units 登记」俱在仍可零安装——登记面/正本面/物理面三层各自为政，缺 reconcile organ 认领=永久 DOA；闭环=专用 reconcile 脚本挂 deploy_watch 拍+unit_registry 差分报。
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
evidence_refs:
  - type: server_fact
    ref: deploy/o-canonhit.{service,timer} 在仓+docs/resident_units.txt 登记周级常驻（O-70790），本机 ~/.config/systemd/user 零 unit、systemctl --user list-unit-files 无 canonhit——O-99396 实证；最近量表行系手动跑非 timer 拍
  - type: code
    ref: scripts/canonhit_reconcile.sh（O-99396 新建）——deploy_watch.sh 每拍调本件收敛 unit 件+enable/start，治「无 organ 认领」层
---

# 登记+正本俱在≠已装——reconcile organ 无认领=永久 DOA

## 坑形

`unit-file-installed-never-enabled` 的复发变体：上坑是「装了忘
enable」，本坑更深一层——**从没人负责装**。o-canonhit 双件
入仓（deploy/）+登记（resident_units.txt）双全，物理面
（~/.config/systemd/user + enable）零动作；仓内文档宣称
「周级常驻」而 systemd 里根本不存在该 unit。

## 机理

常驻单元生命周期有三层面，各自失修互不覆盖：

1. **正本面** deploy/*.service|timer——check_resident_units 对拍
   保证「入仓必登记」，但只验文件存在；
2. **登记面** resident_units.txt / ops.unit_registry——声明
   「应常驻」，unit_watch 只报不动（探针 charter 明示）；
3. **物理面** ~/.config/systemd/user + is-enabled——无 organ
   认领时永远停在「文件可拷但没人拷」。

pipewatch/opstool 各有专用 reconcile 自举自家单元；canonhit
落成时（O-70790）无对应 reconcile，install 步整体缺席。
「在仓∧在册」给了虚假安全感——两者都是声明面非物理面。

## 正解

- 新常驻单元票的验收三拍不可省：正本入仓→reconcile/装机径
  可重放→`systemctl --user is-enabled <timer>`+list-timers
  next runtime 实证。只写 resident_units 行=声明非安装。
- 闭环件形态=专用 `<域>_reconcile.sh` 挂 `deploy_watch.sh`
  每拍（master 收敛后即跑，仓缺件旧树空转兼容）——unit 件
  单向覆 ~/.config/systemd/user+daemon-reload+enable/start/
  变更 restart，与 pipewatch_reconcile/opstool_reconcile 同构。
- 漂移可见性双保险：reconcile 物理收敛 + `ops.unit_registry`
  登记 expect_enabled/expect_active 由 unit_watch 5min 差分报
  「单态」行——装机漏与后期被 disable 都有账可查。
