# O-68534 卫生批——部署树本地支清理 + OCI CI 健康取证

日期：2026-12-05 ｜ 执席：施工席（devin-cli）｜ 支：docs/68534-hygiene-batch

## 件① 部署树本地僵尸支清理（/opt/o）

判据：`git merge-base --is-ancestor <支> origin/master` 逐支核验；
`+` 前缀=worktree checkout 占用支先剔（禁删在飞引用支——spec ban）。

### 结果总账

- 本地支 170 → 139（删 31：28 已并祖先支 + 2 未并陈壳支 + 1 master 外零残留核验）
- 剩余 139 支全部 `+` worktree 在飞引用——**零僵尸支残留**
- starved 噪音源消除：land_queue.sh 补扫面 WTACTIVE 剔集只豁 worktree 占用支；
  未并∧非占用支全集=feat/54602-riskunit-shadow + feat/54607-skew-observe 两枚，
  均已处置删除——下拍 landq_starved 不再现 54602/54607 字样（完工判据）

### A. 未并支 2 支——zmb 双锚归档后删（内容已并实证）

| 支 | 尖 sha | 未并但内容已并证据 | 归档 |
|---|---|---|---|
| feat/54602-riskunit-shadow | 0adbe5938a | `git cherry` 判 `-` patch 等价已在 origin/master（正本经推支 88fdd3f1e 合入，#61996 祖先核验在案） | tag `zmb-feat-54602-riskunit-shadow` |
| feat/54607-skew-observe | 3c47dcd487 | 正本经 rebase 支 fix/54607-rebase@0965adb0d 合入（ancestor=M；skewobserve.go 在 master 树实证；#60730 已裁本地陈壳假火） | tag `zmb-feat-54607-skew-observe` |

### B. 已并祖先支 28 支——`git branch -d` 安全径删除（零损失）

archive/59431-stgyeq-recon-abandoned@cdac4b9ab7、binance-ro@4dc830ec9f、
feat/41030-btc-mining-hedge@7423b5ae9a、feat/50205-binance-dci-exec@7c38fd2ef3、
feat/50409-mined-inv-auto@092cee9d55、feat/50654-binance-wsapi@73e1a30e9b、
feat/54609-cmc-consume-beat@2d79e246a8、feat/54612-cmc-writepath@2d79e246a8、
feat/54613-riskunit-cap@18623b2924、feat/54617-lineage-bridge@3c14beb624、
feat/59240-budget-gate@f006091e6b、feat/59241-wake-economics@a4403741d8、
fix/50205-binance-dci-exec@7c38fd2ef3、fix/53410-closepnl-vanish-multifill@3e48f0fadc、
fix/53707-transit-redesign@4dbf4869bc、fix/53707-transit-redesign-r3@4dbf4869bc、
fix/54601-klines-writechain@b351b8a73f、fix/55787-53534-evalfloor-checkall@af43991871、
fix/hedge-dci-excl@d0d40c4d14、fix/hedge-margin-fed@a71d129e75、
fix/hedge-posside@646a3c1318、fix/hotfix-hedge-clordid@e0b2d53ff3、
fix/roster-grant-review@aabab28cc7、merge-41030@60295b0163、merge-49818@f95ae8ca52、
merge-50205@d1d02b6eae、merge-50409@5263b82706、merge-50654@baabdf79f7、
research/54599-cfd-oppsurvey@f91868cd1d、research/54605-skew-replay@b8824ba7b9

### C. worktree 占用支 11 支——核验留档不删（spec 点名族全覆盖）

祖先态=MERGED（已并 master，landq 未并集扫描天然不入——零噪音）：
feat/54600-gold-trend-probe、fix/54603-evalarm-pulsegate、
fix/54606-landqueue-throughput、fix/54607-rebase、feat/54610-portfolio-riskcap、
feat/54615-cmc-conditional、feat/54616-allocin、feat/54618-position-risk-audit

祖先态=UNMERGED 在飞工单（WTACTIVE 剔集豁免不产噪音）：
feat/54608-evidence-ladder、research/54604-oss-batch4
（zmb-research-54604-oss-batch4 归档 tag 已在案——前清场轮已锚）

## 件② OCI CI 健康核查（#68231 deploy_ci_pending）

### 取证结论：CI 本体健康，病灶=deploy_watch 待闸龄口径误火（已修）

时间线实证（ops_event + gh api 交叉）：

- 03:52:50Z bf0f3411ef99 上树，build-test run 47475636645 起跑
- 03:57:42Z 闸心跳 CI待闸（正常让位）
- **04:16:58Z deploy_ci_pending 误火**——称「待闸 90min>90」，
  但 bf0f3411 committer=%ct=02:46:35Z，push→CI 起跑仅 ~24min；
  commit 提交时戳早于推送 66min（land_queue 批处理窗），
  **闸以 commit 龄冒充 CI 等待龄**
- 04:22:47Z 该 run conclusion=cancelled（并发取消——更新 merge
  顶掉在飞 run，GitHub Actions 正常行为非断供）
- 04:23Z HEAD 推进 da6a2e81；05:09Z deploy rc=0 自愈在案

根因：`deploy_watch.sh` CI 待闸分支用 `git log -1 --format=%ct HEAD`
（commit 提交时戳）计「待闸龄」——merge commit 创建→推送存在
批处理窗，%ct 龄可远大于 CI 实际在飞时长 → 假阳性升件。
同族误火面：gh api 查询败时 CIV 空串落入 pending 分支，同样按
commit 龄误火（#60086 '查询败/缺席' 实证同判）。

### 修法（deploy_watch.sh，本支交付）

- check-runs jq 改三段 `status|conclusion|started_at`；
  待闸龄=check-run `started_at` 起算（CI 真实在飞时长）
- started_at 缺（queued 未启/缺席）→ 回落 commit 龄末位兜底
  （queued-forever/缺席面覆盖不丢）
- gh api rc≠0 → 无 check-run 实证不升 pending（查询败静默让位，
  心跳 CI待闸态可观测）
- 红径结论集语义不变（completed 非 success→deploy_ci_red）

### 验证

`deploy_watch_test.sh` 100/100（新增 ㉜ 系 7 锚：started_at 30min
误火重放不升 / started_at 150min 真滞仍升+note 实龄 / gh 查询败
rc≠0 不升 / 缺席 check-run commit 龄兜底仍升；旧红径桩同步三段制）。

CI 健康终判：**绿证+病灶修证**——GitHub Actions 近 15 run 全
completed（success/cancelled 并发取消并存），最新 master merge
run 47486059256 success 34m16s；病灶=闸龄口径非 CI 断供，已修。

## 账行索引

- 接票 #68764；件①处置簿记 #68773-#68776（30 支删除逐支 sha+
  祖先核验据+11 支 worktree 留档）
- #68282/#68231 闭环由本票处置行自然覆盖（spec ban 禁手工销）
