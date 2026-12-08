#!/usr/bin/env bash
# mig_alloc.sh —— 迁移号中央预约（O-70550②）：fin 链下一空号
#   单原子分配——fin_mig_alloc 分配表（fin_0361）UPDATE...
#   RETURNING 单语句取号，行锁串行化并发取号，撞车在源头消失；
#   号段跳空合法（check_migrations 判重不判连，存量 gap 实证在案）。
#   取代旧径「ls migrations 取 max+1」——读时快照非原子分配，
#   并发必撞（2026-12-07~08 两在飞支同取 fin_0358 实证拆弹×1）。
#
# 用法: scripts/mig_alloc.sh [chain] [who] [note]
#   chain=fin（缺省；md 未开通 rc2——md_* 域启用时对称落）
#   who=预约席位标识（缺省 $USER@host）note=事由附注（可选）
#   stdout 末行 NUM=<NNNN整数>（唯一机读输出）；rc0=取号成
#   rc2=参数/未开通 rc1=库面/仓面败。
#   预约簿记=ops_event 行（seat=施工席 event=簿记——sem_matrix 外
#   说明类不受闸）+ fin_mig_alloc.updated_by/updated_at 留痕双轨；
#   文件名零填 4 位由调用侧格式化：fin_$(printf '%04d' $NUM)_<名>.sql
#
# 桩测缝: O_MIG_PSQL/O_MIG_DSN/O_MIG_ENVF/O_MIG_REPO。
set -uo pipefail

if [ "${1:-}" = "fin" ] || [ "${1:-}" = "md" ]; then CHAIN=$1; shift; fi
CHAIN=${CHAIN:-fin}
WHO=${1:-${USER:-unknown}@$(hostname -s 2>/dev/null || echo '?')}
NOTE=${2:-}
case "$CHAIN" in
	fin) ;;
	*) echo "mig_alloc: chain=$CHAIN 未开通——fin 链先行（O-70550 spec fin号面；md 对称径待 md_* 域启用）" >&2; exit 2;;
esac

REPO="${O_MIG_REPO:-$(git rev-parse --show-toplevel 2>/dev/null)}"
[ -n "$REPO" ] && cd "$REPO" || { echo "mig_alloc: 仓根不可解（O_MIG_REPO/git）" >&2; exit 1; }
ENVF="${O_MIG_ENVF:-/opt/o-research/env}"
DSN="${O_MIG_DSN:-${FIN_PG_DSN:-$(grep '^FIN_PG_DSN=' "$ENVF" 2>/dev/null | cut -d= -f2- | tr -d '"')}}"
PSQL="${O_MIG_PSQL:-psql}"
[ -n "$DSN" ] || { echo "mig_alloc: DSN 不可解（O_MIG_DSN/FIN_PG_DSN/$ENVF 缺）" >&2; exit 1; }

# 种子兜底（分配表缺席/行被清的异常面）=仓内文件 max ∪ 库内
# schema_migrations max 双取大+1——宁高勿低（跳空合法，低了才撞号）。
repo_max=$(ls migrations/fin_*.sql 2>/dev/null | sed -nE 's/.*fin_0*([0-9]+)_.*/\1/p' | sort -n | tail -1)
repo_max=${repo_max:-0}
live_max=$("$PSQL" "$DSN" -qAt -c "SELECT COALESCE(max(version),0) FROM schema_migrations" 2>/dev/null | tr -d '[:space:]')
live_max=${live_max:-0}
case "$repo_max" in ''|*[!0-9]*) repo_max=0;; esac
case "$live_max" in ''|*[!0-9]*) live_max=0;; esac
SEED=$(( (repo_max > live_max ? repo_max : live_max) + 1 ))

WHOQ=$(printf '%s' "$WHO" | sed "s/'/''/g")
# 两语句单 -c 隐式事务=原子对：①幂等种子行（ON CONFLICT 只在缺席时落，
#   种子值仅兜底——常态行已在）；②UPDATE...RETURNING 行锁串行化取号，
#   并发会话各持行锁顺序过——号不重号不漏。
ENSURE="INSERT INTO fin_mig_alloc(chain,next_no,updated_by)
	VALUES('$CHAIN',$SEED,'$WHOQ') ON CONFLICT (chain) DO NOTHING;
UPDATE fin_mig_alloc SET next_no=next_no+1, updated_at=now(), updated_by='$WHOQ'
	WHERE chain='$CHAIN' RETURNING next_no-1;"

NUM=""
for _try in 1 2 3; do
	# 多语句 -c 输出含命令标签（INSERT 0 1/UPDATE 1）——只取纯数字行=RETURNING 值
	OUT=$("$PSQL" "$DSN" -qAt -c "$ENSURE" 2>/dev/null | grep -E '^[0-9]+$' | tail -1) # tolerate: 败=空→重试判
	case "$OUT" in ''|*[!0-9]*) sleep 1;; *) NUM=$OUT; break;; esac
done
[ -n "$NUM" ] || { echo "mig_alloc: 取号败（fin_mig_alloc 表/行缺席或库面不可达——迁移 fin_0361 未落？）" >&2; exit 1; }

# 本地撞号自检——号已中央登记但本树同号文件在案=必撞，顺延再取
# （上限 50 跳——号段跳空合法；跨支不可见文件残面由 check_migrations
#   撞号闸+预约簿记行兜底）。
_skip=0
while ls migrations/fin_*.sql 2>/dev/null | grep -qE "fin_0*${NUM}_[^/]*\.sql$"; do
	_skip=$((_skip+1))
	[ "$_skip" -le 50 ] || { echo "mig_alloc: 连续本地撞号>50（NUM=$NUM 起）——人工核 migrations/ 目录" >&2; exit 1; }
	echo "mig_alloc: 号 $NUM 本地已占（migrations/fin_*_${NUM}_* 在案）——顺延再取" >&2
	OUT=$("$PSQL" "$DSN" -qAt -c "UPDATE fin_mig_alloc SET next_no=next_no+1, updated_at=now(), updated_by='$WHOQ'
		WHERE chain='$CHAIN' RETURNING next_no-1;" 2>/dev/null | grep -E '^[0-9]+$' | tail -1) # tolerate: 败=空→下轮判
	case "$OUT" in ''|*[!0-9]*) echo "mig_alloc: 顺延取号败" >&2; exit 1;; *) NUM=$OUT;; esac
done

# 预约簿记=ops_event 行（说明类事件矩阵外不受闸）+ 表内留痕双轨
NROW="迁移预约 chain=$CHAIN num=$NUM who=$WHO ${NOTE:+note=$NOTE}——O-70550 中央预约径（替代 ls max+1 读时快照）"
NROW_SQL=$(printf '%s' "$NROW" | sed "s/'/''/g")
"$PSQL" "$DSN" -qAt -c "INSERT INTO ops_event(seat,event,ticket,note)
	VALUES('施工席','簿记','','$NROW_SQL')" >/dev/null 2>&1 \
	|| echo "mig_alloc: ⚠️ ops_event 簿记行写败（取号已成——下拍可补）" >&2

echo "NUM=$NUM"
