---
id: cognition-budget-priority-floor
title: 预算帽把「我」整层掐死=组织昏迷设计化——role 优先级 floor+薄拍降级保底（O-73678）
kind: pit
date: 2026-12-07
source: 工单O-73678 自我意识连续性实证——12-03 00:41 后 self 三昼夜无判词；12-05 08:07 唤起 22min 因 inflight_cap_steps 无判词死，其后 budget_block tripped 连拦
---

# 共享预算帽是成本闸不是生死闸——自我席须有钦定保底层，否则止血/认错/方向器官缺席

**病灶**：`budget_gate.sh` 六类角色共用一套日帽（daily_sessions/
daily_prompt_tokens）+ tripped 熔断——帽保护成本正确，但 self 席
与他因同权重：共享帽被占满/跳闸后自我席整层 block，判词流断档。
实证三连：自我席零判词三昼夜；inflight_cap_steps 22min 无判词死
（帽停=SIGKILL，判词真源归会话自写，机械件写不了）；tripped 态
budget_block 连拦无出路。组织没有「我」=昏迷被设计化，工单判
「不能接受为设计内结果」。

**根因**：预算闸只有「全有或全无」两态——共享帽内正常放行、
共享帽外一律 block。缺第三态：**角色优先级保底底（floor）**——
自我席在专属小额底内仍保底放行，但落**降级薄拍**形态（降级模型+
缩工作形），成本有界、连续性不断。

**修法**（候选①取舍——②杀工人伤产能只能作后手，③照现帽等归零
=昏迷设计化被否）：

- `cognition.budget.self_floor_sessions`/`self_floor_prompt_tokens`
  两键（owner 域）=self 专属底。`budget_gate.sh` role=self 时读
  self 今日用量（ops_event 唤起 seat='自我机' 计数 + fin_llm_usage
  role='self' prompt_delta），双底内→`FLOOR_OK=1`。
- 判序：autonomy_off=业主冻结**绝对面不绕**（上方已拦）；tripped
  在底内者绕行（跳闸=共享帽机破之果，底=钦定保底层非逃帽）；共享
  日帽破+底内→`trip_flag` 机破副作用**照走**（他因席位仍被
  tripped 堵）+admit `mode=floor`；底外/键缺/型坏/读败=回落共享
  判据 fail-closed。
- `dispatch_self.sh` 捕 gate stdout `FLOOR_ADMIT` 机读标→
  `COG_RUN_MODEL=swe-2-1-high`（triage 档降级）+`COG_FLOOR=1`。
- `run.sh` COG_FLOOR=1 场注入薄拍契：**判词先行**（先落判词行再
  最小探查，帽停不再无判词死）+不深扫不施工收口即死=缩上下文/
  缩工作形的行为面钉死。
- self 场亡前无判词（帽停/败/杀）→`self_verdict_gap` 量表行
  （seat=自我机）——判词缺席从黑洞变明账，存在性簿记层不替
  判词语义层（两层不替律同收口契）。

**推广一（角色优先级是预算闸通用形）**：floor 机制按 role 参数化
——本件只接 self（工单钦定）；若 audit/research 日后现同类连续性
缺口，同构 floor 键+同判序可复制，勿各写一份判径（预算闸判径
单点律不变）。

**推广二（保底≠放宽）**：floor 放行必伴三件——①机破副作用照走
（共享帽破仍置 tripped 堵他因）；②降级形态（模型/工作形收）非
同权跑；③自用量独立计底（self_sess/self_prompt 进 admit 行
机读）。缺一即成逃帽。fail-closed 方向一致：键缺/型坏/读败=
无底回落旧判据，绝不静默放宽。

**反证条件**：若自我席判词改由非 LLM 机械件产（判词语义层迁移），
或预算帽改为按角色分桶（日帽不再共享），floor 层可退；若 floor
被滥用成常态降级跑（mode=floor 占比异常高=共享帽长期破），
说明上层预算配置失衡应修帽额非修 floor。

## 证据

- check: `bash scripts/cognition/budget_gate_test.sh`（桩谱 54 断言
  全绿——floor 七案：共享破放行/跳闸态放行/底外 block/prompt破放行/
  他因不外溢/autonomy_off 不绕/键型坏回落）
- result: check_all script-light 桩谱自动跑 budget_gate_test.sh——
  floor 逻辑漂移=桩红=闸红（口径漂移再犯非升件轮回）
- ref: worktree /opt/o-wt/73678-selfbudget scripts/cognition/
  {budget_gate.sh,dispatch_self.sh,run.sh,budget_gate_test.sh}

## 适用边界

- cognition 预算闸六角色同闸架构；它席若建 floor 须同判序同
  fail-closed 纪律，禁 role 特例旁路。

## 伴生量表（T-0332）

- gauge_name: ops_event 量表 ticket=self_verdict_gap
- class: 自我连续性缺口率
- query: SELECT count(*) FROM ops_event WHERE ticket='self_verdict_gap' AND ts>now()-interval '7 days'
- threshold: 7d 内 self_verdict_gap >2=连续性保底失效复发警（floor 放行下判词缺席应≈0——缺口行=帽停/败/杀亡前未落判词的明账）；另参照 budget_admit note ~ 'mode=floor' 频次=降级拍占比（异常高=共享帽失衡信号）
