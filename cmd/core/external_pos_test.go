package main

// external_pos_test.go —— O-69300 册外仓登记桩测（真库）：
// enroll 入册/upsert 幂等/own inst 排除/缺席 stale 翻牌/重现回册/
// stale→closed 实结/零仓与 net 负仓方向归一。

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
	"o/internal/trading/okxexec"
)

func extPosPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM fin_external_position`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM ops_event WHERE ticket LIKE 'external_%'`); err != nil {
		t.Fatal(err)
	}
	return pool
}

func extPos(inst, posSide, pos, posID string) okxexec.Position {
	return okxexec.Position{
		InstID: inst, InstType: "SWAP", Pos: pos, PosSide: posSide, PosID: posID,
		AvgPx: "59691.7", NotionalUsd: "2549.28", Lever: "3", Imr: "851.04",
		LiqPx: "89106.6", Ccy: "USDT", Upl: "873.2",
	}
}

func extRow(t *testing.T, pool *pgxpool.Pool, key string) (st, dir string, miss int, n int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(),
		`SELECT state,dir,miss_count FROM fin_external_position
		 WHERE venue='okx' AND dedup_key=$1`, key).Scan(&st, &dir, &miss); err != nil {
		return "", "", -1, 0
	}
	return st, dir, miss, 1
}

func extEventN(t *testing.T, pool *pgxpool.Pool, ticket string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM ops_event WHERE ticket=$1`, ticket).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestExtEnrollUpsert 册外仓入册+同键 upsert 幂等（防双计机械闸）+
// net 负仓 dir=short 归一+imr/liq 实读字段落列。
func TestExtEnrollUpsert(t *testing.T) {
	pool := extPosPool(t)
	ctx := context.Background()
	poss := []okxexec.Position{
		extPos("BTC-USDT-SWAP", "short", "5.74", "pos-hedge"),
		{InstID: "XRP-USDT-SWAP", InstType: "SWAP", Pos: "-100", PosSide: "net",
			PosID: "pos-net", NotionalUsd: "500", Ccy: "USDT"},
	}
	if err := enrollExternalPositions(ctx, pool, "okx:trading", poss, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	st, dir, miss, n := extRow(t, pool, "pos-hedge")
	if n != 1 || st != "open" || dir != "short" || miss != 0 {
		t.Fatalf("入册行错 st=%s dir=%s miss=%d n=%d", st, dir, miss, n)
	}
	st, dir, _, n = extRow(t, pool, "pos-net")
	if n != 1 || dir != "short" {
		t.Fatalf("net 负仓方向归一败 dir=%s n=%d", dir, n)
	}
	var imr, liq *float64
	if err := pool.QueryRow(ctx,
		`SELECT imr_usd::float8,liq_px::float8 FROM fin_external_position WHERE dedup_key='pos-hedge'`).
		Scan(&imr, &liq); err != nil || imr == nil || *imr != 851.04 || liq == nil {
		t.Fatalf("venue 实读字段丢 imr=%v liq=%v err=%v", imr, liq, err)
	}
	if got := extEventN(t, pool, "external_enroll"); got != 2 {
		t.Fatalf("enroll 事件行数=%d 应=2", got)
	}
	// 二拍同键 upsert——不新增行不重复落事件（重复登记机械拒）。
	if err := enrollExternalPositions(ctx, pool, "okx:trading", poss, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	var cnt int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_external_position`).Scan(&cnt); err != nil || cnt != 2 {
		t.Fatalf("upsert 重复登记 cnt=%d err=%v", cnt, err)
	}
	if got := extEventN(t, pool, "external_enroll"); got != 2 {
		t.Fatalf("二拍重复 enroll 事件=%d 应=2（幂等）", got)
	}
}

// TestExtOwnExcluded O 在持同 inst→册外仓不入册（双簿防线同
// fin_venue_position 判据——合并仓不可分保守判 O 的）。
func TestExtOwnExcluded(t *testing.T) {
	pool := extPosPool(t)
	ctx := context.Background()
	if err := enrollExternalPositions(ctx, pool, "okx:trading",
		[]okxexec.Position{extPos("BTC-USDT-SWAP", "short", "5.74", "pos-own")},
		map[string]bool{"BTC-USDT-SWAP": true}); err != nil {
		t.Fatal(err)
	}
	st, _, _, n := extRow(t, pool, "pos-own")
	if n != 0 {
		t.Fatalf("O 单误入册外登记 st=%s n=%d", st, n)
	}
}

// TestExtStaleClose 翻牌链：缺席1拍不动→2拍 stale+事件→重现回 open
// miss 清零→手工置 stale 高 miss→再缺席一拍=closed+closed_at。
func TestExtStaleClose(t *testing.T) {
	pool := extPosPool(t)
	ctx := context.Background()
	one := []okxexec.Position{extPos("BTC-USDT-SWAP", "short", "5.74", "pos-x")}
	if err := enrollExternalPositions(ctx, pool, "okx:trading", one, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	// 缺席第 1 拍——miss=1 仍 open 不翻。
	if err := enrollExternalPositions(ctx, pool, "okx:trading", nil, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	st, _, miss, _ := extRow(t, pool, "pos-x")
	if st != "open" || miss != 1 {
		t.Fatalf("单拍缺席误翻 st=%s miss=%d", st, miss)
	}
	// 缺席第 2 拍——stale+事件行。
	if err := enrollExternalPositions(ctx, pool, "okx:trading", nil, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	st, _, miss, _ = extRow(t, pool, "pos-x")
	if st != "stale" || miss != 2 {
		t.Fatalf("二拍缺席未 stale st=%s miss=%d", st, miss)
	}
	if got := extEventN(t, pool, "external_stale"); got != 1 {
		t.Fatalf("stale 事件=%d 应=1", got)
	}
	// 重现——回 open miss 清零+回册事件。
	if err := enrollExternalPositions(ctx, pool, "okx:trading", one, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	st, _, miss, _ = extRow(t, pool, "pos-x")
	if st != "open" || miss != 0 {
		t.Fatalf("重现未回册 st=%s miss=%d", st, miss)
	}
	if got := extEventN(t, pool, "external_enroll"); got != 2 { // 首入册+回册
		t.Fatalf("回册事件累计=%d 应=2", got)
	}
	// stale 高 miss 直置→再缺席=closed 实结。
	if _, err := pool.Exec(ctx,
		`UPDATE fin_external_position SET state='stale',miss_count=1439 WHERE dedup_key='pos-x'`); err != nil {
		t.Fatal(err)
	}
	if err := enrollExternalPositions(ctx, pool, "okx:trading", nil, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	var closedAt *string
	if err := pool.QueryRow(ctx,
		`SELECT state,closed_at::text FROM fin_external_position WHERE dedup_key='pos-x'`).
		Scan(&st, &closedAt); err != nil {
		t.Fatal(err)
	}
	if st != "closed" || closedAt == nil {
		t.Fatalf("stale≥24h 未判 closed st=%s closed_at=%v", st, closedAt)
	}
	if got := extEventN(t, pool, "external_close"); got != 1 {
		t.Fatalf("close 事件=%d 应=1", got)
	}
}
