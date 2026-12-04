// Package probeinfo —— 探针信息档专用表写径（工单O-60840 容量裁定）：
// 信息档不入 ops_event 事实账——高频观察帧走 probe_info（fin_0327）
// 同键幂等首写赢+60d 保留窗；ops_event 只收升件/处置等事件帧
// （升件径仍归 escpost 唯一 Go 径，本包只管信息档面）。
//
// 三件：Seen=窗内已见键批查（重启零内存依赖——同原 ops_event scope
// 对账径平移）；Record=单帧落账（ON CONFLICT DO NOTHING——并发/
// 重启重复同键静默幂等）；Prune=保留窗顺手清（每拍调用，
// DELETE ts<now()-60d——60d>各探 dedup 窗 30/40d 留余量，
// 删早于对账窗=复写洞）。
package probeinfo

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RetentionDays 保留窗天数——迁移表注/判据同源钉（改此处须同步
// fin_0327_probe_info.sql 头注与域册注释口径）。
const RetentionDays = 60

// Seen 窗内已见 skey 批查——返回 map[skey]bool。读败 err 上抛，
// 调用方按原 scope 对账同判例处理（fail-open 空图+PK 幂等兜底，
// 重复键 DO NOTHING 不双写）。
func Seen(ctx context.Context, pool *pgxpool.Pool, src string, window time.Duration) (map[string]bool, error) {
	out := map[string]bool{}
	rs, err := pool.Query(ctx,
		`SELECT skey FROM probe_info WHERE src=$1 AND ts>now()-make_interval(secs=>$2)`,
		src, window.Seconds())
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	for rs.Next() {
		var s string
		if rs.Scan(&s) == nil {
			out[s] = true
		}
	}
	return out, rs.Err()
}

// Record 单帧落账——PK(src,skey) 首写赢（DO NOTHING 不刷新 ts——
// 保留窗自首见起算）。写败 err 上抛由调用方记日志让位下拍。
func Record(ctx context.Context, pool *pgxpool.Pool, src, skey, note string) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO probe_info(src,skey,note) VALUES($1,$2,$3)
		 ON CONFLICT (src,skey) DO NOTHING`, src, skey, note)
	return err
}

// Prune 保留窗顺手清——每拍调用（拍距内自清无外部终端）。
// 败=静默退（清窗非判据面——下拍再试，不阻断信息档写径）。
func Prune(ctx context.Context, pool *pgxpool.Pool, src string) {
	_, _ = pool.Exec(ctx,
		`DELETE FROM probe_info WHERE src=$1 AND ts<now()-make_interval(days=>$2)`,
		src, RetentionDays)
}
