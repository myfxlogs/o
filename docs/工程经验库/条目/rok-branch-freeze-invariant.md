---
schema_version: 2
id: rok-branch-freeze-invariant
kind: pitfall
risk: high
status: verified
keywords: [rok, 支冻结, 复审后immutable, 相位票机, 增量交付, 分票不分相, landpipe]
scope: [scripts/landpipe, scripts/land_queue, 一切复审签收后的分支]
summary: 复审签收(rok)后该支即immutable——后续增量工作必开新支新票;在已签收支上续推commit=态机非法件(复审签署面与支尖内容脱钩)。根因=票机无相位概念,增量交付的正确形态=分票不分相
first_seen: 2026-12-11
last_verified: 2026-12-11
evidence_refs:
  - type: ticket
    ref: O-100016相2 stranded rework案——Dev2相2两commit(c9514c77c/9e31fed39)续推在相1已rok支上,收口行#105155无路可消化,COS裁新票O-100023承接合法化
  - type: decision
    ref: COS裁词2026-12-11「rok=支冻结不变量——复审签署后该支即immutable,后续工作必开新支新票」+「禁态机改写先例——append-only纪律贬值=因小失大」
repro_or_symptom: 相1签收→施工席续在同一支推相2commit→收口行sha与复审签署sha不符→landpipe/digest无合法径消化→工件stranded(绿戳在案但态机无法前进)
root_cause: 票机无相位概念——ticket一票一命,而施工天然增量迭代;复审签署的对象是「签署时刻的支尖」,续推commit使支尖前移=签署面失效。在已签收支上续工作=签名后改合同
fix_and_prevention: ①rok后支即冻结——任何后续工作(同票余量/相2/补件)一律新支新票,引用旧支sha为祖先承接工件零返工②复审面=增量diff可裁(fromto:=旧签署sha..新支尖)——合法化成本只在态机不在返工③施工席收口前自问:本支是否已被rok签署——是则停手开新支④ Dev2升裁不绕行=纪律范本(2026-12-11 COS记功在案)——撞Invariant即升件不私辟蹊跡
notes: 与completed-not-handed-off-continuation-gap条目同族不同面——彼=交接连续性(verify善终未交接),此=签署不可变性(交接后支冻结);两者共同构成落地链态机完整性双柱
---

## 现象

复审签收(rok)后在同支续推增量commit,收口行无路消化——工件绿戳齐备但态机非法,stranded无径前进。

## 根因

票机无相位概念;复审签署=对「签署时刻支尖」的背书,续推使支尖前移=签署面脱钩。在已签收支上续工作=签名后改合同。

## 修法

rok后支即immutable。后续工作开新支新票,以旧支为祖先承接;复审面=增量diff非全量。撞到即升件,禁私辟态机改写先例(append-only纪律贬值=因小失大)。
