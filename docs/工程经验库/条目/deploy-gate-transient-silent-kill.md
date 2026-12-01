---
schema_version: 2
id: deploy-gate-transient-silent-kill
kind: pitfall
risk: high
status: observed
keywords: [pipefail, set -e, ssh rc=255, ConnectTimeout, stderr吞, FAIL行缺失, land_queue, recent_fail, 落地败, sha缩写, tail截断, check_bridge_registry, O-51979]
scope: [部署管道, check_all 链, land_queue 列车, 桥域对账闸, 一切 $(外部命令) 赋值面]
summary: 闸链把传输瞬断当静默杀壳、把落地证据记成缩写+截尾——fail-closed 退化成 fail-silent：ssh 255/124 无 FAIL 行、9位sha使24h冷却永不命中、tail-3 截掉真 FAIL 首因行
first_seen: 2026-11-26
last_verified: 2026-11-26
skills: []
evidence_refs:
  - type: doc
    ref: scripts/check_bridge_registry.sh
  - type: doc
    ref: scripts/land_queue.sh
  - type: doc
    ref: scripts/check_bridge_registry_test.sh
---

## 事实/症状

工单 O-51979 三连发，同谱=「闸/账件对瞬断与截断零容错」：

1. `check_bridge_registry.sh` 旧形 `timeout ssh … 2>/dev/null | tr -d ' '`——
   stderr 全吞 + `set -euo pipefail` 下 ssh rc=255/124 令 `$(sg_q …)` 赋值
   语句直接杀壳：落地尾只剩 `[oci-route] 直连通`、零 `FAIL[bridge-audit]`
   行（#51954 复发签名——传输瞬断被当成「闸绿」或无诊断暴毙）。
2. 水印列 `count(*)` 对 GB 级源表全扫 + `max(ts)` 无索引——闸自身随表
   长把 check_all/pre-push/合并点验拖向超时（闸的可用性病非数据病）。
3. `land_queue.sh` 列车级「落地败」行只载 9 位缩尖 sha + `tail -3/-2`
   截尾——`recent_fail` 冷却按 40 位全 sha `note ~ '$tip'` 匹配永不命中
   （同尖 24h 冷却形同虚设）；check_all 红输出截尾把真 FAIL 首因行丢掉，
   机器只能重跑定性。

## 根因或策略解释

- `$(cmd)` 赋值语句在 `set -e` 下对管道末段 rc 敏感：ssh 传输败（255
  ConnectTimeout/认证面、124 timeout 杀）经 `| tr` 后 pipefail 判负→整壳
  退出；`2>/dev/null` 把唯一能定位的 stderr 一并吞掉=诊断面双杀。
- 子壳 `$( )` 内变量赋值不跨父壳：即便不杀壳，`fail=1` 也传不出来——
  跨壳状态必须走文件面。
- 落地账把「人读摘要」当「机读键」用：缩写 sha 撞不上全 sha 冷却谓词；
  tail 截尾对「输出尾部才是结论」的假设在 FAIL 行不在尾部时失效。

## 处置

- `_bq_exec` 三分捕获（stdout→tmp/stderr→tmp/rc 分列）：传输型
  （255/124，ssh 层独占码）退避 `sleep 2` 重试一次、终败产
  `FAIL[bridge-audit] 桥查询败: side/logic/rc/stderr尾` 返空 rc0——
  调用方空值 fail-closed 断言不变、绝不静默杀壳；SQL 语义/权限败
  （远端 rc 原样上抛≠255/124）不重试不洗绿。`dead-<侧>`/`failed`
  文件面熔断+收口并入 fail=1（跨子壳补传）。
- 水印「有行/零行」`count(*)`→`EXISTS(SELECT 1 … LIMIT 1)` 布尔语义
  （非空表 O(1) 命中首行；空表扫页=闸死红本就要报的径）；`max(ts)` 全扫
  由 `md_1116`+`fin_0297` ts btree 索引消（桥表两链同形镜像）。
- 列车落地败行载 `tips=<全列尖sha逗号串>`（机读面与 9 位成员摘要并存）；
  check_all 红 `lq_fail_digest`=首个关键失败行（FAIL/❌/panic/fatal/
  error）+末 2 行、ANSI/控制字符剥除、LC_ALL=C.utf8 字符界截 ≤720——
  首因可读非全量入库。

## 证据

- check: `bash scripts/check_bridge_registry_test.sh` → 12/12 案绿
  （瞬断 rc=255×1 重试绿不误报/终败 FAIL 四要素+dead 熔断 ssh 调用封顶
  =2/rc=1 不重试不熔断对照/水印闸死·滞·空三态/oci 死读缺红）。
- check: `bash scripts/land_queue_test.sh` → 75/75 案绿（落地败行
  tips=40 位全 sha+digest 首败/尾行在账+同尖 24h 冷却跳支零重验）。
- ref: 工单 O-51979（/opt/o-research/prompts/O-51979-landq-bridge-flake-root.md）

## 反证条件

- check: 桩测面撤掉 `_bq_exec` 重放旧 `2>/dev/null|tr` 形 → 瞬断案应复现
  静默杀壳零 FAIL 行（falsifies_when：若旧形在桩下也产 FAIL 行+rc≠0，
  本条目根因判错）。
- check: 生产侧若 ssh 层出现 255/124 之外的传输败码（如 255 族外的
  banner timeout 直接 rc=1）→ 死路不断语义仍覆盖（每查询 FAIL 行），
  但熔断不触发=闸变慢非变哑——属可接受降级非反证。

## 适用边界

- 一切「外部命令→$( ) 赋值→set -euo pipefail」组合：ssh/psql/docker
  exec/timeout 径通用；远端命令自身 rc 与传输 rc 须分列（255/124=
  ssh 层独占判据，远端 psql 故意返 255 的病理不存在）。
- 落地账/升件 note 凡被 SQL `~` 正则或跨件 join 消费的字段=机读面，
  禁只载人读缩写；输出入库前截尾必须保「首因行+末行」双锚。
- 非闸链的一次性运维脚本（无 check_all/pre-push 共享径）可宽松，
  但同形 `2>/dev/null|tr` 吞 stderr 仍是诊断面自残。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a（豁免由：复发闸已钉在桩测侧——check_bridge_registry_
  test.sh 12 案随 check_all merge-scoped 档跑，瞬断/终败/熔断语义
  回归即红；land_queue_test.sh 同 75 案钉 tips/digest/冷却面。
  gauges.tsv 新表属产线数据面增编，超本返修票面窄域另立）
