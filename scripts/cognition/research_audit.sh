#!/usr/bin/env bash
# research_audit.sh —— 研究触发链 shadow 审计拍（工单O-60480/E1——
# intake_dry/breed_dry/venue新品/求知票四触发「信号在案→唤起→收口产物」
# 闭环对拍）。只审计：不唤起、不改研究行为、不写任何触发面表。
# 细胞件：dispatch_research.sh 每拍同宿主同数据面调用（同拍距同宿主
# →不立 resident_units，同 regimedigest 先例）。判据矩阵正本=
# docs/designs/research-intake-audit.md。
# 用法: dispatch_research.sh 每拍调 / 手跑；AUDIT_DRY=1∨RES_DRY=1=只打印不落账。
set -u
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
[ -n "$DSN" ] || exit 0 # fail-open: 审计件无凭据=静默退（非硬闸，同 regimedigest 例）

NOW_S=$(date +%s)
WIN_DAYS="${AUDIT_WINDOW_DAYS:-7}"      # 审计窗=esc 视图同界 7d
GRACE_S="${AUDIT_GRACE_S:-7200}"        # 未唤宽限 2h（dispatch 拍距 15min 的 8 倍）
CLOSEOUT_S="${AUDIT_CLOSEOUT_S:-10800}" # 唤起→收口宽限 3h（RuntimeMaxSec=7200+余量）
DRY="${AUDIT_DRY:-${RES_DRY:-0}}"

# ── Q1 信号面：四触发源并集。字段=key|kind|tok|detected_at|sref|src|state
#    kind=判定桶（esc_scope 原值/求知/研究席/venue_rec——spec 四触发映射
#    见 canonical doc）；tok=唤起 trigger= 段 token 前缀（esc#id:/tk#id:/
#    venue=name:——前缀匹配免疫 tk 键内 40 字注记的正则/空格方言）。
SIGS=$(psql "$DSN" -qAt <<'SQL'
SELECT 'esc#'||e.id,e.esc_scope,'esc#'||e.id||':',e.ts::text,
       'ops_event#'||e.id,'esc','-'
FROM ops_event e
WHERE e.event='升件' AND e.esc_scope IN ('intake_dry','breed_dry')
  AND e.ts>now()-interval '7 days'
UNION ALL
SELECT 'tk#'||t.id,CASE WHEN t.note ~ '^求知' THEN '求知' ELSE '研究席' END,
       'tk#'||t.id||':',t.filed_ts::text,'ops_ticket_desk#'||t.id,'tk',
       CASE WHEN t.closed IS TRUE THEN 'closed' ELSE 'open' END
FROM ops_ticket_desk t
WHERE t.note ~ '^(求知[:：]|研究席[:：])' AND t.filed_ts>now()-interval '7 days'
UNION ALL
SELECT 'venue='||c.venue||':recommended','venue_rec','venue='||c.venue||':',
       GREATEST(c.ts,COALESCE(c.last_request_at,c.ts))::text,
       'fin_venue_candidate#'||c.id,'venue','recommended'
FROM fin_venue_candidate c WHERE c.state='recommended'
ORDER BY 4 /*audit:q1-sigs*/
SQL
) || exit 0 # tolerate: 信号面读败=本拍无产（fail-open——审计件非硬闸，下拍补）

# ── Q2 唤起面：研究机唤起行。trigger= 尾段 token 前缀全等匹配——dispatch
#    去重只锚 trigger= 首键位（多键唤起第二键起不被其 NOT EXISTS 认），
#    本审计按 token 语义判「真被取走」——与 dispatch 去重面分歧=审计发现件。
WAKES=$(psql "$DSN" -qAt -c "SELECT w.id||'|'||w.ts||'|'||w.note FROM ops_event w
WHERE w.seat='研究机' AND w.event='唤起' AND w.ts>now()-interval '8 days'
ORDER BY w.ts /*audit:q2-wakes*/" 2>/dev/null) || exit 0 # tolerate: 同上

# ── Q3 会话结局面：唤起果/唤起败（研究机）+会话收口（研究席）。
OUTC=$(psql "$DSN" -qAt -c "SELECT o.ts||'|'||o.seat||'|'||o.event||'|'||o.id||'|'||o.note
FROM ops_event o WHERE o.ts>now()-interval '8 days' AND (
 (o.seat='研究机' AND o.event IN ('唤起果','唤起败'))
 OR (o.seat='研究席' AND o.event='会话收口'))
ORDER BY o.ts /*audit:q3-outcomes*/" 2>/dev/null) || exit 0 # tolerate: 同上

# ── Q4 esc 销件面：处置/恢复行引「升件#<id>」=信号被处置席收走的可审计理由。
DISP=$(psql "$DSN" -qAt -c "SELECT d.ts||'|'||m[1] FROM ops_event d
CROSS JOIN LATERAL regexp_matches(d.note,'升件#([0-9]+)','g') m
WHERE d.event IN ('处置','恢复') AND d.note ~ '升件#[0-9]+'
  AND d.ts>now()-interval '8 days' /*audit:q4-disposed*/" 2>/dev/null) || true # tolerate: 销件面读败=空集→esc 一律按未销判（偏 missing 不偏 covered——审计宁可错报不可漏报）

# ── bash 侧结局索引：unit → 会话收口(note+id)/唤起果在案/唤起败在案。
declare -A CLOSE_NOTE CLOSE_ID HAS_YG HAS_YB
declare -A DISP_TS   # esc sid → 最早销件 ts（suppressed 须销件晚于信号落地）

while IFS='|' read -r ots oseat oev oid onote; do
	[ -n "$ots" ] || continue
	unit=$(printf '%s' "$onote" | grep -oE 'unit=[^ ]+' | head -1 | cut -d= -f2)
	[ -n "$unit" ] || continue
	case "$oev" in
		会话收口) CLOSE_NOTE[$unit]="$onote"; CLOSE_ID[$unit]="$oid" ;;
		唤起果)   HAS_YG[$unit]=1 ;;
		唤起败)   HAS_YB[$unit]=1 ;;
	esac
done <<EOF2
$OUTC
EOF2

while IFS='|' read -r dts did; do
	[ -n "$dts" ] || continue
	cur=${DISP_TS[$did]:-}
	if [ -z "$cur" ] || [ "$(date -d "$dts" +%s 2>/dev/null || echo 0)" -lt "$(date -d "$cur" +%s 2>/dev/null || echo 0)" ]; then
		DISP_TS[$did]="$dts"
	fi
done <<EOF3
$DISP
EOF3

# ── 分类主循环：每信号一行 stdout + 汇总计数。
#    kind 桶序=d/c/r/u/e/s/m/er/dp（det/claimed/res/unrep/empty/supp/miss/err/dup）。
NSIG=0; NCL=0; NRES=0; NUNREP=0; NEMP=0; NSUPP=0; NMISS=0; NERR=0; NDUP=0; NPEND=0
LAT_SUM=0; LAT_MAX=0; LAT_N=0
MISS_REFS=""; ERR_REFS=""; DUP_REFS=""
declare -A KIND_CNT

while IFS='|' read -r skey kdisp stok sdet sref ssrc sstate; do
	[ -n "$skey" ] || continue
	NSIG=$((NSIG+1))
	kc=${KIND_CNT[$kdisp]:-0/0/0/0/0/0/0/0/0}
	IFS='/' read -r kd_d kd_c kd_r kd_u kd_e kd_s kd_m kd_er kd_dp <<< "$kc"
	kd_d=$((kd_d+1))
	det_s=$(date -d "$sdet" +%s 2>/dev/null || echo "$NOW_S")

	# ── 匹配唤起：trigger= 尾段 token 前缀命中。
	claims=""
	while IFS='|' read -r wid wts wnote; do
		[ -n "$wid" ] || continue
		trig=${wnote##*trigger=}
		[ "$trig" = "$wnote" ] && continue # 无 trigger= 段=非触发唤起
		for tok in $trig; do
			case "$tok" in "$stok"*) claims="$claims$wid|$wts|$wnote"$'\n'; break ;; esac
		done
	done <<EOF4
$WAKES
EOF4
	ncl=$(printf '%s\n' "$claims" | grep -c '|' || true) # tolerate: 空集=0——grep -c 无匹配 rc=1
	[ -z "$claims" ] && ncl=0

	if [ "$ncl" -eq 0 ]; then
		# ── 未唤起路径：suppressed/missing/pending（宽限内=pending 不算漏）。
		age=$((NOW_S - det_s))
		oc=""; rs=""
		case "$ssrc" in
			esc)
				sid=${skey#esc#}
				dts=${DISP_TS[$sid]:-}
				dts_s=$(date -d "$dts" +%s 2>/dev/null || echo 0)
				if [ -n "$dts" ] && [ "$dts_s" -gt "$det_s" ]; then
					oc=suppressed; rs=esc_disposed; NSUPP=$((NSUPP+1)); kd_s=$((kd_s+1))
				elif [ "$age" -gt $((WIN_DAYS*86400)) ]; then
					oc=missing; rs=esc_view_expired; NMISS=$((NMISS+1)); kd_m=$((kd_m+1)); MISS_REFS="$MISS_REFS,$skey"
				elif [ "$age" -gt "$GRACE_S" ]; then
					oc=missing; rs=unclaimed_pending; NMISS=$((NMISS+1)); kd_m=$((kd_m+1)); MISS_REFS="$MISS_REFS,$skey"
				else oc=pending; rs=awaiting_grace; NPEND=$((NPEND+1)); fi ;;
			tk)
				if [ "$sstate" = "closed" ]; then
					oc=suppressed; rs=ticket_closed; NSUPP=$((NSUPP+1)); kd_s=$((kd_s+1))
				elif [ "$age" -gt "$GRACE_S" ]; then
					oc=missing; rs=unclaimed_open; NMISS=$((NMISS+1)); kd_m=$((kd_m+1)); MISS_REFS="$MISS_REFS,$skey"
				else oc=pending; rs=awaiting_grace; NPEND=$((NPEND+1)); fi ;;
			venue)
				if [ "$age" -gt "$GRACE_S" ]; then
					oc=missing; rs=unclaimed_recommended; NMISS=$((NMISS+1)); kd_m=$((kd_m+1)); MISS_REFS="$MISS_REFS,$skey"
				else oc=pending; rs=awaiting_grace; NPEND=$((NPEND+1)); fi ;;
		esac
		KIND_CNT[$kdisp]="$kd_d/$kd_c/$kd_r/$kd_u/$kd_e/$kd_s/$kd_m/$kd_er/$kd_dp"
		printf 'AUDIT sig=%s kind=%s outcome=%s reason=%s age=%ss\n' "$skey" "$kdisp" "$oc" "$rs" "$age"
		continue
	fi

	# ── 已唤起路径：dup 计数 + 结局归因（unit 级——多键唤起共 unit，
	#    逐键以收口 触发= 段 token 判归属）。
	NCL=$((NCL+1)); kd_c=$((kd_c+1))
	[ "$ncl" -gt 1 ] && { NDUP=$((NDUP+1)); kd_dp=$((kd_dp+1)); DUP_REFS="$DUP_REFS,$skey"; }
	first=$(printf '%s' "$claims" | head -1)
	f_ts=$(printf '%s' "$first" | cut -d'|' -f2)
	f_note=$(printf '%s' "$first" | cut -d'|' -f3-)
	f_unit=$(printf '%s' "$f_note" | grep -oE 'unit=[^ ]+' | head -1 | cut -d= -f2)
	f_ts_s=$(date -d "$f_ts" +%s 2>/dev/null || echo "$NOW_S")
	lat=$((f_ts_s - det_s)); [ "$lat" -lt 0 ] && lat=0
	LAT_SUM=$((LAT_SUM+lat)); LAT_N=$((LAT_N+1)); [ "$lat" -gt "$LAT_MAX" ] && LAT_MAX=$lat

	oc=""; rs=""; art=""
	if [ -n "${HAS_YB[$f_unit]:-}" ]; then
		oc=error; rs=spawn_failed; NERR=$((NERR+1)); kd_er=$((kd_er+1)); ERR_REFS="$ERR_REFS,$skey"
	elif [ -n "${CLOSE_NOTE[$f_unit]:-}" ]; then
		# 收口 触发= 段 token 前缀判归属（收口载全键表——逐键可归）。
		trigsec=$(printf '%s' "${CLOSE_NOTE[$f_unit]}" | sed -n 's/.*触发=//p' | sed 's/ 产出=.*//')
		found=0
		for tok in $trigsec; do case "$tok" in "$stok"*) found=1; break ;; esac; done
		if [ "$found" = 1 ]; then
			oc=researched; rs=closeout_reported; art="ops_event#${CLOSE_ID[$f_unit]}"
			NRES=$((NRES+1)); kd_r=$((kd_r+1))
		else
			oc=unreported; rs=key_absent_in_closeout; NUNREP=$((NUNREP+1)); kd_u=$((kd_u+1))
			ERR_REFS="$ERR_REFS,$skey"
		fi
	else
		cage=$((NOW_S - f_ts_s))
		if [ -n "${HAS_YG[$f_unit]:-}" ]; then
			oc=empty; rs=no_research_closeout; NEMP=$((NEMP+1)); kd_e=$((kd_e+1))
		elif [ "$cage" -gt "$CLOSEOUT_S" ]; then
			oc=error; rs=missing_closeout; NERR=$((NERR+1)); kd_er=$((kd_er+1)); ERR_REFS="$ERR_REFS,$skey"
		else oc=pending; rs=in_flight; NPEND=$((NPEND+1)); fi
	fi
	KIND_CNT[$kdisp]="$kd_d/$kd_c/$kd_r/$kd_u/$kd_e/$kd_s/$kd_m/$kd_er/$kd_dp"
	printf 'AUDIT sig=%s kind=%s outcome=%s reason=%s lat=%ss unit=%s%s\n' \
		"$skey" "$kdisp" "$oc" "$rs" "$lat" "${f_unit:--}" "${art:+ artifact=$art}"
done <<EOF5
$SIGS
EOF5

# ── 汇总+落账判据：异常（miss/err/unrep/dup>0）∨ 末审计行>24h∨从无 →
#    落一行量表/research_trigger_audit（差分契同 unit_watch——常态静默
#    零写防账洪，异常即报+每日基线保覆盖率可答）。
LASTLINE=$(psql "$DSN" -qAt -c "SELECT ts::text||'|'||note FROM ops_event
WHERE event='量表' AND ticket='research_trigger_audit'
ORDER BY ts DESC LIMIT 1 /*audit:q5-lastaudit*/" 2>/dev/null) # tolerate: 末行查败=空→按「从无」判下拍补写
LASTAUDIT=${LASTLINE%%|*}; LASTNOTE=${LASTLINE#*|}
[ "$LASTNOTE" = "$LASTLINE" ] && LASTNOTE=""
LA_AGE=999999999
if [ -n "$LASTAUDIT" ]; then
	_lts=$(date -d "$LASTAUDIT" +%s 2>/dev/null || echo 0)
	[ "$_lts" -gt 0 ] && LA_AGE=$((NOW_S - _lts))
fi
LAT_AVG=0; [ "$LAT_N" -gt 0 ] && LAT_AVG=$((LAT_SUM/LAT_N))

# kinds 串：非零桶全列 kind:d/c/r/u/e/s/m/er/dp
KINDS=""
for kd in intake_dry breed_dry 求知 研究席 venue_rec; do
	IFS='/' read -r a b c d e f g h i <<< "${KIND_CNT[$kd]:-0/0/0/0/0/0/0/0/0}"
	[ "$a$b$c$d$e$f$g$h$i" != "000000000" ] && KINDS="$KINDS $kd:$a/$b/$c/$d/$e/$f/$g/$h/$i;"
done
KINDS=${KINDS# }; KINDS=${KINDS%;}
ANOM=$((NMISS+NERR+NUNREP+NDUP))
# 异常集指纹：同异常集 24h 内不重写（防恒漏信号每拍刷一行账洪——
# 首报/异集变更/超 24h 基线刷新三态才落；refs 排序去重取 md5 前 8）。
ANOM_REFS=$(printf '%s\n' "$MISS_REFS" "$ERR_REFS" "$DUP_REFS" | tr ',' '\n' | sed '/^$/d' | sort -u | tr '\n' ',' )
ANOM_KEY=$(printf '%s' "$ANOM_REFS" | md5sum | cut -c1-8)
NOTE="win=${WIN_DAYS}d sig=$NSIG claimed=$NCL res=$NRES unrep=$NUNREP empty=$NEMP supp=$NSUPP miss=$NMISS err=$NERR dup=$NDUP pend=$NPEND lat_avg_s=$LAT_AVG lat_max_s=$LAT_MAX anom_key=$ANOM_KEY kinds=$KINDS miss_refs=${MISS_REFS#,} err_refs=${ERR_REFS#,} dup_refs=${DUP_REFS#,}"

echo "[research-audit] $NOTE"
WRITE=0
if [ "$ANOM" -gt 0 ]; then
	# 异常在案：末行非同指纹∨>24h→写（同漏持续=首报已在案，日刷基线）。
	{ [ -z "$LASTAUDIT" ] || [ "$LA_AGE" -ge 86400 ] || ! printf '%s' "$LASTNOTE" | grep -q "anom_key=$ANOM_KEY"; } && WRITE=1
elif [ -z "$LASTAUDIT" ] || [ "$LA_AGE" -ge 86400 ]; then
	WRITE=1 # 零异常：仅每日基线/从无补写
fi
[ "$WRITE" = 1 ] || exit 0
if [ "$DRY" = "1" ]; then echo "[research-audit] dry: 不落账"; exit 0; fi

psql "$DSN" -qAt -v note="$NOTE" <<'SQL' 2>/dev/null || true # tolerate: 审计写败=下拍补（fail-open 非硬闸——唤起主径不受阻）
INSERT INTO ops_event(seat,event,ticket,note)
VALUES('探测席','量表','research_trigger_audit',:'note') /*audit:q6-insert*/
RETURNING id;
SQL
exit 0
