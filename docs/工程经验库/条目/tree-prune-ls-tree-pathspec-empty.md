---
schema_version: 2
id: tree-prune-ls-tree-pathspec-empty
kind: pitfall
risk: high
status: verified
keywords: [deploy_tree_sync, stale-prune, git ls-tree, pathspec, 空集, rm -f, 并发重删, SG]
scope: [scripts/deploy_tree_sync.sh, scripts/deploy_watch_test.sh, deployment]
summary: git ls-tree 的 '*.go' pathspec 不跨目录（与 ls-files 实测语义不同）会把 tracked 集算成空集，stale-prune 差集反转为「SG 全量 Go/SQL 皆陈件」进而同步后反删源树；并发重删下 rm 无 -f 又把已删差集误报同步失败
first_seen: 2026-12-07
last_verified: 2026-12-07
skills: []
evidence_refs:
  - type: ticket
    ref: O-79344
  - type: ops_event
    ref: "#79218/#79219/#79220"
---

## 事实/症状

`deploy_tree_sync.sh` 的 prune tracked 集原取：

```sh
git ls-tree -r --name-only HEAD -- '*.go' 'migrations/*.sql'
```

在 2026-12-07 HEAD 实测输出 0 行；同一 HEAD 全量 tracked `.go` 与
`migrations/*.sql` 为 1706 件。tracked 空集使 `SG find − tracked` 差集
等于 SG 全部 Go/SQL 文件，rsync 刚同步完又被 prune 反删，水位却仍可
写 `rc=0` 假成功。两个 reconcile 实例并发删同批文件时，后到者
`rm: No such file` 使尾步 rc=123，误升 `deploy_tree_sync_fail`。

## 根因或策略解释

`git ls-files '*.go'` 与 `git ls-tree ... -- '*.go'` 的 pathspec 匹配
语义不能凭直觉互搬：本仓实测前者命中递归 tracked Go/SQL，后者不跨
目录且 `ls-tree` 不支持 `:(glob)` magic。prune 属删除面，删除输入集
必须来自已验证的 HEAD 全量清单派生，不该另起一套未验证 pathspec。

## 处置

- tracked 集从同次同步已验证的 `LIST`（全量 `git ls-tree -r --name-only HEAD`）
  派生：`grep -E '[.]go$|^migrations/.*[.]sql$'`。
- 定点删除改 `rm -fv --`：stale 差集在 find 后、rm 前被并发实例删掉
  是幂等终态，不是同步失败。
- `deploy_watch_test.sh` 的 ssh 替身必须真扫/真删本地 SG 替身，禁止用
  「find 默认败」遮盖 prune 行为；夹具钉住 tracked Go/SQL 存活、真
  stale 删除、ghost 差集幂等。

## 适用边界

只覆盖 deploy tree synced 树的 tracked `.go`/`migrations/*.sql` 定点
prune；不引入 rsync `--delete` 全树，非跟踪运行时文件仍不得碰。
