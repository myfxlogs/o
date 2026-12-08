// replay.go —— 历史单复盘拍接线（O-70780——教训矿工同族日级慢拍）：
// hunger.ReplayOrders 复盘器激活径。独立 ticker 节拍 24h（票面钦日级
// ——记忆面非急诊，同 minerLoop 12h 慢拍槽先例：ctx 界内协程、拉起即
// 首拍=部署即回放当前 30d 窗非干等一日、败=log+升件自报不拖主拍）。
package lifecycle

import (
	"context"
	"fmt"
	"log"
	"time"
)

// replayBeatEvery 复盘拍周期（var=测试面覆写锚——生产值票面钦定不动）。
var replayBeatEvery = 24 * time.Hour

// replayLoop 复盘拍：minerLoop 同构 ctx 界内协程——进 ticker 前先跑
// 一次 replayTick（部署即首拍回放当前窗），之后照旧 replayBeatEvery
// 复拍。
func (r *Runner) replayLoop(ctx context.Context) {
	t := time.NewTicker(replayBeatEvery) // sched-exempt-ok 慢拍记忆面（日级复盘窗聚类天然期界）
	defer t.Stop()
	r.replayTick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			r.replayTick(ctx)
		}
	}
}

// replayTick 单拍：ReplayOrders 回放窗；败情自报不拖主拍——本拍自身终结。
func (r *Runner) replayTick(ctx context.Context) {
	rep, err := r.sensor.ReplayOrders(ctx)
	if err != nil {
		log.Printf("[lifecycle] replaytick 败: %v", err)
		r.replayEscalate(ctx, err)
		return
	}
	if rep != nil && (len(rep.Lessons) > 0 || rep.Judged > 0) {
		log.Printf("[lifecycle] replaytick 窗=%dd 已平=%d 可判=%d 判错账疑=%d 教训pending×%d",
			rep.WindowDays, rep.Closed, rep.Judged, len(rep.Wrongish), len(rep.Lessons))
	}
}

// replayEscalate 败情自报升件行（minerEscalate 同构——写败/
// LIFECYCLE-REPLAY 判例键，note 前缀同窗 24h 至多一行；自报行自身
// 写败=静默退）。
func (r *Runner) replayEscalate(ctx context.Context, cause error) {
	if _, err := r.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope)
		SELECT $1,'升件',$2,$3,'写败','LIFECYCLE-REPLAY'
		WHERE NOT EXISTS (SELECT 1 FROM ops_event
			WHERE event='升件' AND note LIKE $4 AND ts>now()-interval '24 hours')`,
		hungerSeat, "", fmt.Sprintf("replaytick 败: %v", cause),
		"replaytick 败%"); err != nil {
		log.Printf("[lifecycle] replaytick 自报行落败（结构性限度静默退）: %v（原败: %v）", err, cause)
	}
}
