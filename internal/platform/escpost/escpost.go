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
		WHERE e.event IN ('升件','候票') AND e.esc_class=$1 AND e.esc_scope=$2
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

// escCfgFloat 读 app_config 标量键（O-69200 预算/冷却闸配置面）——
// 键缺席/读败/非正数=0=该闸不启用（fail-open：闸是经济件非安全件，
// 配置缺失不挡升件——与 dedup 读败 fail-closed 防刷屏相反，因预算闸
// 本身就是防刷屏层，读败时放行交给上层 dedup/票抑兜底）。
func escCfgFloat(ctx context.Context, pool *pgxpool.Pool, key string) float64 {
	var v float64
	if err := pool.QueryRow(ctx,
		`SELECT (value#>>'{}')::float8 FROM app_config WHERE key=$1`, key).Scan(&v); err != nil {
		return 0
	}
	return v
}

// EscGate 升件经济闸（O-69200 工单②——公地悲剧根修：每源每类日配额+
// 复火冷却，两闸均 app_config 键控、缺键不启用）：
//
//	① 复火冷却 esc.cooldown_seconds.<class>——同 class+scope 窗内已有
//	  「未销」升件行→复火并观测（返非空原因串）；对象指纹由 scope 内嵌
//	  承载（mkts scope=inst+kind、vcen scope=base+class、对账 scope=
//	  venue+币对——同 scope=同对象同条件）。未销判据=UndamagedExists
//	  同式升件#id 引证——已销后同 scope 复发=新事证放行（与窗内去重
//	  语义对齐：冷却是去重窗下限的类级兜底非终态压）。
//	② 日预算 esc.budget.<class>——今日（UTC 日）同 class「升件」行数
//	  ≥预算→超支降观测。未配键的类不受闸（crit 信号火力不降——
//	  spec 非目标钦定）。
//
// 返回 ""=放行；非空=降级原因（调用方落「观测」行不丢信息）。
func EscGate(ctx context.Context, pool *pgxpool.Pool, class, scope string) string {
	// esc_scope='*'=类级聚合档约定（O-69200 digest 行）——聚合行本身
	// 即合并产物，冷却闸不适用（否则首 digest 会锁死后续 digest 窗）；
	// 日预算仍按 class 计数生效。
	if scope != "*" {
		if cd := escCfgFloat(ctx, pool, "esc.cooldown_seconds."+class); cd > 0 {
			var hit int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event e
				WHERE e.event IN ('升件','候票') AND e.esc_class=$1 AND e.esc_scope=$2
				  AND e.ts>now()-make_interval(secs=>$3)
				  AND NOT EXISTS (SELECT 1 FROM ops_event x2 WHERE x2.ts>e.ts
					AND x2.note LIKE '%升件#%'
					AND (x2.note ~ ('升件#'||e.id::text||'([^0-9]|$)')
						OR EXISTS (SELECT 1 FROM regexp_matches(x2.note,'升件#(\d+)-(\d+)','g') AS m(mm)
							WHERE e.id BETWEEN mm[1]::bigint AND mm[2]::bigint)))`,
				class, scope, cd).Scan(&hit); err == nil && hit > 0 {
				return "复火冷却:同class+scope窗内已有未销升件"
			}
		}
	}
	if b := escCfgFloat(ctx, pool, "esc.budget."+class); b > 0 {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
			WHERE event IN ('升件','候票') AND esc_class=$1
			  AND ts>=date_trunc('day',now())`, class).Scan(&n); err == nil && float64(n) >= b {
			return "日预算超支"
		}
	}
	return ""
}

// Insert 升件落账统一径：票抑闸→（dedupWindow>0 时）窗内未销去重→
// 经济闸（O-69200：复火冷却/日预算，超支=降「观测」行不丢信息）→
// INSERT ops_event(seat='探测席',event='升件',esc_class,esc_scope)。
// 返回 inserted=是否真落行（抑/去重/闸降/写败均 false——写败 err 上抛，
// 读面判据败按各自判例：票抑读败 fail-open 照插，去重读败 fail-closed
// 不插，经济闸读败 fail-open 放行）。dedupWindow=0=只走票抑
// （coreService escInsert 原行为）。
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
	if reason := EscGate(ctx, pool, class, scope); reason != "" {
		Observe(ctx, pool, class, scope, note+"〔esc-gate:"+reason+"〕")
		return false, nil
	}
	// O-70750 分诊路由（fin_0380 单源 ops_triage_event）：业主桶→升件
	// 照现径入 ops_esc_pending；工程桶→候票（候选票面可查不入业主
	// 待办）；机器桶→观测静默记录。分诊读败=fail-open 回落升件原径
	// （升件优先于抑同律——宁可错列桶不可丢告警）。
	var evt string
	if err := pool.QueryRow(ctx,
		`SELECT ops_triage_event($1,$2,$3)`, class, scope, note).Scan(&evt); err != nil {
		evt = "升件"
	}
	switch evt {
	case "升件", "候票":
		_, err := pool.Exec(ctx,
			`INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
			VALUES('探测席',$4,'',$1,$2,$3)`,
			note, class, scope, evt)
		// 候票行 ticket 列同空串——候选票非正式票号。
		return err == nil, err
	default: // 观测=机器桶
		var dup int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
			WHERE event='观测' AND esc_class=$1 AND esc_scope=$2
			  AND ts>now()-interval '24 hours'`, class, scope).Scan(&dup); err == nil && dup > 0 {
			return false, nil // 机器桶窗内已录=静默去重（防周期信号刷屏）
		}
		return Observe(ctx, pool, class, scope, note)
	}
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
