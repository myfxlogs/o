#!/usr/bin/env bash
# reflex_revive.sh —— O-71090 反射弧复审判复机读径（第二层会话判复唯一正径；
# fin_0331 册行 revive_path 全弧指针本件）。
#
# 用法: reflex_revive.sh <bleed> <verdict> <evidence_id> [--rootfix <ref>] [--actor <seat>]
#   bleed        fin_reflex_arc.bleed（密钥泄/错单撒/敞口越限/网格bot失控/保证金失控）
#   verdict      real=属实失控 | false=误触发（误触判免业主轮换凭据——spec③）
#   evidence_id  复审证据行 ops_event.id——复位前置闸，四断言全过才放行：
#                  ①行在册；②ts>该弧最近「急诊反射」烙痕（判词须对本次事故）；
#                  ③seat≠探测席（反射席自审不算数——breakglass 追验独立性同律）；
#                  ④note 载 bleed 名或「急诊反射/反射=」字样（证据与案绑定）。
#   --rootfix    verdict=real 必带——根因处置证据指针（密钥泄=venue 侧吊销
#                换钥实证；余弧=失控根因已处置实证）。verdict=false 勿带。
#   --actor      落账席（缺省 $SEAT_NAME→unknown——审计行如实记署名）。
#
# 动作序（fail-closed）：册行/烙痕/证据三面核验全过→app_config 翻回
# stop_value 反值+updated_by='reflex-revive'→「急诊反射复活」审计行
# （判词/证据id/前值/复活值/actor/rootfix 随行——UPDATE+INSERT 同 -c
# 隐式事务原子落）。已复位=幂等重落审计行（前值=现值如实记）。
#
# 测试缝：O_RR_PSQL（psql 命令覆写，缺省 psql）/O_RR_DSN（DSN 覆写，
# 缺省 FIN_PG_DSN env→REPORT_ENV_FILE 抓——breakglass_lib 同径）。
set -uo pipefail

RR_PSQL="${O_RR_PSQL:-psql}"
RR_DSN="${O_RR_DSN:-${FIN_PG_DSN:-}}"
if [ -z "$RR_DSN" ]; then
	for _ef in "${REPORT_ENV_FILE:-}" /opt/o-research/env; do
		[ -n "$_ef" ] && [ -f "$_ef" ] || continue
		RR_DSN=$(grep '^FIN_PG_DSN=' "$_ef" 2>/dev/null | cut -d= -f2- | tr -d '"')
		[ -n "$RR_DSN" ] && break
	done
	unset _ef
fi
[ -n "$RR_DSN" ] || { echo "❌ [reflex-revive] DSN 缺席（O_RR_DSN/FIN_PG_DSN/REPORT_ENV_FILE 全空）——fail-closed" >&2; exit 2; }

sqlq() { printf '%s' "$1" | sed "s/'/''/g"; } # tolerate: sed 恒 rc0——纯转义器非闸
rr_q() { "$RR_PSQL" "$RR_DSN" -qAt -c "$1" 2>/dev/null; } # tolerate: 读败=空行由调用方判
rr_x() { "$RR_PSQL" "$RR_DSN" -qAt -v ON_ERROR_STOP=1 -c "$1"; } # tolerate: 写败上抛 rc 判

usage() { sed -n '2,30p' "$0" | sed 's/^# \{0,1\}//'; exit "${1:-2}"; }
BLEED="${1:-}"; VERDICT="${2:-}"; EVID="${3:-}"
[ -n "$BLEED" ] && [ -n "$VERDICT" ] && [ -n "$EVID" ] || usage 2
ROOTFIX=""; ACTOR="${O_RR_ACTOR:-${SEAT_NAME:-unknown}}"
shift 3
while [ $# -gt 0 ]; do
	case "$1" in
		--rootfix) ROOTFIX="${2:-}"; shift 2;;
		--actor)   ACTOR="${2:-}";   shift 2;;
		-h|--help) usage 0;;
		*) echo "❌ [reflex-revive] 词表外参数 '$1'" >&2; usage 2;;
	esac
done
case "$VERDICT" in real|false) ;; *) echo "❌ [reflex-revive] verdict 词表外 '$VERDICT'（real|false）" >&2; exit 2;; esac
case "$EVID" in ''|*[!0-9]*) echo "❌ [reflex-revive] evidence_id 须=ops_event 数字 id（实得 '$EVID'）" >&2; exit 2;; esac
if [ "$VERDICT" = "real" ] && [ -z "$ROOTFIX" ]; then
	echo "❌ [reflex-revive] verdict=real 须带 --rootfix <根因处置证据>（密钥泄=venue 轮换实证）——fail-closed" >&2; exit 2
fi
if [ "$VERDICT" = "false" ] && [ -n "$ROOTFIX" ]; then
	echo "❌ [reflex-revive] verdict=false 勿带 --rootfix（误触判无根因处置义务——带=语义矛盾拒）" >&2; exit 2
fi

B=$(sqlq "$BLEED")
# ①册行在册+停件键值
ARC=$(rr_q "SELECT stop_key, stop_value FROM fin_reflex_arc WHERE bleed='$B'")
[ -n "$ARC" ] || { echo "❌ [reflex-revive] 册行缺席 bleed='$BLEED'——fail-closed" >&2; exit 3; }
SKEY=$(printf '%s' "$ARC" | cut -d'|' -f1)
SVAL=$(printf '%s' "$ARC" | cut -d'|' -f2)
[ -n "$SKEY" ] && [ "$SVAL" = "true" -o "$SVAL" = "false" ] \
	|| { echo "❌ [reflex-revive] 册行停件键值异常 key='$SKEY' val='$SVAL'" >&2; exit 3; }
# ②该弧最近烙痕行（反射=<bleed> 前缀定域——多弧同停件键不串判）
SCORCH=$(rr_q "SELECT id FROM ops_event WHERE event='急诊反射' AND note LIKE '反射=$B %' ORDER BY id DESC LIMIT 1")
[ -n "$SCORCH" ] || { echo "❌ [reflex-revive] 烙痕行缺席（bleed='$BLEED' 无「急诊反射」行——无可复活对象 fail-closed）" >&2; exit 3; }
SID="$SCORCH"
# ③复审证据行四断言（fresh=ts>烙痕 在 SQL 内判——epoch 浮点精度不外泄；
#   O-71110：bool 不 ::text——cast 后 psql 返 true/false 而断言认 t 恒拒；
#   裸 bool -qAt 返 t/f，外壳断言兼容 t|true 双表征防渲染漂移）
EV=$(rr_q "SELECT seat, (ts > (SELECT ts FROM ops_event WHERE id=$SID)), COALESCE(note,'') FROM ops_event WHERE id=$EVID")
[ -n "$EV" ] || { echo "❌ [reflex-revive] 证据行 #$EVID 不在册——fail-closed" >&2; exit 3; }
EVSEAT=$(printf '%s' "$EV" | cut -d'|' -f1)
EVFRESH=$(printf '%s' "$EV" | cut -d'|' -f2)
EVNOTE=$(printf '%s' "$EV" | cut -d'|' -f3-)
[ "$EVSEAT" != "探测席" ] || { echo "❌ [reflex-revive] 证据席=$EVSEAT=反射席自审——独立性闸拒（breakglass 追验同律）" >&2; exit 3; }
case "$EVFRESH" in t|true) ;; *) echo "❌ [reflex-revive] 证据行 ts 未晚于烙痕 #$SID（fresh='$EVFRESH'）——判词不对本次事故拒" >&2; exit 3;; esac
case "$EVNOTE" in *"$BLEED"*|*急诊反射*|*反射=*) ;; *) echo "❌ [reflex-revive] 证据 note 未载 bleed/急诊反射字样——案证不绑定拒" >&2; exit 3;; esac
# ④现值+翻回值
CUR=$(rr_q "SELECT value#>>'{}' FROM app_config WHERE key='$(sqlq "$SKEY")'")
RVAL=$([ "$SVAL" = "true" ] && echo false || echo true)
# ⑤复位+审计行（单 -c 隐式事务原子）
K=$(sqlq "$SKEY")
N="反射复活 反射=$BLEED 停=config_bool:$SKEY 判词=$VERDICT 证据=#$EVID 烙痕=#$SID 前值=${CUR:-<ABSENT>} 复活值=$RVAL actor=$ACTOR rootfix=${ROOTFIX:--}"
NN=$(sqlq "$N")
rr_x "UPDATE app_config SET value='$RVAL', updated_by='reflex-revive' WHERE key='$K'; INSERT INTO ops_event(seat,event,ticket,note) VALUES('$(sqlq "$ACTOR")','急诊反射复活','','$NN')" \
	|| { echo "❌ [reflex-revive] 复位+审计写败——fail-closed 未落账（人工核查 app_config.$SKEY 现值）" >&2; exit 4; }
echo "OK: 反射复活落账——bleed=$BLEED 停=$SKEY 前值=${CUR:-<ABSENT>}→$RVAL 判词=$VERDICT 证据=#$EVID 烙痕=#$SID actor=$ACTOR"
