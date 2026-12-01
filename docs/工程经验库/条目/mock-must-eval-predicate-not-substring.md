---
id: mock-must-eval-predicate-not-substring
title: 测试桩复演被测判定谓词——naive子串仿真正则=边界锚测双向空转
kind: pit
date: 2026-12-01
source: 工单#53394（land_queue_test psql桩子串匹配证 fix/a⊂fix/ax 假绿+CJK粘连假红——锚测空转实证）
---

# 桩的仿真度须盖住被测谓词的判定语义

**坑形**：SQL/正则/谓词类被测逻辑的测试桩用 naive 子串/包含关系
仿真——边界语义丢失：子串方向（fix/a 是 fix/ax 的子串）假绿，
粘连方向（CJK 字符贴串尾）假红，锚测双向空转（过了不证对，
红了不证错）。更毒一层：仿真升级件的运行期依赖漏接（本例 sqlrx
路径走 $T 变量而 mock 执行环境无导出=恒 rc2 落回子串旧径）——
**首跑即须验「新径真在跑」**（负锚红转绿=证，正锚绿不可证）。

**判别**：桩代码里出现 `*substr*`/strings.Contains/==*x* 形匹配
被测正则/谓词目标时=警戒。判据：被测判定含边界/优先级/集合语义
时，桩必须复演同语义（本例修法=从 SQL 原文抽真正则 python 复演
PG 判定——抽败才落子串兜底且留痕）。

**修法**：①桩从被测件输出（SQL 文本/配置）抽取判定式求值，非
抄一份平行实现（平行实现与被测件漂移=测的是桩不是码）；②升级
桩后必跑负锚证新径激活（负锚=旧径必败新径必胜的 discriminate
案）；③桩运行环境变量依赖显式导出（$T 类测试根变量 mock 进程
不可见=静默 fallback）。

**关联**：okx-envelope-stub-fidelity（信封形 fidelity 同族——
桩仿真度不足=测试绿无义）；esc-writepath-dual-track-ticket-gate-bypass
（双轨脱层——平行实现漂移同根）。
