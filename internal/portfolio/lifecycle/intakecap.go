// intakecap.go —— WIP帽背压探针拍（工单O-68300 件A——机制票 P-A：
// 进水口机械背压，盒内零认知成本）：hunger.Sensor.ProbeIntakeCap
// 独立 15min 慢拍槽（paramIntakeLoop/riskunitShadowLoop 同型——
// ctx 界内协程非野径；hungerTick 6h 同槽拍距不够快故不入本拍）。
// 探针只写 ops_event 观测信号行（intake_freeze/intake_resume+三辅数），
// dispatch_worker.sh 件A闸机械消费——探测薄壳不分类不起草（五环律）。
package lifecycle

import (
	"context"
	"log"
	"time"
)

// intakeCapEvery 背压探针拍距（工单钉值 15min——在飞支帽粒度需分钟级
// 背压；var=测试面覆写锚，生产值不动）。
var intakeCapEvery = 15 * time.Minute

// intakeCapLoop 背压探针拍：拉起即首拍（hungerLoop 同律——部署即首侦，
// 首拍再等 +15min 是起表副作用非设计意图）；败情自报不拖拍。
func (r *Runner) intakeCapLoop(ctx context.Context) {
	tk := time.NewTicker(intakeCapEvery) // sched-exempt-ok 背压探针钉拍距15min（机械三数零LLM——事件径结构性失明段兜底）
	defer tk.Stop()
	r.intakeCapTick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			r.intakeCapTick(ctx)
		}
	}
}

// intakeCapTick 单拍：探针败=log+升件自报（hungerTick 同款败情隔离位——
// 探针自身病不拖主环，本拍自身终结）。
func (r *Runner) intakeCapTick(ctx context.Context) {
	if err := r.sensor.ProbeIntakeCap(ctx); err != nil {
		log.Printf("[lifecycle] intakecap 背压探针败: %v", err)
		r.hungerEscalate(ctx, "intakecap_probe", err)
	}
}
