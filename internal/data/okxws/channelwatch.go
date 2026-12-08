// channelwatch.go —— O-78593 OKX 公共 WS 分频道活性看门：
// 全局帧戳只证连接活，单频道订阅死会被他频道流量掩盖；本件按频道记戳
// 并供连接看门狗超龄重连。
package okxws

import (
	"time"

	"o/internal/platform/legset"
)

// expectedFastChannels 本连接应高频出帧频道集（funding/liquidation 稀疏不入；
// tickers 只在活跃集非空时纳入——空仓/零提案期静默合法）。mark/index
// 期望必须镜像 subscribeArgsFull 的真实订阅面：显式宇宙若只有现货/只有
// SWAP，未订频道不得误判死空转重连。
func (c *Collector) expectedFastChannels(syms []string, subTick map[string]bool) []string {
	out := []string{}
	if len(subTick) > 0 {
		out = append(out, "tickers")
	}
	if c.FullSub {
		mark, index := false, false
		for _, s := range syms {
			switch {
			case legset.IsSwapInst(s), legset.DatedFutRe.MatchString(s):
				mark = true
			default:
				index = true
			}
		}
		if mark {
			out = append(out, "mark-price")
		}
		if index {
			out = append(out, "index-tickers")
		}
	}
	if len(c.depth5Syms) > 0 && c.ctvFeed != nil {
		out = append(out, "books5")
	}
	return out
}

// armChannel 频道列入期望集时起表（首帧宽限窗——动态加订不得
// 因 chanLast 缺席在下一拍被误杀；真帧再由 noteChannel 续鲜）。
func (c *Collector) armChannel(ch string) {
	if ch == "" {
		return
	}
	c.chanMu.Lock()
	if c.chanLast == nil {
		c.chanLast = make(map[string]time.Time)
	}
	c.chanLast[ch] = time.Now()
	c.chanMu.Unlock()
}

// disarmChannel 频道退出期望集时撤表（空仓/零提案期 tickers 静默合法，
// 重入活跃集须重新起表而非吃上次陈旧戳）。
func (c *Collector) disarmChannel(ch string) {
	c.chanMu.Lock()
	delete(c.chanLast, ch)
	c.chanMu.Unlock()
}

// noteChannel 业务帧分频道活性戳（解析/写谓词/节流前计——帧到即证订阅活；
// 下游 ctval 缺或写闸拒落不是订阅死，重连修不了也不应空转）。
func (c *Collector) noteChannel(ch string) {
	if ch == "" {
		return
	}
	c.chanMu.Lock()
	if c.chanLast == nil {
		c.chanLast = make(map[string]time.Time)
	}
	c.chanLast[ch] = time.Now()
	c.chanMu.Unlock()
}

// deadFastChannels 分频道静默面（超阈即 reconnect 重置订阅——部分频道死
// 不再被其他频道帧流掩盖）。
func (c *Collector) deadFastChannels(syms []string, subTick map[string]bool, idle time.Duration) []string {
	c.chanMu.Lock()
	defer c.chanMu.Unlock()
	var out []string
	for _, ch := range c.expectedFastChannels(syms, subTick) {
		last, ok := c.chanLast[ch]
		if !ok || time.Since(last) > idle {
			out = append(out, ch)
		}
	}
	return out
}
