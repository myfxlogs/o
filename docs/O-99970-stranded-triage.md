# O-99970 landq_starved 滞留支分类处置——事实包说明

源报警：ops_event #101449（2026-12-10 04:04Z）landq_starved 报 35 支面外滞留。
全量分类表：`docs/O-99970-stranded-branches.csv`（branch/tip/remote/补丁数/判据/分类/证据/处置）。
已删支全量 sha 留档：`docs/O-99970-deleted-branch-shas.txt`（删名不删货——sha 可考古恢复）。

## 判据链（全部实证非名推）

1. `git merge-base --is-ancestor <tip> origin/master`——35 支全 UNMERGED（无祖先已落地）。
2. `git cherry origin/master <ref>` 数 `+` 行——19 支零未并补丁=全合并尸。
3. cherry+ 支逐 commit 题串对拍 `git log origin/master --grep=<subject>`——题串命中=异 sha 落地（rebase/ff 漂移致 patch-id 不等，cherry 结构性误 +）。
4. 票态/票号考古：tickets.db + master git log 票号命中数。
5. audit/* 豁免锚核查：`ops_event event='审计' AND note ~ '分支=audit/'` 全量枚举 vs 三支支名。

## 处置结果

- **判废清支 30/35**（全部 local-only 壳，无远端——零共享态损毁；sha 全量留档上件）：
  - 零未并补丁 19 支（cherry+=0，仓内大扫除判据直接适用）
  - 异 sha 已落地 7 支（题串全命中 master：o70620/59415/70200/70230/79344/batch-79344-79253/o70600）
  - 已替代 4 支：fix/81411-landpipe-race→O-99800（merge df754bf97a87 同根修 #81411）；
    fix/batch-81044-81410-78593→O-70990（81410 digest 窗已愈，O-99640 审计在案）；
    feat/o70660-eqnav-recon→O-70660 实现已落 d3cc63355（设计裁决请求已决，doc 失效）；
    fix/70440-preopen-funding→O-70440 票态 deployed + opener_gate.go 在 master
- **保留 5 支**（证据不足不判废，spec 硬约束）：
  - audit/1206-closure-review、audit/1207-simdrill、audit/1208-fengkong——审计断言载支。
    设计内豁免=「审计」收口行含 `分支=audit/<名>` 锚方入 AUDIT_EXEMPT；三支**均无锚**
    （全量审计收口行枚举无分支=audit/1206|1207|1208-fengkong）→ 现行滞留=正确非误报。
    audit/1208 另有 81216「唤知收养猝死 audit/1208 证据支」收口补记=孤儿载支实证。
    **处置归 CTO**：补审计收口锚（收口行落 `分支=` 字样→下拍自动豁免+面外登记）或判废。
  - feat/81044-batch-eval-infra（cherry+=2，题串命中 1/2）、fix/55342-53450-batch
    （cherry+=3，题串命中 0/3 但组件票 55342/53450 有 master 命中）——疑似异题落地，
    需 patch 级等价核对，本席证据不足不判废。

## 结构性观察（移交非施工面）

- 面外滞留集无衰减机制：判废支删名前会无限复报（#97325→#101449 六连拍同集）。
  本票清存量后，增量面=新面外支累积。starved 统计口径本身无误——
  「面外」后缀语义=超 7d 候选窗/非候选前缀/本地壳，滞留=设计内提醒非 bug。
  audit/* 豁免链（审计收口行→AUDIT_EXEMPT→audit_park 面外登记）实证在案
  （landq_oos:audit/1126-* 等 15 行登记在账），1206-1208 三支缺的是上游收口锚非机制病。
- feat/70310-directive-gate 与 fix/70310-owner-directive-gate 同 tip 双壳、
  feat/o70590 在 DEL 表内重复行——双壳同 tip 是历史 branch-cleanup 遗留形态。

## 验收对位

① 35 支全量 CSV/事实包=本目录三件。② audit/* 三支核实=设计内豁免**锚缺失**非统计误判——
   不修口径（修=豁免无锚载支=静默前缀豁免被否案不收，land_queue.sh:684 注释明载）；
   处置=CTO 裁定补锚/判废。③ 30 支判废后滞留集 35→5，剩余均有 owner/下一步。
④ 无 land_queue 代码改动→无回归测试新增义务（口径未动）。
