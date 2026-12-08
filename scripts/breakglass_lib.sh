#!/usr/bin/env bash
# breakglass_lib.sh —— O-69090 急诊 break-glass 通道共享库（source 非执行）。
#
# 破门行机读契约（ops_event append-only；业主令 2026-12-05 斧头钦定
# 归属=待审席，spec=prompts/O-69090-breakglass-emergency-lane.md）：
#   seat='待审席' event='急诊破门'
#   note='急诊破门 靶=<sha:<hex>|config:<key>|svc:<name>> 据=<证据链指针>
#         绕=<闸token逗号集> 截=<ISO8601|epoch> 时差=<失血速率vs管道时长论证>'
#   ——五字段齐才成门；值内禁空格（字段分隔=空白）。
#
# 有效判据（bg_row_active）：seat='待审席' ∧ 五字段齐 ∧ now<截 ∧
#   无关闭行。关闭行两族：
#     event='急诊追验' seat<>'待审席' note~'破门#<id>'  → 追验完即失效
#       （复审独立强制——待审席自写追验不算数，spec②③）；
#     event='急诊回滚' note~'破门#<id>'（任意席）          → 已回滚即失效。
#
# 绕= 闸 token 词表（机读，spec①②「豁免对应闸/按靶别三径」）：
#   直推  breakglass_push sha 径授权（配 '戳' 同豁 pre-push 绿戳闸）
#   直改  breakglass_push config 径授权
#   直停  breakglass_push svc    径授权（钱径停件）
#   戳    绿戳闸族豁免（pre-push stamp_ok / land_queue stamp_ok）
#   复审  land_queue review_ok 豁免
#   合并验 land_queue 合并点 check_all 跳过（追验另补——不豁验证义务）
#   CI    deploy_watch build-test 闸豁免
#   窗    deploy_watch o-core 换件部署窗豁免
# 非词表 token=该闸不认（fail-closed——写错词=没绕，不静默放行）。
#
# 测试缝（桩谱全注入，缺省走真件）：
#   O_BG_PSQL       psql 命令覆写（缺省 psql）
#   O_BG_DSN        DSN 覆写（缺省 FIN_PG_DSN env→REPORT_ENV_FILE 抓）
#   O_BG_NOW_EPOCH  时钟覆写（缺省 date +%s——截窗/追验时限可重放）
#   O_BG_GIT        git 命令覆写（缺省 git——sha 靶 merge ^2 旁路判用）
set -uo pipefail

BG_PSQL="${O_BG_PSQL:-psql}"
BG_DSN="${O_BG_DSN:-${FIN_PG_DSN:-}}"
if [ -z "$BG_DSN" ]; then
	for _ef in "${REPORT_ENV_FILE:-}" /opt/o-research/env; do
		[ -n "$_ef" ] && [ -f "$_ef" ] || continue
		BG_DSN=$(grep '^FIN_PG_DSN=' "$_ef" 2>/dev/null | cut -d= -f2- | tr -d '"')
		[ -n "$BG_DSN" ] && break
	done
	unset _ef
fi
BG_GIT="${O_BG_GIT:-git}"
bg_now() { printf '%s' "${O_BG_NOW_EPOCH:-$(date +%s)}"; }
bg_sqlq() { printf '%s' "$1" | sed "s/'/''/g"; } # tolerate: sed 恒 rc0——纯转义器非闸
bg_q() { # $1=sql → stdout；DSN/psql 败=空（调用方按空判不猜）
	[ -n "$BG_DSN" ] || return 0
	"$BG_PSQL" "$BG_DSN" -qAt -c "$1" 2>/dev/null
}
bg_esc() { # 升件函件径（与 deploy_watch esc() 同 ops_esc 语义；$1=class $2=scope $3=detail）
	[ -n "$BG_DSN" ] || return 0
	printf '%s\n' "SELECT ops_esc('探测席','','${1//\'/}','${2//\'/}','急诊/${2}:','${3//\'/}')" \
		| "$BG_PSQL" "$BG_DSN" -q -A -t -v ON_ERROR_STOP=1 >/dev/null 2>&1 || true # tolerate: 升件写败=下拍重试非静默吞——watchdog 每拍重估
}

# bg_field <note> <key> → stdout=值（行内「 key=值」首配；值=非空白串）
bg_field() {
	printf '%s' "$1" | grep -oE "(^|[[:space:]])$2=[^[:space:]]+" | head -1 | sed "s/^[[:space:]]*$2=//"
}
# bg_fields_ok <note> → rc0=五字段齐非空（靶/据/绕/截/时差——spec③时差论证必填）
bg_fields_ok() {
	local n="$1" k
	for k in 靶 据 绕 截 时差; do
		[ -n "$(bg_field "$n" "$k")" ] || return 1
	done
	return 0
}
# bg_deadline <截值> → stdout=epoch；败 rc1（行判无效不猜）
bg_deadline() {
	local v="$1"
	case "$v" in
		''|*[!0-9]*) ;;
		*) printf '%s' "$v"; return 0;;
	esac
	date -u -d "$v" +%s 2>/dev/null
}
# bg_sha_cands <sha> → stdout=候选 sha 集（本体+merge 第二亲——合并点
# 落地形 merge sha≠支尖，破门靶钉支尖；pre-push/deploy 判面须两面试）
bg_sha_cands() {
	local s="$1" p
	printf '%s\n' "$s"
	p=$("$BG_GIT" rev-parse --verify -q "$s^2" 2>/dev/null) || return 0 # tolerate: 非 merge/对象缺=单候选合法径
	[ -n "$p" ] && printf '%s\n' "$p"
}
# bg_target_hit <靶值> <kind> <value> → rc0=靶命中
#   kind=sha   ：靶=sha:<hex>，value=全 sha——双向前缀（≥9 位防短碰）
#   kind=config：靶=config:<key> 全等
#   kind=svc   ：靶=svc:<name> 全等
bg_target_hit() {
	local t="$1" kind="$2" val="$3" tv
	tv=${t#*:}
	[ "$t" = "$tv" ] && return 1 # 无前缀形=词表外靶不命中（fail-closed）
	case "$kind" in
		sha)
			[ "${#tv}" -ge 9 ] || return 1
			case "$val" in "$tv"*) return 0;; esac
			case "$tv" in "$val"*) return 0;; esac
			# 破门靶 sha 的 merge ^2 旁路：靶=支尖、判面 sha=合并点
			while IFS= read -r c; do
				[ -n "$c" ] || continue
				case "$c" in "$tv"*) return 0;; esac
				case "$tv" in "$c"*) return 0;; esac
			done < <(bg_sha_cands "$val")
			return 1;;
		config|svc) [ "$tv" = "$val" ];;
		*) return 1;;
	esac
}
# bg_row_state <id> <seat> <tsepoch> <note> → 判有效性；stdout=「ACTIVE|VERIFIED|ROLLED|BAD_*|EXPIRED」
#   判定序：字段齐→关闭行（终态先判——追验/回滚过即永闭，截期后不误报
#   EXPIRED 升件）→有效窗→ACTIVE。seat 双档（spec②）：
#     待审席=永久破门——有效窗=截
#     唤知  =临时斧——反射烙痕在案（3h 内有「急诊反射」行）前提下，
#             有效窗=min(截, 起步+2h)；待审席「急诊追认」行（ts<起步+2h
#             才算数——追认迟到不复活已死斧）转正=有效窗=截。
#             窗过未追认=EXPIRED（watchdog valence95 升件）。
bg_row_state() { # $1=破门id $2=seat $3=起步epoch $4=note
	local id="$1" seat="$2" tsepoch="$3" note="$4" now dl clo eff pd rat ref
	now=$(bg_now)
	case "$seat" in 待审席|唤知) ;; *) echo "BAD_SEAT"; return 0;; esac
	bg_fields_ok "$note" || { echo "BAD_FIELDS"; return 0; }
	dl=$(bg_deadline "$(bg_field "$note" 截)") || { echo "BAD_DEADLINE"; return 0; }
	# 临时斧前提：近 3h 内须有反射烙痕行（机器发现型专属——无反射在案
	# 的「唤知」破门=伪造面 fail-closed；待审席斧不受此限）
	if [ "$seat" = "唤知" ]; then
		ref=$(bg_q "SELECT 1 FROM ops_event WHERE event='急诊反射'
			AND ts > now() - interval '3 hours' LIMIT 1")
		[ -n "$ref" ] || { echo "BAD_PROVISIONAL"; return 0; }
	fi
	# 关闭行判定（90d 界防全表扫；破门窗内关闭行必在界内）——先于截期
	# 判：已追验/已回滚=终态永闭，截过不追溯升件。
	clo=$(bg_q "SELECT event||'|'||COALESCE(seat,'') FROM ops_event
		WHERE event IN ('急诊追验','急诊回滚') AND note ~ '破门#${id}([^0-9]|\$)'
		  AND ts > now() - interval '90 days' ORDER BY id DESC LIMIT 5")
	while IFS='|' read -r ev cseat; do
		[ -n "$ev" ] || continue
		if [ "$ev" = "急诊回滚" ]; then echo "ROLLED"; return 0; fi
		# 急诊追验：复审独立强制——seat=待审席 自写不算数（spec②）
		[ "$cseat" != "待审席" ] && { echo "VERIFIED"; return 0; }
	done <<< "$clo"
	# 有效窗：待审席=截；唤知=临时斧窗（追认在窗内=转正回截窗）
	eff=$dl
	if [ "$seat" = "唤知" ]; then
		pd=$(( ${tsepoch:-0} + 7200 ))
		rat=$(bg_q "SELECT 1 FROM ops_event WHERE event='急诊追认' AND seat='待审席'
			AND note ~ '破门#${id}([^0-9]|\$)' AND ts < to_timestamp(${pd}) LIMIT 1")
		[ -z "$rat" ] && [ "$pd" -lt "$eff" ] && eff=$pd
	fi
	[ "$now" -lt "$eff" ] || { echo "EXPIRED"; return 0; }
	echo "ACTIVE"
}
# bg_gate_exempt <gate-token> <靶spec> → rc0=有有效破门豁免此闸此靶；stdout=破门id
#   靶spec=sha:<hex>|config:<key>|svc:<name>（与破门行 靶= 同构）
bg_gate_exempt() {
	local gate="$1" spec="$2" kind val rows id seat tse note st tgt
	[ -n "$BG_DSN" ] || return 1
	kind=${spec%%:*}; val=${spec#*:}
	[ "$kind" != "$val" ] || return 1
	rows=$(bg_q "SELECT id||'|'||seat||'|'||extract(epoch from ts)::bigint||'|'||note FROM ops_event
		WHERE event='急诊破门' ORDER BY id DESC LIMIT 50")
	[ -n "$rows" ] || return 1
	while IFS='|' read -r id seat tse note; do
		[ -n "$id" ] || continue
		st=$(bg_row_state "$id" "$seat" "$tse" "$note")
		[ "$st" = "ACTIVE" ] || continue
		# 绕= token 命中（逗号集精确词——子串误配防：两侧补逗号界）
		case ",$(bg_field "$note" 绕)," in *",$gate,"*) ;; *) continue;; esac
		tgt=$(bg_field "$note" 靶)
		bg_target_hit "$tgt" "$kind" "$val" || continue
		printf '%s' "$id"; return 0
	done <<< "$rows"
	return 1
}
# bg_open_doors → stdout=未关闭破门行「id|靶|截epoch|state」逐行（watchdog/verify 消费）
bg_open_doors() {
	[ -n "$BG_DSN" ] || return 0
	local rows id seat tse note st dl
	rows=$(bg_q "SELECT id||'|'||seat||'|'||extract(epoch from ts)::bigint||'|'||note FROM ops_event
		WHERE event='急诊破门' AND ts > now() - interval '30 days'
		ORDER BY id DESC LIMIT 50")
	[ -n "$rows" ] || return 0
	while IFS='|' read -r id seat tse note; do
		[ -n "$id" ] || continue
		st=$(bg_row_state "$id" "$seat" "$tse" "$note")
		case "$st" in ACTIVE|EXPIRED) ;; *) continue;; esac
		dl=$(bg_deadline "$(bg_field "$note" 截)") || dl=0
		printf '%s|%s|%s|%s\n' "$id" "$(bg_field "$note" 靶)" "$dl" "$st"
	done <<< "$rows"
}
# bg_verify_fresh <破门id> → rc0=近 2h 内有「急诊验证」启动/进展行
#   （verify 在飞凭据——事件族=急诊验证≠急诊追验，启动行不误闭门：
#   bg_row_state 只认 急诊追验(独立席裁决)/急诊回滚 为关闭行）
bg_verify_fresh() {
	bg_q "SELECT 1 FROM ops_event WHERE event='急诊验证'
		AND note ~ '破门#${1}([^0-9]|\$)' AND ts > now() - interval '2 hours'
		LIMIT 1" | grep -q .
}
# bg_fact <event> <note> ——破门族事实行（seat=探测席 machine-actor；矩阵外事件直通）
bg_fact() {
	[ -n "$BG_DSN" ] || return 0
	local n; n=$(bg_sqlq "$2")
	"$BG_PSQL" "$BG_DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','$1','','$n')" >/dev/null 2>&1 || true # tolerate: 事实行写败下拍补非静默吞
}
# bg_watchdog ——deploy_watch 每拍挂账（spec③留证探针）：
#   ①使用频率探针：30d 破门案数>3=滥用升温→esc 急诊频率（valence=70 种键在册）
#   ②超时未追验：EXPIRED 破门无关闭行→esc 急诊/breakglass_unverified
#     （valence=95 种键在册——最高规格被审计对象）
#   ③未追验未启动：ACTIVE 破门无追验启动行→唤 breakglass_verify.sh
bg_watchdog() {
	[ -n "$BG_DSN" ] || return 0
	local n30 nref opens oid otgt odl st on
	# O-84363 频率口径修：raw 行数→案数——同靶同小时窗内多行=一次破门
	# 的写放大（授权面每行皆有效门，频率语义=使用次数非写次数）；实证
	# =2026-12-08 手术刀令同靶 sha 4 行/80s→raw4>3 误报滥用升温，案数
	# 口径=1 不越阈。GROUP BY(靶,小时桶)——异靶同小时多案仍各计，
	# 同靶跨小时重开=新案照计（滥用面不收窄）。raw 行仍在 ops_event
	# 供审计，量表行改标「案」字防口径误读。
	n30=$(bg_q "SELECT count(*) FROM (
		SELECT 1 FROM ops_event WHERE event='急诊破门'
			AND ts > now() - interval '30 days'
		GROUP BY substring(note from '靶=[^ ]+'), date_trunc('hour', ts)
	) s")
	case "$n30" in ''|*[!0-9]*) n30=0;; esac
	# spec⑦滥用探针·反射侧：30d 反射烙痕>5=反射弧滥用升温（破门频率
	# >3 同阈族——频率本身成探针，fin 量表行见下节流写）。
	nref=$(bg_q "SELECT count(*) FROM ops_event WHERE event='急诊反射'
		AND ts > now() - interval '30 days'")
	case "$nref" in ''|*[!0-9]*) nref=0;; esac
	if [ "$n30" -gt 3 ]; then
		bg_esc '急诊频率' 'breakglass_freq' \
			"30d破门案$n30>3——急诊门使用频率探针阈值越（滥用升温；案数=同靶同时段窗合并，逐条破门行在案供审计）"
	fi
	if [ "$nref" -gt 5 ]; then
		bg_esc '急诊频率' 'breakglass_reflex_freq' \
			"30d反射$nref>5——反射弧触发频率探针阈值越（失血型枚举表外信号=表枚举不足或误触发，逐条烙痕行在案）"
	fi
	opens=$(bg_open_doors)
	on=$(printf '%s\n' "$opens" | grep -c . || true) # tolerate: 空集=0
	on=${on:-0}
	# 频率量表行（spec⑦「fin 量表行」——只述数不升件，1h 节流幂等）
	bg_q "INSERT INTO ops_event(seat,event,ticket,note)
		SELECT '探测席','量表','breakglass_gauge',
		 '急诊频率: 破门案30d='$n30' 反射30d='$nref' 在飞破门='$on
		||'——频率成探针只述数;阈值越升件见 ops_esc 急诊频率族'
		WHERE NOT EXISTS (SELECT 1 FROM ops_event
			WHERE ticket='breakglass_gauge' AND ts>now()-interval '1 hour')" >/dev/null 2>&1 || true # tolerate: 量表写败下拍补
	[ -n "$opens" ] || return 0
	while IFS='|' read -r oid otgt odl st; do
		[ -n "$oid" ] || continue
		if [ "$st" = "EXPIRED" ]; then
			bg_esc '急诊' 'breakglass_unverified' \
				"破门#$oid 截=${odl}已过未闭环(独立席急诊追验行/待审席急诊追认行缺一)——valence95升件；回滚包在案待裁"
			continue
		fi
		# ACTIVE：追验义务未了——无新鲜验证行则唤 verify（verify 件自身
		# flock+启动行双幂等；验死>2h 无新行=下拍补唤，超时升件兜底）
		bg_verify_fresh "$oid" && continue
		if [ -n "${O_BG_VERIFY_CMD:-}" ]; then
			"$O_BG_VERIFY_CMD" "$oid" >/dev/null 2>&1 & # tolerate: 唤起败=下拍重试——启动行未落则下拍再唤
		else
			nohup bash "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/breakglass_verify.sh" "$oid" \
				>/dev/null 2>&1 & # tolerate: 同上——verify 自身落启动行幂等
		fi
	done <<< "$opens"
	return 0
}
