#!/usr/bin/env bash
# pipeup.sh —— O-70160 兼容 shim：旧黑箱拉起件退役。
# 手工拉起不再是第二套逻辑；统一转版本化 reconcile 单拍（幂等）。
exec /opt/o/scripts/pipewatch_reconcile.sh
