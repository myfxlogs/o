---
id: landing-reject-invisible-diagnosis
title: 落地管道拒因只进 journal 不上行——五票假待并+畸形复审行出生即死（O-69900）
kind: pit
date: 2026-12-05
source: 工单O-69900 落地拒诊断链根修——69090/69100/69200/69210 四支滞留数日拒因不可分
---

# 「跳过了」≠「知道为什么跳过」——负结果不上行族病在 land_queue 实证

**病灶**：`land_queue.sh` scan 环逐支拒（缺戳/缺复审/回执不可证/
迁移依赖/冲突）全部只走 `say`→systemd journal——journal 15min 一拍
滚动即蒸发，ops_event 事实账零痕。`landq_starved` 升件 note 只载
支名清单不载因由，唤知/会话面对 5 支滞留支无法分诊「该补戳还是
该补复审还是该判废」。复审侧更尖锐：69100/69200 的复审过行是徒手
SQL 写的畸形形（`复审过(devin-cli独立复审):O-票@短sha`——行首锚
`^复审过 sha=<40hex>` 永不匹配），**出生即死**——写的人以为审过了，
闸那边根本不认，且无人能从账上看出「有复审行但形不对」。

**修法（三件联动）**：
- 件①逐支拒结构化落账：`落地拒` ops_event 行（seat=落地件），
  note 载 `支/尖全sha/rc码/因枚举/证据串`；因枚举闭集
  stamp_missing|stamp_stale|receipt_missing|receipt_sha_drift|
  review_absent|review_sha_drift|review_format|review_same_seat|
  mig_dep|merge_conflict；24h 同支同尖同因节流（新尖/因变=新行
  正当）；写败 `say` 断流警不静默。
- 件②升件分诊化：`landq_starved` note 逐支挂当拍拒因中文后缀
  （（戳缺）（回执缺）（复审格式）…），证据位指 `落地拒` 行。
- 件③复审落账唯一径：`scripts/review_pass.sh` 机械闸——自读支尖
  （不信手抄 sha）、自验 seat≠aseat∧≠cseat（撞席拒写+应急径须
  REVIEW_EMERGENCY=1 且 note 载『应急授权』）、按闸正则一字不差
  落行+落行后自验。规约/runbook/worker_runbook 三面改引，
  徒手 SQL 写复审行=违规。

**推广一（负结果必须落账）**：任何「判了不落/落了不合」的管道点，
拒因必须进 append-only 事实账且带枚举因+证据位——journal/日志是
易失面，账是持久面。判据：「若此支永不合，三个月后有人能否仅凭
ops_event 回答它为什么不合」。

**推广二（写径要有唯一机械闸）**：凡「写了但下游按正则消费」的
行，徒手写=格式即兴发挥=出生即死。消费侧闸正则是契，写侧必须
有同源机械闸（自读关键字段+自验+落行自验），文档约定拦不住手。

**推广三（考古先行）**：「14:16 后零升件」表象=滞留集未变的正确
去重（6h 同集重升兜底+集变化即升）——先查升件去重语义再怀疑
哑火，别把设计内节流误诊为病灶。

**反证条件**：若未来复审过行改由 DB 约束/触发器强制形状，
review_pass.sh 可退化为便利件；落地拒因若由统一拒因注册表接管，
枚举闭集需同步迁册。
