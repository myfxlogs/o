#!/usr/bin/env bash
# 审计锚 2026-12-01: risk 闸 equity 派件 ⊇ 名册 active+execute 户——
# cmd/core/venue_readers.go riskGate.WithEquity 闭包硬编码 venue 支路
# (exness/okx),而 cfdOpen.cfdVenueFor 按名册枚举 proto='cfd' 活跃户
# 解析开仓 venue:名册侧 xmglobal=active+execute(exness=disabled),
# 产线 mt5_dir_mom 毕业开仓 intent Venue='xmglobal'→派件无支→
# deny equity_missing 恒拒(钻件 FeedDrill equity 桩 1e9 无条件过=
# 演习毕业凭据对此维空转,simdrill-gate-domain-coverage-mismatch 同族)。
# 76be5a50f「venue→account硬编码全撤」后此闭包=幸存硬编码面。
# 锚义:名册 active+execute 户逐户须有派件支路——修后自然转绿。
set -u
cd "$(dirname "$0")/../../.."
DSN="${FIN_PG_DSN:?need FIN_PG_DSN}"
# ① 名册 active+execute 户(产线实数)
roster=$(psql "$DSN" -qAtc "SELECT venue FROM fin_venue_roster
  WHERE state='active' AND 'execute'=ANY(roles) ORDER BY venue")
# ② 派件形判——升件#52098 修复后闭包两名册驱动形皆正确:
#   形A 名册驱动:WithEquity 闭包段内 cfd 户走 IsCfdProtoVenue/ActiveCfdVenue/
#     VenueAccounts 名册判定路由(覆盖结构性自闭,逐户字面支路不再必要);
#   形B 字面支路:venue == "X" 逐户硬编码——须逐户覆盖名册(原判据)。
closure=$(awk '/riskGate\.WithEquity\(/,/^\t\}\)/' cmd/core/venue_readers.go)
if echo "$closure" | grep -qE 'IsCfdProtoVenue|ActiveCfdVenue|VenueAccounts'; then
  # 形A 名册驱动——补强约束:cfd 类名册户字面硬编码禁回潮(死支病灶源)
  cfd_roster=$(psql "$DSN" -qAtc "SELECT venue FROM fin_venue_roster WHERE proto='cfd' ORDER BY venue")
  regress=""
  for v in $cfd_roster; do
    echo "$closure" | grep -q "venue == \"$v\"" && regress="$regress $v"
  done
  if [ -n "$regress" ]; then
    echo "RED: cfd 户字面硬编码回潮——$regress(名册驱动形下字面支=死支空挂病灶源,升件#52098同族)" >&2
    exit 1
  fi
  echo "GREEN: equity 派件名册驱动——active+execute 户($roster)覆盖结构性自闭"
  exit 0
fi
# 形B 字面支路覆盖判(原构)
branches=$(echo "$closure" | grep -oE 'venue == "[a-z0-9]+"' | sed 's/.*"\(.*\)"/\1/')
echo "$branches" | grep -qx okx || branches="$branches
okx"
miss=""
for v in $roster; do
  echo "$branches" | grep -qx "$v" || miss="$miss $v"
done
if [ -n "$miss" ]; then
  echo "RED: 名册 active+execute 户无 equity 派件支——$miss(名册枚举=$roster;支路=$branches)——产线开仓 intent 入闸即 deny equity_missing 死径" >&2
  exit 1
fi
echo "GREEN: 名册 active+execute 户 equity 派件全覆盖(字面支路形)"
