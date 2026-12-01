#!/usr/bin/env bash
# deploy_sync.sh —— 兼容壳：源码树→SG 同步唯一实现已迁 deploy_tree_sync.sh
# （工单O-51896——HEAD 精确 archive+水位幂等+败退避的独立 reconcile 面；
# 本壳仅转发参数，旧径/文档引用不漂两套同步逻辑）。
# 用法：./scripts/deploy_sync.sh [-n 干跑]
exec bash "$(dirname "$0")/deploy_tree_sync.sh" "$@"
