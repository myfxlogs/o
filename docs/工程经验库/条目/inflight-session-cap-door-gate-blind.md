---
schema_version: 2
id: inflight-session-cap-door-gate-blind
kind: pitfall
risk: high
status: verified
keywords: [在飞硬帽, 门外闸盲区, final_metrics完场才写, per-step增量求和径, 在飞态采样实证, cognition-economics §2.4, 10.59M prompt_delta, SIGINT宽限SIGKILL, CAP_MARKER禁续, O-60720, ops_event#60774, O-60780, export异步写盘在飞空档, sessions.db流径量测, request_id双写去重, degraded墙钟当量, setsid组杀孤儿持管, fin_0325]
scope: [唤知面, run.sh 在飞 watchdog, 用量账]
summary: 门外闸+事后熔断对在飞新会话零约束——单场 41min/126 步/10,593,171 prompt_delta 烧穿日预算 8M 才被事后 trip（ops_event#60774）；修法=三层帽第三层「在飞硬帽」：watchdog 拍间读量测信道三维判阈（token/steps/wallclock），达阈先落 升件 再进程组 SIGINT→宽限→SIGKILL，残档 export 保 usage 会计闭环，CAP_MARKER 禁下拍盲续。O-60780 再修：export --export 异步写盘在飞全程空档（完场档≠在飞档第二层），量测信道改 sessions.db message_nodes 流径
first_seen: 2026-12-04
last_verified: 2026-12-04
skills: []
evidence_refs:
  - type: doc
    ref: /opt/o-research/designs/cognition-economics.md §2.4
  - type: code
    ref: scripts/cognition/run.sh
  - type: code
    ref: scripts/cognition/run_inflight_test.sh
  - type: ops_event
    ref: "60774"
  - type: ops_event
    ref: "60979"
  - type: ops_event
    ref: "62123"
  - type: code
    ref: migrations/fin_0325_inflight_burn_key.sql
---

## 病灶（生产实证 ops_event#60774）

o-cognition-1796308635 单场 41min/126 steps/prompt_delta=10,593,171——
三层闸的结构性盲区定案：

```
①spawn 前日预算闸 budget_gate.sh —— 只查当日累计,spawn 后闸门不再管
②续会话准入帽 session_max_*      —— 只管下一场 --continue 准入
③（缺失层）在飞运行中无帽        —— 新会话在飞期间随便烧,
                                    超日额后 budget_gate 事后才 trip
```

门外闸+事后熔断的组合=「烧穿才被记仇」——单场即可把日预算一口吃掉。

## 根修形（O-60720）

1. **在飞硬帽三维实时判**：run.sh 后台 watchdog 同心跳拍（60s,
   `COG_TICK_S` 覆写）读 export——`--export` 语义=**逐 turn 整档重写**
   （CLI docs commands.mdx 在案）。**在飞档实证结构**（976 实档普查
   复审#60979）:steps[] 每步携 metrics 逐turn增量,`final_metrics`
   **完场才写在飞全程缺席**——token 在飞径=**Σ steps[].metrics.
   prompt_tokens**（81/81 完场档 Σ≡total_prompt_tokens r=1.000 两径
   等价）,fm 在场=完场优先径直读;steps 退 `len(steps[])`;无增量可
   量化→token 帽本拍让位;全缺/撕裂→本拍跳过量化闸,**wallclock 帽
   恒守**（墙钟独立可测不依赖 export——精度限 canonical 明示）。
2. **停法禁静默**：达阈先 `升件`（inflight_cap_<capname>,note 携
   unit/outcome=blocked/dur/steps/prompt）再 SIGINT→宽限
   `COG_CAP_GRACE_S`→SIGKILL。会记闭环=export 逐 turn 落盘——
   SIGINT 走完场径写终态档（含 fm）则 usage 水印差分照落；SIGKILL/
   未补写残档=在飞形（steps 增量在档 fm 缺席）→usage 四字段缺一
   不虚构,`usage_unreadable` 如实径接管（用量不可知是事实账）。
3. **帽停禁盲续**：`CAP_MARKER`（.inflight-capped）落 SESSION_DIR——
   resume 判词必 deny（烧穿场上下文不继承）;OK=1 完整场自清。

## 三个实现坑（同票自审捕获）

- **僵尸态 kill -0 假活**：devin 退出→父壳回收间 kill -0 仍真,末拍
  恰跨阈会录假帽停（会话自终误记止损）——procfs `/proc/<pid>/stat`
  Z 态剔除。
- **set -e 下 `[ ] &&` 语句短路误杀**：帽停覆写/清标等「有则改」句
  必带 `|| true`——假值短路 rc≠0 在 errexit 区直接杀脚本（usage
  会计段同区,不兜=账断）。
- **帽停场 RC≠0 致 unreadable 径闭**：原 usage_unreadable 判词要求
  RC=0——帽停+export 双缺场景升件/禁续标全漏;判词加
  `|| [ -f CAP_FLAG ]` 放行（规格:帽停后 usage 失明仍须
  marker+升件照落）。
- **在飞态字段在场性未采样假设**（复审#60979 实证拒——协议取证
  取 docs+完场档未采样在飞档）:`final_metrics` 完场才写,在飞全程
  缺席被当「早场/新格式」边缘案→token 帽全期让位,三维帽实仅两维
  在守;桩测夹具同病（每帧含 fm 非真实在飞形）。修法=在飞径
  Σ steps[].metrics.prompt_tokens（逐turn增量,完场档实证与 fm
  精确等价）+夹具复刻真实在飞结构——**协议字段「在场」断言前必须
  在飞态/夭亡态采样实证,完场档不代表在飞档**。

## 再修（O-60780——同一教训第二层：在飞档文件本身不存在）

O-60720 修法上线后首场受帽实证（ops_event#60774 同源案 almond-
double）：会话在飞 4min 仍烧 6,999,813 prompt/73 步——watchdog 的
export 读取径**全程读空**。根因取证定案：

- `--export` 是**异步写盘**非逐 turn 重写——在飞期 export 文件
  **根本不存在**（实测：spawn 后 export.json 直到进程 exit 才首
  次落盘,mtime 滞后~5min,工单#22868 同证）。976 份普查+81/81
  Σ≡total 等价性全对——但样本全是**完场档**，在飞档连文件都没有,
  「逐 turn 重写」前提从未在生产成立。**「完场档不代表在飞档」
  教训的第二层：在飞期连档都不存在,采样「文件在场」本身要先证**。
- 量测信道根修=**sessions.db 流径**：`~/.local/share/devin/cli/
  sessions.db` `message_nodes.chat_message` JSON
  `metadata.metrics.context_input_tokens` ≡ export
  `steps[].metrics.prompt_tokens`（逐字段等价实证）——在飞期逐
  inference 实时落行,不等 export 写盘。会话识别=
  `session_locks/<sid>.lock` 载 acp 子 pid→父链溯 spawn devin
  pid（并发零歧义）;db 兜底=sessions 表 working_directory 最新
  +本场新行计数>0 防陈旧冒名。
- **request_id 双写去重**：同 rid live+终写双行,不 GROUP BY
  去重 prompt 虚高一倍（桩测实证）;`created_at>=spawn` 界=本场
  口径（续会话旧行不入）。steps 口径=推理调用数（export
  total_steps 含 system/user 步——流径偏宽登记 canonical §2.4.2,
  禁混称）。
- **degraded 过渡闸**：sid 解出宽限 `COG_CAP_RESOLVE_GRACE_S`
  （缺省120s）尽未解→墙钟帽当量独守=min（册值, prompt帽÷
  `inflight_burn_p90_tok_s`=4800 tok/s 初值）——equiv≈416s 使
  墙钟单独守单场 token 期望≤prompt 帽（1800s×4.8K≈8.6M 现状
  不可接受）。新键 fin_0325 种子+owner 可覆写。
- **组杀根修（桩测⑤连带实证）**：cap 停径原=单 pid SIGINT→
  SIGKILL——`devin -p` 的 acp 子替身成孤儿持 tee 管道写端,
  **run.sh 主径永挂**（sleep 替身 600s 持管实测卡死）。修法=
  spawn 经 `setsid` 独立会话（pgid==pid）+停径进程组信号
  （`pgid==pid` 双证才组杀,防误杀本壳组）——孤儿全收管道断
  主径通。
- 桩测纪律再钉：夹具须复刻**真实在飞态**——export 全程缺席
  （迟写形）,量测数据走 sessions.db fixture（`O_DEVIN_DATA_DIR`
  指 fixture 目录）;「export 逐 turn 重写」假想夹具只配当兜底
  径回归件,禁当主证。
