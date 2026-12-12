#!/usr/bin/env bash
# 工单#53449 锚：ops_event_act 投影纯度——①零孤儿行（act.id 无父
# ops_event 行=直写遗迹，投影径 ops_event_act_trg 同事务同 id 拷贝
# 物理不可能产无父行）；②直写禁闸在案（ops_event_act_write_gate_bi
# BEFORE INSERT 触发器+GUC 投影标双闸）。病灶史：28 条唤知席
# suspend/close 孤儿（ts 空/id 邻 rel+1——会话挂起/销票行误写 act
# 表非 ops_event，note 文本永失=簿记毒），fin_0315 封死+清账后
# 本锚钉零复积。
set -u
DSN="${FIN_PG_DSN:?need FIN_PG_DSN}"
orphan=$(psql "$DSN" -qAtc "SELECT count(*) FROM ops_event_act a
  WHERE NOT EXISTS (SELECT 1 FROM ops_event e WHERE e.id=a.id)")
[ "$orphan" = "0" ] || {
  echo "RED: ops_event_act 孤儿行 $orphan 条——直写径复积（投影 purity 破口，工单#53449）" >&2
  exit 1
}
gate=$(psql "$DSN" -qAtc "SELECT count(*) FROM pg_trigger
  WHERE tgname='ops_event_act_write_gate_bi' AND tgrelid='public.ops_event_act'::regclass")
[ "$gate" = "1" ] || {
  echo "RED: ops_event_act_write_gate_bi 触发器缺席——直写禁闸未落（fin_0315 未部署？）" >&2
  exit 1
}
echo "GREEN: ops_event_act 投影纯度——零孤儿+直写禁闸在案"
