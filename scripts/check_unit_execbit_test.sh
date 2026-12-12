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

# 案④ 解释器前缀+非bin仓外径 → 免判（644 仓内件经 bash 调用亦免）
d=$(mktemp -d /tmp/uexb-XXXXXX); mkdir -p "$d/deploy"
cat > "$d/deploy/o-y.service" <<'EOF'
[Service]
ExecStart=/usr/bin/python3 /opt/o-research/bin/pipewatch.py gen
ExecStart=/usr/local/go/bin/go run ./tools/mechwake
ExecStart=/opt/o-research/o-research
ExecStart=/usr/bin/ssh -N tunnel@host
EOF
if UNIT_EXECBIT_ROOT="$d" bash "$CHK" >/dev/null 2>&1; then ok "案④解释器/非bin仓外径免判"; else bad "案④仓外径误拦"; fi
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

# 案⑦ O-105827：bin 直执件反解映射源 644 → 红（cto_supervisor 同型）
d=$(mktemp -d /tmp/uexb-XXXXXX); mkdir -p "$d/deploy" "$d/tools/opstool" "$d/scripts"
printf '[Service]\nExecStart=/opt/o-research/bin/foo.sh\n' > "$d/deploy/o-z.service"
printf '#!/bin/sh\n' > "$d/tools/opstool/foo.sh"; chmod 644 "$d/tools/opstool/foo.sh"
if UNIT_EXECBIT_ROOT="$d" bash "$CHK" >/dev/null 2>&1; then bad "案⑦bin映射644未拦"; else ok "案⑦bin映射644拦"; fi
rm -rf "$d"

# 案⑧ bin 直执件反解映射源 755 → 绿
d=$(mktemp -d /tmp/uexb-XXXXXX); mkdir -p "$d/deploy" "$d/tools/opstool" "$d/scripts"
printf '[Service]\nExecStart=/opt/o-research/bin/foo.sh\n' > "$d/deploy/o-z.service"
printf '#!/bin/sh\n' > "$d/tools/opstool/foo.sh"; chmod 755 "$d/tools/opstool/foo.sh"
if UNIT_EXECBIT_ROOT="$d" bash "$CHK" >/dev/null 2>&1; then ok "案⑧bin映射755放行"; else bad "案⑧bin映射755误拦"; fi
rm -rf "$d"

# 案⑨ bin 直执件零映射未豁免 → 红（禁裸跳过）
d=$(mktemp -d /tmp/uexb-XXXXXX); mkdir -p "$d/deploy" "$d/scripts"
printf '[Service]\nExecStart=/opt/o-research/bin/ghost.sh\n' > "$d/deploy/o-z.service"
if UNIT_EXECBIT_ROOT="$d" bash "$CHK" >/dev/null 2>&1; then bad "案⑨无映射未豁免未拦"; else ok "案⑨无映射未豁免拦"; fi
rm -rf "$d"

# 案⑩ bin 直执件零映射+豁免册理由非空 → 绿；理由空行 → 仍红
d=$(mktemp -d /tmp/uexb-XXXXXX); mkdir -p "$d/deploy" "$d/scripts"
printf '[Service]\nExecStart=/opt/o-research/bin/ghost.sh\n' > "$d/deploy/o-z.service"
printf '%s\t%s\n' '/opt/o-research/bin/ghost.sh' '编译产物非仓内正本' > "$d/scripts/check_unit_execbit_exempt.txt"
if UNIT_EXECBIT_ROOT="$d" bash "$CHK" >/dev/null 2>&1; then ok "案⑩豁免册在案放行"; else bad "案⑩豁免册误拦"; fi
printf '%s\n' '/opt/o-research/bin/ghost.sh' > "$d/scripts/check_unit_execbit_exempt.txt"
if UNIT_EXECBIT_ROOT="$d" bash "$CHK" >/dev/null 2>&1; then bad "案⑪空理由豁免放行"; else ok "案⑪空理由豁免仍拦"; fi
rm -rf "$d"

echo "check_unit_execbit_test: PASS=$PASS FAIL=$FAILN"
[ "$FAILN" = 0 ]
