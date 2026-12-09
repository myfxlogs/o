---
schema_version: 2
id: reflex-credential-falsekill-dd-misattrib
kind: pitfall
risk: high
status: verified
keywords: [急诊反射, 密钥泄, kill_switch, dd_30d, 冒名归因, updated_by, reflex_arc_kind, kill_switch_flatten, 凭据运维词, O-71090, O-98606]
scope: [migrations/fin_0383_reflex_credprecise.sql, internal/guard/ddline.go, scripts/reflex_revive.sh, fin_reflex_arc, risk.kill_switch]
mech: [mech#名册盲]
immune_layer: [反射弧判据收窄, 续平归因分离, 复活证据前置]
summary: 急诊反射弧判据用「凭据/密钥」裸词族计数=运维词即泄面信号——MT5 connect 缺凭据+OKX 断流排查提示两条升件 30min 内凑够≥2 误触 risk.kill_switch；kill_switch 落闸后 guard ddResume 续平径一律以 dd_30d 冒名全平（dd 柱面 2.42%<3% 非真实回撤）——双病灶：判据面缺精确指纹+归因面缺写者实账
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
scenes: [急诊反射误触发, kill_switch误熔断, dd_30d冒名, 凭据运维词, 复审判复]
evidence_refs:
  - type: ticket
    ref: O-71090 / ops_event#98606
  - type: doc
    ref: ops_event#98291（MT5 DNS/connect 缺凭据）、#98324（OKX 私流断流排查提示）、#98325（误触发烙痕行）
---

## 事实/症状

2026-12-09 07:05 #98325 急诊反射「密钥泄」落 risk.kill_switch=true：
判据=升件 30min 内 note ~* '(api_key|secret|...|凭据|密钥|私钥)' ≥2。
#98291「账户实读缺凭据/会话…ConnectEx Unavailable」、#98324「私流断流
…（凭据/OKX WS 断连）」——运维词含「凭据」即计数，非泄露证据。
07:28 guard 续平径以 trigger=dd_30d 全平 #311/#312/#316/#317 四仓，
而 dd 柱面 2.42%<3%——非真实回撤，纯 kill_switch 冒名。

## 根因或策略解释

两处独立病灶叠加：

1. **判据面**：裸词族匹配把「提到凭据的运维叙述」当「凭据被拒的
   泄露证据」。泄露的可观测指纹=venue 侧鉴权拒绝（Invalid API-key/
   signature、OKX sCode 50119-50122、binance -2014/-2015、auth failed、
   签名/认证失败词），不是词汇本身。
2. **归因面**：ddResume 在 kill_switch=true 时一律发 dd_30d closeTrig，
   不问闸是谁落的。kill_switch 是多源写键（dd 硬线/反射弧/人工热改），
   续平触发词必须按写者实账归因。

## 修法与判据

- fin_0383：密钥泄 trigger_sql 收窄=venue 侧凭据拒绝指纹集
  （阈值 30min≥2 不变，保守向）；revive_path 全弧机读化=
  scripts/reflex_revive.sh。
- ddline.go：落闸写 updated_by='guard-dd'；ddResume 先
  killSwitchAttribution——updated_by 最近写者实账分流，
  reflex-arc 再对拍最新「急诊反射」烙痕时效（scorch.ts 须不早于
  updated_at，陈迹+遗存 updated_by=人工改写冒名防），产
  kill_switch_flatten+facts{kill_switch_source,reflex_arc_kind,
  flatten}；guard.postmortem.known_triggers 补词。
- reflex_revive.sh：复位前置四断言（册行/烙痕在案、证据行晚于
  烙痕、seat≠探测席独立性、note 载案名）；verdict=real 必带
  --rootfix（密钥泄=venue 轮换实证），false=误触免轮换；
  UPDATE+INSERT「急诊反射复活」审计行同 -c 隐式事务原子。

## 验收锚

- 重放 #98291/#98324 note → 正则 miss、窗内命中计数零增量。
- 真实指纹（-2015/50119）双升件 → 册行判据翻真。
- by=reflex-arc+新鲜烙痕 → close trigger=kill_switch_flatten、
  reason_kv 携 reflex_arc_kind=密钥泄；by='' → source=manual；
  烙痕陈迹 → manual 不采信；真 dd → 照旧 dd_30d+updated_by=guard-dd。
