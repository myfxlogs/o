// btcwatch.go —— BTC 决策点阈值升件探针拍（工单O-70350——业主令
// 2026-12-07「60K=决策点非自动开仓点」）：hunger.Sensor.
// ProbeBtcResumeWatch 独立 5min 慢拍槽（intakeCapLoop 同型——
// ctx 界内协程非野径；hungerTick 6h 同槽拍距对触价粒度太粗故不入
// 本拍）。探针只写 ops_event 升件行+app_config 沿态件——只报不裁，
// 对冲恢复裁决归业主（hedge.paused 翻回=directiveGate/业主径）。
package lifecycle

import (
	"context"
	"log"
	"time"
)

// btcWatchEvery 阈值 watch 拍距（钉值 5min——触价粒度需分钟级；
// var=测试面覆写锚，生产值不动）。
var btcWatchEvery = 5 * time.Minute

// btcWatchLoop 阈值 watch 拍：拉起即首拍（hungerLoop 同律——部署即
// 首侦，首拍再等 +5min 是起表副作用非设计意图）；败情自报不拖拍。
func (r *Runner) btcWatchLoop(ctx context.Context) {
	tk := time.NewTicker(btcWatchEvery) // sched-exempt-ok 阈值watch钉拍距5min（机械价判零LLM——事件径结构性失明段兜底）
	defer tk.Stop()
	r.btcWatchTick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			r.btcWatchTick(ctx)
		}
	}
}

// btcWatchTick 单拍：探针败=log+升件自报（hungerTick 同款败情隔离位——
// 探针自身病不拖主环，本拍自身终结）。
func (r *Runner) btcWatchTick(ctx context.Context) {
	if err := r.sensor.ProbeBtcResumeWatch(ctx); err != nil {
		log.Printf("[lifecycle] btcwatch 阈值watch探针败: %v", err)
		r.hungerEscalate(ctx, "btcwatch_probe", err)
	}
}
