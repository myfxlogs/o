---
schema_version: 2
id: alert-conjunction-swallows-single-severe
kind: pitfall
risk: high
status: verified
keywords: [门铃, 告警, cos_scan, intake, 假阴性, 合取, 析取, untriaged]
scope: [tools/opstool/cos_scan.sh, tools/opstool/cos_scan_test.sh]
summary: 告警条件写成合取（积压∧告警旗标双满）会把「单条件严重」整批吞成假阴性——响铃面必须是析取覆盖各严重度独立成立；O-99700 取证后 O-99720 实证 untriaged=47 无旗标永静默
---

## 坑形

门铃/告警谓词若写成 `A ∧ B`（如「可动作面>0 且 告警旗标>0」），
则 A 单独严重、B 全零的情形**永不响**——积压本身就是最严重
信号时反而最安静。告警面的正确形态=**析取**：任一严重度
独立成立即响（`untriaged>阈 ∨ prio1∨timeout∨blocked>0`）。

## 实证锚（O-99720，2026-12-10）

- 修前 cos_scan INTAKE 门铃=`(untr+tri+wcos+wown+blk>0) ∧
  (p1+tmo+blk>0)`——生产实测 untr=**47**、p1/tmo/blk=全 0：
  47 件未分诊积压门铃永静默，正是本票假阴性现场。
- 修后响铃=`untr>20 ∨ p1>0 ∨ tmo>0 ∨ blk>0`；resolved 仅在
  `untr<=20 ∧ 三闸全0` 时自然出账（emit 缺席→消亡键补发）。
- 桩测锚：untr=57 无旗标必响 / untr=20 边界静默转已恢复 /
  untr=21 必响 / untr=5+prio1 告警闸独立不被稀释。

## 判读律

- 写告警谓词先问「每个严重度是否独立能触发」——合取只允许
  用于「必须同时成立才算异常」的真复合条件。
- 阈值型积压（untriaged>N）与旗标型告警（prio1/timeout/blocked）
  是两类独立严重度，应用 OR 不用 AND。
- 「不响」的验收必须带「单条件严重」反例——只测全零/全满
  两端会漏掉合取吞件这一整类假阴性。
