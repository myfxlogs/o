---
schema_version: 2
id: registry-ship-ssh-r-tunnel-pull
kind: strategy
risk: medium
status: verified
keywords: [registry, docker save, ssh -R, 隧道, 层去重, 镜像船运, insecure-registries]
scope: [deploy, registry, docker, ssh]
summary: 本机 registry:2 localhost 绑定+SG 侧 ssh -R 临时隧道 pull——零新凭据零公网口的层去重船运；127.0.0.1 registry 免 insecure-registries 配置；manifest 删留+garbage-collect 保去重不损
first_seen: 2026-12-09
last_seen: 2026-12-09
evidence_refs:
  - type: ticket
    ref: O-71080
  - type: commit
    ref: feat/o71080-regship
---

## 镜像船运 registry 化：localhost registry + ssh -R 隧道 pull

- **病灶**：`docker save|gzip|ssh|docker load` 整镜像重复传输——相邻
  sha 共享层全量重发（实测 ~167MB/次），SG 5Mbps 链上分钟级税。
- **解**（O-71080，deploy_image.sh `ship_registry()`）：
  - **registry 自建本机**：`registry:2` 容器绑 `127.0.0.1:5000`
    （+`REGISTRY_STORAGE_DELETE_ENABLED=true`+named volume）。
    鉴权/网络边界=localhost 绑定+隧道——无新凭据、无公网口、
    无 insecure-registries 配置需求（docker 对 127.0.0.1/localhost
    registry 默认放行 HTTP）。
  - **push**：`docker tag o-core:<sha> 127.0.0.1:5000/o-core:<sha>`
    +latest 双 ref→push。层按 digest 寻址——未变层 push 端即跳过，
    天然满足「未变层不重传」。
  - **pull**：dev 持 `ssh -R 127.0.0.1:<port>:127.0.0.1:5000 -N SG`
    临时隧道（复用既有 dev→SG ssh 凭据，零新增信任面）→SG
    `docker pull 127.0.0.1:<port>/o-core:<sha>`→`docker tag` 本地别名
    `o-core:<sha>`——**下游解析面零改**（compose image/deployed_
    core_sha 正则/landpipe deploy_verify 全不感 registry 前缀）。
  - **fallback 律**：registry 任一段败→escalate 告警+显式落回
    分段旧船运（O-71070 save→gzip→传→load 四段实测径）——不静默
    降级；`O_SHIP_VIA_REGISTRY=0` 直走旧径。
- **留存窗**：`registry_gc()` 尾步——manifest 只留本 sha+latest
  （DELETE API 按 digest 删，注意同 digest 多 tag 连带语义——
  keepd 比对防误删）+`garbage-collect -m` 收无引用 blob。**删
  manifest 不删在用 blob=相邻部署共享层仍在引用，去重收益不损**。
- **中转径预留**：`O_REGISTRY_ADDR` 可覆写——OCI:5000 公网段实测
  timeout（OCI Security List 云层拦，host iptables REJECT 只见
  refused——timeout=云层先拦实证锚）；业主 console 放行 5000 后
  iptables ACCEPT 一条即可切 OCI 中转（arm64 host 存 amd64 manifest
  无碍——registry 存储与架构无关）。
- **测试面**：deploy_image_test.sh 五段桩测——registry 径/legacy
  径/pushfail→fallback 三径全链+计时段在账断言（22 锚绿）。
