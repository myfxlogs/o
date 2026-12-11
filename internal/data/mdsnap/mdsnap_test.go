package mdsnap

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 10, 12, 0, 30, 0, time.UTC)

func newTestCollector() *Collector {
	c := New(nil, nil, nil)
	c.now = func() time.Time { return testNow }
	return c
}

func testCohort() *Cohort {
	return &Cohort{ComputedTS: testNow, ByInst: map[string]*Member{
		"BTC-USDT":      {InstID: "BTC-USDT", Mkt: "spot", CtVal: 1, Raw: true},
		"BTC-USDT-SWAP": {InstID: "BTC-USDT-SWAP", Mkt: "swap", CtVal: 0.01, Raw: true},
		"AAA-USDT-SWAP": {InstID: "AAA-USDT-SWAP", Mkt: "swap", CtVal: 1},
	}}
}

func TestSelectCohort(t *testing.T) {
	insts := map[string]instRow{
		"BTC-USDT": {instID: "BTC-USDT", mkt: "spot", live: true},
		"ETH-USDT": {instID: "ETH-USDT", mkt: "spot", live: true},
	}
	for i := 0; i < 22; i++ {
		id := "S" + string(rune('A'+i)) + "-USDT-SWAP"
		insts[id] = instRow{instID: id, mkt: "swap", ctVal: 0.1, live: true}
	}
	ticks := map[string]tickRow{
		"BTC-USDT": {volCcy24: 500e6, last: 100000},
		"ETH-USDT": {volCcy24: 300e6, last: 4000},
	}
	for i := 0; i < 22; i++ {
		id := "S" + string(rune('A'+i)) + "-USDT-SWAP"
		ticks[id] = tickRow{volCcy24: float64(1000 + i), last: 10}
	}
	co := selectCohort(insts, ticks, testNow)
	if len(co.Members) != 22 { // 2 spot + 20 swap 帽
		t.Fatalf("成员数=%d 期望 22", len(co.Members))
	}
	if co.ByInst["BTC-USDT"].QuoteVol24 != 500e6 {
		t.Fatalf("BTC-USDT quote=%v 期望 5e8（volCcy24h 直读非×last）", co.ByInst["BTC-USDT"].QuoteVol24)
	}
	if !co.ByInst["SV-USDT-SWAP"].Raw {
		t.Fatal("quote 榜首未入 raw 集")
	}
	if _, ok := co.ByInst["SA-USDT-SWAP"]; ok {
		t.Fatal("quote 末位 swap 误入 cohort")
	}
}

func TestSelectCohortSpotPinAbsent(t *testing.T) {
	insts := map[string]instRow{"BTC-USDT": {instID: "BTC-USDT", mkt: "spot", live: true}}
	for i := 0; i < 3; i++ {
		id := "S" + string(rune('A'+i)) + "-USDT-SWAP"
		insts[id] = instRow{instID: id, mkt: "swap", ctVal: 1, live: true}
	}
	co := selectCohort(insts, map[string]tickRow{}, testNow)
	if _, ok := co.ByInst["ETH-USDT"]; ok {
		t.Fatal("钉定缺席现货被虚构入册")
	}
	if len(co.Members) != 4 {
		t.Fatalf("成员数=%d 期望 4", len(co.Members))
	}
}

func TestParseTradesFrame(t *testing.T) {
	ts := strconv.FormatInt(testNow.UnixMilli(), 10)
	good := `{"instId":"BTC-USDT-SWAP","tradeId":"t1","px":"100.5","sz":"2","side":"buy","ts":"` + ts + `"}`
	bad := `{"instId":"BTC-USDT-SWAP","tradeId":"t2","px":"bad","sz":"2","side":"sell","ts":"` + ts + `"}`
	rows, badN := parseTradesFrame([]json.RawMessage{json.RawMessage(good), json.RawMessage(bad)})
	if len(rows) != 1 || badN != 1 {
		t.Fatalf("rows=%d bad=%d 期望 1/1", len(rows), badN)
	}
	if rows[0].px != 100.5 || rows[0].side != "buy" || !rows[0].ts.Equal(testNow.Truncate(time.Millisecond)) {
		t.Fatalf("行解析错位: %+v", rows[0])
	}
}

func TestParseBooks5Frame(t *testing.T) {
	ts := strconv.FormatInt(testNow.UnixMilli(), 10)
	good := `{"instId":"BTC-USDT-SWAP","bids":[["100","1"],["99","2"]],"asks":[["101","1"]],"ts":"` + ts + `"}`
	row, ok := parseBooks5Frame("BTC-USDT-SWAP", json.RawMessage(good))
	if !ok || row.instID != "BTC-USDT-SWAP" || string(row.bids) == "" {
		t.Fatalf("books5 好帧拒入: %+v", row)
	}
	// 行内 instId 与 arg 不一致=异常帧拒
	mis := `{"instId":"ETH-USDT-SWAP","bids":[["1","1"]],"asks":[["2","1"]],"ts":"` + ts + `"}`
	if _, ok := parseBooks5Frame("BTC-USDT-SWAP", json.RawMessage(mis)); ok {
		t.Fatal("instId 错配帧误入")
	}
	// 空 bids 拒
	empty := `{"instId":"BTC-USDT-SWAP","bids":[],"asks":[["2","1"]],"ts":"` + ts + `"}`
	if _, ok := parseBooks5Frame("BTC-USDT-SWAP", json.RawMessage(empty)); ok {
		t.Fatal("空 bids 帧误入")
	}
}

func tradesFrame(inst, tradeID, px, sz, side string) []byte {
	ts := strconv.FormatInt(testNow.UnixMilli(), 10)
	return []byte(`{"arg":{"channel":"trades","instId":"` + inst + `"},"data":[{"instId":"` + inst +
		`","tradeId":"` + tradeID + `","px":"` + px + `","sz":"` + sz +
		`","side":"` + side + `","ts":"` + ts + `"}]}`)
}

func TestHandleTradesRouting(t *testing.T) {
	c := newTestCollector()
	c.cohort.Store(testCohort())
	// raw 成员（BTC-USDT-SWAP Raw=true）+非 raw（AAA-USDT-SWAP）
	c.handle(tradesFrame("BTC-USDT-SWAP", "t1", "100", "2", "buy"))
	c.handle(tradesFrame("AAA-USDT-SWAP", "t2", "50", "4", "sell"))
	c.handle(tradesFrame("NOT-IN-COHORT", "t3", "1", "1", "buy"))
	// raw 队列：仅 BTC-USDT-SWAP 一行；base_sz=sz×ctVal=2×0.01=0.02
	it, ok := <-c.queue
	if !ok || it.kind != wiRaw {
		t.Fatalf("raw 队列首件错型: %+v", it)
	}
	if it.raw.instID != "BTC-USDT-SWAP" || it.raw.baseSz == nil || *it.raw.baseSz != 0.02 {
		t.Fatalf("raw 行错位: %+v", it.raw)
	}
	// 聚合：两 cohort 成员各一桶（AAA 在 handle 内 aggAdd 过）
	c.aggMu.Lock()
	_, hasAAA := c.aggs["AAA-USDT-SWAP"]
	_, hasBTC := c.aggs["BTC-USDT-SWAP"]
	c.aggMu.Unlock()
	if !hasAAA || !hasBTC {
		t.Fatal("非 raw 成员聚合缺失")
	}
	// 队列里应有 1 raw + 0 agg（同分钟桶未跨界不冲刷——agg 在 flush 时才落队）
	if qlen := len(c.queue); qlen != 0 {
		t.Fatalf("队列残余=%d 期望 0（agg 待分钟拍）", qlen)
	}
}

func TestAggRolloverAndFlush(t *testing.T) {
	c := newTestCollector()
	c.cohort.Store(testCohort())
	c.handle(tradesFrame("AAA-USDT-SWAP", "t1", "10", "1", "buy"))
	// 跨分钟：now 拨快一分——新笔触发旧桶落队
	c.now = func() time.Time { return testNow.Add(time.Minute) }
	c.handle(tradesFrame("AAA-USDT-SWAP", "t2", "12", "3", "sell"))
	var agg *minAggRow
	for len(c.queue) > 0 {
		it := <-c.queue
		if it.kind == wiRaw {
			continue
		}
		if it.kind == wiAgg {
			a := it.agg
			agg = &a
		}
	}
	if agg == nil {
		t.Fatal("跨分钟旧桶未落队")
	}
	if agg.bucket != testNow.Truncate(time.Minute) || agg.open != 10 || agg.close != 10 ||
		agg.high != 10 || agg.low != 10 || agg.tradeCount != 1 || agg.buyVol != 1 {
		t.Fatalf("聚合行错位: %+v", agg)
	}
	// vwap=quoteVol/vol=(10×1)/1=10
	if agg.vwap != 10 {
		t.Fatalf("vwap=%v 期望 10", agg.vwap)
	}
}

func TestSnapBeatDedup(t *testing.T) {
	c := newTestCollector()
	c.cohort.Store(testCohort())
	vt := testNow.Add(-5 * time.Second)
	c.snapMu.Lock()
	for _, m := range c.memberSet() {
		c.snaps[m.InstID] = snapEntry{venueTs: vt, recvTs: testNow,
			bids: json.RawMessage(`[["1","1"]]`), asks: json.RawMessage(`[["2","1"]]`)}
	}
	c.snapMu.Unlock()
	c.snapBeat()
	if n := len(c.queue); n != 3 {
		t.Fatalf("首拍落队=%d 期望 3（全员一桶）", n)
	}
	// 同 snap_minute 再拍=零新增（每桶一行）
	c.snapBeat()
	if n := len(c.queue); n != 3 {
		t.Fatalf("同桶重拍落队=%d 期望仍 3", n)
	}
	// venue ts 进下一分钟→新桶落队
	vt2 := vt.Truncate(time.Minute).Add(time.Minute).Add(2 * time.Second)
	c.snapMu.Lock()
	for _, m := range c.memberSet() {
		c.snaps[m.InstID] = snapEntry{venueTs: vt2, recvTs: testNow,
			bids: json.RawMessage(`[["1","1"]]`), asks: json.RawMessage(`[["2","1"]]`)}
	}
	c.snapMu.Unlock()
	c.snapBeat()
	if n := len(c.queue); n != 6 {
		t.Fatalf("新分钟桶落队=%d 期望 6", n)
	}
	// 陈帧（recv 超鲜度窗）=缺口计数不落队
	stale := testNow.Add(-2 * time.Minute)
	c.snapMu.Lock()
	for _, m := range c.memberSet() {
		c.snaps[m.InstID] = snapEntry{venueTs: vt2, recvTs: stale,
			bids: json.RawMessage(`[["1","1"]]`), asks: json.RawMessage(`[["2","1"]]`)}
	}
	c.snapMu.Unlock()
	c.snapBeat()
	c.stats.Lock()
	miss := c.stats.snapMiss
	c.stats.Unlock()
	if miss != 3 {
		t.Fatalf("陈帧缺口计数=%d 期望 3", miss)
	}
}

func TestFingerprint(t *testing.T) {
	co := testCohort()
	fp1 := fingerprint(co.ByInst)
	delete(co.ByInst, "AAA-USDT-SWAP")
	if fingerprint(co.ByInst) == fp1 {
		t.Fatal("成员集变更指纹未变")
	}
	co.ByInst["AAA-USDT-SWAP"] = &Member{InstID: "AAA-USDT-SWAP", Raw: true}
	if fingerprint(co.ByInst) == fp1 {
		t.Fatal("raw 标记变更指纹未变")
	}
}
