#!/usr/bin/env bash
# 审计锚 2026-12-01: 机制票三栏契(scripts/cognition/runbook.md:455
# 「修法/机制类票票面必填 修法候选≥2/被否方案/取舍理由」反问器件①)
# 对侧稽查——契在册而零机检:产线近7d机制票 8 张备选择证全缺
# (单一修法无人挑战直装=契钦定坑母本靶)。本锚只钉「零择证」失格集:
# note 无修法候选词∧无∨备择分隔∧无①枚举符∧无被否栏=候选<2 且
# 零对抗自审痕;∨压缩枚举/单修法+被否栏=次级灰面本锚不判(实质
# 齐否归处置席裁)。窗随时刻滚——立案纪律改善即自然转绿。
# 收编修正(工单#51607)：加 NOT closed——8 张破口票全销=历史不可改
# （票面 note 不可回填，退件径不适用），闸面只钉未销在办集；销票
# 后出窗自然转绿不阻断。
set -u
DSN="${FIN_PG_DSN:?need FIN_PG_DSN}"
viol=$(psql "$DSN" -qAtc "
SELECT string_agg(id::text,' ' ORDER BY id)
FROM ops_ticket_desk
WHERE filed_ts > now() - interval '7 days'
  AND tkind = '工单'
  AND closed IS NOT TRUE
  AND (note LIKE '%修法%' OR note LIKE '%机制%')
  AND note NOT LIKE '%修法候选%'
  AND note NOT LIKE '%∨%'
  AND note NOT LIKE '%①%'
  AND note NOT LIKE '%被否%'")
if [ -n "$viol" ]; then
  echo "RED: 机制票三栏契破口——近7d修法候选枚举全缺票: $viol" >&2
  exit 1
fi
echo "GREEN: 近7d机制票修法候选枚举齐"
