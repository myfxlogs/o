// gridsnap_test.go —— O-68900 快照细胞锚：①度量口径+判据缺 fail-closed
// ②落账行+出/回区间态变观测幂等（真库——testutil.Pool+fin 迁移链）。
package okxgrid

import (
	"context"
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestGridSnapCalc(t *testing.T) {
	mk := func(px, lo, hi, inv, cb, cq string) *Details {
		return &Details{RunPx: px, MinPx: lo, MaxPx: hi, Investment: inv,
			CurBaseSz: cb, CurQuoteSz: cq, FloatProfit: "-3.5"}
	}
	// 出区间（价破下界——本票立项病因形）
	v := gridSnapCalc(mk("90", "100", "200", "100", "1.0", "40"))
	if !v.oorKnown || !v.outOfRange || v.invCost != 60 {
		t.Fatalf("下破: %+v", v)
	}
	// 上破同判
	if v := gridSnapCalc(mk("250", "100", "200", "100", "1", "0")); !v.outOfRange {
		t.Fatalf("上破未判出区间: %+v", v)
	}
	// 带内
	if v := gridSnapCalc(mk("150", "100", "200", "100", "1", "50")); v.outOfRange {
		t.Fatalf("带内误判出区间: %+v", v)
	}
	// 判据缺=不可判不虚构（minPx 缺→oorKnown=false→outOfRange=false）
	if v := gridSnapCalc(mk("90", "", "200", "100", "1", "0")); v.oorKnown || v.outOfRange {
		t.Fatalf("判据缺未 fail-closed: %+v", v)
	}
	// inv_cost=investment−cur_quote（quote 计价库存成本口径）
	if v := gridSnapCalc(mk("150", "100", "200", "100", "2", "30")); v.invCost != 70 {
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
	r := &Runner{pool: pool}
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
	r.gridSnap(ctx, 1, mk("90")) // 首见即出区间→观测 1 行
	if n := count(); n != 1 {
		t.Fatalf("首见出区间观测行=%d want=1", n)
	}
	r.gridSnap(ctx, 1, mk("95")) // 同态出区间→不重落
	if n := count(); n != 1 {
		t.Fatalf("同态重落=%d want=1", n)
	}
	r.gridSnap(ctx, 1, mk("150")) // 回区间→观测第 2 行
	if n := count(); n != 2 {
		t.Fatalf("回区间观测行=%d want=2", n)
	}
	// 落账行在案（out_of_range 末行=false）
	var oor bool
	var runPx float64
	if err := pool.QueryRow(ctx,
		`SELECT out_of_range,run_px::float8 FROM fin_grid_snap
		 WHERE algo_id=$1 ORDER BY id DESC LIMIT 1`, algo).Scan(&oor, &runPx); err != nil {
		t.Fatal(err)
	}
	if oor || runPx != 150 {
		t.Fatalf("末行 oor=%v run_px=%v", oor, runPx)
	}
}
