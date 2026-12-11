---
schema_version: 2
id: completed-not-handed-off-continuation-gap
kind: pitfall
risk: high
status: verified
keywords: [绿戳孤儿, completed≠handed-off, 续链断点, stamp orphan, 轮次边界断, chain_continue, verify 在飞态]
scope: [scripts/land_queue.sh, scripts/landpipe.sh, /opt/o-research/bin/ticket_done.sh, /opt/o-research/bin/seat_ticket.sh]
summary: 会话「写码→check_all绿戳」善终后，推支+收口+踢复审三步全押会话轮次边界——轮次一断交接永不发生（verify 绿≠链动）。根修=机械续链归机器席：绿戳孤儿扫描机器自接 push+ticket_done，席位止于写码+发起 verify；配套返工即签/老化 probe/verify 三问/在飞态四件
first_seen: 2026-12-11
last_verified: 2026-12-11
evidence_refs:
  - type: ticket
    ref: O-100016（链连续性三缺根修——业主令 20261211c 相位律）
  - type: prod_fact
    ref: 2026-12-11 三尸实证——O-100015 绿戳落 45min 未推支（COS 踹醒手动续链）、O-100017 32min、O-100003 前案 3h40m
related: [round-fresh-reviewing-gate]
---

# completed ≠ handed-off——绿戳善终但交接永不发生（O-100016）

## 病灶

施工链末段「推支→ticket_done→踢 Land」三个动作全在**会话轮次内**：
check_all 写绿戳后，若会话恰在轮次边界 idle/转场，交接无人触发。
verify 善终（绿戳已落）与链动（支上远端+收口行+复审队列）之间
没有任何机器承接点——**戳是终点不是中点**。

三变体实证（同日）：
- 戳落后会话 idle 转场，宣布的动作成了轮次终点（COS 踹醒实证）
- 戳落后会话直接死，新会话不知道有戳要接
- 戳落后推支失败/半途，无人复核

## 根修（O-100016——机械续链全归机器席）

业主令 20261211c：**席位止于写码+发起 verify**，其余全归机器。

### 相1 止血：stamp_orphan 孤儿扫（land_queue.sh 15min 拍）

绿戳龄 >`O_STAMP_ORPHAN_MIN`(20m) ∧（sha 无远端支 ∨ 收口族行缺）
→踹原施工席。防误伤：>24h 归老化面③ / master 祖先戳跳过 /
2h 去重 / seat=LANDQ 排除。

### 相2 根治：chain_continue 机器自接

孤儿判据成立后机器**直接做**续链三步，不再等席：

1. `git push origin <br>`——br=含 sha 之本地支
2. `SEAT_NAME=machine ticket_done.sh <tk> <sha> <lane>`——
   收口行 seat='施工席'（ticket_done 为钦定机写格式）、
   closed 转移 seat=machine（矩阵允许：事实性转录签）、
   seat_ticket 内建钩自动踢 Land 复审队列
3. 处置行 `chain_continue` 落账（观测面）

**四层安全闸**（缺一不可）：
- tk/br 双解——无票号无支名跳过
- **支尖=戳 sha**——`rev-parse br == sha` 才动；支尖已移=席在
  返工活件，推支会携未验尖上远端（红线），跳过且**禁踹**
  （cc=2 活件让位——陈戳非孤儿，踹了=误伤在岗席）
- lane 解析——该票上轮收口行 `lane=` 提取缺省 direct，
  train 列车道不误标会话道
- pre-push 形闸同径——钩拒=cc 败回落踹席径，不绕闸

半成态自愈：push 成 done 败 → 下拍重入（pushed=1 closed=0
分支只补 done 不重推）。

### 配套三件（同拍 land_queue/landpipe）

- **②返工即签**：tickets.db `state='rejected'` → 机器代签
  building（seat_ticket machine→building?? 不——machine 只签
  landed/deployed/closed；实际实现=SEAT_NAME=machine 调
  seat_ticket building 会被矩阵拒！见下「实施注」）
- **③停滞老化 probe**：末次转移超阈无继任 → esc 升件。
  阈分态：非终态{dispatched,accepted,reviewing,rejected}=60m，
  building=240m（编码期 ops_event 本无转移属正常，1h 阈必误伤）
- **④verify 三问**（landpipe.sh）：超时阈 `O_LP_VERIFY_TIMEOUT_S`
  =3600s 机读（rc124 标记行）；谁接盘=lp_digest 定时拍重试
  (attempt≤3)；是否自动回流驳回=**否**——verify 败非复审
  verdict，踹原施工席裁决（码红返工/超时查环境），票态不自动改
- **⑤pipe 在飞态**：ops_headless `LPVERIFY` 行=verify 段在飞证据
  （与 LPDIG alive 同构），段首写/善终+一切 die 经 lp_cleanup 双清

## 实施注（矩阵约束实录）

返工即签②的机器签字面：seat_ticket 矩阵 machine 只签
landed/deployed/closed——**building 越权必拒**。定案取径=
`SEAT_NAME=<assignee>` 走 Dev|Dev2 正席+绑定闸（assignee==SEAT
恰过）正规武装，transition note 明载「machine代签」——
席位字段=票主权威，行为字段=机器执行，不冒名不绕矩阵。
签后若席真不动工，③老化 probe（building 阈 240m）接棒升件——
②管可见性③管停滞，同机不同面。

## 判据

- 绿戳落 → ≤35min（20m 阈+15m 拍距）内支上远端+closed 签字
  +Land 收通知——全程零会话参与
- 席在返工（支尖≠戳）→ 零动作零踹（活件让位）
- verify 败 → ≤1 拍内原施工席收到回流踹件
