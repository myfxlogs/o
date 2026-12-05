#!/usr/bin/env bash
# review_pass.sh —— 复审过行机械落账闸（工单O-69900 件③）：
# 复审落账唯一径——入参票号+支名，脚本自读支尖全sha（不信手抄
# ——69100/69200「复审过(devin-cli独立复审):O-票@短sha」畸形行
# 实证：徒手写行格式即兴发挥没人拦=出生即死），自验独立性
# （seat≠aseat/cseat 否则拒写+明示），按 land_queue review_ok
# 闸正则一字不差落行。徒手 SQL 写复审行=违规（规约已改引本件）。
#
# 用法：
#   REVIEW_SEAT=<落账席> bash scripts/review_pass.sh O-<票号> <支名> '<判词附注>'
#   判词附注=复审三维判词（内部一致/oracle对拍/边界语义）——闸只管
#   形不管质，判词实质归复审席职责；空判词拒写（复审过行非签收条）。
#
# 独立性判据=land_queue review_ok 同源两查（谓词逐字镜像不另造口径）：
#   aseat=完工回执族首行席（支名∨尖前9 关联，取行序 id ASC）；
#   cseat=同票最新施工收口行席（O-68300 件B）。
#   REVIEW_SEAT=aseat → 永拒（landq 端 seat<>aseat 硬闸无应急径）；
#   REVIEW_SEAT=cseat → 拒写，除非 REVIEW_EMERGENCY=1 显式应急——
#     此时 note 强制载『应急授权』字样（landq 件B 放行判据同源，
#     无字样=landq 端照拒，本闸不放水不代背书）。
#
# 桩测缝：O_RPASS_REPO（仓径，缺省 /opt/o）/O_RPASS_PSQL/
#   O_RPASS_DSN/O_RPASS_ENV（env 文件径）。
set -euo pipefail

say() { echo "[review_pass] $*" >&2; }
die() { say "拒写——$*"; exit 1; }

TICKET="${1:-}"; BR="${2:-}"; VERDICT="${3:-}"
[ -n "$TICKET" ] && [ -n "$BR" ] || die "用法: REVIEW_SEAT=<席> review_pass.sh O-<票号> <支名> '<判词>'"
[[ "$TICKET" =~ ^O-[0-9]+$ ]] || [[ "$TICKET" =~ ^[0-9]+$ ]] || die "票号形非法: $TICKET（要 O-<数字> 或 <数字>）"
TID=$(printf '%s' "$TICKET" | grep -oE '[0-9]+')
TICKET="O-$TID"
[ -n "$VERDICT" ] || die "判词附注空——复审过行须载三维判词实质，签收条形=违规"
SEAT="${REVIEW_SEAT:-}"
[ -n "$SEAT" ] || die "REVIEW_SEAT 未供——落账席真值是独立性判据原料，不可缺"
# 席名与 SQL 引号隔离：席名入单引号串，禁引号/反斜杠（seat 词表无此二字符合法形）
[[ "$SEAT" =~ ^[A-Za-z0-9_一-龥-]+$ ]] || die "REVIEW_SEAT 字符非法: $SEAT"
[[ "$BR" =~ ^[A-Za-z0-9._/-]+$ ]] || die "支名字符非法: $BR"

REPO="${O_RPASS_REPO:-/opt/o}"
ENVF="${O_RPASS_ENV:-/opt/o-research/env}"
DSN="${O_RPASS_DSN:-${FIN_PG_DSN:-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')}}"
PSQL="${O_RPASS_PSQL:-psql}"
[ -n "$DSN" ] || die "无 DSN——独立性不可证 fail-closed（同 landq review_ok rc2 语义）"
q() { "$PSQL" "$DSN" -qAt -c "$1" 2>/dev/null; }

# ── 支尖自读（不信手抄）：origin 真态为准，fetch 单支 refspec 取新鲜 ──
git -C "$REPO" fetch origin -q "+refs/heads/${BR}:refs/remotes/origin/${BR}" 2>/dev/null || true # tolerate: fetch 败=沿用本地远端ref——rev-parse 自拒兜底
TIP=$(git -C "$REPO" rev-parse --verify -q "origin/${BR}^{commit}" 2>/dev/null \
	|| git -C "$REPO" rev-parse --verify -q "${BR}^{commit}" 2>/dev/null || true) # tolerate: 双径皆败=TIP空→下行[ -n "$TIP" ]die自报拒写，不静默
[ -n "$TIP" ] || die "支 ${BR} 在 origin/本地皆不可解——先推支再审"
[[ "$TIP" =~ ^[0-9a-f]{40}$ ]] || die "支尖解析非40hex: $TIP"

# ── 独立性两查（review_ok 同源谓词逐字镜像）──
BRE=$(printf '%s' "$BR" | sed 's/[][\\.*^$()+?{}|]/\\&/g')
ASEAT=$(q "SELECT seat FROM ops_event
	WHERE ((event ~ '完工|候审|施工收口|工单完工|回执'
		OR note ~ '^.{0,40}(完工回执|完工推支候审|候审回执|施工收口)'
		OR (event='处置' AND note ~ '^O-[0-9]+[^@]*@[0-9a-f]{9,40}'))
		AND note !~ '^复审过[[:space:]]*sha=' AND seat NOT IN ('复审席','落地件')
		AND (note ~ ('$BRE' || '([^0-9A-Za-z/_-]|\$)') OR note ~ '${TIP:0:9}'))
	ORDER BY id ASC LIMIT 1")
ASEAT=$(printf '%s' "$ASEAT" | tr -d "\"'\\")
[ -n "$ASEAT" ] || die "完工回执缺/作者席不可证（aseat=空）——分席不可证 fail-closed，先补回执行再审"
[ "$ASEAT" = "落地件" ] && die "aseat=落地件——分席不可证 fail-closed"
CSEAT=$(q "SELECT seat FROM ops_event
	WHERE event='施工收口'
	AND (note ~ ('$BRE' || '([^0-9A-Za-z/_-]|\$)') OR note ~ '${TIP:0:9}')
	ORDER BY id DESC LIMIT 1")
CSEAT=$(printf '%s' "$CSEAT" | tr -d "\"'\\")

EMERG=0
if [ "$SEAT" = "$ASEAT" ]; then
	die "自审自放拒写——REVIEW_SEAT=$SEAT=完工回执席(aseat)，分席硬闸无应急径（landq seat<>aseat 同判）"
fi
if [ -n "$CSEAT" ] && [ "$CSEAT" != "落地件" ] && [ "$SEAT" = "$CSEAT" ]; then
	if [ "${REVIEW_EMERGENCY:-0}" = "1" ]; then
		EMERG=1
		say "应急径——REVIEW_SEAT=$SEAT=施工收口席(cseat)，REVIEW_EMERGENCY=1 显式授权，note 将载『应急授权』"
	else
		die "自审自放拒写——REVIEW_SEAT=$SEAT=施工收口席(cseat)；应急径须 REVIEW_EMERGENCY=1 且 note 载『应急授权』（landq 件B 同判）"
	fi
fi

# ── 落行：note 契形=「复审过 sha=<支尖全40sha> ——…」行首锚一字不差 ──
VERDICT=$(printf '%s' "$VERDICT" | tr '\n\t' '  ')
DUPCNT=$(q "SELECT count(*) FROM ops_event
	WHERE note ~ '^复审过[[:space:]]*sha=[[:space:]]*${TIP}'")
DUPCNT=$(printf '%s' "$DUPCNT" | tr -d '[:space:]')
case "$DUPCNT" in ''|*[!0-9]*) DUPCNT=0;; esac
[ "$DUPCNT" -gt 0 ] && say "注意——该尖已有${DUPCNT}条契形复审过行在案，仍落行（landq 任一命中即过，重复无害）"
NOTE="复审过 sha=$TIP ——支 $BR（票=$TICKET）。$VERDICT"
[ "$EMERG" = 1 ] && { case "$NOTE" in *应急授权*) ;; *) NOTE="$NOTE ——应急授权";; esac; }
# sqlq 同径：单引号双写防注
N2=$(printf '%s' "$NOTE" | sed "s/'/''/g")
NEWID=$("$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
	VALUES('$SEAT','复审过','$TICKET','$N2') RETURNING id" 2>/dev/null) || die "落行 INSERT 败——复审过行未落账"
NEWID=$(printf '%s' "$NEWID" | tr -d '[:space:]')
case "$NEWID" in ''|*[!0-9]*) die "落行后 id 不可解: ${NEWID:-空}——行可能已落但回执断，人工核 ops_event";; esac

# ── 落行自验：闸正则对真行复核（写径不自证=形同虚设）──
OK=$(q "SELECT count(*) FROM ops_event WHERE id=$NEWID AND seat='$SEAT'
	AND note ~ '^复审过[[:space:]]*sha=[[:space:]]*${TIP}'")
[ "$OK" = "1" ] || die "落行 #$NEWID 但闸正则复核不匹配——行形与 land_queue review_ok 契不合，人工核 note"
say "复审过行已落 #$NEWID seat=$SEAT 支=$BR 尖=${TIP:0:9}（票=$TICKET）——land_queue 下拍 review_ok 自验，三件齐即列车"
exit 0
