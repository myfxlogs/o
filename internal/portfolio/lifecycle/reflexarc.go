// reflexarc.go —— O-69090 第一层机器反射弧拍接线（spec 钦定生物反射弧
// 模型——「脊髓缩手不等大脑」：失血型枚举表驱动零裁量停件，秒级/常驻
// 语义下 hungerTick 6h 同槽拍距结构性太慢，独立快拍槽同 intakeCapLoop
// 先例——ctx 界内协程非野径）。探针本体=internal/portfolio/hunger
// ProbeReflexArc（表驱动执行器——判据全在 fin_reflex_arc 册行）。
package lifecycle

import (
	"context"
	"log"
	"time"
)

// reflexArcEvery 反射弧拍距（O-69090——失血型分钟级止血需求；判据窗
// 15-30min 级，1min 拍给 ≤1min 检出时延，var=测试面覆写锚）。
var reflexArcEvery = 1 * time.Minute

// reflexArcLoop 反射弧拍：拉起即首拍（hungerLoop 同律——部署即首侦）；
// 败情自报不拖拍（hungerTick 同款隔离位——反射自身病不拖主环）。
func (r *Runner) reflexArcLoop(ctx context.Context) {
	tk := time.NewTicker(reflexArcEvery) // sched-exempt-ok 反射弧钉拍距1min（机器反射弧秒级语义落地——枚举表五行轻量SQL判据零LLM）
	defer tk.Stop()
	r.reflexArcTick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			r.reflexArcTick(ctx)
		}
	}
}

// reflexArcTick 单拍：探针败=log+升件自报（hungerTick 同款败情隔离位）。
func (r *Runner) reflexArcTick(ctx context.Context) {
	if err := r.sensor.ProbeReflexArc(ctx); err != nil {
		log.Printf("[lifecycle] reflexarc 反射弧探针败: %v", err)
		r.hungerEscalate(ctx, "reflexarc_probe", err)
	}
}
