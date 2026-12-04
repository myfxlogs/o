// Package escpost —— 升件落账唯一 Go 径（工单#47357 写径统一件）：
// 票抑闸+窗内未销去重+INSERT 三段单源——cmd/core escInsert 与
// internal/ledger diff_brief 同消费，Go 面禁各写裸 INSERT
// （.sh 面归一=scripts/ops_esc() fin_0228 函件，两轨即本包+函件）。
package escpost

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TicketSuppressed 票抑判据（feed_esc.go escInsert 同源谓词单源化）：
// scope 有开工单（30d 内 event='工单' note 载 scope=<scope>，act='close'
// 未销，且期限未过∨未挂起）→true 静默让位——持续条件转票后探针不再
// 重火，票自载期限管催。读败=false=fail-open（升件优先于抑——同原判例）。
func TicketSuppressed(ctx context.Context, pool *pgxpool.Pool, scope string) bool {
	var tick int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event t
		WHERE t.event='工单' AND t.ts>now()-interval '30 days'
		AND t.note ~ ('(^|[^a-zA-Z0-9_])scope='||$1||'([^a-zA-Z0-9_]|$)')
		AND NOT EXISTS (SELECT 1 FROM ops_event_act a
				WHERE a.rel=t.id AND a.act='close' AND a.ts>t.ts)
		AND (t.ts + COALESCE((substring(t.note from '期限=([0-9]+)h'))::int,24)*interval '1 hour' > now()
			OR NOT EXISTS (SELECT 1 FROM ops_event_act s
				WHERE s.rel=t.id AND s.ts>t.ts AND s.act='suspend'))`,
		scope).Scan(&tick); err != nil {
		return false
	}
	return tick > 0
}

// UndamagedExists 窗内未销升件判据（diff_brief 内联 dedup 单源化）：
// 同 class+scope 窗内有「升件」行且无后续「升件#<id>」/「升件#<a>-<b>」
// 引证销案行→true=复升抑（销案后差仍在/新差=新事证重升——未销才抑）。
// err=读败——调用方按 fail-closed 让位（不落行防刷屏，同原判例）。
func UndamagedExists(ctx context.Context, pool *pgxpool.Pool, class, scope string, window time.Duration) (bool, error) {
	var open int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event e
		WHERE e.event='升件' AND e.esc_class=$1 AND e.esc_scope=$2
		AND e.ts>now()-make_interval(secs=>$3)
		AND NOT EXISTS (SELECT 1 FROM ops_event x2 WHERE x2.ts>e.ts
			AND x2.note LIKE '%升件#%'
			AND (x2.note ~ ('升件#'||e.id::text||'([^0-9]|$)')
				OR EXISTS (SELECT 1 FROM regexp_matches(x2.note,'升件#(\d+)-(\d+)','g') AS m(mm)
					WHERE e.id BETWEEN mm[1]::bigint AND mm[2]::bigint)))`,
		class, scope, window.Seconds()).Scan(&open)
	if err != nil {
		return false, err
	}
	return open > 0, nil
}

// Insert 升件落账统一径：票抑闸→（dedupWindow>0 时）窗内未销去重→
// INSERT ops_event(seat='探测席',event='升件',esc_class,esc_scope)。
// 返回 inserted=是否真落行（抑/去重/写败均 false——写败 err 上抛，
// 读面判据败按各自判例：票抑读败 fail-open 照插，去重读败 fail-closed
// 不插）。dedupWindow=0=只走票抑（coreService escInsert 原行为）。
func Insert(ctx context.Context, pool *pgxpool.Pool, class, scope, note string, dedupWindow time.Duration) (bool, error) {
	if TicketSuppressed(ctx, pool, scope) {
		return false, nil
	}
	if dedupWindow > 0 {
		dup, err := UndamagedExists(ctx, pool, class, scope, dedupWindow)
		if err != nil || dup {
			return false, err // 读败/已在案=不落（fail-closed 防刷屏）
		}
	}
	_, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		VALUES('探测席','升件','',$1,$2,$3)`,
		note, class, scope)
	return err == nil, err
}

// Observe 观测档落账径（O-60830 探针火力纪律——信息档不入待决）：
// event='观测' seat='探测席'——矩阵外事件直通（sem_gate 只闸矩阵内
// event），ops_esc_pending 只收 event='升件' 故观测行永不占待决队列；
// esc_class/esc_scope 照填保 fp 对账/分族查询面。票抑/去重闸不走——
// 观测非升件请求，幂等归调用方 fp 纹。返回 inserted=是否真落行。
func Observe(ctx context.Context, pool *pgxpool.Pool, class, scope, note string) (bool, error) {
	_, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		VALUES('探测席','观测','',$1,$2,$3)`,
		note, class, scope)
	return err == nil, err
}
