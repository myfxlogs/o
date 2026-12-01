---
schema_version: 2
id: git-commit-pipe-masks-hook-failure
kind: pitfall
risk: high
status: verified
keywords: [git-commit, 管道, pipefail, pre-commit-hook, tail, amend, merge-commit污染, D-585]
scope: [tooling, cognition]
summary: git commit 成败禁经管道判（cmd|tail 的 rc=tail 的 rc——pre-commit 钩拒 commit 被吞成假成功）；随后 git commit --amend 会就地改写 HEAD 上既有 commit——若 HEAD 恰是 merge commit（如 land-queue 合点），amend 继承其双亲把别支内容裹进己支，复审 diff/land_scope 全谱失真
first_seen: 2026-12-01
last_verified: 2026-12-01
skills: []
---

# git-commit-pipe-masks-hook-failure —— commit 管道吞钩拒+amend 就地改写 merge 双连坑

工单#52386 施工实证（2026-12-01,~40min 返工+一次 check_all 谱费）：

## 坑形

```
git commit -q -m "..." 2>&1 | tail -2 && git rev-parse HEAD
```

pre-commit 钩（D-585 坑处置闸）**拒了 commit**，但管道 rc=tail 的 rc=0
——`&&` 照跑，`rev-parse HEAD` 打出的是**未动的旧支尖**，形似
「commit 成功 sha=xxx」。后续 `git commit --amend` 补 trailer 时，
amend 就地改写的不是自己的 commit 而是**支尖上既有的 land-queue
merge commit**——继承其双亲（ff82e6438+别支尖），把别支全部内容
裹进己支 tip：复审 diff/land_scope 分类全谱失真（本支没碰的钱径
文件全列 REVIEW），且 git 层看不出异常（净合照过）。

## 判别/修法

- `git commit` 后**禁经管道判成败**——直跑或 `set -o pipefail`；
  实证判别用 `git log --format='%P' -1`（亲数）+`git show --stat`。
- commit 后疑失败先查 `git log -1 --format=%s` 是否己文再 amend。
- amend 前核 `git log --format='%P' -1`——单支施工 commit 亲数必=1，
  亲数=2 即改错对象。
- 已污染修法（失基重写）：备份真触文件→`git reset --hard origin/master`
  →文件拷回→kbgen 类生成件**在新基上重建**（索引件禁整文件拷回——
  会盖掉基上他支新条目）→重 commit 重跑谱。

## 触发词

commit 管道 tail 吞钩 amend merge commit 污染 双亲 diff 失真
