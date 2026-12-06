// gridsnap_test.go —— O-68900 快照细胞锚：①度量口径+判据缺 fail-closed
// ②落账行+出/回区间态变观测幂等（真库——testutil.Pool+fin 迁移链）。
package okxgrid

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestGridSnapCalc(t *testing.T) {
	mk := func(px, lo, hi, inv, cb, cq string) *Details {
		return &Details{RunPx: px, MinPx: lo, MaxPx: hi, Investment: inv,
			CurBaseSz: cb, CurQuoteSz: cq, FloatProfit: "-3.5"}
	}
	// O-69210 regression：判据价=livePx(ticker)非 runPx——runPx 在带内
	// 而市价已破带=必须判出区间（2026-12-05 假阴实证形态）。
	v := gridSnapCalc(mk("150", "100", "200", "100", "1.0", "40"), 90)
	if !v.oorKnown || !v.outOfRange || v.invCost != 60 {
		t.Fatalf("下破(runPx带内迷惑面): %+v", v)
	}
	if v := gridSnapCalc(mk("150", "100", "200", "100", "1", "0"), 250); !v.outOfRange {
		t.Fatalf("上破未判出区间: %+v", v)
	}
	if v := gridSnapCalc(mk("150", "100", "200", "100", "1", "50"), 150); v.outOfRange {
		t.Fatalf("带内误判出区间: %+v", v)
	}
	// 判据缺=不可判不虚构（minPx 缺→oorKnown=false→outOfRange=false）
	if v := gridSnapCalc(mk("150", "", "200", "100", "1", "0"), 90); v.oorKnown || v.outOfRange {
		t.Fatalf("判据缺未 fail-closed: %+v", v)
	}
	if v := gridSnapCalc(mk("150", "100", "200", "100", "1", "0"), 0); v.oorKnown || v.outOfRange {
		t.Fatalf("活价零值未 fail-closed: %+v", v)
	}
	// inv_cost=investment−cur_quote（quote 计价库存成本口径）
	if v := gridSnapCalc(mk("150", "100", "200", "100", "2", "30"), 150); v.invCost != 70 {
		t.Fatalf("inv_cost=%v want=70", v.invCost)
	}
}

// TestGridSnapTransitions 真库锚：首见出区间落观测→同态不重落→回区间再落。
func TestGridSnapTransitions(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	// O-69210 语义随迁：判据价=ticker 活价非 runPx——桩注活价驱动真链
	// （Doer 钦定测试桩替位），runPx 填带内值充迷惑面复刻原缺陷形态。
	fake := &fakeDoer{last: "90"}
	r := &Runner{pool: pool, ad: NewAdapter(fake)}
	algo := "gsnaptest001"
	defer func() {
		pool.Exec(ctx, `DELETE FROM fin_grid_snap WHERE algo_id=$1`, algo)
		pool.Exec(ctx, `DELETE FROM ops_event WHERE esc_scope=$1`, "okxgrid_oor_GS-TEST")
	}()
	mk := func(px string) *Details {
		return &Details{AlgoID: algo, InstID: "GS-TEST", State: "running",
			RunPx: px, MinPx: "100", MaxPx: "200", Investment: "100",
			CurBaseSz: "1", CurQuoteSz: "40", GridProfit: "1", FloatProfit: "-3"}
	}
	count := func() int {
		var n int
		pool.QueryRow(ctx,
			`SELECT count(*) FROM ops_event WHERE esc_scope='okxgrid_oor_GS-TEST'`).Scan(&n)
		return n
	}
	r.gridSnap(ctx, 1, mk("150")) // 活价90破带(runPx150带内迷惑)→观测1行
	if n := count(); n != 1 {
		t.Fatalf("首见出区间观测行=%d want=1", n)
	}
	fake.last = "95"
	r.gridSnap(ctx, 1, mk("150")) // 同态出区间→不重落
	if n := count(); n != 1 {
		t.Fatalf("同态重落=%d want=1", n)
	}
	fake.last = "150"
	r.gridSnap(ctx, 1, mk("150")) // 活价回带内→观测第2行(回归)
	if n := count(); n != 2 {
		t.Fatalf("回区间观测行=%d want=2", n)
	}
	fake.err = errFakeTicker
	r.gridSnap(ctx, 1, mk("90")) // ticker读败→fail-closed不虚构不新落
	if n := count(); n != 2 {
		t.Fatalf("读败虚构落行=%d want=2", n)
	}
	// 上破隔离钉:读败拍遮蔽后恢复——livePx上破(runPx带内迷惑面上破向)
	// prev已判行过滤生效:读败拍mark_px=NULL不成prev,真迁移不吞
	fake.err = nil
	fake.last = "250"
	r.gridSnap(ctx, 1, mk("150")) // 上破出区间→观测第3行(读败拍不遮蔽)
	if n := count(); n != 3 {
		t.Fatalf("上破出区间观测行(读败遮蔽隔离)=%d want=3", n)
	}
}

// fakeDoer 测试桩（Doer 钦定替位）——可控活价/可控读败。
type fakeDoer struct {
	last string
	err  error
}

var errFakeTicker = errors.New("fake ticker 读败注入")

func (f *fakeDoer) Get(_ context.Context, pathWithQuery string) (json.RawMessage, error) {
	if f.err != nil {
		return nil, f.err
	}
	if strings.Contains(pathWithQuery, "market/ticker") {
		return json.RawMessage(`[{"last":"` + f.last + `"}]`), nil
	}
	return json.RawMessage(`[]`), nil
}

func (f *fakeDoer) Post(_ context.Context, _ string, _ []byte) (json.RawMessage, error) {
	return nil, errors.New("fake 只读件Post拒")
}
