---
id: landpipe-chain-fixation
title: 验证→落地→簿记→部署链式固化——landpipe.sh 单入口+五坑判据（O-70320）
kind: contract
date: 2026-12-07
source: 工单O-70320——2026-12-07 单会话五坑伤谱实证（70310 提前 merge+假簿记/守望黑洞/ff未验先簿记两犯/SG白跑15h旧件/手工接力遗忘）
---

# landpipe——链式机械件契形：每步状态物化+裸戳精确路径+三验链+簿记后置+部署对拍

**病灶根因**：验证→落地→簿记→部署全链=外席会话手工开环操作——单件
有脚本（check_all/deploy_at_sha/git_push），成链靠人肉记忆。人会
忘/误判/顺序错——五坑全是「链断在人工接力点」。

**契形（现行法）**：

- **单入口**：`scripts/landpipe.sh <票号> <收口sha40> [--no-deploy]`——
  会话道（lane=direct 显式声明）专属；lane=train 归 land_queue、
  未声明 fail-closed（D-70220 分区）。绑定=ops_event 最新回执行
  提取 支=/sha=/lane=，入参 sha≠绑定 sha=漂移拒。
- **同步段**：origin/master 非尖祖先→`merge --no-ff`（deploypipe
  机械重并先例）**不用 rebase**——rebase 重写提交断 O-70260 复审
  祖先绑定（复审过 sha=旧尖非新尖祖先=恒拒）；merge 保原尖为 M
  祖先=复审绑定经祖先语义存活。冲突=abort+停报+escalate 升件，
  不自动瞎合。
- **戳判据**：`-f $GITDIR/check-green-<全sha>` **精确路径禁 glob**
  ——`.mode` 伴生件 check_all 测试中途即写，glob 匹配=假戳落
  （70310 提前 merge+假簿记实证，免疫闸守推送红线兜住）。
- **三验链**：ff 预检（origin/master 须 M 祖先）→push rc→
  `git ls-remote origin master` 对拍==M——推报成功但远端未含
  （闸拒/网阻/分叉）=拒落地不簿记。
- **簿记后置**：落成行只在 ls-remote 实证后 INSERT——物理不可能
  假账（③ff未验先簿记两犯+冲正行在案的根修）。落成行形
  `落成 支=<br> 尖=<原收口sha> merge=<M>`——尖=支尖喂 deploypipe
  landed() 幂等、merge=真合入 sha 双锚。
- **部署对拍**：`deploy_at_sha.sh <M>` 显式 sha 实参（缺参=
  `${1:?}` 显式红非静默死）→部署后 `ssh SG docker inspect` 镜像
  tag==`o-core:<M12>`∧健康态∈{healthy,none}——SG 白跑 15h 旧件
  实证面（簿记新件部署旧件=账实分叉）。
- **状态物化**：每步 `step=<名> state=<ok|fail|skip>` 追加
  `/tmp/landpipe-<票>.result`（非 stdout 依赖——后台循环死/会话
  蒸发=账在）+ops_event 分步行（seat=落地件 event=落地 同
  deploypipe/land_queue 事实行族）。终态 `verdict=landed|failed`。

**推广判据**：

- 一切「多脚本成链靠人肉接力」的面=同型病灶——链式件判据四问：
  ①每步状态物化了吗（非 stdout）②每个「成功」有独立对拍吗
  （rc+远端真态，非自报）③簿记在实证后吗（物理序非纪律）
  ④终态可机读吗（result 文件/verdict 行）。
- 戳/凭据/锁类判据**禁 glob/禁前缀匹配**——伴生件（.mode/.log/
  .tmp）中途即写是常态，精确全路径 `-f` 是唯一安全形。
- 「报成功」≠「做成了」——push/deploy 类副作用操作必须有
  **独立第二通道对拍**（ls-remote/docker inspect），单 rc 不足信。

**反证条件**：若 land_queue/deploypipe 收编会话道全链（lane 分区
裁撤），本件退化为其前置同步段——词表/判据面仍有效。
