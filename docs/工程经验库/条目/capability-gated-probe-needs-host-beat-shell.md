---
schema_version: 2
id: capability-gated-probe-needs-host-beat-shell
kind: pitfall
status: verified
risk: medium
source: 工单O-99940——audit_hunger_intakecap_deadpath（升件#97591）：ProbeIntakeCap 物理证据域（git+/opt/o 在飞支枚举）o-core 容器内恒缺席→lifecycle.intakeCapLoop 15min 槽每拍静默让位=死环；freeze/resume 末行 2026-12-05 后零产出（生产实证）
keywords: [ProbeIntakeCap, intakecapbeat, constarvebeat, desklifebeat, 宿主能力闸, defaultConstarveHost, land_queue, models宿主, 死径, 探针拍点]
---

## 事实/症状

hunger 探针族里凡物理证据域=git+/opt/o 仓面的探针，在
o-core 容器内由 `defaultConstarveHost` 能力闸**每拍静默
让位**（return nil 不刷败账——设计如此）。若只挂容器内
拍槽而无 models 宿主拍壳，该探针=**全谱死径**：循环照转
零产出零报错。O-99940 实证：intake_freeze/intake_resume
ops_event 末行停在 2026-12-05，三辅数 scope 从未产出——
WIP帽背压机制票 O-68300 上线五天来从未真正跑过。

补壳存在仍不等于拍点活：2026-12-11 复证 `land_queue` 虽每拍
调 `tools/{constarve,desklife,intakecap,disposal}beat`，但脚本内
`DSN`/`FIN_PG_DSN` 只是 shell 局部值，Go 子进程环境为空，四壳
全部 `FIN_PG_DSN 缺` fail-closed（o-land-queue systemd 日志实证）。
「壳被调用」≠「壳拿到运行前提」；修复=唤起处显式
`FIN_PG_DSN="$DSN" timeout ... go run`，并有桩测记录子进程环境。

## 根因

「能力闸静默让位」与「真实拍点另置」是**两半设计**——
constarve（O-69700）/desklife（O-70300）落地时各配
`tools/<name>beat` 壳+land_queue.sh 钩子；intakecap 只落了
前半（闸+容器内槽），后半拍壳漏配=探针单方面退役。

## 修法（O-99940 落地形）

`tools/intakecapbeat/main.go`（constarvebeat 同构壳：
FIN_PG_DSN→pool→config→`hunger.New(pool,cfg).ProbeXxx`）
+ land_queue.sh 每拍唤块（file 闸未落地静默/壳败 say 不阻
主径/timeout 600/go run 同径）。land_queue.timer 15min
与探针设计拍距同构。resident_units.txt land_queue.sh
职责行同步登记第三拍。

## 判式（防再犯）

- **凡 `defaultConstarveHost` 能力闸探针**：落地清单必含
  「models 宿主拍壳+land_queue 钩子」——闸让位是常态非异常，
  无拍壳=探针不存在。
- **验收死径的实证锚**=ops_event 该探针 scope 末行龄——
  「循环在转」≠「探针在跑」，信号面零产出即死径实锤。
- shell 调用 Go beat 时凭据/DSN 必须显式继承或命令前缀传入；
  父 shell 局部变量不进子进程，「脚本里有 DSN」不是子进程有 DSN。
- 容器内嵌槽保留不删：能力闸语义=宿主具备时自激活的兜底，
  与拍壳并存不冲突（迁移沿写幂等）。

## 锚

- 码：`tools/intakecapbeat/main.go`、`scripts/land_queue.sh`
  intakecapbeat 块、`docs/resident_units.txt`。
- 证：升件#97591、ops_event intake_freeze 末行 12-05、
  constarve_evidence.go:18-22 拓扑注释。
