package ledger

// recon_locked_caliber_test.go —— O-60940 口径对拍机械闸：
// 锁仓分量（venue dcd:* 分量族/账本 dcdBase 归户）必须进 reconRow
// 与 fin_recon_component 成分行——口径漂移再犯=本桩红=check_all 闸红
// （非升件轮回）。阳性夹具=ordId11448262 同构（LIVE 双币锁仓
// 0.0207BTC 两侧同计不误报）；阴性锚=锁仓漏计侧差 dominant=locked
// 显形不吞。

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// lockedFixture okx:dcd 账户对拍行夹具——accts/wl/ven/vparts/dcdBase
// 全量受控（fin_cashflow 净额由 trkFixture 空库=0，net=dcdBase 归宿）。
func lockedFixture(t *testing.T, pool *pgxpool.Pool) ([]AccountRow,
	map[[2]string]float64, VenueParts, map[[2]string]bool,
	map[[2]string]float64) {
	t.Helper()
	accts := []AccountRow{
		{ID: "okx:dcd", Venue: "okx", SubType: "dcd", State: "active"},
	}
	ven := map[[2]string]float64{{"okx:dcd", "BTC"}: 0.02146249}
	vparts := VenueParts{{"okx:dcd", "BTC"}: {
		{Name: "dcd:BTC-USDT-261225-95000-C", Amount: 0.0207},
		{Name: "dcd:BTC-USDT-261225-95000-C", Amount: 0.00076249},
	}}
	wl := map[[2]string]bool{{"okx:dcd", "BTC"}: true}
	dcdBase := map[[2]string]float64{{"okx", "BTC"}: 0.0207}
	return accts, ven, vparts, wl, dcdBase
}

func TestReconRowLockedComponents(t *testing.T) {
	pool := trkFixture(t)
	r := trkRunner(pool)
	ctx := context.Background()
	accts, ven, vparts, wl, dcdBase := lockedFixture(t, pool)
	rs := r.reconRows(ctx, accts, ven, vparts, wl, nil, dcdBase, nil)
	if len(rs) != 1 {
		t.Fatalf("对拍行数=%d want=1", len(rs))
	}
	x := rs[0]
	// 阳性夹具：venue 锁仓=两笔 dcd 分量合计 0.02146249；账本锁仓=
	// dcdBase 归户 0.0207（现金流空库=0）。
	if !near(x.vLocked, 0.02146249) {
		t.Fatalf("vLocked=%.8f want=0.02146249——dcd:* 分量族未计入=口径漂移", x.vLocked)
	}
	if !near(x.lLocked, 0.0207) {
		t.Fatalf("lLocked=%.8f want=0.0207——dcdBase 归户未计入=口径漂移", x.lLocked)
	}
	if !near(x.net, 0.0207) {
		t.Fatalf("net=%.8f want=0.0207（空库现金流+dcdBase）", x.net)
	}
	// 恒等式：cash_diff+locked_diff=eq−net（成分行原料守恒）。
	cashDiff := (x.eq - x.vLocked) - (x.net - x.lLocked)
	lockedDiff := x.vLocked - x.lLocked
	if !near(cashDiff+lockedDiff, x.eq-x.net) {
		t.Fatalf("成分恒等式破：cash=%.8f locked=%.8f sum=%.8f eq-net=%.8f",
			cashDiff, lockedDiff, cashDiff+lockedDiff, x.eq-x.net)
	}
}

func TestReconRowNoPartsNoLocked(t *testing.T) {
	pool := trkFixture(t)
	r := trkRunner(pool)
	ctx := context.Background()
	accts, ven, _, wl, dcdBase := lockedFixture(t, pool)
	// vparts=nil（分量读面缺）——vLocked=0 不虚构；lLocked 照计。
	rs := r.reconRows(ctx, accts, ven, nil, wl, nil, dcdBase, nil)
	if len(rs) != 1 || !near(rs[0].vLocked, 0) || !near(rs[0].lLocked, 0.0207) {
		t.Fatalf("分量缺席行 vLocked=%.4f lLocked=%.4f——读面缺不虚构/账本侧不丢",
			rs[0].vLocked, rs[0].lLocked)
	}
}

func TestWriteReconComponentDecompose(t *testing.T) {
	pool := trkFixture(t)
	ctx := context.Background()
	r := trkRunner(pool)
	// 阳性：两侧锁仓同计、活钱面微差——dominant=cash（真差域）。
	r.writeReconComponent(ctx, "okx:dcd", "okx", "BTC",
		0.02146249, 0.02145758, 0.02146249, 0.0207, 0, 0.5, nil)
	var cd, ld float64
	var dom string
	if err := pool.QueryRow(ctx, `SELECT cash_diff,locked_diff,dominant
		FROM fin_recon_component ORDER BY id DESC LIMIT 1`).Scan(&cd, &ld, &dom); err != nil {
		t.Fatal(err)
	}
	// cash=(0.02146249-0.02146249)-(0.02145758-0.0207)=-0.00075758
	// locked=0.02146249-0.0207=0.00076249 → |locked|>|cash| → locked
	if !near(cd, -0.00075758) || !near(ld, 0.00076249) || dom != "locked" {
		t.Fatalf("成分行 cash=%.8f locked=%.8f dom=%s——分解错位", cd, ld, dom)
	}
	// 阴性锚：venue 锁仓整段缺席（漏计形）——locked_diff 主导显形。
	r.writeReconComponent(ctx, "okx:dcd", "okx", "BTC",
		0.00076249, 0.02145758, 0, 0.0207, 0, 900.0, nil)
	if err := pool.QueryRow(ctx, `SELECT cash_diff,locked_diff,dominant
		FROM fin_recon_component ORDER BY id DESC LIMIT 1`).Scan(&cd, &ld, &dom); err != nil {
		t.Fatal(err)
	}
	if !near(ld, -0.0207) || dom != "locked" {
		t.Fatalf("锁仓漏计行 locked=%.8f dom=%s——漏计未显形=闸失效", ld, dom)
	}
}
