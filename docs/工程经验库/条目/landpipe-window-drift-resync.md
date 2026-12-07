---
id: landpipe-window-drift-resync
title: verify窗内master漂移共存根修——landpipe末刻resync+态势页戳随树迁（O-70380）
kind: contract
date: 2026-12-07
source: 工单O-70380——70360实证push步非ff形败（cognition解冻后每拍态势页簿记推master尖，verify窗内尖必漂移=ff形必坏）
---

# landpipe 落地段末刻resync——漂移不赌窗：态势页单件漂移戳随树迁，他件漂移原地重验，上界3拍显式败

**病灶根因**：landpipe verify段（check_all 5-25min）与 push 段之间
master尖必漂移——自我席每拍态势页簿记commit直推master尖
（docs/态势.md），叠加 mirror_push/land_queue/他会话推件，窗内
任何一推都使 `origin/master` 非 M 祖先=ff形必坏。70360 实证：
sync M=24daf93e（合 57c8a80d4）→verify 4.5min→push 判
origin/master=4477de5c4（态势页）非祖先→die push 整链重跑。
旧码 fetch 在链首（sync 前），push 前用的是可陈达 25min 的
remote-tracking ref——「ff预检过」是对旧快照的假阳性。

**契形（现行法，landpipe.sh §6）**：

- **末刻resync**：push 前 `git fetch origin master` 取真态→
  `merge-base --is-ancestor` 判 ff——非祖先即工树
  `merge --no-ff origin/master` 末刻再合（同 sync 段径保祖先链，
  复审绑定经 O-70260 存活），回环重判至 ff 形或上界。
- **漂移面分诊**（`git -c core.quotepath=false diff OLD_M M
  --name-only`——CJK 径须 quotepath=false 否则转义形永不等=假重验）：
  - 全中 `docs/态势.md` 单件 → **戳随树迁**（`cp check-green-OLD_M
    check-green-M`）——态势页=check_all 全谱闸/go测试/桥审计零
    消费面实证（仅 deploy_tree_sync 排除引用+会话 runbook 读面），
    码面逐比特同=绿判定不变，land_queue 快径同判据；
  - 含他件 → **原地重跑 check_all** 再验（窗缩到推前秒级——不赌
    窗不裸迁；戳由 check_all 自盖 M）。
- **上界与分辨**：resync 合并≤3 拍，持续漂移=die push 显式败让位
  人工（不静默重试）；推败后 fetch 重判——远端仍非 M 祖先=窗内
  再漂移回环，已是祖先=真闸拒/网阻 die。末刻合冲突=abort+升件
  停报同 sync 径。簿记仍只在 ls-remote 对拍后落（WOUND③不动）。

**推广判据**：

- 「先验后推」链的**验窗即赌窗**——凡 verify→push 间有时延的
  落地件，ff 判据必须绑**推前末刻 fetch 的真态**而非链首快照；
  快照龄>0 的祖先判=假阳性源。
- 簿记/状态页类高频 commit 与票落地**共存不互斥**的正解=落地侧
  resync 韧性（漂移面分诊+戳随树迁），不是禁推（态势页是连续
  自我的命根，禁推=断页）也不是全量重验（态势页零消费面白烧
  5-25min/次）。
- 「零消费面」判据要**实证枚举**（grep 全部闸脚本+go test 读面），
  不是「看着像文档」——docs/工程经验库/条目/*.md 即反例
  （miner_skill_test.go 实读，漂移须重验）。

**反证条件**：若 master 演进为单写者串行（land_queue 全谱收编
会话道+机器簿记改隔离支），漂移源归零本径退化为纯兜底——判据
面仍有效（末刻 fetch 永远比链首快照新）。
