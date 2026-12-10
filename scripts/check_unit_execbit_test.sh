#!/usr/bin/env bash
# check_unit_execbit_test.sh —— O-100012② ExecStart 执行位闸桩测：
# 644直执红案 / +x绿案 / 解释器前缀免案 / 仓外径免案 / 指空件红案。
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
CHK="$HERE/check_unit_execbit.sh"
PASS=0; FAILN=0
ok()  { PASS=$((PASS+1)); echo "  ok $1"; }
bad() { FAILN=$((FAILN+1)); echo "  FAIL $1"; }

mkfix() { # 夹具树：$1=deploy单元名内容 $2=脚本内容(可空) $3=脚本执行位
	local d; d=$(mktemp -d /tmp/uexb-XXXXXX)
	mkdir -p "$d/deploy" "$d/scripts/cognition"
	printf '%s\n' "$1" > "$d/deploy/o-x.service"
	if [ -n "${2:-}" ]; then
		printf '%s\n' "$2" > "$d/scripts/cognition/x.sh"
		[ "${3:-755}" = 644 ] && chmod 644 "$d/scripts/cognition/x.sh" || chmod 755 "$d/scripts/cognition/x.sh"
	fi
	echo "$d"
}

# 案① 直执目标 644 → 红
d=$(mkfix '[Service]
ExecStart=/opt/o/scripts/cognition/x.sh' '#!/bin/sh' 644)
if UNIT_EXECBIT_ROOT="$d" bash "$CHK" >/dev/null 2>&1; then bad "案①644直执未拦"; else ok "案①644直执拦"; fi
rm -rf "$d"

# 案② 直执目标 +x → 绿
d=$(mkfix '[Service]
ExecStart=/opt/o/scripts/cognition/x.sh' '#!/bin/sh' 755)
if UNIT_EXECBIT_ROOT="$d" bash "$CHK" >/dev/null 2>&1; then ok "案②+x直执放行"; else bad "案②+x误拦"; fi
rm -rf "$d"

# 案③ /bin/bash 前缀 → 解释器面免判（644 亦放行）
d=$(mkfix '[Service]
ExecStart=/bin/bash /opt/o/scripts/cognition/x.sh --digest' '#!/bin/sh' 644)
if UNIT_EXECBIT_ROOT="$d" bash "$CHK" >/dev/null 2>&1; then ok "案③bash前缀免判"; else bad "案③bash前缀误拦"; fi
rm -rf "$d"

# 案④ 仓外绝对径+PATH裸名 → 全免
d=$(mktemp -d /tmp/uexb-XXXXXX); mkdir -p "$d/deploy"
cat > "$d/deploy/o-y.service" <<'EOF'
[Service]
ExecStart=/opt/o-research/bin/cto_supervisor.sh
ExecStart=/usr/bin/python3 /opt/o-research/bin/pipewatch.py gen
ExecStart=/usr/local/go/bin/go run ./tools/mechwake
ExecStart=%h/o-research/bin/eventbus
EOF
if UNIT_EXECBIT_ROOT="$d" bash "$CHK" >/dev/null 2>&1; then ok "案④仓外径全免"; else bad "案④仓外径误拦"; fi
rm -rf "$d"

# 案⑤ ExecStart 指仓内缺席件 → 红（指空件）
d=$(mkfix '[Service]
ExecStart=/opt/o/scripts/cognition/ghost.sh' '' )
if UNIT_EXECBIT_ROOT="$d" bash "$CHK" >/dev/null 2>&1; then bad "案⑤缺席件未拦"; else ok "案⑤缺席件拦"; fi
rm -rf "$d"

# 案⑥ systemd 前缀 -@+! 与 ./ 裸相对径 +x → 绿
d=$(mkfix '[Service]
ExecStart=-./scripts/cognition/x.sh' '#!/bin/sh' 755)
if UNIT_EXECBIT_ROOT="$d" bash "$CHK" >/dev/null 2>&1; then ok "案⑥前缀+裸相对径放行"; else bad "案⑥误拦"; fi
rm -rf "$d"

echo "check_unit_execbit_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
