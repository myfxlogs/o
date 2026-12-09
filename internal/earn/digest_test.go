package earn

// digest_test.go —— O-69400 件②决策上下文公开制锚：
// ①dgVerdict 三态机读判词纯函数全谱；②dgNormReason 归一化闭集；
// ③dgFlush 真库落行——量表 ticket=earn_sweep JSON 帧 verdict 可解。

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

// TestDgVerdict 三态判词全谱（纯函数——win/skips 构造即证）。
func TestDgVerdict(t *testing.T) {
	win := func(moves, above int) econWin {
		return econWin{moves: moves, aboveThr: above}
	}
	cases := []struct {
		name     string
		win      econWin
		attempts int
		skips    map[string]int
		want     string
	}{
		{"钱动=action", win(2, 0), 0, map[string]int{"below_line:threshold": 5}, "action"},
		{"钱动压一切", win(1, 3), 2, map[string]int{"deposit_failed": 2}, "action"},
		{"试了但败=action_fail", win(0, 0), 3, map[string]int{"deposit_failed": 3}, "action_fail"},
		{"过阈零动=action_fail", win(0, 4), 0, map[string]int{"sweep_backoff": 4}, "action_fail"},
		{"有据饥饿=warrant", win(0, 0), 0, map[string]int{
			"below_line:threshold": 100, "intent:redeem_inflight": 2}, "warrant"},
		{"全让位正当=warrant", win(0, 0), 0, map[string]int{
			"auto_purchase_off": 120, "sweep_skip_inflight": 3}, "warrant"},
		{"读面断=starved", win(0, 0), 0, map[string]int{"idle_missing": 120}, "starved"},
		{"纯故障集=starved", win(0, 0), 0, map[string]int{
			"idle_missing": 60, "rate_fetch_failed": 70}, "starved"},
		{"混合正当+故障=warrant", win(0, 0), 0, map[string]int{
			"below_line:threshold": 50, "rate_fetch_failed": 70}, "warrant"},
		{"空窗=warrant", win(0, 0), 0, map[string]int{}, "warrant"},
	}
	for _, c := range cases {
		if got := dgVerdict(c.win, c.attempts, c.skips); got != c.want {
			t.Fatalf("%s：verdict=%s want=%s", c.name, got, c.want)
		}
	}
}

// TestDgNormReason 归一化锚——动态尾归 canon（机读键闭集）。
func TestDgNormReason(t *testing.T) {
	cases := map[string]string{
		"redeem_inflight:3":                          "redeem_inflight",
		"collateral_reserve:avail=1.00<floor=2.00":   "collateral_reserve",
		"margin_loan_open":                           "margin_loan_open",
		"venue_liability":                            "venue_liability",
		"collateral_reserve_key_missing":             "collateral_reserve_key_missing",
		"intent_read_fail":                           "intent_read_fail",
		"sweep 让位（意向豁免） trailing":                    "sweep",
		"below_line:position_cover":                  "below_line:position_cover",
		"intent:redeem_inflight:12":                  "intent:redeem_inflight",
		"intent:collateral_reserve:avail=9.00<floor": "intent:collateral_reserve",
	}
	for in, want := range cases {
		if got := dgNormReason(in); got != want {
			t.Fatalf("dgNormReason(%q)=%q want=%q", in, got, want)
		}
	}
}

// TestDigestFlushRow 真库锚：构造窗（beats+skips+rej 差分）→dgFlush
// →ops_event 量表行 ticket=earn_sweep JSON 可解 verdict/fields。
func TestDigestFlushRow(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{}, map[string]string{"earn.sweep_min_usd": "100"})
	w.dgBeat()
	w.dgBeat()
	w.dgBeat()
	w.dgSkip("idle_missing")
	w.dgSkip("idle_missing")
	w.dgObserve(9328.05, math.NaN(), 25)
	w.rej.Inc("rate_fetch_failed") // rej 差分并入 skips（非显式键）
	w.dgMu.Lock()
	w.dg.start = time.Now().Add(-2 * time.Hour) // 强制到窗
	w.dgMu.Unlock()
	w.dgFlush(ctx)
	var note string
	if err := w.pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE event='量表' AND ticket='earn_sweep'
		 ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatalf("digest 行缺席: %v", err)
	}
	var d econDigest
	if err := json.Unmarshal([]byte(note), &d); err != nil {
		t.Fatalf("digest note 非 JSON 契约: %v\nnote=%s", err, note)
	}
	if d.Verdict != "starved" {
		t.Fatalf("verdict=%s want=starved（纯故障集——idle_missing+rate_fetch_failed）", d.Verdict)
	}
	if d.Skips["idle_missing"] != 2 || d.Skips["rate_fetch_failed"] != 1 {
		t.Fatalf("skips 聚合错: %v", d.Skips)
	}
	if d.Beats != 3 {
		t.Fatalf("beats=%d want=3", d.Beats)
	}
	if d.Idle == nil || *d.Idle != 9328.05 || d.Thr == nil || *d.Thr != 25 {
		t.Fatalf("读值快照错: idle=%v thr=%v", d.Idle, d.Thr)
	}
	// 幂等键域：seat=配管（census unreg diff 覆盖——登记册同名在案后）。
	var seat string
	if err := w.pool.QueryRow(ctx,
		`SELECT seat FROM ops_event WHERE event='量表' AND ticket='earn_sweep'
		 ORDER BY id DESC LIMIT 1`).Scan(&seat); err != nil {
		t.Fatal(err)
	}
	if seat != "配管" {
		t.Fatalf("seat=%s want=配管", seat)
	}
}

// TestDigestCheckpointRestore 重启恢复锚：检查点落库→新 Worker 恢复
// beats/skips/attempts/start，rejBase 改挂新进程快照不双计。
func TestDigestCheckpointRestore(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{}, map[string]string{"earn.sweep_min_usd": "100"})
	w.dgBeat()
	w.dgSkip("below_line:threshold")
	w.rej.Inc("rate_fetch_failed")
	w.rej.Inc("deposit_failed")
	w.dgBeat() // fold rej 差分入窗
	w.dgMu.Lock()
	start := time.Now().Add(-42 * time.Minute)
	w.dg.start = start
	w.dgMu.Unlock()
	w.dgCheckpoint(ctx, w.dgSnapshot())

	w2 := NewWorker(w.pool, w.cfg)
	w2.dgRestore(ctx)
	w2.dgMu.Lock()
	got := w2.dg
	w2.dgMu.Unlock()
	if !got.start.Equal(start) || got.beats != 2 {
		t.Fatalf("恢复窗锚错: start=%v want=%v beats=%d", got.start, start, got.beats)
	}
	if got.skips["below_line:threshold"] != 1 || got.skips["rate_fetch_failed"] != 1 || got.skips["deposit_failed"] != 1 {
		t.Fatalf("恢复 skips 错: %v", got.skips)
	}
	if got.attempts != 1 {
		t.Fatalf("恢复 attempts=%d want=1", got.attempts)
	}
	w2.dgFlush(ctx)
	var note string
	if err := w2.pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE event='量表' AND ticket='earn_sweep'
		 ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatalf("恢复后冲刷行缺席: %v", err)
	}
	var d econDigest
	if err := json.Unmarshal([]byte(note), &d); err != nil {
		t.Fatalf("恢复后 digest 非 JSON: %v", err)
	}
	if d.Verdict != "action_fail" || d.Attempts != 1 || d.WindowS < 2500 {
		t.Fatalf("恢复后判词错: verdict=%s attempts=%d window=%d", d.Verdict, d.Attempts, d.WindowS)
	}
}

// TestDigestPartialWindowFlush 短窗冲刷锚：优雅退出径 dgFlush 不等满 1h，
// <1h 窗也产新鲜 digest 行（重启<1h census 不判 digest 陈）。
func TestDigestPartialWindowFlush(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{}, nil)
	before := 0
	if err := w.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE ticket='earn_sweep'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	w.dgBeat()
	w.dgFlush(ctx)
	var note string
	if err := w.pool.QueryRow(ctx,
		`SELECT note FROM ops_event WHERE event='量表' AND ticket='earn_sweep'
		 ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatalf("短窗 digest 行缺席: %v", err)
	}
	var d econDigest
	if err := json.Unmarshal([]byte(note), &d); err != nil {
		t.Fatalf("短窗 digest 非 JSON: %v", err)
	}
	if d.WindowS >= 3600 || d.Beats != 1 || d.Verdict != "warrant" {
		t.Fatalf("短窗帧错: window=%d beats=%d verdict=%s", d.WindowS, d.Beats, d.Verdict)
	}
	var after int
	if err := w.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE ticket='earn_sweep'`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before+1 {
		t.Fatalf("短窗行数 before=%d after=%d", before, after)
	}
}

// TestDigestFlushEmptyWindow 空窗不落行（beats=0 早退——启动间隙/
// 测试面不产噪声行）。
func TestDigestFlushEmptyWindow(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{}, nil)
	before := 0
	w.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE ticket='earn_sweep'`).Scan(&before)
	w.dgFlush(ctx)
	var after int
	w.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE ticket='earn_sweep'`).Scan(&after)
	if after != before {
		t.Fatalf("空窗不应落行：before=%d after=%d", before, after)
	}
}

// TestDigestCheckpointAbsentAndNilPool 无 checkpoint 首启+写败不 panic
// 锚（O-70990 spec④补件）：dgRestore 空表=false（首启径 dgBootFlush
// 语义不受影响）；pool=nil 写/读两径早退不 panic——checkpoint 是
// 增强件非判据，账面缺席让位不虚构。
func TestDigestCheckpointAbsentAndNilPool(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{}, nil)
	if _, err := w.pool.Exec(ctx, `DELETE FROM fin_econ_digest_state`); err != nil {
		t.Fatal(err)
	}
	if w.dgRestore(ctx) {
		t.Fatal("无 checkpoint 行 restore 应=false（首启径）")
	}
	wn := &Worker{} // pool=nil——写败/读败双径不 panic
	wn.dgCheckpoint(ctx, econWin{start: time.Now()})
	if wn.dgRestore(ctx) {
		t.Fatal("nil pool restore 应=false")
	}
}
