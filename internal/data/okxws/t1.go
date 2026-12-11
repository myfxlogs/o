// t1.go —— O-100007 CN-005 T1 一周数据面：分钟级 K 线臂。
// ①连续面：klineSync 扩 cohort×{candle1m,candle5m} 订阅（business 端点
//
//	同 candle1D 径——帧走 handle→parseCandle→queue→writer 同幂等写面，
//	store.go 按 bar 路由 md_klines_1m/md_klines_5m 超表）。
//
// ②回填面：t1BackfillLoop 单线程分页臂——cohort（app_config md.t0.cohort
//
//	册，O-100006 persistCohort 产物；缺席=臂闲）×{1m,5m} history-candles
//	before 游标回填至 retention 窗（1m=90d/5m=1y），状态落 md_t1_backfill
//	断点续传；done 后转尾愈模式（每扫拉最新页 have-check 补断连窗缺齿，
//	同 klineback 1D 律）。空洞=相邻 confirm=1 间隔>周期且双端老于宽限
//	→md_t1_gap 记档（禁 forward-fill——缺=缺）。
//
// 写径纪律：K线回填走 queue 同径（writer 单写者——md_klines 先例）；
// OI/资金费史臂直写 pool（OIPoller 先例——慢变量批写非 tick 流）。
package okxws

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	t1PageGap    = 300 * time.Millisecond // 分页限速（~3.3req/s——OKX 20req/2s 界内保守半速）
	t1SweepPause = 5 * time.Second        // 全扫间歇（单线程臂自 paced）
	t1IdleEvery  = 60 * time.Second       // cohort 缺席/空集重试节拍
	t1PageLimit  = 100                    // history-candles 单页上限
	t1GapGrace   = 30 * time.Minute       // 空洞判据宽限——近端未收线簇不误判
)

// t1KlineBars T1 K线周期集（bar 名=频道后缀=candle<bar>）。
var t1KlineBars = []string{"1m", "5m"}

// t1Window 回填窗（spec：1m raw 90d / 5m·OI 1y / 资金费 venue 界内 730d
// 拉满——回填深度对齐 retention/史面保留实证）。
func t1Window(bar string) time.Duration {
	switch bar {
	case "5m", "oi5m":
		return 365 * 24 * time.Hour
	case "fund":
		return 730 * 24 * time.Hour
	}
	return 90 * 24 * time.Hour
}

// t1BarMs 周期毫秒（空洞判据间距）。
func t1BarMs(bar string) int64 {
	if bar == "5m" {
		return 300_000
	}
	return 60_000
}

// t1Table bar→超表名（store.go 路由同源——两处必须同判）。
func t1Table(bar string) string {
	switch bar {
	case "1m":
		return "md_klines_1m"
	case "5m":
		return "md_klines_5m"
	}
	return ""
}

// t1SeriesKey 回填序列键（inst|bar——bar 词表 1m/5m/oi5m/fund）。
func t1SeriesKey(inst, bar string) string { return inst + "|" + bar }

func t1SplitKey(key string) (inst, bar string) {
	i := strings.LastIndex(key, "|")
	if i < 0 {
		return key, ""
	}
	return key[:i], key[i+1:]
}

// t1BackfillLoop T1 回填主循环：cohort 在→每轮全序列各进一页（自 paced
// 限速）；cohort 缺席→60s 重试。done 序列转尾愈（klineStep 内分派）。
// O-100021 双判闸：T1Surface 宿主标记缺席=臂不启（SG 瘦件结构性归零）；
// 表存在实证未备=臂闲长拍重试（60s——迁移在途/部署错位窗自复不装死）。
func (c *Collector) t1BackfillLoop(ctx context.Context) {
	if !c.T1Surface {
		log.Printf("[okxws] t1 回填臂停（T1Surface 未置——非 T1 宿主装配，O-100021 宿位闸）")
		return
	}
	if c.restGet == nil {
		log.Printf("[okxws] t1 回填臂停（restGet 未注——装配层 AttachRestGet 缺）")
		return
	}
	for ctx.Err() == nil {
		pause := t1SweepPause
		if !c.t1TablesReady(ctx) {
			pause = t1IdleEvery
			log.Printf("[okxws] t1 回填臂让位（md_1122 表面未在册——宿主非 T1 写域）")
		} else {
			cohort, err := c.t1Cohort(ctx)
			if err != nil {
				log.Printf("[okxws] t1 cohort 读败（本轮让位）: %v", err)
			} else if len(cohort) == 0 {
				log.Printf("[okxws] t1 cohort 空集（md.t0.cohort 未产——臂闲）")
			} else {
				c.t1Sweep(ctx, cohort)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause): // sched-exempt-ok 扫间歇（自 paced 回填臂非事件源）
		}
	}
}

// t1Sweep 单轮：载全态→逐序列一步（K线臂+史臂分派）→落态。序列序=
// cohort 序×bar 序——确定性遍历利于复现/审计。
func (c *Collector) t1Sweep(ctx context.Context, cohort map[string]string) {
	states, err := c.t1LoadStates(ctx)
	if err != nil {
		c.rej.Inc("t1_state_err")
		log.Printf("[okxws] t1 状态载入败（本轮让位）: %v", err)
		return
	}
	insts := make([]string, 0, len(cohort))
	for inst := range cohort {
		insts = append(insts, inst)
	}
	sort.Strings(insts)
	for _, inst := range insts {
		if ctx.Err() != nil {
			return
		}
		for _, bar := range t1KlineBars {
			c.t1KlineStep(ctx, inst, bar, c.t1StateOf(states, inst, bar))
			select {
			case <-ctx.Done():
				return
			case <-time.After(t1PageGap): // sched-exempt-ok venue 分页限速（REST 退避非事件源）
			}
		}
		if cohort[inst] == "swap" {
			c.t1OiStep(ctx, inst, c.t1StateOf(states, inst, "oi5m"))
			select {
			case <-ctx.Done():
				return
			case <-time.After(t1PageGap): // sched-exempt-ok venue 分页限速（REST 退避非事件源）
			}
			c.t1FundStep(ctx, inst, c.t1StateOf(states, inst, "fund"))
			select {
			case <-ctx.Done():
				return
			case <-time.After(t1PageGap): // sched-exempt-ok venue 分页限速（REST 退避非事件源）
			}
		}
	}
}

// t1StateOf 序列态取/建（windowStart 首建=now-保留窗——回填深度=retention）。
func (c *Collector) t1StateOf(states map[string]*t1State, inst, bar string) *t1State {
	key := t1SeriesKey(inst, bar)
	if st, ok := states[key]; ok {
		return st
	}
	st := &t1State{windowStart: time.Now().UTC().Add(-t1Window(bar))}
	states[key] = st
	return st
}

// t1FetchPage 单页 REST 拉取（before 游标——nil=最新页）。
func (c *Collector) t1FetchPage(ctx context.Context, path string) ([]json.RawMessage, error) {
	raw, err := c.restGet(ctx, path)
	if err != nil {
		return nil, err
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("t1 页解析败: %w", err)
	}
	return rows, nil
}

// t1KlineStep K线序列单步：!done=回填页（before=cursor 翻旧）；
// done=尾愈页（最新页 have-check 补缺）。confirm=1 才入队（形成中帧
// 归 WS 臂——klineback 同律）。
func (c *Collector) t1KlineStep(ctx context.Context, inst, bar string, st *t1State) {
	path := fmt.Sprintf("/api/v5/market/history-candles?instId=%s&bar=%s&limit=%d",
		inst, bar, t1PageLimit)
	if !st.done && st.cursorMs != nil {
		path += "&before=" + strconv.FormatInt(*st.cursorMs, 10)
	}
	rows, err := c.t1FetchPage(ctx, path)
	if err != nil {
		st.lastErr = err.Error()
		c.rej.Inc("t1_backfill_err")
		c.t1SaveState(ctx, inst, bar, st)
		return
	}
	st.lastErr = ""
	if len(rows) == 0 {
		st.done = true
		c.t1SaveState(ctx, inst, bar, st)
		return
	}
	var candles []*klineRow
	minMs := int64(1<<62 - 1)
	for _, e := range rows {
		var a []string
		if err := json.Unmarshal(e, &a); err != nil || len(a) < 9 {
			continue
		}
		ms, _ := strconv.ParseInt(a[0], 10, 64)
		if ms > 0 && ms < minMs {
			minMs = ms
		}
		if k := parseCandle(inst, bar, e); k != nil && k.confirm {
			k.hist = true // 回填臂产出标记——rows_written 落账计数只认 hist（尾愈同 slice 共享）
			candles = append(candles, k)
		}
	}
	if minMs == int64(1<<62-1) {
		st.done = true // 页全坏=venue 侧无可翻——触底
		c.t1SaveState(ctx, inst, bar, st)
		return
	}
	// 进度守卫：cursor 未前进=before 参未被 venue 认（防死循环）。
	if st.cursorMs != nil && minMs >= *st.cursorMs {
		st.done = true
		st.lastErr = "no_progress"
		c.t1SaveState(ctx, inst, bar, st)
		return
	}
	if st.done {
		c.t1TailHeal(ctx, inst, bar, st, candles)
		return
	}
	// 空洞判据：confirm=1 序升序，相邻间隔>周期且双端老于宽限。
	if len(candles) > 0 {
		c.t1ScanGaps(ctx, inst, bar, candles)
		// 跨页边界洞：edge=上轮页最老 confirm（较新界）vs 本页最新 confirm
		// （较老界——翻页衔接缝；本页更旧故 edge 恒为 newerTs）。
		if st.edgeTs != nil {
			c.t1ScanGapPair(ctx, inst, bar, *st.edgeTs, candles[0].ts)
		}
		oldest := candles[len(candles)-1].ts // rows 新→旧序，末=最老
		if st.edgeTs == nil || oldest.Before(*st.edgeTs) {
			st.edgeTs = &oldest
		}
	}
	for _, k := range candles {
		if k.ts.Before(st.windowStart) {
			continue // 出窗行不入库（retention 前缘外）
		}
		select {
		case c.queue <- rowItem{kline: k}:
		case <-ctx.Done():
			return
		}
	}
	st.cursorMs = &minMs
	st.pages++
	if !time.UnixMilli(minMs).UTC().After(st.windowStart) {
		st.done = true // 翻至窗底=回填完成（后续尾愈接管）
	}
	c.t1SaveState(ctx, inst, bar, st)
}
