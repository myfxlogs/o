---
schema_version: 2
id: fasttrack-whitelist-stale-exec-reason
done_by: O-71050
kind: pitfall
risk: medium
status: verified
keywords: [fasttrack, 白名单, 陈旧排除理由, 能力登记推导, family_manifest, terminal=live, LegShapeOf, mt5_dir_mom, cfdOpen, 时序颠倒]
scope: [internal/portfolio/lifecycle fasttrack 直通准入, internal/platform/execfam 能力册, internal/platform/excell 腿形册]
mech: [mech#名册盲]
immune_layer: [canon]
summary: fasttrackTmpl 硬编码白名单以「mt5_dir_mom CFD腿无方向真单径」排除该族——理由时序颠倒：排除 commit fcb9e67be(2026-11-26 07:27) 早于 cfdOpen 真单径落位 354a84943(同日 16:13, O-41368)，family_manifest terminal=live/cfd_single/exness「live可达」一直在案。修法=资格判据改三面单源推导（terminal=live ∩ 单腿演习形 ∩ direction 词闸），白名单语义随能力登记自校正——硬编码排除理由必须随执行面落位复审，登记册已载 live 可达时手工排除=册漂移。
first_seen: 2026-12-09
last_verified: 2026-12-09
skills: []
evidence_refs:
  - type: commit
    ref: fcb9e67be
  - type: commit
    ref: 354a84943
  - type: doc
    ref: internal/platform/execfam/family_manifest.tsv:36
  - type: doc
    ref: internal/platform/excell/drillshape.go:40
  - type: doc
    ref: internal/portfolio/lifecycle/fasttrack.go:37
---

## 病灶形

`fasttrackTmpl` map 硬编码 {dir_perp_mom, perp-trend-daily}，注释载
「mt5_dir_mom 例外不收——CFD 腿无方向真单径」。该理由在写入时可能为真，
但 cfdOpen/ShapeCFDSingleLeg 真单径同日稍晚落位后理由失效而白名单未复审——
prod 实证 paper=26/probe=0/live=0 全卡 conf_lb_fail：纸面慢证明永远过不了
置信下界闸，fasttrack 直通径又因陈旧排除不可达，族实际无任何真钱入场通道。

## 根因

资格判据=「模板有真执行径」本是能力事实题，却用手工名单表达——名单与
能力登记册（family_manifest/excell/execfam）是两份真源，执行面落位不回写
白名单即漂移。同类判据还有 execfam.set（paper 链贯通册）、paperOnly
（dirpaper 结算域册）、excell.Drillable（演习产能谓词）——四者语义各异，
「有真单径」唯一真源=family_manifest terminal 列。

## 处置

`fasttrackTmplOK(tmpl)` = execfam.LiveReachable（manifest terminal=live）
∩ excell.LegShapeOf 单腿形（ShapeOKXSingleLeg/ShapeCFDSingleLeg）∩
eligible() 内 direction∈{long_perp,short_perp} 词闸。现推导集恰为方向动量
三族；纸面对照簿语义经 paper.go 同源消费自动对齐（onset∩fasttrack 族
paper=对照簿只记账）。红锚先行：修前 fresh mt5_dir_mom 落 paper 实证，
修后 mint probe。

## 证据

- check: `git log -1 fcb9e67be` / `git log -1 354a84943`——排除早于执行径 8.8h
- check: `go test ./internal/portfolio/lifecycle/ -run TestFasttrackMt5`——案⑥红锚→绿、案⑦⑧⑨⑩ 全过
- result: 148 lifecycle 测试全绿；推导集={dir_perp_mom,perp-trend-daily,mt5_dir_mom}
- ref: fasttrack_test.go 案⑥-⑩

## 反证条件

- falsifies_when: family_manifest 将 mt5_dir_mom terminal 降 paper_only 而
  cfdOpen 仍在册——则推导自动出册与执行现实冲突，需复审 manifest 登记。

## 适用边界

推导集=live∩单腿形∩方向词三重交；双腿/篮/DCD/grid_bot/xvenue 形族结构性
不入。direction 词闸是词表判非族属判——未来非方向族若产 long_perp/short_perp
裸词需复审（prod fin_opp_eval 实读仅方向动量三族产该词）。

## 伴生量表（T-0332 强制——新坑条目必填，无表=门禁红）

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a（豁免由：资格推导正确性由 fasttrack_test.go 案⑧纯函数矩阵+案⑥⑦端到端锚覆盖，无运行时量表适配——册面漂移由 check_funnel_census 类对拍闸另守）
