#!/usr/bin/env bash
# dream_rollup.sh —— 做梦器官机械巩固层（O-60770/canonical §1 钦定
# 「机械巩固层可挂 dispatch 同拍」——零 LLM SQL rollup，可先行不依赖
# 解冻）。每拍（dispatch 15min 细胞槽）扫 ops_event 非量表增量行，按
# scope 域键聚合落 dream_card 雏形行（src=mech）：
#   卡契=canonical §1：v=<fp> scope=<域键> rev=<n> sup=#<prev>|- asof=<ts>
#   hz=<dur> src=mech wm=<覆盖maxid> | st=<机械聚合文> ev=#<id>,… | conf=hi
#   （wm=机械层覆盖水印扩展字段——ev 指针集只载最近30行，wm 才是「本卡
#     覆盖到 ops_event 第几行」簿记；LLM 卡不写 wm，其覆盖水印在
#     dream_run 账行）。
# 域键派生=COALESCE(esc_scope, 'ticket#'||ticket, esc_class, 'ev:'||event)
#   ——canonical §1 scope 键域（esc_scope∨ticket#∨unit/venue/族键）的
#   机械投影；LLM 巩固层可产更细 scope，两层同 scope 卡同链（rev/sup
#   链按 scope 最新卡续，src 不分链）。
# 排除事件=量表/在办/心跳/等锁/方言mint/态账（已固化遥测+机械存在性
#   簿记——非语义原料；canonical §1 原料面=升件/处置/收口/复审/落地/
#   候审/部署/参数调整/唤起系等语义行）。
# 幂等：scope 无新行（id>wm）=不写卡；同 fp 卡已存在=跳（fp=md5内容纹）。
# 有界：每拍最多 15 scope（新增行数降序），ev≤30 近行 id。
# fail-open：读败/写败=本拍静默不产卡——dispatch 主径不受阻。
set -u
SCRIPT_DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN=$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')
[ -n "$DSN" ] || exit 0 # DSN 读不出=本拍静默（细胞层 fail-open——dispatch 主径不阻）

# 域键派生+每 scope 水印对拍+新行聚集 一单查询（wm 表=src=mech 卡覆盖
# 水印；latest 表=同 scope 任意 src 最新卡→rev/sup 续链）。
ROWS=$(psql "$DSN" -qAt -F'|' <<'SQL' 2>/dev/null
WITH mwm AS (  -- 机械卡覆盖水印（wm= 字段；无机械卡=0 全量首扫）
  SELECT substring(note from 'scope=([^ ]+)') scope,
         max(substring(note from 'wm=([0-9]+)')::bigint) wm,
         max(ts) last_ts
  FROM ops_event WHERE ticket='dream_card' AND note LIKE '%src=mech%'
  GROUP BY 1
),
latest AS (  -- 同 scope 最新卡（任意 src）→rev/sup 续链
  SELECT DISTINCT ON (substring(note from 'scope=([^ ]+)'))
         substring(note from 'scope=([^ ]+)') scope, id,
         COALESCE(substring(note from 'rev=([0-9]+)')::int,0) rev
  FROM ops_event WHERE ticket='dream_card'
  ORDER BY substring(note from 'scope=([^ ]+)'), id DESC
),
new AS (
  SELECT e.id, e.event, e.ts,
    COALESCE(NULLIF(e.esc_scope,''),
      CASE WHEN e.ticket<>'' THEN 'ticket#'||e.ticket END,
      NULLIF(e.esc_class,''), 'ev:'||e.event) scope
  FROM ops_event e
  WHERE e.event NOT IN ('量表','在办','心跳','等锁','方言mint','态账')
    AND e.ts > now() - interval '14 days' -- 冷启窗界——wm=0 首扫不吞全史
                                       -- （wm 生长后 id>wm 天然界，陈史
                                       --  不属「增量」原料面钦定语义）
),
agg AS (
  SELECT n.scope, count(*) n, max(n.id) mx,
         string_agg(n.id::text,',' ORDER BY n.id DESC) ids,
         to_char(min(n.ts),'MM-DD') dfrom, to_char(max(n.ts),'MM-DD HH24:MI') dto,
         COALESCE(l.id,0) sup, COALESCE(l.rev,0) prev_rev, COALESCE(w.wm,0) wm
  FROM new n
  LEFT JOIN mwm w ON w.scope=n.scope
  LEFT JOIN latest l ON l.scope=n.scope
  WHERE n.id > COALESCE(w.wm, 0)
  GROUP BY n.scope, l.id, l.rev, COALESCE(w.wm,0), w.last_ts
  -- 每 scope 增量阈——≥25 新行 ∨ 卡龄>24h 有新料才改版（热 scope 不逐拍
  -- 刷版，卡=状态面非逐行流水；无先卡 last_ts NULL→COALESCE 放行首卡）
  HAVING count(*) >= 25 OR COALESCE(w.last_ts,'1970-01-01'::timestamptz) < now() - interval '24 hours'
  ORDER BY count(*) DESC
  LIMIT 15
)
SELECT a.scope, a.n, a.mx, a.ids,
       (SELECT string_agg(k||'×'||c,'+' ORDER BY c DESC,k)
        FROM (SELECT n2.event k,count(*) c FROM new n2
              WHERE n2.scope=a.scope AND n2.id>a.wm GROUP BY n2.event) kc),
       a.dfrom, a.dto, a.sup, a.prev_rev
FROM agg a
SQL
)
[ -n "$ROWS" ] || exit 0 # 零新行=本拍静默（常态非异常）

NOW=$(date '+%Y-%m-%d %H:%M')
while IFS='|' read -r scope n mx ids kinds dfrom dto sup prev_rev; do
	[ -n "$scope" ] || continue
	# ev 指针集=最近 30 行 id 纯集（截断注进 st——ev 只载 #id 保下游
	# 校验器口径统一）；覆盖全量=wm 簿记位
	evids=$(printf '%s' "$ids" | cut -d, -f1-30)
	evcap=""; [ "$(printf '%s' "$ids" | tr ',' '\n' | grep -c .)" -gt 30 ] && evcap=" evcap=$((n - 30))"
	ev=$(printf '%s' "$evids" | sed 's/,/,#/g; s/^/#/')
	rev=$((prev_rev + 1)); supf="-"; [ "$sup" != "0" ] && supf="#$sup"
	st="n=$n kinds=$kinds last=#$mx span=$dfrom..$dto$evcap"
	fp=$(printf '%s' "mech|$scope|$rev|$st|$ev|$mx" | md5sum | cut -c1-10)
	note="v=$fp scope=$scope rev=$rev sup=$supf asof=$NOW hz=72h src=mech wm=$mx | st=$st ev=$ev | conf=hi"
	printf '%s\n' "INSERT INTO ops_event(seat,event,ticket,note)
		SELECT '探测席','量表','dream_card',:'note'
		WHERE NOT EXISTS (SELECT 1 FROM ops_event
		  WHERE ticket='dream_card' AND note LIKE 'v=$fp %')" \
		| psql "$DSN" -qAt -v note="$note" >/dev/null 2>&1 || true # tolerate: 单卡写败=本 scope 本拍跳过,下拍 wm 未进自动重试（幂等 wm 水位不丢料）
done <<< "$ROWS"
exit 0
