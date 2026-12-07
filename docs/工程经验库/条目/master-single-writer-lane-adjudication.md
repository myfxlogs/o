---
schema_version: 2
id: master-single-writer-lane-adjudication
kind: ops
risk: high
status: verified
keywords: [master, 单写者, 单写者律, lane, D-70220, 直部署律, ruleset, non_fast_forward, enforce_admins, GitHub App, 53334, O-53727, pre-push, 绿戳]
scope: [docs/collab.md, scripts/cognition/runbook.md, scripts/cognition/worker_runbook.md, scripts/cognition/runbook.d/playbook-esc.md, scripts/cognition/runbook_card.md, scripts/cognition/statecard.sh, scripts/check_deploy_commit_seat.sh, GitHub repo rulesets]
summary: P1#53727「master单写者执法」复裁——单写者律已被 D-70220 lane 分区+直部署律取代（多写者合法化），执法对象从「谁写」迁到「什么能上岸」（戳+复审+lane闸+CI+部署闸五层机械链已在位）；GitHub 同 actor 洞残值=业主供物 GitHub App/bot（REST 无立 App 端点机器不可为，备忘#58195/#73679 在案）；可机修面已落地=repo ruleset id=28874532 master 禁 force-push+禁删 bypass_actors=[]（current_user_can_bypass=never——服务端硬约束，--no-verify/新克隆/admin bypass 全不免）
first_seen: 2026-12-01
last_verified: 2026-12-06
skills: []
evidence_refs:
  - type: doc
    ref: docs/decisions/D-70220-落地通道lane分区裁定.md
  - type: doc
    ref: docs/工单规约.md:28-29
  - type: commit
    ref: 9d66aacbe
  - type: server_fact
    source: postgres
    query: SELECT id,left(note,200) FROM ops_event WHERE ticket='O-58196' OR note LIKE '%53727%' ORDER BY id DESC LIMIT 10
    observed_at: 2026-12-06T23:50:00+08:00
    server_revision: ""
    response_hash: ""
---

## 事实/症状

工单#53727（P1，源=53334 生产事故：人工 merge 73bada6b bypass
land_queue 直推 master 并部署，16min 腐蚀账簿）自 12-01 起挂起——
原修法候选①GitHub ruleset 禁 machine seats 直推仅 land_queue 专用
凭据/App 可推、②required build-test 禁 bypass+应急仅业主凭据，
唯一解锁径=业主 web 立 GitHub App/bot 账（REST 无立 App 端点=
机器物理不可为，ops_event#58153/#68487/#73679 三次取证同判）。

2026-12-06 业主令直部署律+D-70220 lane 分区落地后，master 写者面
拓扑根变：单写者（land_queue 唯一合并写者）→ lane 分区多写者
（direct=处理会话当场合∥train=landq 机械合∥未声明=会话道
fail-closed）。票面三候选中③deploy_watch provenance 闸已被
O-58196 裁定销案（与直部署律正面冲突会刑事化合法行为，
ops_event#73518/#73523）。

## 根因或策略解释（取证裁定）

**① 单写者面已死=被覆盖非残留**。D-70220 三问裁定明载：直部署律
下「没人合」的判据不存在，会话活着就该当场合——机械合对
direct 支=抢跑越权。旧律文本残面=docs/collab.md、runbook、
worker_runbook、playbook-esc、runbook_card、statecard、
check_deploy_commit_seat.sh 共 9 处仍钦定「落地队列机械合/
land_queue 单写者/部署树禁本地 merge」——与 lane_sem 冲突，
会误导会话把合法 direct 径当越权。本 commit 已逐处对齐。

**② 执法对象已迁移且机械链在位**。单写者时代执法问「谁写
master」；现行秩序执法问「什么能上岸」——在位五层全为 git/机
械面非文档律：pre-push 形闸（origin 唯一、master 只许 /opt/o、
禁删禁 force 禁映射）+C0 合流闸+绿戳闸（6h 鲜戳逐 head）+
check_master_direct（first-parent 施工前缀闸）+票号对账；
landq lane_of() 闸（仅 lane=train 显式声明支入机械合评估）；
deploy_watch CI conclusion=success 闸（未绿不部署=53334 型腐蚀
链在部署环已断）。landq 合并也走 /opt/o pre-push 同一漏斗
（部署树发 merge_sha:master）——写径物理单漏斗未变。

**③ GitHub 层残值=actor 不分化，非 git 层可修**。全机进程同
PAT 同 actor（myfxlogs type=User），GitHub 无法分机器进程彼此；
branch protection enforce_admins=false 必须保持 false——master
上每个 push 的 sha 都无 pre-existing check（merge_sha 本地新生），
enforce_admins=true=全落地链死锁（12-05 取证#68487 复核仍立）。
同 actor 下 ruleset「restrict updates」无可分边=死路；
「require status checks」同 enforce_admins 死锁。**唯一解=第二
actor（App/bot）=业主供物，机器不可为**——残值裁定=供物挂起
非施工挂起，备忘#58195/#73679 在案不重复立。

**④ 可机修面已落地（本票②若修兑现）**。ruleset API 实测可写：
`POST /repos/myfxlogs/o/rulesets` 建
`master-ff-only-nodelete-O53727`（id=28874532，enforcement=active，
conditions=refs/heads/master，rules=[non_fast_forward, deletion]，
bypass_actors=[]→current_user_can_bypass=never）——master
force-push+删除从「仅客户端 pre-push 禁（--no-verify/新克隆可绕
+admin bypass）」升级为**服务端硬约束对所有 actor 生效含业主
token**。合法径零影响：全部 master 推送形态均为 ff（mirror_push
ff-only 预检/landq merge_sha 首亲=origin/master/breakglass sha 径
非 force refspec/直部署 ff 合），无任何合法面需 force/delete。

## 处置

- **残值裁定=核销建议**：#53727 施工面内容穷尽——候选①②供物
  阻塞（非 git 层可修），③已销，单写者律被 lane 分区取代；
  执法本意由五层机械链+新 ruleset 承继，供物残值由备忘#58195/
  #73679 承载（actor 分化供后可自闭 installation token+ruleset
  bypass 配置面）。
- **已落地**：ruleset id=28874532（服务端 ff-only+禁删）；
  9 处陈旧单写者律文档面对齐 lane_sem（collab/runbook/
  worker_runbook/playbook-esc×2/runbook_card/statecard 注释/
  check_deploy_commit_seat.sh 引导串）。
- **不做**：文档级自觉律充执法（票面明禁）；restrict_updates/
  require_status_checks ruleset（同 actor 无分边/同死锁已证伪）。

## 证据

- check: `gh api repos/myfxlogs/o/rulesets` → `[]`（建前空集）
- check: `gh api repos/myfxlogs/o/rulesets -X POST {...}` →
  `{"id":28874532,"enforcement":"active","bypass_actors":[],
  "current_user_can_bypass":"never","rules":[non_fast_forward,
  deletion]}`
- check: `gh api repos/myfxlogs/o/branches/master/protection` →
  enforce_admins=false∧required_status_checks=build-test∧
  allow_force_pushes=false（客户端面禁令在案，服务端由 ruleset 补）
- check: `git log --format='%P' master` → [部署:O-XXXXX] 系列单亲
  线性 commit+landq merge 双亲并存=ff/merge 双形合法，force/delete
  无合法径
- ref: ops_event#53727（原票三候选+验收面）、#58153/#68487/
  #73679（供物阻塞三次取证）、#73518/#73523（O-58196 销案）、
  #74904-913（70150 抢跑实案）、D-70220、工单规约 lane_sem

## 反证条件

- falsifies_when: 任一合法流程需 master force-push/删除（如历史
  重写类应急）→ ruleset 将拒→届时须业主裁定 bypass 配置或拆件；
  若发现同 actor 下仍有未过戳/未复审 commit 上岸且非 force/delete
  形 → 本裁定「机械链在位」判词失效，须重开执法面取证。

## 适用边界

- ruleset 只封 force-push+删除两形；**普通 commit 直推内容面仍
  由客户端 pre-push 戳闸+CI build-test+deploy_watch CI 闸三层承
  ——同 actor 下伪造戳/绕 --no-verify 的残余风险不变，根治=业主
  供 App/bot actor（备忘在案）**。
- 直部署律下「人工 merge 直推」本身不再是违例——53334 真损失链
  （未验码部署）已由戳闸+CI+部署闸承继防护（O-58196 销案判词）。
- 本裁定不涉钱径面、不改任何运行时代码——纯取证+文档对齐+
  GitHub repo 配置面。

## 伴生量表

- gauge_name: n/a（裁定/取证件——执法面完备性无运行时量表域；
  ruleset 拒推事件可由 GitHub audit log 事后查，未建探针）
