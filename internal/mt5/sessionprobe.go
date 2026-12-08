// sessionprobe.go —— O-70740 会话活性探针（conn 级半开检出径）：
// OnQuote 死流看门狗只管「实报价帧龄」——conn 半开（对端不发 FIN，
// Recv 永阻不返 err）在报价活跃窗由看门狗 ≤dead 阈兜住，但检出
// 延迟=死流阈量级（缺省 300s）；周末/薄市报价合法静默期看门狗
// 本就按静默判死收尸（行为不变——本探针不改判据只加检出面）。
// 本探针=周期 unary AccountSummary 真值探活（CallCtx 90s 预算内
// 必返成败——半开 conn 在预算窗内显式败）：连续 sessProbeFailsFail
// 拍败=判会话死，经 profitErr 通道送真因+cancel 收尸走 session()
// 正常死法退→外层退避重连换血（复挂序 sessTok+CheckAlive 不动）。
// unary 探活与持仓态解耦——空仓静默期（OnOrderProfit/OnOrderUpdate
// 事件流合法零帧）探针照跑不误判（流帧龄判据在事件流上结构性不可
// 用——无变动≠流死，此系 spec 取证定性③语义面）。
package mt5

import (
	"context"
	"fmt"
	"log"
	"time"
)

const (
	// sessProbeEveryDef 活性探针拍距缺省——60s：半开 conn 检出界
	// ≈拍距+RPC预算量级（远优于死流阈 300s 下限），unary 负载
	// 每会话 1req/min 量级可忽略。
	sessProbeEveryDef = 60 * time.Second
	// sessProbeFailsFail 连败判死阈——2 拍：单拍瞬断（网关重启/
	// 网络抖动）不炸会话，连续败=conn 级死实锤。
	sessProbeFailsFail = 2
)

// livenessLoop 会话活性探针环——sessCtx 绑定会话命（随 session()
// 收尸自退）。probe=unary 活性读（生产=cl.AccountSummary——CallCtx
// 预算内必返；桩测注假探针）。连败判死经 profitErr 送真因（先于
// cancel——quoteConsume 归因序保住探针判词）+cancel 收尸。
// profitErr 发送 select-ctx 双避（缓冲满+会话已死=不堵探针 goroutine）。
func (c *Collector) livenessLoop(ctx context.Context, probe func(context.Context) error,
	venue string, profitErr chan<- error, cancel context.CancelFunc) {
	every := sessProbeEveryDef
	if c.cfg != nil {
		if v, err := c.cfg.GetFloat("mt5.sess_probe_every"); err == nil && v > 0 {
			every = time.Duration(v * float64(time.Second))
		}
	}
	fails := 0
	t := time.NewTicker(every) // sched-exempt-ok 会话内活性探针拍（非独立轮询器——同会话细胞随流生死）
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := probe(ctx); err != nil {
			fails++
			if fails >= sessProbeFailsFail {
				log.Printf("[mt5] %s 会话活性探针连败 %d 拍（%v）——判死收尸重连", venue, fails, err)
				select {
				case profitErr <- fmt.Errorf("会话活性探针连败: %w", err):
				case <-ctx.Done():
				}
				cancel()
				return
			}
			log.Printf("[mt5] %s 会话活性探针败 %d/%d: %v", venue, fails, sessProbeFailsFail, err)
			continue
		}
		fails = 0
	}
}
