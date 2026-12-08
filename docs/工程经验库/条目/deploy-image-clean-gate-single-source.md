---
schema_version: 2
id: deploy-image-clean-gate-single-source
diff_kind: deployment
kind: pitfall
risk: medium
status: verified
keywords: [部署吞吐, image_face_clean, 证空闸, deploy_image, deploy_watch, landpipe, 部署合批, 计时分解, o-core-clean, clean-skip, DEPLOYED基线]
scope: [scripts/deploy_image.sh, scripts/deploy_watch.sh, scripts/landpipe.sh, scripts/image_face_lib.sh]
mech: [名册盲]
immune_layer: [机制防呆]
summary: 部署分级判据双写漂移病灶——image_face_clean 原只在 deploy_watch 滞差判内联，会话径 deploy_at_sha→deploy_image 每票全量重建镜像（船运 2m16s/167MB 主灶）；判式抽库 image_face_lib 单源后证空闸下沉唯一合法径，docs/scripts/tools 类变更部署分钟→秒级；clean-skip 的 image= 账标必须诚实否则 DEPLOYED 基线被假账污染
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: []
evidence_refs:
  - type: ticket
    ref: O-70730
  - type: doc
    ref: scripts/image_face_lib.sh
  - type: doc
    ref: scripts/deploy_image.sh
---

## 事实/症状

业主判部署拖后腿。实测计时分解（deploy_image 各段，tmark 落
deploy.log）：

| 段 | 实测 |
|---|---|
| worktree+bootstrap | ~3-5s |
| docker build（热缓存增量） | ~19s |
| save+gzip+ssh+load（167MB） | **2m16s 主灶** |
| compose up+健康闸 | ~45s |
| 尾步组（prune/migrate/gc/tree_sync） | ~1-3min |
| landpipe deploy 步合计 | 3m53s–9m16s（占全链 85%） |

病灶三枚：①分级判据只在 deploy_watch——会话径每票全量镜像；
②逐票按 merge sha 部署=队列积压；③rebase 戳绑税 verify×3。

## 判据/机理

- `image_face_clean <base>`：diff base..HEAD 全件在
  `go list -deps ./cmd/core` 实算闭包∪构建输入硬列外→二进制行为
  不可变→证空。**migrations/ 在闭包内**（o/migrations embed 包被
  cmd/core 传递依赖）——迁移件变更自动证内照部署，勿漏。
- 抽库单源：判式双写=漂移温床（arm_faces_lib 同例先例）。
- clean-skip 账标：deploy_event `image=` 不得写真 `o-core:<sha>`
  ——DEPLOYED 基线 regex 会把未建未运镜像当真账=基线假新。
- 合批：landpipe 部署步取 origin/master 最新尖（M 恒为尖祖先），
  deploy_at_sha 本体保持 sha-faithful——回滚/热补径不被尖解析吞。
- 戳绑松绑评估结论：patch-id 等价不可继承——戳证树态非补丁，
  rebase 换基树必变；树哈希等价实践中几乎不保树=零收益。

## 处置/修法

scripts/image_face_lib.sh 抽库（image_dep_clean/image_face_clean/
deployed_core_sha 三件）；deploy_image 出处闸后证空闸（不占 SG
锁——不碰 compose/镜像面）；landpipe 部署尖+deploy.log 谱系证空
标记→DEP_STATE=clean-skip 如实记（O-70800 标签对齐 deploy 行
image=clean-skip 词表）；deploy_image tmark 计时分解面。

修前债注明（O-70800）：ops_event #85816 `verdict=landed deploy=
verify_fail` 系 O-70730 自身落地时 landpipe 跑**部署树旧版**所致
——鸡生蛋形：deploy_at_sha 经 sha checkout 自更新 deploy_image
（谱系证空闸已生效），而 landpipe.sh 本体驻部署树未同步，无
clean-skip 分支→走 ok→SG 对拍期望新 sha 实得旧镜像→verify_fail
误标。append-only 历史行不改；此后 clean-skip verdict 如实记
`deploy=clean-skip`（rc=0 不验镜像——对拍义务由 tree_sync+水位
行履约）。

## 验证

landpipe_test 绿（证空跳径案钉 deploy=clean-skip+尖实参）；
deploy_image_test/deploy_watch_test 夹具带库件全绿；生产实证
待首个 clean-skip 真部署（tmark 分段数落 deploy.log）。
