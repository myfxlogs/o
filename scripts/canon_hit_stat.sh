#!/usr/bin/env bash
# canon_hit_stat.sh —— canon 消费闸周级统计本体（O-70790③，
# o-canonhit.timer 驱；宿点 dev(models)——/opt/o 部署树+ssh sg 账通道）
#
# 观测先行不硬闸：只记不拦。产出三件——
#   ①量表行 seat='canonstat' ticket='canon_hit'（kv 摘要恒落）
#   ②零命中全量清单 JSON 落 $CANON_HIT_SHARE_DIR/canon_hit_zero.json
#   ③零命中数环比上期升件（ops_esc canon/hit_zero——首跑=基线升件；
#     持平/下降不重复吵，清单新鲜度由周级量表行承载）
#
# 命中三径（全事实零推断）：
#   应用/否决/参考=ops_event event='canon消费' 回执 note 四键解析
#   （canon_receipt.sh 同构 canon|scene|verdict|ctx）
#   引用=git log 30d 提交体 canon id 词边界命中（隐式消费实证）
# 零命中=三径合计=0；first_seen<7d 新条 grace=1 仍列清单但不计
# 「应出清」headline（新条未满暴露期——判据窗与统计窗解耦注记）。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WINDOW_D="${CANON_HIT_WINDOW_D:-30}"
GRACE_D=7
SHARE_DIR="${CANON_HIT_SHARE_DIR:-/opt/o-research/share}"
PSQL="${CANON_HIT_PSQL:-ssh sg docker exec -i o-postgres psql -U o -d o -qAt -v ON_ERROR_STOP=1}"
[[ "$WINDOW_D" =~ ^[0-9]+$ ]] || { echo "CANON_HIT_WINDOW_D 非整数: $WINDOW_D" >&2; exit 2; }

# shellcheck source=canon_lib.sh
. "$ROOT/scripts/canon_lib.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

# ── ① canon 全集（id|first_seen|scenes 三列）────────────────────
: > "$WORK/entries.tsv"
for d in "docs/工程经验库/条目" "docs/经济经验库/条目"; do
	canon_entries "$ROOT" "$d" | while IFS='|' read -r _p id _k _s scenes fs _sum; do
		[ -n "$id" ] && printf '%s\t%s\t%s\n' "$id" "$fs" "$scenes"
	done >> "$WORK/entries.tsv"
done
entries_n=$(wc -l < "$WORK/entries.tsv" | tr -d ' ')

# ── ② 显式回执（窗内 canon消费 行）─────────────────────────────
# 查询败=receipts_ok=0——回执面缺=命中数系统性低估→zero_hit 虚高，
# 量表行载旗标+升件闸抑制（宁可少报不可虚报——第零条）。
receipts_ok=1
if ! $PSQL 2>/dev/null > "$WORK/receipts.txt" <<SQL
SELECT note FROM ops_event
WHERE event='canon消费' AND ts > now() - interval '${WINDOW_D} days';
SQL
then
	receipts_ok=0
fi

# per-id 计数：apply/veto/ref 三桶 + scene 级否决（canon_id='-'）另计
declare -A APPLY=() VETO=() REF=()
scene_veto_n=0; receipts_n=0
while IFS= read -r line; do
	[ -n "$line" ] || continue
	receipts_n=$((receipts_n + 1))
	kv_canon=""; kv_verdict=""
	IFS='|' read -ra F <<< "$line"
	for f in "${F[@]}"; do
		case "$f" in
		canon=*)   kv_canon="${f#canon=}" ;;
		verdict=*) kv_verdict="${f#verdict=}" ;;
		esac
	done
	[ -n "$kv_canon" ] && [ -n "$kv_verdict" ] || continue
	if [ "$kv_canon" = "-" ]; then
		[ "$kv_verdict" = "否决" ] && scene_veto_n=$((scene_veto_n + 1))
		continue
	fi
	case "$kv_verdict" in
	应用) APPLY[$kv_canon]=$(( ${APPLY[$kv_canon]:-0} + 1 )) ;;
	否决) VETO[$kv_canon]=$(( ${VETO[$kv_canon]:-0} + 1 )) ;;
	参考) REF[$kv_canon]=$(( ${REF[$kv_canon]:-0} + 1 )) ;;
	esac
done < "$WORK/receipts.txt"

# ── ③ 隐式引用：git log 窗内提交体 canon id 词边界命中 ──────────
# id 词表=严格 kebab（^[a-z0-9][a-z0-9-]*$）才入 PCRE 交替——
# 非 kebab id 仍走显式回执径，隐式面不硬猜。
awk -F'\t' '$1 ~ /^[a-z0-9][a-z0-9-]*$/ {print $1}' "$WORK/entries.tsv" \
	| sort -u > "$WORK/ids.txt"
ids_n=$(wc -l < "$WORK/ids.txt" | tr -d ' ')
# 读败面自报不吞：git 败/grep rc>1（2+=真错，1=零命中正常）→
# implicit_ok=0 载入量表行+抑升件闸（命中面不全零命中虚高禁吵）。
implicit_ok=1
if [ "$ids_n" -gt 0 ]; then
	git -C "$ROOT" log --since="${WINDOW_D} days ago" --format=%B \
		> "$WORK/log.txt" 2>/dev/null || implicit_ok=0
	if [ "$implicit_ok" -eq 1 ]; then
		pat="$(paste -sd'|' "$WORK/ids.txt")"
		grc=0
		grep -oP "(?<![A-Za-z0-9_-])(${pat})(?![A-Za-z0-9_-])" "$WORK/log.txt" \
			> "$WORK/implicit_raw.txt" 2>/dev/null || grc=$?
		[ "$grc" -gt 1 ] && implicit_ok=0
		sort "$WORK/implicit_raw.txt" | uniq -c > "$WORK/implicit.txt"
	else
		: > "$WORK/implicit.txt"
	fi
else
	: > "$WORK/implicit.txt"
fi
implicit_ids=$(wc -l < "$WORK/implicit.txt" | tr -d ' ')
declare -A IMP=()
while read -r cnt iid; do
	[ -n "${iid:-}" ] && IMP[$iid]=$cnt
done < "$WORK/implicit.txt"

# ── ④ 聚合+零命中清单 ──────────────────────────────────────────
# 覆盖四字段（O-99396）：scenes 空=无场景键→显式消费面结构性不可达，
# 与「有 scenes 但零消费」分列——量表须能区分两类零命中，升件只按
# zero_with_scenes 环比（sceneless 噪声不驱动升件虚报）。
now_ts=$(date +%s)
: > "$WORK/zero.jsonl"
zero_n=0; zero_exposed=0; zero_new=0; top_n=0
with_scenes_n=0; sceneless_n=0; zero_ws_n=0; zero_sl_n=0
top_zero=""
while IFS=$'\t' read -r id fs scenes; do
	[ -n "$id" ] || continue
	if [ -n "$scenes" ]; then with_scenes_n=$((with_scenes_n + 1)); else sceneless_n=$((sceneless_n + 1)); fi
	hits=$(( ${APPLY[$id]:-0} + ${VETO[$id]:-0} + ${REF[$id]:-0} + ${IMP[$id]:-0} ))
	if [ "$hits" -eq 0 ]; then
		age_d=-1; grace=0
		if [[ "$fs" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2} ]]; then
			fs_ts=$(date -d "$fs" +%s 2>/dev/null || echo "$now_ts")
			age_d=$(( (now_ts - fs_ts) / 86400 ))
			[ "$age_d" -lt "$GRACE_D" ] && grace=1
		fi
		zero_n=$((zero_n + 1))
		if [ -n "$scenes" ]; then zero_ws_n=$((zero_ws_n + 1)); else zero_sl_n=$((zero_sl_n + 1)); fi
		if [ "$grace" -eq 1 ]; then zero_new=$((zero_new + 1)); else zero_exposed=$((zero_exposed + 1)); fi
		# JSON 串字段消毒（引号/反斜杠剥除——canon_lib 键形已控，双保险）
		js_id="${id//[\"\\]/}"; js_fs="${fs//[\"\\]/}"; js_sc="${scenes//[\"\\]/}"
		printf '{"id":"%s","first_seen":"%s","age_d":%s,"grace":%s,"scenes":"%s"}\n' \
			"$js_id" "$js_fs" "$age_d" "$grace" "$js_sc" >> "$WORK/zero.jsonl"
		if [ "$top_n" -lt 20 ]; then
			top_zero="${top_zero:+$top_zero,}$id"; top_n=$((top_n + 1))
		fi
	fi
done < "$WORK/entries.tsv"

mkdir -p "$SHARE_DIR"
zero_file="$SHARE_DIR/canon_hit_zero.json"
{
	printf '{"window_d":%s,"generated_at":"%s","zero_hit":%s,"entries_with_scenes":%s,"sceneless":%s,"zero_with_scenes":%s,"zero_sceneless":%s,"entries":[\n' \
		"$WINDOW_D" "$(date -u +%FT%TZ)" "$zero_n" "$with_scenes_n" "$sceneless_n" "$zero_ws_n" "$zero_sl_n"
	first=1
	while IFS= read -r row; do
		[ -n "$row" ] || continue
		[ "$first" -eq 0 ] && printf ',\n'
		printf '  %s' "$row"
		first=0
	done < "$WORK/zero.jsonl"
	printf '\n],"note":"scenes=条目场景键csv；grace=1=first_seen<%dd新条宽限"}\n' "$GRACE_D"
} > "$zero_file"

# ── ⑤ 环比基线先取（须在本拍量表行落账前——否则自读自比恒等；
#    读败=prev_ok=0 载旗标，升件闸同抑——无基线不称「环比升」。
#    O-99396：比对键切 zero_with_scenes——sceneless 条目结构性不可
#    显式消费，其零命中是覆盖缺口非消费失职，混入环比=噪声虚报；
#    上期量表行无该字段（旧格式）=基线不可判→prev_ok=0 抑一拍自愈）──
prev_ok=1
$PSQL 2>/dev/null > "$WORK/prev.txt" <<'SQL' || prev_ok=0
SELECT substring(note from 'zero_with_scenes=([0-9]+)')
FROM ops_event WHERE event='量表' AND ticket='canon_hit'
ORDER BY id DESC LIMIT 1;
SQL
prev_zw="$(cat "$WORK/prev.txt")"
if [[ "$prev_zw" =~ ^[0-9]+$ ]]; then prev_zw=$((10#$prev_zw)); else prev_zw=0; prev_ok=0; fi

# ── ⑥ 量表行恒落（kv 摘要）────────────────────────────────────
note="window_d=${WINDOW_D} entries=${entries_n} entries_with_scenes=${with_scenes_n} sceneless=${sceneless_n} receipts_ok=${receipts_ok} receipts=${receipts_n} implicit_ok=${implicit_ok} implicit_ids=${implicit_ids} prev_ok=${prev_ok} scene_veto=${scene_veto_n} zero_hit=${zero_n} zero_with_scenes=${zero_ws_n} zero_sceneless=${zero_sl_n} zero_exposed=${zero_exposed} zero_new=${zero_new} top_zero=[${top_zero}] list=${zero_file}"
sql_note="${note//\'/\'\'}"
$PSQL 2>/dev/null <<SQL
INSERT INTO ops_event(seat,event,ticket,note)
VALUES('canonstat','量表','canon_hit','${sql_note}');
SQL

# ── ⑦ 环比升件（zero_with_scenes 较上期升=可消费条目零命中新增，
#    才吵——sceneless 覆盖缺口不入比；三读面任一败=命中数不可信
#    不升——虚高零命中禁吵；升件写败=esc_state=fail 载尾行自报
#    不炸本体——量表已落）──────────────────────────────────────
esc_state=skip
if [ "$receipts_ok" -eq 1 ] && [ "$prev_ok" -eq 1 ] && [ "$implicit_ok" -eq 1 ] \
	&& [ "$zero_ws_n" -gt "$prev_zw" ]; then
	esc_state=sent
	$PSQL 2>/dev/null <<SQL || esc_state=fail
SELECT ops_esc('canonstat','canon_hit','canon','hit_zero','canon_hit_zero:',
 '可消费零命中环比升='||'${zero_ws_n}'||'（上期='||'${prev_zw}'||' zero_hit='||'${zero_n}'||' sceneless='||'${sceneless_n}'||' exposed='||'${zero_exposed}'||' new='||'${zero_new}'||'）清单='||'${zero_file}');
SQL
fi

echo "canon_hit_stat: entries=${entries_n} with_scenes=${with_scenes_n} sceneless=${sceneless_n} receipts=${receipts_n} implicit=${implicit_ids} zero=${zero_n}(with_scenes=${zero_ws_n} sceneless=${zero_sl_n} exposed=${zero_exposed} new=${zero_new}) prev_zw=${prev_zw} esc=${esc_state} list=${zero_file}"
