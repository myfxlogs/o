#!/usr/bin/env bash
# check_claim_sync.sh —— O-53498 claim面同步对拍闸（外派径失明根修件③）。
#
# 契约：event='接票'（claim_ticket.sh 机械闸=工单规约D0唯一接票径）赢票行
# 在认领死线窗内且无其后同wt接票退行 → ops_ticket_desk.claimed 必须=t
# （票未闭）。失明实证形=act解析断链/视图谓词漏接→claimed=f 而活在干
# →消费方（自我席判晾/唤知排程/stuck_esc探）失真——本闸把「接票→claimed」
# 同步链钉成机械对拍，脱钩即闸红列犯。
#
# 自武装闸：ops_act_parse 对 '接票'/'施工收口' 的 act 投影是 fin_0346/
# fin_0350 迁移产物——迁移未应用期（合并→migrate 窗）投影不存在，
# claimed=f 是「未部署」非「失明」，闸探函数活体判据：两映射齐=武装
# 全量断言；缺一=warn 跳过（rc0）并明示欠账——迁移永不到则闸永不
# 执法=失明复归可观测（warn 行入日志面）。
#
# 反向（claimed=t 无接票据）不在本闸——认领径 act='claim' 由「认领」行
# 担，claim 语义全谱归 ops_ticket_desk 视图本体；本闸只钉外派径同步链。
#
# 测试缝：O_CLAIM_SYNC_DSN 指夹具库（check_claim_sync_test.sh 喂
# 接票已投/未投/接票退/已闭四案）。
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1

ENVF="${REPORT_ENV_FILE:-/opt/o-research/env}"
DSN="${O_CLAIM_SYNC_DSN:-${FIN_PG_DSN:-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')}}"
[ -n "$DSN" ] || { echo "❌ [claim-sync] FIN_PG_DSN 读不出——fail-closed不猜" >&2; exit 1; }

PSQL="psql "$DSN" -qAt -v ON_ERROR_STOP=1"

# ── 自武装探针：本闸断言所需的 act 投影活体判据——「接票→claim」
#    映射是 fin_0346 产物；函数级探针覆盖迁移应用与否，不受存量行有无
#    影响。映射在=武装全量断言；缺=warn 跳过（rc0）明示欠账——迁移
#    永不到则闸永不执法=失明复归可观测（warn 行入日志面）。
ARM=$($PSQL -c "SELECT (ops_act_parse('接票','[接票:O-1] seat=x wt=y——claim_ticket机械闸','O-1',NULL)).act" 2>/dev/null | head -1)
if [ "$ARM" != "claim" ]; then
	echo "⚠️ [claim-sync] 未武装——ops_act_parse 接票→claim 映射欠账（probe='$ARM'，应=claim；fin_0346 migrate 未应用）——跳过断言" >&2
	exit 0
fi

# ── 对拍：有效接票（死线窗内∧无同wt接票退）→ desk.claimed 必须=t ──
# 死线公式与视图 arm1 同源逐claim行：note 认领期限=Nh ∥ sem.claim_ttl_h
# ∥ app_config ticket_desk.claim_ttl_hours ∥ 8h；会话收口排除对接票行
# 恒不触发（契形无 unit= 键——substring→NULL 不配对），故本闸谓词=
# 视图 arm1 在「event=接票」子集上的确定性投影。
OFFENDERS=$($PSQL <<'SQL'
WITH claims AS (
  SELECT e.id, e.ticket, e.ts, e.note, e.sem,
         (regexp_match(e.note,'\[接票:O-([0-9]+)\]'))[1]::bigint AS tid0,
         (regexp_match(e.note,'(^|[^a-zA-Z0-9_])wt=([A-Za-z0-9_-]+)'))[2] AS wt
    FROM ops_event e
   WHERE e.event='接票'
     AND (regexp_match(e.note,'\[接票:O-([0-9]+)\]'))[1] IS NOT NULL
), claims_r AS (
  -- O-70400：接票锚O号≠行id代（票号序列与行id序列分岔）——tid归一
  -- 行id（ops_act_parse rel归一同判据：行id在案优先∥ticket='O-N'
  -- 立案行反解，皆无原样）；原 t.id=tid 直取在O代恒假=闸空转。
  SELECT c.*,
    COALESCE(
      (SELECT t.id FROM ops_event t WHERE t.id=c.tid0 AND t.event IN ('工单','立案')),
      (SELECT t.id FROM ops_event t WHERE t.event IN ('工单','立案') AND t.ticket='O-'||c.tid0 ORDER BY t.id LIMIT 1),
      c.tid0) AS tid
    FROM claims c
), alive AS (
  SELECT c.*
    FROM claims_r c
   WHERE c.ts + make_interval(hours => COALESCE(
           NULLIF((regexp_match(c.note,'认领期限=([0-9]+)h'))[1],'')::int,
           NULLIF((regexp_match(c.sem->>'claim_ttl_h','^([0-9]+)$'))[1],'')::int,
           (SELECT (value)::int FROM app_config WHERE key='ticket_desk.claim_ttl_hours'),
           8)) > now()
     AND c.tid IS NOT NULL
     AND EXISTS (SELECT 1 FROM ops_event t
                  WHERE t.id=c.tid AND t.event IN ('工单','立案') AND c.ts > t.ts)
     AND NOT EXISTS (SELECT 1 FROM ops_event r
                      WHERE r.event='接票退' AND r.ticket=c.ticket AND r.id>c.id
                        AND (regexp_match(r.note,'(^|[^a-zA-Z0-9_])wt=([A-Za-z0-9_-]+)'))[2] = c.wt)
)
SELECT a.tid
  FROM alive a
  JOIN ops_ticket_desk d ON d.id=a.tid
 WHERE COALESCE(d.closed,false) IS NOT TRUE
   AND COALESCE(d.claimed,false) IS NOT TRUE
 GROUP BY a.tid
 ORDER BY a.tid;
SQL
) || { echo "❌ [claim-sync] 对拍查询败——fail-closed" >&2; exit 1; }

if [ -n "$OFFENDERS" ]; then
	echo "❌ [claim-sync] claim面失明 ${OFFENDERS//$'\n'/,}——有效接票在窗内而 desk.claimed≠t（act投影/视图谓词脱钩）" >&2
	exit 1
fi
echo "✅ [claim-sync] 对拍绿——窗内有效接票全量 desk.claimed=t"
