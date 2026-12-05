#!/usr/bin/env bash
# analog_cards.sh —— analog_card 校验落账器（O-60800/canonical
# analog-organ §3/§4「量表/analog_card 帧契启用」——dream_card 同契
# subset：scope/st/ev/conf/hz 五键，rev/sup/asof 不入契——类推断言
# 是机制不变量非版本快照，fp 幂等即修订面）。
# 巩固/裁定会话产物 analog_cards.txt 逐行校验→合格行落 ops_event
# 量表 analog_card；终场落 analog_run 账行（unit=触发面载）。
# 用法: analog_cards.sh <cards_file>
#   env: REPORT_ENV_FILE（FIN_PG_DSN）/ANALOG_UNIT=<unit 名>
# 行契=空格分 k=v（值禁空格——st 机制文用下划线连写同 dream 卡契）：
#   scope=mech#<slug>  st=<机制不变量+适用域集>  ev=<dom>:<ptr>(,…)*
#   conf=hi|mid|lo  hz=\d+[hd]|inf  [src=<产出面>]
#   ptr=#<ops_event_id>∨kb:<条目id>（KB 正本指针——canonical §3
#   「各回指 ops_event/KB 正本」双形态）；dom=域轴标签
#   [a-zA-Z0-9_-]+（cls/ven/fn 轴词或条目域词 kebab——声明该指针所证域）。
# 校验面（fail-closed 逐行，废行进 dropped 计数不拦他行）：
#   ①scope=mech#<slug> 且 slug 在册——登记册=eng 库 frontmatter mech:
#     键直扫（recall.sh stage-2 同源；索引.md mech 列同再生物）。自造
#     slug=废行（§3 slug 登记册闸——LLM/会话不得自造 slug 入册）；
#   ②ev ≥2 项且 ≥2 不同 dom——「≥2 域各 ≥1 指针，域内不并凑」机读钉死；
#   ③每指针实证：#id→ops_event 存在；kb:id→条目正本在库（幻影指针=
#     废行——回指不存在行比无指针更毒：伪造溯源）；
#   ④conf/hz 型对；⑤fp=md5(src|scope|st|ev|conf|hz)[0:10] 幂等——
#     同纹卡已存在=跳。
# 读败向：DSN 读不出=全废不落（幻觉落地风险高于丢一场——账行写败
#   亦不阻，analog_run 照落防产出面滞留）。
set -u
FILE=${1:?usage: analog_cards.sh <cards-file>}
SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
REPO=$(cd -- "$SCRIPT_DIR/../.." && pwd)
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
[ -n "$DSN" ] || { echo "[analog-cards] FIN_PG_DSN 读不出——全废不落" >&2; exit 1; }
[ -f "$FILE" ] || FILE=/dev/null # 产出面零产出=零卡场（analog_run 照落）

UNIT=${ANALOG_UNIT:-manual}
WRITTEN=0; DROPPED=0; SKIPPED=0

ENG_DIR="$REPO/docs/工程经验库/条目"
ECON_DIR="$REPO/docs/经济经验库/条目"

# slug 登记册=eng 库 mech: 键直扫（recall.sh stage-2 同源 awk 契）
SLUGS=""
if [ -d "$ENG_DIR" ]; then
	SLUGS=$(awk '
		FNR==1 { c=0 }
		$0=="---" { c++; next }
		c==1 && $0 ~ /^mech:[ \t]*\[/ {
			line=$0
			sub(/^mech:[ \t]*\[[ \t]*/, "", line)
			sub(/\][ \t]*$/, "", line)
			gsub(/[",]/, " ", line)
			n=split(line, a, /[ \t]+/)
			for (i=1; i<=n; i++)
				if (a[i] ~ /^mech#/) print a[i]
		}
	' "$ENG_DIR"/*.md 2>/dev/null | sort -u)
fi

kv() { # $1=行 $2=键 → 值（行=空格分 k=v 契约——st 下划线连写在案）
	printf '%s\n' "$1" | grep -oE "(^| )$2=[^ ]*" | head -1 | sed "s/.*$2=//"
}

ptr_ok() { # $1=dom:ptr 项 → 0=实证在 1=幻影/形坏
	local dom=${1%%:*} ptr=${1#*:}
	[[ "$dom" =~ ^[a-zA-Z0-9_-]+$ ]] || return 1
	case "$ptr" in
		\#*) # ops_event id 实证
			local id=${ptr#\#}
			[[ "$id" =~ ^[0-9]+$ ]] || return 1
			local ex
			ex=$(psql "$DSN" -qAt -c "SELECT count(*) FROM ops_event WHERE id=$id" 2>/dev/null)
			[ "$ex" = "1" ] ;;
		kb:*) # KB 正本实证（eng∨econ 条目面）
			local kid=${ptr#kb:}
			[[ "$kid" =~ ^[a-z0-9-]+$ ]] || return 1
			[ -f "$ENG_DIR/$kid.md" ] || [ -f "$ECON_DIR/$kid.md" ] ;;
		*) return 1 ;;
	esac
}

while IFS= read -r line; do
	case "$line" in ''|'#'*) continue;; esac
	scope=$(kv "$line" scope); st=$(kv "$line" st); ev=$(kv "$line" ev)
	conf=$(kv "$line" conf); hz=$(kv "$line" hz); src=$(kv "$line" src)
	[ -n "$src" ] || src=manual
	# 形闸：字段全在+型对（任一缺=废行——半卡比无卡毒）
	bad=0
	[[ "$scope" =~ ^mech#.+$ ]] || bad=1
	if [ "$bad" = 0 ]; then
		printf '%s\n' "$SLUGS" | grep -qxF "$scope" || bad=1
	fi
	[ -z "$st" ] && bad=1
	# ev=<dom>:<ptr>(,…)*——≥2 项且 dom 集 ≥2（域内不并凑机读钉死）
	ndom=0
	if [ "$bad" = 0 ]; then
		IFS=',' read -ra _evs <<<"$ev"
		[ "${#_evs[@]}" -ge 2 ] || bad=1
	fi
	if [ "$bad" = 0 ]; then
		for _it in "${_evs[@]}"; do
			ptr_ok "$_it" || { bad=1; break; }
		done
		ndom=$(printf '%s\n' "${_evs[@]}" | sed 's/:.*//' | sort -u | grep -c .)
		[ "$ndom" -ge 2 ] || bad=1
	fi
	case "$conf" in hi|mid|lo) ;; *) bad=1;; esac
	[[ "$hz" =~ ^([0-9]+[hd]|inf)$ ]] || bad=1
	if [ "$bad" = 1 ]; then DROPPED=$((DROPPED+1)); continue; fi
	# fp 重算+幂等（同纹卡已存在=跳）
	fp=$(printf '%s' "$src|$scope|$st|$ev|$conf|$hz" | md5sum | cut -c1-10)
	note="v=$fp scope=$scope st=$st ev=$ev | conf=$conf hz=$hz src=$src"
	rid=$(printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
		SELECT '举一反三机','量表','analog_card',:'note'
		WHERE NOT EXISTS (SELECT 1 FROM ops_event
		  WHERE ticket='analog_card' AND note LIKE 'v=$fp %')
		RETURNING id" \
		| psql "$DSN" -qAt -v note="$note" 2>/dev/null)
	rc=$?
	# RETURNING 有行=新落；空=同纹已在册（幂等跳——非废非写）；
	#   psql 败=落账败计 dropped（写径缺口≠幂等跳）
	if [ "$rc" -ne 0 ]; then DROPPED=$((DROPPED+1))
	elif [ -n "$rid" ]; then WRITTEN=$((WRITTEN+1)); else SKIPPED=$((SKIPPED+1)); fi
done < "$FILE"

# analog_run 账行——产出面覆盖记账（零卡场也落：料已馈，
#   不可巩固=产出面/校验器裁面，非料没到过）。
printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
	VALUES('举一反三机','量表','analog_run',:'note')" \
	| psql "$DSN" -qAt \
	-v note="unit=$UNIT cards=$WRITTEN skipped=$SKIPPED dropped=$DROPPED src=canon-seed" \
	>/dev/null 2>&1 || true # tolerate: 账行写败=产出面下轮重馈（保守向）
echo "[analog-cards] unit=$UNIT cards=$WRITTEN skipped=$SKIPPED dropped=$DROPPED"
exit 0
