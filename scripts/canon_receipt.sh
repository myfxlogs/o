#!/usr/bin/env bash
# canon_receipt.sh —— canon 消费回执写径（O-70790②）
# 用法: canon_receipt.sh <canon_id|-> <scene> <应用|否决|参考> [ctx]
#   应用=按 canon 条目行事；否决=查过/考虑过显式不采（canon_id='-'
#   表场景级零适用）；参考=读过留意未直采。
# 落 ops_event event='canon消费'（矩阵外事件直通闸——fin_0154 只闸
# 相位词×seat 白名单）；note 载 canon|scene|verdict|ctx 四键
# 管道分隔（canon_hit_stat.sh 同构解析）。seat 取 SEAT_NAME 环境
# （缺省=外席——消费席自报，v1 记录不拦截不核验）。
set -euo pipefail

cid="${1:-}"; scene="${2:-}"; verdict="${3:-}"; ctx="${4:-}"
if [ -z "$cid" ] || [ -z "$scene" ] || [ -z "$verdict" ]; then
	echo "usage: canon_receipt.sh <canon_id|-> <scene> <应用|否决|参考> [ctx]" >&2
	exit 2
fi
case "$verdict" in
应用|否决|参考) ;;
*) echo "verdict 词表=应用|否决|参考（实得=$verdict）" >&2; exit 2 ;;
esac
[[ "$cid$scene$ctx" =~ [\|] ]] && { echo "canon/scene/ctx 禁含 |（note 四键分隔符）" >&2; exit 2; }

seat="${SEAT_NAME:-外席}"
sql_note="canon=${cid}|scene=${scene}|verdict=${verdict}|ctx=${ctx}"
sql_note="${sql_note//\'/\'\'}"
seat_sql="${seat//\'/\'\'}"
ssh sg "docker exec -i o-postgres psql -U o -d o -qAt -v ON_ERROR_STOP=1" 2>/dev/null <<SQL | tee /dev/stderr | grep -q "receipt#"
INSERT INTO ops_event(seat,event,ticket,note)
VALUES('${seat_sql}','canon消费','canon','${sql_note}')
RETURNING 'receipt#'||id;
SQL
