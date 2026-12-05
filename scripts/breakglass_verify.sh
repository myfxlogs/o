#!/usr/bin/env bash
# breakglass_verify.sh —— O-69090 急诊追验件（spec②③：check_all/复审/
# 落账一件不豁免全部事后追补；追补不过=自动回滚到破门前态）。
#
# 用法：breakglass_verify.sh <破门id|all>
#   由 breakglass_push.sh 动作落成即唤 + deploy_watch bg_watchdog 补唤
#   （ACTIVE 破门无新鲜追验启动行=下拍再唤——自愈径）。
#
# 流程（码面 sha 靶）：
#   ① flock 单实例（/tmp/o-breakglass-verify.lock——多破门串行验，
#     急诊罕件串行无代价）；落「急诊验证 启动」行=在飞凭据。
#   ② 独立 worktree 钉破门靶 sha → bootstrap → check_all（戳落公共
#     gitdir——绿则该 sha 回常态要件面：land_queue/pre-push 自复）。
#   ③ check_all 绿 → 落「急诊验证→绿」行，门仍 ACTIVE 等独立席
#     「急诊追验」裁决行关闭（复审独立强制在 bg_row_state 闸内）。
#   ④ check_all 红 → bg_do_rollback 自动回滚破门前态 + 落「急诊验证→
#     红·已回滚」——追补不过=自动回滚 spec②钉死件。
#   非码面靶（config/svc）：无 check_all 对象——落「急诊验证→非码面」
#   行，追验=独立席核前态快照+处置裁决（回滚包在案随时可执）。
#
# 测试缝：O_BG_PSQL/O_BG_DSN/O_BG_NOW_EPOCH/O_BG_GIT（lib 同件）+
#   O_BG_WT（worktree 根，缺省 /tmp）+ O_BG_CHECK_ALL（缺省
#   bash scripts/check_all.sh）+ O_BG_BOOTSTRAP + O_BG_VERIFY_LOCK。
set -uo pipefail
cd "$(git rev-parse --show-toplevel 2>/dev/null)" || exit 1
# shellcheck source=breakglass_lib.sh
. "$(dirname "$0")/breakglass_lib.sh"

VLOCK="${O_BG_VERIFY_LOCK:-/tmp/o-breakglass-verify.lock}"
WTBASE="${O_BG_WT:-/tmp}"
CHECK_ALL="${O_BG_CHECK_ALL:-bash scripts/check_all.sh}"
BOOTSTRAP="${O_BG_BOOTSTRAP:-bash scripts/bootstrap_worktree.sh}"

say() { echo "[breakglass_verify] $*"; }
exec 8>"$VLOCK"
flock -n 8 || { say "他实例在途——让位"; exit 0; }

# bg_verify_row <破门id> <verdict-note> ——急诊验证族行（seat=探测席）
bg_verify_row() {
	[ -n "$BG_DSN" ] || return 0
	local n; n=$(bg_sqlq "破门#$1 $2")
	"$BG_PSQL" "$BG_DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','急诊验证','','$n')" >/dev/null 2>&1 || true # tolerate: 验证行写败=下拍 watchdog 重唤补记
}
# bg_door_note <id> → 破门 note 原文
bg_door_note() {
	bg_q "SELECT note FROM ops_event WHERE id=$1 AND event='急诊破门'" | head -1
}
# bg_verify_one <破门id> → 单门追验
doors="${1:-all}"
if [ "$doors" = "all" ] || [ "$doors" = "open" ]; then
	bg_open_doors | while IFS='|' read -r oid otgt odl st; do
		[ "$st" = "ACTIVE" ] && printf '%s\n' "$oid"
	done > /tmp/.bgv-$$.lst
	doors=$(cat /tmp/.bgv-$$.lst); rm -f /tmp/.bgv-$$.lst
fi
[ -n "$doors" ] || { say "无待追验破门"; exit 0; }

for oid in $doors; do
	note=$(bg_door_note "$oid")
	[ -n "$note" ] || { say "破门#$oid 行不可解——跳"; continue; }
	tgt=$(bg_field "$note" 靶); dl=$(bg_field "$note" 截)
	case "$tgt" in
		sha:*) ;;
		*)
			bg_verify_row "$oid" "验中→非码面靶($tgt)——check_all不适用；前态快照在案可回滚，待独立席急诊追验裁决"
			say "破门#$oid 非码面靶 $tgt——复审追验径"
			continue;;
	esac
	sha="${tgt#sha:}"
	# sha 前缀靶→全 sha 解（rev-parse 前缀唯一解析）
	full=$("$BG_GIT" rev-parse --verify -q "$sha^{commit}" 2>/dev/null) \
		|| { bg_verify_row "$oid" "验中→靶sha=$sha 本地不可解——人工裁决"; continue; }
	bg_verify_row "$oid" "验中→启动 sha=${full:0:12} 截=$dl——check_all 追验排他插入（独立worktree钉靶）"
	say "破门#$oid 追验 sha=${full:0:12}"
	WT="$(mktemp -d "${WTBASE}/o-bgverify-XXXXXX")"
	cleanup_wt() {
		[ -n "$WT" ] && [ -d "$WT/wt" ] && "$BG_GIT" worktree remove --force "$WT/wt" >/dev/null 2>&1
		rm -rf "$WT" 2>/dev/null
	}
	trap cleanup_wt EXIT
	if ! "$BG_GIT" worktree add --detach "$WT/wt" "$full" >/dev/null 2>&1; then
		bg_verify_row "$oid" "验中→worktree建立败 sha=${full:0:12}——人工裁决"
		continue
	fi
	( cd "$WT/wt" && bash -c "$BOOTSTRAP" >/dev/null 2>&1 ) || {
		bg_verify_row "$oid" "验中→bootstrap败 sha=${full:0:12}——人工裁决"; continue; }
	COUT=$( cd "$WT/wt" && bash -c "$CHECK_ALL" 2>&1 ); CRC=$?
	if [ "$CRC" -eq 0 ]; then
		bg_verify_row "$oid" "验中→check_all绿 sha=${full:0:12} 戳在案——门仍开待独立席急诊追验裁决（复审独立强制）"
		say "破门#$oid check_all 绿——待独立席裁决"
	else
		digest=$(printf '%s\n' "$COUT" | grep -m1 -iE 'FAIL|❌|panic|fatal' | head -c 200 || true) # tolerate: 空=无关键行如实
		bg_verify_row "$oid" "验中→check_all红 sha=${full:0:12} 首败=$digest——追补不过自动回滚执行"
		say "破门#$oid check_all 红——自动回滚"
		bash "$(dirname "$0")/breakglass_push.sh" rollback "$oid" || true # tolerate: 回滚败自有急诊回滚败行——不翻 verify rc
	fi
done
say "本轮追验毕"
