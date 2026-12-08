---
schema_version: 2
id: cap-zero-freezes-evidence-loop
kind: pitfall
risk: medium
status: verified
keywords: [仓位帽, 证据采集面, 封顶律, ladder.cap, dormant, 冷启动死锁, probe级]
scope: [任何「证据→规模/仓位」晋级机制的 cap 下限设计, ladder_exec/分配器/阶梯类执行面]
summary: 晋级机制里把「样本不足/低档族」cap 设为 0=永久冻结证据采集面——probe 级小仓本身是攒证据的唯一通道，cap=0 让族永远升不了档（冷启动死锁）；正确下限=probe 级预算非零值。
first_seen: 2026-12-08
last_verified: 2026-12-08
skills: []
evidence_refs:
  - type: doc
    ref: "docs/designs/ladder-exec.md §0/§1——sub-live 三档 cap=probeUSD 档基线（dormant/paper/probe 同封顶）；retired 才是 cap=0+gate.kill 停开仓档"
  - type: code
    ref: "cmd/core/ladderexec_state.go lxCapUSD——tierRank≤probe 档基线=probeUSD 非 0；lxNext dormant_retire/kill 两径才产 CapUSD=0"
repro_or_symptom: "C2 施工初版把 dormant/paper/probe 三档 cap 基线设为 0——推演即死锁：dormant 族 cap=0→opener 拒开→零新仓→零新证据→永远 dormant；live 档 should 缺席时若同样落 0 则拒升档族连 probe 采集面都被误冻。spec 封顶律原文「样本不足永封顶 probe」的 probe=级非零——cap≤probeUSD 是上界语义非下界语义。"
fix_and_prevention: "①晋级/阶梯类机制设计 cap 下限时先问「证据从哪来」——若低档仓位兼任证据采集面，下限必须>0（probe 预算）；停开仓只给终态档（retired/kill）不波及采集档；②cap 三线（应配/硬线/风险帽）只压不抬——缺席线豁免不编值，但「应配=0」与「应配缺席」必须分语义（0=分配器判零合法停、缺席=禁升档）；③写状态机前先画迁移图验证每个态都有出边——无出边的态=死态。"
---
# cap=0 冻结证据环——晋级机制的冷启动死锁

（见 front matter；O-70510 C2 施工自纠实证——初版 dormant/paper/probe
三档 cap 基线=0 会让弱证族永远攒不到证据。修正=probe 级开仓=证据采集
面，sub-live 三档同封顶 probeUSD；retired 档才产 cap=0+gate.kill。
判据与三线只压不抬律全文在 docs/designs/ladder-exec.md。）
