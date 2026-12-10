#!/usr/bin/env bash
# dispatch_verdict.sh —— 裁定机触发拍（工单O-100009：fin_econ_lesson
# pending 验尸裁定链机械唤起——唤知/施工 dispatch 除编 fe7615467 后
# 触发面真空，pending 22 件/最老 69h+ 零裁定实证；verdict_tick 注释
# 幽灵引用本件=设计落地）。
# 触发条件（阈面 env 可覆写，钉死语义不猜）:
#   ① pending 计数 ≥ VRT_MIN_PENDING(缺省5) ——批量窗防「一案一唤」烧额度;
#   ② 最老 pending 龄 > VRT_STALE_H(缺省24h) ——少量但陈年案同唤。
# 抑制/冷却（参照 dispatch_research 形制——唤起败不抑下拍）:
#   · 唤起行载 trigger=econlesson maxid=<当前max pending id>——
#     冷却窗 VRT_COOLDOWN_H(缺省3h) 内同 maxid 已唤=覆盖不重唤;
#     maxid 增长=新案到=新唤（但受 60min 硬地板——案涓流不连拍）;
#   · 冷却外（≥3h）积压仍在阈=再唤——会话裁不动也轮转重试非真空;
#   · 单飞闸=o-verdict-*.service 有 active/activating 即退;
#   · 跨机单飞=PG advisory lock(7975)+唤起在案行判据（30min 唤起无
#     配对唤起果/唤起败/会话收口=在飞——seat='裁定机' 分账面）。
# 复发监控哨（结构性盲区根修——cognition_dead 只看升件处置不看
#   lesson 链）：积压达触发阈 ∧ 最近唤起龄 >24h（含从未唤起）=
#   escalate.sh 落 ops_esc_pending 升件（24h note 前缀去重天然节流）——
#   「阈内但唤起链疑死」独立可见，不依赖本拍后续成败。
# SLA：触发到唤起落行≤一个拍距（timer 15min）；触发到裁定产出超限
#   由上条哨升件承接（裁定产出 SLA 不在本件判——会话侧时长归预算闸）。
# 用法: systemd timer 周期驱(o-verdict.timer 建议 15min)或手跑;
#   VRT_DRY=1=干跑(探针照跑唤起前退出打判定,不落行不 spawn)。
set -u
SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
[ -n "$DSN" ] || { echo "[dispatch-verdict] FIN_PG_DSN 读不出($ENVF)——fail-closed不猜" >&2; exit 1; }

MIN_PEND=${VRT_MIN_PENDING:-5}
STALE_H=${VRT_STALE_H:-24}
COOLDOWN_H=${VRT_COOLDOWN_H:-3}
FLOOR_MIN=60 # 新案唤起硬地板——涓流案不连拍烧额度

# 每拍 headless beat——timer 起拍=单元活证（同 research 件口径）。
psql "$DSN" -qAt -c "INSERT INTO ops_headless(ticket,seat,state,last_activity)
	VALUES('VRTDSP','裁定机','alive',now())
	ON CONFLICT (ticket) DO UPDATE SET seat=EXCLUDED.seat,state=EXCLUDED.state,last_activity=now(),updated_at=now()" \
	>/dev/null 2>&1 || true # tolerate: beat=尽力径——写败不阻主径，下拍覆写自愈

# 主机钉位（deploy/seat-hosts.tsv——业主令 2026-11-16 职能固定；
# 表缺/行缺=放行向后兼容——钉位真源在表）。
PIN_ALLOW=$(awk -v u=o-verdict 'BEGIN{FS="[ \t]+"} $1==u{print $2; exit}' \
	"$SCRIPT_DIR/../../deploy/seat-hosts.tsv" 2>/dev/null || true) # tolerate: 钉位表读败=放行向后兼容
if [ -n "$PIN_ALLOW" ]; then
	PIN_HOST=$(hostname 2>/dev/null || echo unknown)
	case ",$PIN_ALLOW," in
		*",$PIN_HOST,"*) ;;
		*) psql "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('裁定机','唤起败','','host=$PIN_HOST 主机钉位拒唤——pin=$PIN_ALLOW(deploy/seat-hosts.tsv)')" \
			>/dev/null 2>&1 || true # tolerate: 拒唤报账尽力
		   echo "[dispatch-verdict] 主机钉位拒唤 host=$PIN_HOST pin=$PIN_ALLOW" >&2
		   exit 1 ;;
	esac
fi

# 积压探针：pending 计数/最老龄/max id/最近唤起龄（单查询出账）。
read -r PEND_N OLDEST_H MAX_ID LAST_WAKE_AGE <<<"$(psql "$DSN" -qAt -F' ' <<'SQL'
SELECT (SELECT count(*) FROM fin_econ_lesson WHERE status='pending'),
       COALESCE((SELECT round(extract(epoch from now()-min(ts))/3600.0,1)
                 FROM fin_econ_lesson WHERE status='pending'),0),
       COALESCE((SELECT max(id) FROM fin_econ_lesson WHERE status='pending'),0),
       COALESCE((SELECT round(extract(epoch from now()-max(ts))/3600.0,1)
                 FROM ops_event WHERE seat='裁定机' AND event='唤起'),-1);
SQL
)"
PEND_N=${PEND_N:-0}; OLDEST_H=${OLDEST_H:-0}; MAX_ID=${MAX_ID:-0}; LAST_WAKE_AGE=${LAST_WAKE_AGE:--1}

# 复发监控哨：触发阈内 ∧ 唤起链 24h 无唤起行（含从未）=链疑死独立升件。
# 在判定/抑制之前跑——本件死了哨也死的盲区由 unit_watch/resident_units
# 对拍兜底（单元缺席=登记差分可见），哨只管「件活而链哑」。
if awk "BEGIN{exit !($PEND_N>=$MIN_PEND || $OLDEST_H>$STALE_H)}" \
	&& awk "BEGIN{exit !($LAST_WAKE_AGE<0 || $LAST_WAKE_AGE>24)}"; then
	"$SCRIPT_DIR/escalate.sh" 裁定机 '' lesson_chain_stale fin_econ_lesson \
		econ_lesson_stale "pending_n=$PEND_N oldest_h=$OLDEST_H last_wake_h=${LAST_WAKE_AGE}minP=$MIN_PEND staleH=$STALE_H" \
		|| true # tolerate: 升件写败=静默退（结构性限度在案——升件不能再升件）
fi

# 触发判定（阈=env 钉死缺省；读败按零=不触发不猜）。
if ! awk "BEGIN{exit !($PEND_N>=$MIN_PEND || $OLDEST_H>$STALE_H)}"; then
	[ "${VRT_DRY:-}" = 1 ] && echo "[dispatch-verdict] dry: trigger=none pend=$PEND_N oldest_h=$OLDEST_H"
	exit 0
fi
TRIG="econlesson maxid=$MAX_ID n=$PEND_N oldest_h=$OLDEST_H"

# 冷却/覆盖抑制：60min 硬地板内一律退；3h 冷却窗内且最近唤起
# maxid 已覆盖当前积压=退（新案 maxid 增长=破覆盖放行——但仍受地板）。
# 「最近唤起」只认未配对唤起败的行——spawn 落败不吞源键可重唤
# （唤起败不抑下拍，钉死语义）。
LAST_MAXID=$(psql "$DSN" -qAt -c "SELECT COALESCE(substring(e.note from 'maxid=([0-9]+)')::bigint,0)
	FROM ops_event e
	WHERE e.seat='裁定机' AND e.event='唤起'
	  AND NOT EXISTS (SELECT 1 FROM ops_event x
	    WHERE x.seat='裁定机' AND x.event='唤起败' AND x.ts>e.ts
	      AND x.note ~ (substring(e.note from 'unit=[^ ]+')||'([^0-9A-Za-z_-]|\$)'))
	ORDER BY e.ts DESC LIMIT 1" 2>/dev/null)
LAST_WAKE_MIN=$(psql "$DSN" -qAt -c "SELECT COALESCE(round(extract(epoch from now()-max(e.ts))/60.0)::bigint,-1)
	FROM ops_event e
	WHERE e.seat='裁定机' AND e.event='唤起'
	  AND NOT EXISTS (SELECT 1 FROM ops_event x
	    WHERE x.seat='裁定机' AND x.event='唤起败' AND x.ts>e.ts
	      AND x.note ~ (substring(e.note from 'unit=[^ ]+')||'([^0-9A-Za-z_-]|\$)'))" 2>/dev/null)
LAST_WAKE_MIN=${LAST_WAKE_MIN:--1}; LAST_MAXID=${LAST_MAXID:-0}
if [ "$LAST_WAKE_MIN" -ge 0 ] && [ "$LAST_WAKE_MIN" -lt "$FLOOR_MIN" ]; then
	[ "${VRT_DRY:-}" = 1 ] && echo "[dispatch-verdict] dry: suppress=floor60 pend=$PEND_N"
	exit 0
fi
if [ "$LAST_WAKE_MIN" -ge 0 ] && [ "$LAST_WAKE_MIN" -lt $((COOLDOWN_H*60)) ] \
	&& [ "$LAST_MAXID" -ge "$MAX_ID" ]; then
	[ "${VRT_DRY:-}" = 1 ] && echo "[dispatch-verdict] dry: suppress=cooldown pend=$PEND_N"
	exit 0
fi
[ "${VRT_DRY:-}" = 1 ] && { echo "[dispatch-verdict] dry: trigger=$TRIG"; "$SCRIPT_DIR/budget_gate.sh" verdict "$TRIG" || echo "[dispatch-verdict] dry: budget=BLOCK"; exit 0; }

# 单飞闸: o-verdict-*.service 有 active/activating 即退(裁定道串行——
# 双会话抢同一案集=双起草双账;剔本dispatch unit防自锁)。
if systemctl --user list-units 'o-verdict-*.service' --state=active,activating --no-legend --plain 2>/dev/null \
	| grep -vE 'o-verdict-dispatch\.service' | grep -q .; then
	exit 0
fi

UNIT="o-verdict-$(date +%s)"

# O-59240 统一预算闸（八类同一入口——判径单点 scripts/cognition/budget_gate.sh）。
"$SCRIPT_DIR/budget_gate.sh" verdict "$TRIG" || exit 0

# 跨机单飞闸: advisory lock(7975) 序列化临界区,「30min 唤起在案且无同
# unit 唤起败/果∧无后随收口」=跨机在飞判据——seat='裁定机' 分账面
# 与唤知/施工/研究/复审互不见(各道各自有锁);VRT- 心跳键同不入别道在飞面。
WON=$(psql "$DSN" -qAt <<SQL
SELECT pg_advisory_lock(7975);
INSERT INTO ops_event(seat,event,ticket,note)
SELECT '裁定机','唤起','','unit=$UNIT host=$(hostname) trigger=$TRIG'
WHERE NOT EXISTS (
	SELECT 1 FROM ops_event e
	WHERE e.seat='裁定机' AND e.event='唤起' AND e.ts>now()-interval '30 minutes'
	  AND NOT EXISTS (SELECT 1 FROM ops_event x
	    WHERE x.ts>e.ts AND (
	      (x.seat='裁定机' AND x.event IN ('唤起败','唤起果')
	        AND x.note ~ (substring(e.note from 'unit=[^ ]+')||'([^0-9A-Za-z_-]|\$)'))
	      OR (x.event='会话收口'
	        AND x.note ~ (substring(e.note from 'unit=[^ ]+')||'([^0-9A-Za-z_-]|\$)')))))
AND NOT EXISTS (
	SELECT 1 FROM ops_headless h
	WHERE h.ticket ~ '^VRT-' AND h.state='alive'
	  AND h.last_activity > now() - interval '100 seconds')
RETURNING id;
SELECT pg_advisory_unlock(7975);
SQL
)
WON=$(printf '%s\n' "$WON" | grep -oE '^[0-9]+$' | head -1)
[ -n "$WON" ] || exit 0 # 30min 内跨机裁定唤起在案=在飞会话非本机辖——退

systemd-run --user --unit="$UNIT" --collect \
	--property=Description="裁定席会话(trigger=$TRIG)" \
	--property=RuntimeMaxSec=7200 \
	--setenv=COG_UNIT="$UNIT" \
	--setenv=COG_ROLE=verdict \
	--setenv=COG_RUN_MODEL=swe-2-1-xhigh \
	--setenv=COG_RUNBOOK="$SCRIPT_DIR/verdict_runbook.md" \
	"$SCRIPT_DIR/run.sh" || {
		psql "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
			VALUES('裁定机','唤起败','','unit=$UNIT host=$(hostname) trigger=$TRIG spawn落败')" >/dev/null 2>&1
		echo "[dispatch-verdict] systemd-run 唤起落败(败迹已清锁)" >&2; exit 1; }
echo "[dispatch-verdict] 唤起 $UNIT trigger=$TRIG"
