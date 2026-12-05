---
schema_version: 2
id: bash-case-pattern-quote-strip
kind: pitfall
risk: medium
status: observed
keywords: [bash, case, glob, pattern, 引号剥脱, stub, psql桩, 静默不匹配, NOMATCH]
scope: [bash脚本, 测试桩, SQL词面匹配, deploy管道]
summary: bash case 模式里的单引号被模式解析剥脱——*event='x'* 实际期望 event=x 无引号串，含引号 SQL 永不命中且零报错静默落空
first_seen: 2026-12-05
last_verified: 2026-12-05
skills: [事实核验]
evidence_refs:
  - type: doc
    ref: scripts/breakglass_test.sh:68
---

# bash case 模式单引号剥脱——词面匹配桩静默落空

## 事实/症状

给 psql/git 类桩写「按 SQL 词面分流」的 `case "$sql" in` 应答器时，模式
`*event='急诊破门'*` 看着对 SQL `WHERE event='急诊破门'` 恒真，实测恒
NOMATCH：桩对破门行集查询返回空，`bg_gate_exempt`/`bg_open_doors` 全链
rc1——表象是「门不放行」，真因是桩从未命中分支。

## 根因或策略解释

case 的 pattern 在 shell 解析期就过引号消去：`'…'` 引号字符本身被剥掉、
内容转字面量——`*event='急诊破门'*` 的实际匹配串是 `event=急诊破门`
（无引号）。SQL 文本里的字面单引号 `'` 永远匹配不上。同理 `*'3 hours'*`
剥成 `*3 hours*`——碰巧仍命中（`interval '3 hours'` 内层文本含
`3 hours` 子串），属侥幸非设计。括号同族：`*ops_esc(*)` 非法语法错，
须写 `*ops_esc\(*)`。

## 处置

模式内要配字面引号用反斜杠转义：`*event=\'急诊破门\'*`（heredoc 'EOF'
引用内 `\'` 原样落盘，bash case 解析时 `\'`=字面 `'`）。配括号同理
`\(`。写完桩先跑「NOMATCH 兜底支」自检：`*) echo NOMATCH >&2;;` 插在
esac 前，未命中模式当场现形——比「全链 rc1 排查半天」便宜一个量级。

## 证据

- check: `bash -x 桩脚本 -c "SELECT ... event='急诊破门' ..."` → case 后直接 exit 0 无分支命令轨迹
- result: 插 `*) echo NOMATCH` 兜底支后输出 NOMATCH；改 `\'` 转义后 26 案桩测全绿
- ref: scripts/breakglass_test.sh:68（修复点）、scripts/breakglass_lib.sh:161

## 反证条件

- check: 同型桩在含引号 SQL 上分流正确
- falsifies_when: 发现 bash 版本/case 语义下引号不剥脱（如 shopt 改变模式解析）——本条即失效；或所有桩改走正则/参数化分流不再用 case 词面匹配

## 适用边界

bash/zsh case 语句 pattern 匹配场景；`[[ $x == pat ]]` 同受引号消去律管。
不适用：引号在变量展开后才进入匹配串的场景（那时引号是真实字符）。

## 伴生量表

- gauge_name: n/a
- class: n/a
- query: n/a
- threshold: n/a
- 豁免由：桩件调试期教训件——无对应运行时量表表（gauge 面只载运行事实非开发坑）
