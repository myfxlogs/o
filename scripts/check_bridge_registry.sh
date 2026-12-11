#!/usr/bin/env bash
# check_bridge_registry.sh —— T-0223 桥域对账闸（D-0036 §12.4 前置闸）一体三列：
#  ①授权列：domain.tsv 桥域表 × SG 实查授权——bridge-reverse 源表 projector_rw
#    SELECT 必在（T-0214 md_earn_rate 漏配崩环实证）；同表 research_rw SELECT
#    按需钉（研究面隧道读径）；bridge 正向表 projector_rw SELECT 钉（投影镜像
#    源读）——差即红报表名×角色×权。
#  ②存在性列：迁移册派生触发器清单（fin_*→SG 侧/md_*→OCI 侧，仅桥域表）×
#    pg_trigger 实查——缺即红报表名×触发器名（T-0194 静默丢失疤）。
#  ③模板列：deploy/ 模板 DSN 字段（user@host:port）× OCI 实机 env 同键对拍
#    ——漂移即红报件名×键×双值（模板即图，漂移=错图施工）。
# 挂径：check_all 步进（pre-push 绿戳闸）+check_schema_live.sh 尾调（哨兵双径）。
# 桩测友好：声明侧全读本仓——对拍对象=SG/OCI SSH 实查；doctored checkout 即
# 可验三红不触产。
set -euo pipefail
cd "$(dirname "$0")/.."
SG_HOST="${SG_HOST:-root@192.229.85.35}"
MD_HOST="${MD_HOST:-ubuntu@149.118.58.98}"
source "$(dirname "$0")/oci_ssh_route.sh" "$MD_HOST" # OCI 路由自愈(直连死→SG跳板,恒显式解耦用户ssh_config)
fail=0
red() { echo "FAIL[bridge-audit] $1" >&2; fail=1; }

# ── 桥查询执行径（O-51979 根修——传输瞬断零诊断静默杀壳病灶）──────
# 旧形 `… 2>/dev/null | tr -d ' '` 双病灶：stderr 全吞 + pipefail/set-e
# 下 ssh rc=255/124 令 $(sg_q …) 赋值语句直接杀壳——落地尾只剩
# [oci-route] 直连通、零 FAIL 行（#51954 复发签名）。根修=_bq_exec：
# stdout/stderr/rc 三分捕获（stderr 落 $BQ_ERR 供 FAIL 摘要不再吞）；
# 传输型失败（ssh rc=255 / timeout rc=124——远端命令自身 rc 原样上抛，
# 255/124=ssh 层独占）只退避重试一次，终败产可定位 FAIL[bridge-audit]
# （侧别/逻辑/rc/stderr尾）返空 rc0——调用方按空判 fail-closed，绝不
# 静默杀壳；SQL 语义/权限/远端 psql 败不重试（不洗绿）。状态面走文件
# 不走变量：$( ) 子壳内赋值不跨父壳——dead-<侧> 熔断标记让传输死确认
# 后本拍该侧查询短路返空（防每查询 ConnectTimeout×2 重试把闸拖成分钟
# 级，check_all/pre-push/合并点验共享径）；failed 标记在收口行并入
# fail=1（子壳 red() 的赋值同样不跨——文件面补传保 fail-closed）。
BQ_STATE=$(mktemp -d /tmp/bridge-audit-state-XXXXXX) || exit 1
BQ_OUT=$(mktemp /tmp/bridge-audit-out-XXXXXX) || exit 1
BQ_ERR=$(mktemp /tmp/bridge-audit-err-XXXXXX) || exit 1
trap 'rm -rf "$BQ_STATE" "$BQ_OUT" "$BQ_ERR"' EXIT

_bq_red() { # $1=侧别 $2=逻辑名 $3=rc —— FAIL 行（逻辑截110/err尾160）
	local lcut etail
	lcut=$(printf '%s' "$2" | tr '\n\r\t' '   ' | tr -d '[:cntrl:]' | cut -c1-110)
	etail=$(tail -c 240 "$BQ_ERR" | tr '\n\r\t' '   ' | tr -d '[:cntrl:]' | cut -c1-160)
	echo "FAIL[bridge-audit] 桥查询败: side=$1 logic=${lcut:-<空>} rc=$3 stderr=[${etail:-<空>}]" >&2
}
_bq_exec() { # $1=侧别 $2=逻辑名 $3=tmo秒 $4=squash(1=tr -d ' ') $5..=ssh argv
	local side="$1" logic="$2" tmo="$3" squash="$4" rc attempt
	shift 4
	[ -f "$BQ_STATE/dead-$side" ] && return 0
	for attempt in 1 2; do
		rc=0; : > "$BQ_ERR"
		timeout "$tmo" "$@" >"$BQ_OUT" 2>"$BQ_ERR" || rc=$?
		[ "$rc" -eq 0 ] && break
		if [ "$attempt" -eq 1 ] && { [ "$rc" -eq 255 ] || [ "$rc" -eq 124 ]; }; then
			sleep 2   # 传输型失败唯一退避重试（O-51979——只一次）
			continue
		fi
		: > "$BQ_STATE/failed"   # 任一查询终败→收口并入 fail=1（跨子壳）
		if [ "$rc" -eq 255 ] || [ "$rc" -eq 124 ]; then : > "$BQ_STATE/dead-$side"; fi
		_bq_red "$side" "$logic" "$rc"
		return 0
	done
	if [ "$squash" = "1" ]; then tr -d ' ' < "$BQ_OUT"; else cat "$BQ_OUT"; fi
}
sg_q() { _bq_exec sg "$1" 60 1 ssh -n -o BatchMode=yes -o ConnectTimeout=8 "$SG_HOST" \
	"docker exec o-postgres psql -U o -d o -Atc \"$1\""; }
md_q() { _bq_exec md "$1" 60 1 ssh -n -o BatchMode=yes -o ConnectTimeout=8 $O_OCI_JARG "$MD_HOST" \
	"sudo docker exec o-postgres-md psql -U o -d o -Atc \"$1\""; }
oci_f() { _bq_exec oci "cat:$1" 30 0 ssh -n -o BatchMode=yes -o ConnectTimeout=8 $O_OCI_JARG "$MD_HOST" "cat $1"; }

# ── ① 授权列 ─────────────────────────────────────────────
# domain.tsv 桥域表集（bridge+bridge-reverse——登记表=名册唯一真源）。
mapfile -t rev_tables < <(grep -P '\tbridge-reverse$' migrations/domain.tsv | cut -f1)
mapfile -t fwd_tables < <(grep -P '\tbridge$' migrations/domain.tsv | cut -f1)
# 期望授权矩阵（钉死钦定面——扩权不判，缺权红）：
#  projector_rw:SELECT×全桥表（反向源读+正向源读）；research_rw:SELECT×reverse 表
want() { echo "$1"; }
for t in "${rev_tables[@]}" "${fwd_tables[@]}"; do
	[ -f "$BQ_STATE/dead-sg" ] && break   # 传输死熔断——首个 FAIL 行已定位，余表全不可验
	# 部署窗 grace（fin_0226/0229/0252 同律推广到①授权列——O-38820
	# 实证：新桥表出生即红=先有鸡先有蛋死锁；表未落实机=迁移未施
	# 授权无从谈起。仅显式 'f' 跳——查询败空值照断言 fail-closed）。
	exists=$(sg_q "SELECT to_regclass('public.$t') IS NULL")
	if [ -z "$exists" ]; then red "授权列存在性读空: $t（桥查询败 fail-closed）"; continue; fi
	if [ "$exists" = "t" ]; then
		echo "[bridge-audit] 授权列: $t 未部署——grace 跳（部署窗）"
		continue
	fi
	for g in "projector_rw|SELECT"; do
		role="${g%%|*}"; priv="${g##*|}"
		n=$(sg_q "SELECT count(*) FROM information_schema.role_table_grants WHERE grantee='$role' AND table_name='$t' AND table_schema='public' AND privilege_type='$priv'")
		if [ -z "$n" ]; then red "授权列对拍读空: $t $role.$priv（桥查询败 fail-closed）"; continue; fi
		[ "$n" = "1" ] || red "授权缺: SG $role.$priv on $t（domain.tsv 桥域册有、实机无——T-0214 同型漏配）"
	done
done
for t in "${rev_tables[@]}"; do
	[ -f "$BQ_STATE/dead-sg" ] && break
	exists=$(sg_q "SELECT to_regclass('public.$t') IS NULL")
	if [ -z "$exists" ]; then red "授权列存在性读空: $t（桥查询败 fail-closed）"; continue; fi
	if [ "$exists" = "t" ]; then
		echo "[bridge-audit] 授权列: $t 未部署——grace 跳（部署窗）"
		continue
	fi
	n=$(sg_q "SELECT count(*) FROM information_schema.role_table_grants WHERE grantee='research_rw' AND table_name='$t' AND table_schema='public' AND privilege_type='SELECT'")
	if [ -z "$n" ]; then red "授权列对拍读空: $t research_rw.SELECT（桥查询败 fail-closed）"; continue; fi
	[ "$n" = "1" ] || red "授权缺: SG research_rw.SELECT on $t（reverse 源表研究面按需读）"
done
echo "OK[bridge-audit] 授权列: $((${#rev_tables[@]}+${#fwd_tables[@]})) 桥表×projector_rw.SELECT + ${#rev_tables[@]} reverse×research_rw.SELECT 齐"

# ── ①b 法证读面列（fin_0226——o_fin_ro 钱账底表 SELECT 钉；
# 迁移在案才断言:部署窗内 schema_migrations 无 0226=grace 跳,
# 已迁移缺权=红——授权回潮 CI 拦）─────────────────────────────
HAS226=$(sg_q "SELECT count(*) FROM schema_migrations WHERE version=226")
if [ -z "$HAS226" ]; then
	red "法证读面列探针读空: fin_0226（桥查询败 fail-closed）"
elif [ "$HAS226" = "1" ]; then
	for t in fin_bot_order fin_bot_equity_snap fin_paper_fill fin_holding; do
		n=$(sg_q "SELECT count(*) FROM information_schema.role_table_grants WHERE grantee='o_fin_ro' AND table_name='$t' AND table_schema='public' AND privilege_type='SELECT'")
		if [ -z "$n" ]; then red "法证读面对拍读空: $t"; continue; fi
		[ "$n" = "1" ] || red "法证读面授权缺: SG o_fin_ro.SELECT on $t（fin_0226 在案而实机无——宣告vs物理对拍断径回潮）"
	done
	echo "OK[bridge-audit] 法证读面列: 4 表×o_fin_ro.SELECT 齐（fin_0226 在案）"
else
	echo "[bridge-audit] 法证读面列: fin_0226 未迁移——grace 跳（部署窗）"
fi

# ── ①c 域视图读面列（fin_0229——fin_cashflow_domain 视图本体 o_fin_ro
# SELECT 钉；审计 audit/1122-forensic 实证：底表 4 件授权齐而视图漏授
# =对拍面自身黑盒。同律：已迁移缺权=红）──────────────────────────────
HAS229=$(sg_q "SELECT count(*) FROM schema_migrations WHERE version=229")
if [ -z "$HAS229" ]; then
	red "域视图读面列探针读空: fin_0229（桥查询败 fail-closed）"
elif [ "$HAS229" = "1" ]; then
	n=$(sg_q "SELECT count(*) FROM information_schema.role_table_grants WHERE grantee='o_fin_ro' AND table_name='fin_cashflow_domain' AND table_schema='public' AND privilege_type='SELECT'")
	if [ -z "$n" ]; then red "域视图读面对拍读空: fin_cashflow_domain"; else
		[ "$n" = "1" ] || red "域视图读面授权缺: SG o_fin_ro.SELECT on fin_cashflow_domain（fin_0229 在案而实机无——劈⑤对拍面自身黑盒回潮）"
	fi
	echo "OK[bridge-audit] 域视图读面列: fin_cashflow_domain×o_fin_ro.SELECT 齐（fin_0229 在案）"
else
	echo "[bridge-audit] 域视图读面列: fin_0229 未迁移——grace 跳（部署窗）"
fi

# ── ①d 法证宣告面读列（fin_0252——7 宣告面 o_fin_ro SELECT 钉；审计
# audit/1125-forensic 实证 grant-base-forget-view 判例第二发：成分劈主面/
# 豁免册/演习凭据/关停判词全盲。同律：已迁移缺权=红，断言脚本
# scripts/audit/asserts/finro-declared-face-grants.sh 同义异构双轨）────
HAS252=$(sg_q "SELECT count(*) FROM schema_migrations WHERE version=252")
if [ -z "$HAS252" ]; then
	red "法证宣告面列探针读空: fin_0252（桥查询败 fail-closed）"
elif [ "$HAS252" = "1" ]; then
	for t in fin_report fin_pnl_net fin_park_baseline fin_known_residual fin_exec_drill fin_guard_close fin_strategy_transition; do
		n=$(sg_q "SELECT count(*) FROM information_schema.role_table_grants WHERE grantee='o_fin_ro' AND table_name='$t' AND table_schema='public' AND privilege_type='SELECT'")
		if [ -z "$n" ]; then red "法证宣告面对拍读空: $t"; continue; fi
		[ "$n" = "1" ] || red "法证宣告面授权缺: SG o_fin_ro.SELECT on $t（fin_0252 在案而实机无——grant-base-forget-view 三发回潮）"
	done
	echo "OK[bridge-audit] 法证宣告面列: 7 面×o_fin_ro.SELECT 齐（fin_0252 在案）"
else
	echo "[bridge-audit] 法证宣告面列: fin_0252 未迁移——grace 跳（部署窗）"
fi

# ── ①e 迁移授权全谱列（GRANTCOV-DYN——审计/1201-forensic 升件#51560：
# 迁移 GRANT 声明对全谱枚举×实机特权对拍——漏授/回潮只在生产 WARN
# 显形（fin_0294 判例第三发；fin_0295 修复实证 5 对象面授权被抹）。
# 声明侧=迁移册唯一真源：SELECT 含谓行逐对钉——表级谓
# has_table_privilege 逐谓核（GRANT A,B 复合行逐谓）、列级
# SELECT (cols) 逐列 has_column_privilege 核；对象未部署/角色缺=
# grace 跳（声明先于部署窗），钉对缺权=红。侧别=文件名链
# （fin_*→SG/md_*→OCI）；批式一拍一 SQL 非逐对 SSH。
# 显式豁免册=GRANTCOV_EXEMPT（键 obj|role——声明在而本不该表级
# 核者注因列此；豁免≠销权，只销本列断言）。）───────────────────
declare -A GRANTCOV_EXEMPT=()
grant_decl_scan() { # $1=侧(fin|md) → 产 TSV 行 obj\trole\tpriv\tcols(空=表级)\tver
	local side="$1" m line priv objs role o p cols ver gl
	for m in migrations/${side}_*.sql; do
		[ -f "$m" ] || continue
		ver=$(basename "$m" | sed -E "s/^${side}_0*([0-9]+).*/\1/")
		case "$ver" in ''|*[!0-9]*) ver=0;; esac # 文件名非标准→ver=0=恒断言(不享pending宽限)
		gl=$(cat "$m" | tr '\n\t' '  ' | sed 's/  */ /g' \
			| grep -oE "GRANT +[A-Z(), a-z_]+ +ON +[A-Za-z_, ]+ +TO +[a-z_]+" || true) # tolerate: 无 GRANT 迁移合法——grep rc1 非抽取败，pipefail 下须吞
		printf '%s\n' "$gl" | while IFS= read -r line; do
				priv=$(printf '%s' "$line" | sed -E 's/.*GRANT +//I;s/ +ON .*//I')
				case "$priv" in *SELECT*|*select*) ;; *) continue;; esac
				objs=$(printf '%s' "$line" | sed -E 's/.* ON +//I;s/ +TO .*//I')
				role=$(printf '%s' "$line" | sed -E 's/.* TO +//I;s/[; ].*//I' | tr -d "'\"")
				for o in ${objs//,/ }; do
					o=$(printf '%s' "$o" | tr -d " '\";")
					case "$o" in SEQUENCE|FUNCTION|SCHEMA) continue;; esac
					[ -n "$o" ] || continue
					if printf '%s' "$priv" | grep -q '('; then
						cols=$(printf '%s' "$priv" | sed -E 's/.*\(//;s/\).*//;s/ //g')
						p=$(printf '%s' "$priv" | sed -E 's/ *\(.*//')
						for c in ${cols//,/ }; do
							[ -n "$c" ] && printf '%s\t%s\t%s\t%s\t%s\n' "$o" "$role" "$p" "$ver" "$c"
						done
					else
						for p in ${priv//,/ }; do
							p=$(printf '%s' "$p" | tr -d ' ')
							[ -n "$p" ] && printf '%s\t%s\t%s\t%s\t\n' "$o" "$role" "$p" "$ver"
						done
					fi
				done
			done
	done | awk -F'\t' '{k=$1 FS $2 FS $3 FS $5; if ($4+0 >= m[k]+0) m[k]=$4} END {for (k in m) {split(k,a,FS); print a[1] FS a[2] FS a[3] FS m[k] FS a[4]}}'
}
grant_check_side() { # $1=侧 $2=查询函数名(sg_q|md_q)
	local side="$1" qfn="$2"
	local vals="" o r p c ver res
	while IFS=$'\t' read -r o r p ver c; do
		[ -n "$o" ] || continue
		vals+="('$o','$r','$p','$c',${ver:-0}),"
	done < <(grant_decl_scan "$side")
	if [ -z "$vals" ]; then
		local nsel
		nsel=$(cat migrations/${side}_*.sql 2>/dev/null | tr '\n\t' '  ' \
			| grep -oE "GRANT +[A-Z(), a-z_]+ +ON" | grep -c SELECT || true) # tolerate: 零 SELECT 声明=grace 分诊件——grep -c 空集 rc1 须吞
		[ "${nsel:-0}" -eq 0 ] \
			&& { echo "[bridge-audit] 迁移授权列: $side 侧零 SELECT 声明——grace 跳"; return; }
		red "$side 侧迁移 GRANT 声明抽取空（闸失效 fail-closed）"; return
	fi
	# 钉格判序：角色缺→对象未部署→末次声明迁移未施(pending 部署窗——
	# 重申/新授迁移在飞,施后自归断言)→relkind=S 走 has_sequence_privilege→
	# 列级走 has_column_privilege→表级 has_table_privilege。
	res=$($qfn "SELECT o||'|'||r||'|'||p||'|'||c||'|'||ver||'|'||CASE WHEN to_regrole(r) IS NULL THEN 'norole' WHEN to_regclass('public.'||o) IS NULL THEN 'nodeploy' WHEN v.ver>0 AND NOT EXISTS (SELECT 1 FROM schema_migrations sm WHERE sm.version=v.ver) THEN 'pending' WHEN c<>'' THEN CASE WHEN has_column_privilege(r,o,c,p) THEN 't' ELSE 'f' END WHEN (SELECT relkind FROM pg_class WHERE oid=to_regclass('public.'||o))='S' THEN CASE WHEN has_sequence_privilege(r,o,p) THEN 't' ELSE 'f' END WHEN has_table_privilege(r,o,p) THEN 't' ELSE 'f' END FROM (VALUES ${vals%,}) v(o,r,p,c,ver)")
	[ -n "$res" ] || { red "$side 侧迁移授权对拍读空（fail-closed）"; return; }
	local checked=0 skipped=0
	while IFS='|' read -r o r p c ver st; do
		[ -n "$o" ] || continue
		case "$st" in
			t) checked=$((checked+1));;
			nodeploy|norole) skipped=$((skipped+1)); echo "[bridge-audit] 迁移授权列: $o×$r $st——grace 跳";;
			pending) skipped=$((skipped+1)); echo "[bridge-audit] 迁移授权列: $o×$r.$p 声明迁移 $side$ver 未施——部署窗 grace";;
			f) if [ -n "${GRANTCOV_EXEMPT[$o|$r]:-}" ]; then
					echo "[bridge-audit] 迁移授权列: $o×$r.$p 缺权——豁免册在案（${GRANTCOV_EXEMPT[$o|$r]}）"
				elif [ -n "$c" ]; then
					red "迁移授权缺: $side $r.$p($c) on $o（列级声明在而实机无——grant 回潮）"
				else
					red "迁移授权缺: $side $r.$p on $o（声明在而实机无——漏授静默读洞，fin_0294/0295 判例）"
				fi;;
		esac
	done <<< "$res"
	echo "OK[bridge-audit] 迁移授权列: $side 侧钉权核 $checked 格（grace 跳 $skipped）"
}
grant_check_side fin sg_q
grant_check_side md md_q

# ── ② 触发器存在性列 ─────────────────────────────────────
# 迁移册派生：TRIGGER <name> ... ON <table>，按文件名链分侧（fin_*→SG，md_*→OCI）。
# 清单空=红（抽取败静默过=闸失效同病灶）。
TRG_LIST=$(mktemp)
for m in migrations/fin_*.sql migrations/md_*.sql; do
	[ -f "$m" ] || continue
	side=fin; case "$(basename "$m")" in md_*) side=md;; esac
	grep -oE 'TRIGGER [a-z_]+ (AFTER|BEFORE|INSTEAD OF)[A-Z ]* ON [a-z_]+' "$m" \
		| sed -E "s/TRIGGER ([a-z_]+) .* ON ([a-z_]+)/$side\t\1\t\2/" >> "$TRG_LIST" || true # grep 无匹配+pipefail→set -e 斩（静默死病灶实证）
done
sort -u -o "$TRG_LIST" "$TRG_LIST"
trgn=$(wc -l < "$TRG_LIST")
[ "$trgn" -gt 0 ] || red "触发器清单空——迁移册抽取败（闸失效 fail-closed）"
while IFS=$'\t' read -r side tg tbl; do
	[ -n "$tg" ] || continue
	is_bridge=0
	for t in "${rev_tables[@]}" "${fwd_tables[@]}"; do [ "$t" = "$tbl" ] && is_bridge=1; done
	[ "$is_bridge" = 1 ] || continue
	# 部署窗 grace（O-41395——授权列同律推广：表未落实机=迁移未施，
	# 触发器无从存在；仅显式 'f' 跳——查询败空值照断言 fail-closed）。
	if [ "$side" = fin ]; then qs=sg; qf=sg_q; else qs=md; qf=md_q; fi
	[ -f "$BQ_STATE/dead-$qs" ] && break
	exists=$($qf "SELECT to_regclass('public.$tbl') IS NULL")
	if [ -z "$exists" ]; then red "触发器列存在性读空: $side.$tbl（桥查询败 fail-closed）"; continue; fi
	if [ "$exists" = "t" ]; then
		echo "[bridge-audit] 触发器列: $side.$tbl 未部署——grace 跳（部署窗）"
		continue
	fi
	# O-100014③：relnamespace 限定 public——pg_trigger/pg_class 为集群级
	# catalog 全 schema 可见，t_* 测试 schema 同名表/触发器混入计数=假阳
	# （t_core_* 实证堵链）；to_regclass('public.'||tbl) 已在册同口径。
	n=$($qf "SELECT count(*) FROM pg_trigger t JOIN pg_class c ON c.oid=t.tgrelid WHERE NOT t.tgisinternal AND c.relname='$tbl' AND t.tgname='$tg' AND c.relnamespace='public'::regnamespace")
	if [ -z "$n" ]; then red "触发器列对拍读空: $side.$tbl.$tg（桥查询败 fail-closed）"; continue; fi
	[ "$n" = "1" ] || red "触发器缺: $side 侧 $tbl.$tg（迁移册声明在、pg_trigger 实查无——T-0194 同型静默丢失）"
done < "$TRG_LIST"
rm -f "$TRG_LIST"
echo "OK[bridge-audit] 存在性列: ${trgn} 声明×桥域实查齐（含 arch-源水印回退径位 T-0230 接入）"

# ── ③ 模板漂移列 ─────────────────────────────────────────
# 模板 DSN 键 × 实机 env 同键对拍（user@host:port——PASSWORD 占位不比对密文）。
dsn_fields() { true; grep -oE "$2=postgres://[a-z_]+(:[^@\"]*)?@[0-9.]+:[0-9]+" "$1" 2>/dev/null \
	| sed -E "s|$2=postgres://([a-z_]+)(:[^@\"]*)?@([0-9.]+:[0-9]+)|\1@\3|" | head -1; }
env_field() { # $1=remote file $2=key
	oci_f "$1" | grep -oE "$2=postgres://[a-z_]+(:[^@\"]*)?@[0-9.]+:[0-9]+" \
	| sed -E "s|$2=postgres://([a-z_]+)(:[^@\"]*)?@([0-9.]+:[0-9]+)|\1@\3|" | head -1; }
pairs="deploy/o-projector.env.example|SG_PG_DSN|/home/ubuntu/o-projector.env
deploy/o-projector.env.example|MD_PG_DSN|/home/ubuntu/o-projector.env
deploy/o-research.env.example|SG_PG_DSN|/home/ubuntu/o-research/env
deploy/o-research.env.example|ROSTER_PG_DSN|/home/ubuntu/o-research/env
deploy/o-research.env.example|FIN_PG_DSN|/home/ubuntu/o-research/env"
# compose 内嵌 DSN 形（SG_PG_DSN: postgres://...）：键分隔符是 ': ' 非 '='。
tpl_field() { # $1=file $2=key —— env 形 KEY= 与 compose 形 KEY: 双兼容
	grep -oE "$2[=:] ?postgres://[a-z_]+(:[^@\" ]*)?@[0-9.]+:[0-9]+" "$1" 2>/dev/null \
	| sed -E "s|$2[=:] ?postgres://([a-z_]+)(:[^@\" ]*)?@([0-9.]+:[0-9]+)|\1@\3|" | head -1; }
while IFS='|' read -r tpl key envf; do
	[ -n "$tpl" ] || continue
	[ -f "$BQ_STATE/dead-oci" ] && break   # 传输死熔断——首个 FAIL 行已定位
	tv=$(tpl_field "$tpl" "$key" || true)  # || true 防 grep miss rc=1 杀壳
	av=$(env_field "$envf" "$key" || true)  # T-0318 静默死根修——显报径可达
	if [ -z "$av" ]; then red "模板对拍实机读缺: $envf $key（漂移面 fail-closed）"; continue; fi
	if [ -z "$tv" ]; then red "模板键缺: $tpl $key（模板即图——键缺=图缺件）"; continue; fi
	[ "$tv" = "$av" ] || red "模板漂移: $tpl $key 册=$tv 实机=$av"
done <<< "$pairs"
echo "OK[bridge-audit] 模板列: deploy 三件套 DSN 键×实机对拍过"


# ── ④ arch-源水印列（T-0230 回退径——源表 max(ts) vs arch max(src_ts) 日级
# 滞>24h=红；arch 表缺行且源有行=闸死红——T-0223 存在性列留位接入）。
wm() { # $1=侧(fin|md) $2=源表 $3=arch表
	# 水印取末行 src_ts——arch_id pkey 单调递同向时间序（2026-11-11 病灶:
	# max(src_ts) 对 7GB arch_eval 全扫 >20s 闸限,表长把闸顶死=闸自身
	# 扩展性缺陷非数据病;ORDER BY pkey DESC LIMIT 1 同语义零扫描）。
	# O-51979：源/arch「有行/零行」布尔列 count(*)→EXISTS…LIMIT 1——
	# GB 级表 count 全扫放大面根修（非空表 EXISTS 命中首行即返 O(1)；
	# 空表扫页=闸死红本就要报的径）。「源有行∧arch 零行=闸死红」语义不变，
	# 消息行数退化为有/无；max(ts) 全扫由 md_1116/fin_0297 ts btree 索引消。
	local qf
	if [ "$1" = fin ]; then qf=sg_q; else qf=md_q; fi
	lag=$($qf "SELECT COALESCE(EXTRACT(EPOCH FROM (SELECT max(ts) FROM $2)-(SELECT src_ts FROM $3 ORDER BY arch_id DESC LIMIT 1)),0)")
	src_has=$($qf "SELECT EXISTS(SELECT 1 FROM $2 LIMIT 1)")
	arch_has=$($qf "SELECT EXISTS(SELECT 1 FROM $3 LIMIT 1)")
	if [ -z "$lag" ] || [ -z "$src_has" ] || [ -z "$arch_has" ]; then
		red "水印对拍读败: $1 $2→$3（fail-closed）"; return
	fi
	if [ "$src_has" = "t" ] && [ "$arch_has" = "f" ]; then
		red "arch 闸死: $1 $2 源有行 $3 零行（触发器失效/未迁——历史正在丢）"
	elif [ "${lag%.*}" -gt 86400 ] 2>/dev/null; then
		red "水印滞: $1 $2→$3 lag=${lag%.*}s>86400s（arch 追不上源写）"
	fi
}
wm md fin_opp_eval arch_eval
wm md md_signal arch_signal
wm fin fin_eval_reject arch_eval_reject
echo "OK[bridge-audit] 水印列: arch×源三对日级滞 ≤24h"

[ -f "$BQ_STATE/failed" ] && fail=1   # 桥查询终败文件面补传（$( ) 子壳赋值不跨父壳——O-51979 fail-closed）
[ "$fail" = 0 ] && echo "OK[bridge-audit] 四列全绿" || exit 1
