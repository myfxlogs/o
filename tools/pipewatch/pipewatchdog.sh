#!/usr/bin/env bash
# pipewatchdog.sh —— O-70160 兼容 shim：旧版本控制外常驻 loop 退役。
# 真正拍程归 o-pipewatchdog.timer；本 shim 只防旧手工/脚本调用失义，
# 统一转版本化 reconcile 单拍后退出，不重建无 supervisor loop。
echo "[pipewatchdog] 旧常驻loop已退役——归 o-pipewatchdog.timer；现执行单拍 reconcile" >&2
exec /opt/o/scripts/pipewatch_reconcile.sh
