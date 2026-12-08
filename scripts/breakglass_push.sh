#!/usr/bin/env bash
# breakglass_push.sh —— O-69090 急诊直推径执行件（业主令斧头钦定归属=
# 待审席；spec=prompts/O-69090-breakglass-emergency-lane.md）。
#
# 用法：
#   breakglass_push.sh sha <sha>              码面直推：<sha>:master 上岸
#   breakglass_push.sh config <key> <value>   配置键直改：app_config 写值
#   breakglass_push.sh svc <name>             钱径停件：SG compose 停服务
#   breakglass_push.sh rollback <破门id>      手动触发回滚（验收径/演练）
#
# 授权链（spec①②——门只放行时间序不豁验证义务）：
#   每径先 bg_gate_exempt <直*token> <靶>——有效破门行（seat=待审席∧
#   五字段齐∧now<截∧未关闭）在案才动手；无门/门不配靶/门已闭=rc1 拒。
#   sha 径另须 绕∋'戳'（pre-push 绿戳闸豁免配对——直推≠绕戳）。
#   动作前先落「急诊回滚包」行（前态快照+回滚径——spec②破门同时生成
#   回滚件必备组件）；动手后落「急诊执行」行（做了什么/追验时限=截）。
#   sha 径落成后即唤 breakglass_verify.sh（check_all 追验自动排他插入）。
#
# 回滚三径（bg_do_rollback——追补不过/手动同件）：
#   sha    → SG 重跑破门前镜像 tag（o-core:<pre12>——compose up 不动 git，
#            急诊 commit 留史待正式 revert 走常态 lane）
#   config → app_config 写回前值
#   svc    → SG compose up -d <svc> 拉起
#
# 测试缝（全注入）：O_BG_PSQL/O_BG_DSN/O_BG_NOW_EPOCH/O_BG_GIT 走
#   breakglass_lib；O_BG_PUSH（缺省 scripts/git_push.sh）、
#   O_BG_SSH（缺省 ssh）、O_BG_SG（缺省 root@192.229.85.35）、
#   O_BG_VERIFY_CMD（缺省 nohup breakglass_verify.sh）、
#   O_BG_REPO（缺省 git rev-parse --show-toplevel）。
set -uo pipefail
cd "$(git rev-parse --show-toplevel 2>/dev/null)" || exit 1
# shellcheck source=breakglass_lib.sh
. "$(dirname "$0")/breakglass_lib.sh"

PUSH="${O_BG_PUSH:-bash scripts/git_push.sh}"
SSH="${O_BG_SSH:-ssh}"
SG="${O_BG_SG:-${O_SG_HOST:-root@192.229.85.35}}"
VERIFY="${O_BG_VERIFY_CMD:-}"
REPO="${O_BG_REPO:-$(pwd)}"

say() { echo "[breakglass] $*"; }
die() { say "拒：$*" >&2; exit 1; }

# bg_write_row <seat> <event> <note> ——破门族行直写（库内函件不收
# 非升件 event；INSERT 败=die——授权面写不进=不动手 fail-closed）
bg_write_row() {
	local seat="$1" ev="$2" n; n=$(bg_sqlq "$3")
	[ -n "$BG_DSN" ] || die "无DSN——破门族行无处落账，拒动手"
	"$BG_PSQL" "$BG_DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('$seat','$ev','','$n')" >/dev/null 2>&1 \
		|| die "ops_event 写败（$ev）——授权面不可落账 fail-closed"
}
# bg_find_door <靶spec> <gate> → stdout=破门id（bg_gate_exempt 同径）
bg_find_door() { bg_gate_exempt "$2" "$1"; }

# bg_pre_state_sha → 破门前 master sha（回滚锚——origin/master 实读）
bg_pre_state_sha() {
	"$BG_GIT" -C "$REPO" rev-parse origin/master 2>/dev/null
}
# bg_pre_state_cfg <key> → app_config 现值（空=键缺席如实空）
bg_pre_state_cfg() {
	bg_q "SELECT COALESCE(value #>> '{}','') FROM app_config WHERE key='$(bg_sqlq "$1" | sed "s/'/''/g")'" | head -1
}
# bg_pre_state_svc <name> → SG compose 服务在跑态（running/exited/未知）
bg_pre_state_svc() {
	"$SSH" "$SG" "docker inspect ${1}-1 --format '{{.State.Status}}' 2>/dev/null || docker ps -a --filter name=^/${1} --format '{{.Status}}' | head -1" 2>/dev/null | head -1
}

# ── 回滚包落账+执行 ──
bg_emit_pack() { # $1=破门id $2=kind(sha|config|svc) $3=target $4=prestate $5=rollback-cmd-hint
	bg_write_row '待审席' '急诊回滚包' \
		"破门#$1 回滚包 kind=$2 靶=$3 前态=$4——回滚径=$5（追补不过/手动 bg rollback 同件执行；急诊 commit 留史待正式 revert 走常态 lane）"
}
bg_do_rollback() { # $1=破门id → 找回滚包行执行回滚+落「急诊回滚」行
	local oid="$1" pack pre kind tgt cmd out
	pack=$(bg_q "SELECT note FROM ops_event WHERE event='急诊回滚包'
		AND note ~ '破门#${oid}([^0-9]|\$)' ORDER BY id DESC LIMIT 1")
	[ -n "$pack" ] || { say "破门#$oid 无回滚包行——拒回滚（破门同时生成回滚件是硬契约）"; return 1; }
	kind=$(bg_field "$pack" kind); tgt=$(bg_field "$pack" 靶)
	pre=$(bg_field "$pack" 前态)
	case "$kind" in
		sha)
			# 前态=破门前 origin/master sha——SG 重跑其镜像 tag
			local pre12="${pre:0:12}"
			[ -n "$pre" ] || { say "回滚包前态空——拒"; return 1; }
			out=$("$SSH" "$SG" "cd /opt/o && O_CORE_IMAGE=o-core:$pre12 docker compose -f docker-compose.yml -f docker-compose.sg.yml up -d o-core" 2>&1) || {
				bg_write_row '探测席' '急诊回滚' "破门#$oid 回滚执行败 kind=sha pre=$pre 尾=${out: -200}——人工接管"
				return 1; }
			;;
		config)
			# 前态=config:<key>=<oldval>——写回旧值（键缺席前态=<ABSENT>→DELETE）
			local ck="${tgt#config:}"
			if [ "$pre" = "<ABSENT>" ]; then
				bg_q "DELETE FROM app_config WHERE key='$ck'" >/dev/null
			else
				local pv; pv=$(printf '%s' "$pre" | sed "s/'/''/g")
				bg_q "INSERT INTO app_config(key,value) VALUES('$ck','\"$pv\"'::jsonb)
					ON CONFLICT (key) DO UPDATE SET value='\"$pv\"'::jsonb" >/dev/null
			fi
			;;
		svc)
			out=$("$SSH" "$SG" "cd /opt/o && docker compose -f docker-compose.yml -f docker-compose.sg.yml up -d ${tgt#svc:}" 2>&1) || {
				bg_write_row '探测席' '急诊回滚' "破门#$oid 回滚执行败 kind=svc tgt=$tgt 尾=${out: -200}——人工接管"
				return 1; }
			;;
		*) say "回滚包 kind=$kind 词表外——拒"; return 1;;
	esac
	bg_write_row '探测席' '急诊回滚' "破门#$oid 回滚执行 kind=$kind 靶=$tgt 前态=$pre——回滚到破门前态完成（追补不过径/手动径同件）"
	say "回滚执行完 破门#$oid kind=$kind"
	return 0
}

# bg_kick_verify <破门id> ——追验唤起（sha 径 check_all 优先排他；
# config/svc 径=复审席追验，无 check_all 对象——verify 件自判）
bg_kick_verify() {
	local oid="$1"
	if [ -n "$VERIFY" ]; then
		"$VERIFY" "$oid" >/dev/null 2>&1 &
		return 0
	fi
	local vf="$(dirname "$0")/breakglass_verify.sh"
	[ -f "$vf" ] || { say "verify 件缺席 $vf——追验未排（watchdog 下拍补唤）"; return 0; }
	nohup bash "$vf" "$oid" >/dev/null 2>&1 &
	return 0
}

cmd_sha() { # $1=sha
	local sha="$1" did pre
	[ -n "$sha" ] || die "sha 空"
	"$BG_GIT" -C "$REPO" rev-parse --verify -q "$sha^{commit}" >/dev/null 2>&1 \
		|| die "sha=$sha 本地不可解——急诊件须先在仓"
	bg_find_door "sha:$sha" '直推' >/dev/null \
		|| die "无有效破门授权 直推×sha:$sha"
	bg_find_door "sha:$sha" '戳' >/dev/null \
		|| die "破门绕=缺'戳'——pre-push 绿戳闸豁免未声明，直推必被形闸拒"
	# 取最新有效破门 id（双 token 可能分属不同行——取直推行）
	did=$(bg_find_door "sha:$sha" '直推')
	pre=$(bg_pre_state_sha); [ -n "$pre" ] || die "origin/master 不可解——前态无锚拒动手"
	bg_emit_pack "$did" sha "sha:$sha" "$pre" \
		"ssh $SG 'cd /opt/o && O_CORE_IMAGE=o-core:${pre:0:12} docker compose -f docker-compose.yml -f docker-compose.sg.yml up -d o-core'"
	# 出处闸同 deploy_image 语义——脏树/未上岸拒（急诊不豁常态红线，
	# O_DEPLOY_ALLOW_UNPUSHED 只豁「不在 origin/master」不豁脏树）
	[ -z "$("$BG_GIT" -C "$REPO" status --porcelain 2>/dev/null)" ] \
		|| die "部署树脏——急诊直推不豁常态红线，先清树"
	# O-83535 bash-c吞参根修：bash -c 的串后首参=$0 次参=$1——旧形
	# 「bash -c "$PUSH" origin "$sha:master"」把 remote/refspec 吞成
	# $0/$1，git_push.sh 实收零参=缺省 origin HEAD:master——急诊直推
	# 推的是 HEAD 非授权 sha（门放行的靶与实推对象脱钩=授权语义破）。
	# 修=命令串尾挂 "$@"、_ 占 $0——remote/refspec 经位置参原样透传，
	# PUSH 值（空格分词命令行）与桩路径（单词）双形态兼容。
	( cd "$REPO" && bash -c "$PUSH \"\$@\"" _ origin "$sha:master" ) || die "git_push 败——回滚包已在案"
	bg_write_row '待审席' '急诊执行' "破门#$did 直推 sha=$sha→master 前态=$pre——check_all/复审/落账追补义务挂破门截时限；回滚包在案"
	bg_kick_verify "$did"
	say "直推落成 sha=${sha:0:12} master——追验已唤"
}
cmd_config() { # $1=key $2=value
	local key="$1" val="$2" did pre
	[ -n "$key" ] && [ -n "$val" ] || die "config 用法: <key> <value>"
	bg_find_door "config:$key" '直改' >/dev/null \
		|| die "无有效破门授权 直改×config:$key"
	did=$(bg_find_door "config:$key" '直改')
	pre=$(bg_pre_state_cfg "$key"); [ -n "$pre" ] || pre="<ABSENT>"
	bg_emit_pack "$did" config "config:$key" "$pre" \
		"app_config key=$key 写回前值（<ABSENT>=DELETE 行）"
	local pv; pv=$(printf '%s' "$val" | sed "s/'/''/g")
	bg_q "INSERT INTO app_config(key,value) VALUES('$key','\"$pv\"'::jsonb)
		ON CONFLICT (key) DO UPDATE SET value='\"$pv\"'::jsonb" >/dev/null \
		|| die "app_config 写败"
	bg_write_row '待审席' '急诊执行' "破门#$did 直改 config:$key 前值=$pre→新值=$val——复审追验义务挂破门截时限；回滚包在案"
	bg_kick_verify "$did"
	say "配置直改落成 $key——追验已唤"
}
cmd_svc() { # $1=name
	local svc="$1" did pre
	[ -n "$svc" ] || die "svc 空"
	case "$svc" in ''|*[!A-Za-z0-9_-]*) die "svc 名非法 $svc";; esac
	bg_find_door "svc:$svc" '直停' >/dev/null \
		|| die "无有效破门授权 直停×svc:$svc"
	did=$(bg_find_door "svc:$svc" '直停')
	pre=$(bg_pre_state_svc "$svc"); [ -n "$pre" ] || pre="unknown"
	bg_emit_pack "$did" svc "svc:$svc" "$pre" \
		"ssh $SG 'cd /opt/o && docker compose -f docker-compose.yml -f docker-compose.sg.yml up -d $svc'"
	"$SSH" "$SG" "cd /opt/o && docker compose -f docker-compose.yml -f docker-compose.sg.yml stop $svc" >/dev/null 2>&1 \
		|| die "SG 停件败——回滚包已在案"
	bg_write_row '待审席' '急诊执行' "破门#$did 直停 svc:$svc 前态=$pre→stopped——复审追验义务挂破门截时限；回滚包在案"
	bg_kick_verify "$did"
	say "钱径停件落成 $svc——追验已唤"
}

case "${1:-}" in
	sha)      cmd_sha "${2:-}";;
	config)   cmd_config "${2:-}" "${3:-}";;
	svc)      cmd_svc "${2:-}";;
	rollback) bg_do_rollback "${2:-}" || exit 1;;
	*) echo "用法: breakglass_push.sh sha <sha>|config <key> <value>|svc <name>|rollback <破门id>" >&2; exit 2;;
esac
