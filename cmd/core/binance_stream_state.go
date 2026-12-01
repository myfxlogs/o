// binance_stream_state.go —— Binance 用户流余额缓存态/落账件（棘轮拆分——
// binance_stream.go 保会话/事件消费主径，本件承状态与持久化小函数）。
package main

import (
	"sync"
	"time"
)

// binanceStreamState 流宿主态（余额缓存+断供旗——WS 读协程写/beat
// 协程读，互斥锁护）。
type binanceStreamState struct {
	mu        sync.Mutex
	balances  map[string][2]float64 // ccy→{free,locked}
	seeded    bool                  // 全账户快照已播种——未播种的 balanceUpdate 只补内存禁落缓存行
	lastEvent time.Time
	down      bool // 断供旗（feed断更 行一次报/恢复复位）
}

func (st *binanceStreamState) snapshotBalances() map[string]any {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make(map[string]any, len(st.balances))
	for ccy, bl := range st.balances {
		out[ccy] = map[string]float64{"free": bl[0], "locked": bl[1]}
	}
	return out
}
