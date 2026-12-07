---
id: desk-lan-case-blindness
title: 立案event与O号票据双词表漂移——desk投影失明+act rel悬空根修（O-70400）
kind: contract
date: 2026-12-07
source: 工单O-70400——70270三层分桌后立案票(70350-70420)全不进ops_ticket_desk，pipe帧失真账页说谎；深挖出act rel=O号≠行id第二层断链
---

# desk 票据身份双契形归一——立案→工单出生归一+act rel O号→行id反解+视图兼容历史

**病灶（两层同根=词表漂移）**：

- **event词表漂移**：票据出生契形唯一=`event='工单'`（runbook钉死、
  ~20处直读点+birth/pool/anchor触发器族+desk view全键此名），但
  工单面/值守席会话自70350代起写`event='立案'`（19行/3席/3周，
  零消费方）——视图WHERE只认'工单'→立案票全屏外隐形。
- **票号词表漂移**：票号契形=ops_event工单行id（规约C/D节
  「票号=工单行id」），旧代O号==行id所以全链无事；70260代起
  立案/工单面自取O号序列（70380≠行id78296）——`[接票:O-N]`/
  `[施工收口:O-N]` note锚被ops_act_parse直取N为rel，而rel契形
  =行id（view/Go/desklife/claim_sync全join a.rel=t.id）→claim/
  receipt/close act全悬空指到无关行（rel=70380→量表行!），
  就算票可见也是永开僵尸。fin_0350为claim面修的O锚在「O号=行id」
  旧世正确、新代失效——半迁移态。

**契形（fin_0354 现行法）**：

- **ops_act_parse rel归一**：rel0原始抽取不变（act判词
  `工单#||rel0`模式须配note字面量用原始形），出口rel=
  行id∈工单/立案→原样；否则ticket='O-'||rel0立案行在案→行id；
  皆无→原样（dangling保形fail-visible——fin_0350「列形不解rel
  防爆半径」律的O号等价物：只解能解到真票的）。IMMUTABLE→STABLE
  （rel解析须读表）。
- **ev_canonical_trg出生归一**：event='立案'∧票形守卫
  (ticket~O-N∥note^工单|方向|止血|立案[/：:])→event='工单'，
  原形留sem.filed_event审计轨，note前缀立案[:：/]→工单/保
  tkind/slug派生。名序ev_*<ops_*先于birth/pool/anchor/sem/chain
  全闸——下游全件零改动；非票形立案不碰。
- **ops_ticket_desk**：WHERE扩event IN('工单','立案')兼容19行
  历史（append-only不可改写）；尾列ticket_no=ticket列O号抽取
  ——desklife支名对拍号集原只取desk.id∪note内号，O代票支名
  （fix/70360-…）恒失配=落定销永不触发同族病灶。
- **存量act重投影**：27行O号rel源+19行立案tkind，DELETE+投影径
  重插（act_proj GUC双闸同0346/0350律）；ticket列部分索引供
  rel反解+claim_ticket查面。

**推广判据**：

- **「同物异名/同号异义」是投影失明的第一根因**——事件枚举/
  编号体系只要存在第二种写法，所有字面量谓词（event='X'、
  rel=t.id）的消费面即盲区；修法优先级=出生归一（机械闸）>
  消费面全改（永久双税）> 投影兼容（治标不治本）。
- **半迁移态比没迁移更毒**——fin_0350加O锚时「O号=行id」假设
  已在悄悄失效（票号序列先于行id分岔），锚修对了形却接错了号；
  契形变更必须全链对拍（写径/读径/号域三件套），单点修=埋雷。
- **append-only账的兼容径=投影层**——历史行不可改写时，VIEW/
  解析函数兼容旧形+新写入归一新形，是账本系统演进的标准两段式。

**反证条件**：若业主裁定O号序列为票号正统（废行id锚），则本修
方向反转——view/act/claim_sync全改锚ticket列O号，工程量大一个
量级；当前证据（规约钉死行id+全消费面join行id）支持行id正统。

**残余声明**：~20处直读event='工单'探针/自态面对历史立案行仍盲
（30d窗自然老化+新立案归一后不再新增）；desklife_dangleclose
票籍同盲（历史立案豁免dangling闸——窗内件已了结）。支清场径
拆活worktree无commit树（70400案发当日自愈席误拆在制树）——
清场判据应加「活claim在案不拆」对拍，另案。
