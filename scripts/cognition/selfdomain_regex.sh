# selfdomain_regex.sh —— 施工道自域剔除 slug 正则单一真源（工单#53878）。
# dispatch_worker.sh TICKET_N / batchdesk.sh ROWS 双消费点 source 本件——
# 「三处谓词同源无漂移」验收的结构保证=同源非同步（改一处即全改）。
#
# 语义契：剔出集=认知/派发/队列机制自身的自管类票（唤知道件，施工道
# 不该拣——修派生机件之机件票归唤知自裁面）。剔除按 slug 前缀族。
#
# 收窄史（工单#53878 候选②小步止血）：landq 族剔出项删除——产线取证
# 2026-12-01：slug=landq-* 票全为修修/验戳工单（landq-receipt-cjk-
# delimiter=land_queue.sh 码修、landq-noise-rebase-stamp*=验戳运维、
# landq-starved-rework-aware=探针码修），无一自域机制票；裸前缀族
# 误伤实证 #53770 dispatchable=true 却永不可拣被迫重立#53871 绕行。
# 防线契（候选③补充）：非自域票立案禁用本表保留前缀——slug 首词
# 撞表者=机制票误判归唤知道，立案面须另择名（如 stamp-53394-* 形）。
SELFDOMAIN_SLUG_RE='^工单/(dispatch|spawn|runbook|selfwatch|self-|stall|stuck|session|seat|pin-refuse|queue|host-consol|close-finality|meta-|digest-|canon|kb-|org-|frame|probe|watch|beat|ticket-|worker-|cognition-|audit-|review-|lease|monologue|alert|feed-)'
