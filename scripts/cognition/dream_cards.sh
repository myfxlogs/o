#!/usr/bin/env bash
# dream_cards.sh —— dream_card 校验落账器（O-60770/canonical §1/§2
# 「每条 state 断言必携≥1 provenance 指针回指 episodic 行，无指针断言=
# 废行不录」机读闸）。巩固会话产物 dream_cards.txt 逐行校验→合格行落
# ops_event 量表 dream_card；终场落 dream_run 账行（wm=覆盖水印——
# dream.sh 触发器下轮起点；零卡场也落账行防水印滞留重唤）。
# 用法: dream_cards.sh <cards_file>
#   env: REPORT_ENV_FILE（FIN_PG_DSN）/DREAM_WM=<覆盖 max id>/
#        DREAM_UNIT=<unit 名——dream_run 账行载>
# 校验面（fail-closed 逐行，废行进 dropped 计数不拦他行）：
#   字段契=scope 非空/rev 正整数/sup=#id∨-/asof 非空/hz=\d+[hd]|inf/
#   st 非空/ev=#id(,…)*≥1 指针/conf∈{hi,mid,lo}；
#   ev id 全须真实存在于 ops_event（幻影指针=废行——回指不存在行
#   比无指针更毒：伪造溯源）；
#   v= 由校验器重算（md5 内容纹[0:10]）——巩固器写 v=- 占位即可，
#   fp 同纹卡已存在=跳（幂等）。
#   rev/sup 语义续链归巩固器（快照底本在输入面）——校验器只管形。
# 读败向：DSN/查询败=全废+不记账行（幻觉落地风险高于丢一场——
#   账行写败亦不进水印，下轮同料重馈）。
set -u
FILE=${1:?usage: dream_cards.sh <cards-file>}
SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
[ -n "$DSN" ] || { echo "[dream-cards] FIN_PG_DSN 读不出——全废不落" >&2; exit 1; }
[ -f "$FILE" ] || FILE=/dev/null # 巩固器零产出=零卡场（dream_run 照落）

UNIT=${DREAM_UNIT:-manual}; WM=${DREAM_WM:-0}
WRITTEN=0; DROPPED=0

kv() { # $1=行 $2=键 → 值（行=空格分 k=v 契约——st 下划线连写在案）
	printf '%s\n' "$1" | grep -oE "(^| )$2=[^ ]*" | head -1 | sed "s/.*$2=//"
}

while IFS= read -r line; do
	case "$line" in ''|'#'*) continue;; esac
	scope=$(kv "$line" scope); rev=$(kv "$line" rev); sup=$(kv "$line" sup)
	asof=$(kv "$line" asof); hz=$(kv "$line" hz); st=$(kv "$line" st)
	ev=$(kv "$line" ev); conf=$(kv "$line" conf); src=$(kv "$line" src)
	[ -n "$src" ] || src=llm
	# 形闸：字段全在+型对（任一缺=废行——半卡比无卡毒）
	bad=0
	[ -z "$scope" ] && bad=1
	[[ "$rev" =~ ^[0-9]+$ ]] && [ "$rev" -ge 1 ] || bad=1
	[[ "$sup" =~ ^(#[0-9]+|-)$ ]] || bad=1
	[ -z "$asof" ] && bad=1
	[[ "$hz" =~ ^([0-9]+[hd]|inf)$ ]] || bad=1
	[ -z "$st" ] && bad=1
	[[ "$ev" =~ ^#[0-9]+(,#[0-9]+)*$ ]] || bad=1
	case "$conf" in hi|mid|lo) ;; *) bad=1;; esac
	if [ "$bad" = 1 ]; then DROPPED=$((DROPPED+1)); continue; fi
	# 指针实证闸：ev 全 id 须真实存在 ops_event（幻影指针=废行）
	ids_csv=$(printf '%s' "$ev" | tr -d '#')
	exist=$(psql "$DSN" -qAt -c "SELECT count(*) FROM ops_event WHERE id IN ($ids_csv)" 2>/dev/null)
	need=$(printf '%s' "$ids_csv" | tr ',' '\n' | grep -c .)
	if ! [[ "$exist" =~ ^[0-9]+$ ]] || [ "$exist" -lt "$need" ]; then
		DROPPED=$((DROPPED+1)); continue
	fi
	# fp 重算+幂等（同纹卡已存在=跳）
	fp=$(printf '%s' "$src|$scope|$rev|$st|$ev|$conf" | md5sum | cut -c1-10)
	note="v=$fp scope=$scope rev=$rev sup=$sup asof=$asof hz=$hz src=$src | st=$st ev=$ev | conf=$conf"
	printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
		SELECT '做梦机','量表','dream_card',:'note'
		WHERE NOT EXISTS (SELECT 1 FROM ops_event
		  WHERE ticket='dream_card' AND note LIKE 'v=$fp %')
		RETURNING id" \
		| psql "$DSN" -qAt -v note="$note" >/dev/null 2>&1 \
		&& WRITTEN=$((WRITTEN+1)) || DROPPED=$((DROPPED+1))
done < "$FILE"

# dream_run 账行——覆盖水印=触发器下轮起点（零卡场也落：料已馈，
#   不可巩固=巩固器/校验器裁面，非料没到过）。
printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
	VALUES('做梦机','量表','dream_run',:'note')" \
	| psql "$DSN" -qAt \
	-v note="unit=$UNIT wm=$WM cards=$WRITTEN dropped=$DROPPED src=llm" \
	>/dev/null 2>&1 || true # tolerate: 账行写败=水印不进，下轮同料重馈（保守向）
echo "[dream-cards] unit=$UNIT cards=$WRITTEN dropped=$DROPPED wm=$WM"
exit 0
