package main

// venue_pos_beat_test.go —— O-33207 B 面桩测：OKX 手动仓快照→
// fin_venue_position upsert/O 单 instId 排除（不双簿）/stale 清场/
// mtm_off 直给值域/账户归户注册表解析。

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
	"o/internal/trading/okxexec"
)

func venuePosPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM fin_venue_position WHERE venue='okx'`); err != nil {
		t.Fatal(err)
	}
	return pool
}

func okxPos(inst, posSide, pos, posID, upl string) okxexec.Position {
	return okxexec.Position{InstID: inst, InstType: "SWAP", PosSide: posSide,
		Pos: pos, PosID: posID, AvgPx: "65000", Upl: upl, Ccy: "USDT", CTime: "1764000000000"}
}

// TestVenuePosManualUpsert 手动仓（instId 无 O 在持）→open 行+mtm_off
// 直给；二拍 upl 变→行更新不重键。
func TestVenuePosManualUpsert(t *testing.T) {
	pool := venuePosPool(t)
	ctx := context.Background()
	fn := func(context.Context) ([]okxexec.Position, error) {
		return []okxexec.Position{okxPos("BTC-USDT-SWAP", "net", "0.5", "pos-1", "12.5")}, nil
	}
	if err := venuePosOnce(ctx, pool, fn, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	var st, side, ccy string
	var off float64
	if err := pool.QueryRow(ctx,
		`SELECT state,side,ccy,mtm_off FROM fin_venue_position
		 WHERE account_id='okx:trading' AND ticket='pos-1'`).
		Scan(&st, &side, &ccy, &off); err != nil {
		t.Fatalf("手动仓行缺: %v", err)
	}
	if st != "open" || side != "buy" || ccy != "USDT" || off != 12.5 {
		t.Fatalf("行域错 st=%s side=%s ccy=%s off=%v", st, side, ccy, off)
	}
	// upl 漂移→同票 upsert 更新不新增
	fn2 := func(context.Context) ([]okxexec.Position, error) {
		return []okxexec.Position{okxPos("BTC-USDT-SWAP", "net", "0.5", "pos-1", "-3.0")}, nil
	}
	if err := venuePosOnce(ctx, pool, fn2, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	var n int
	var off2 float64
	if err := pool.QueryRow(ctx,
		`SELECT count(*),max(mtm_off) FROM fin_venue_position WHERE ticket='pos-1'`).
		Scan(&n, &off2); err != nil || n != 1 || off2 != -3.0 {
		t.Fatalf("upsert 失效 n=%d off=%v err=%v", n, off2, err)
	}
}

// TestVenuePosOwnExcluded O 在持同 instId→venue 仓判 O 的不入册
// （双簿防线——合并仓不可分保守方向）。
func TestVenuePosOwnExcluded(t *testing.T) {
	pool := venuePosPool(t)
	ctx := context.Background()
	var eid int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO fin_execution(inst_id,notional_usd,state) VALUES('BTC-USDT-SWAP',100,'open') RETURNING id`).
		Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_position(execution_id,inst_id,notional_usd,state) VALUES($1,'BTC-USDT-SWAP',100,'open')`, eid); err != nil {
		t.Fatal(err)
	}
	fn := func(context.Context) ([]okxexec.Position, error) {
		return []okxexec.Position{okxPos("BTC-USDT-SWAP", "net", "0.5", "pos-o", "9.9")}, nil
	}
	if err := venuePosOnce(ctx, pool, fn, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_venue_position WHERE ticket='pos-o'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("O 单误入手动仓册 n=%d err=%v", n, err)
	}
}

// TestVenueFlatOrphans 外结翻牌锚（根修对抗件——生产实证:warden 误平
// 事件后仓行晾 open 7h+零探测）:O 在持 SWAP 乐器 venue 实读零仓→
// orphaned+载明行;simdrill 行/venue 实持/新仓(<90s 宽限)/非 SWAP 免翻。
func TestVenueFlatOrphans(t *testing.T) {
	pool := venuePosPool(t)
	ctx := context.Background()
	mk := func(tpl, inst, state string, ageMin int) int64 {
		var sid, eid, pid int64
		if err := pool.QueryRow(ctx,
			`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue) VALUES($1,$2,'live',100,'okx') RETURNING id`,
			inst, tpl).Scan(&sid); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx,
			`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state) VALUES($1,$2,100,'open') RETURNING id`,
			sid, inst).Scan(&eid); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx,
			`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,state,opened_at)
			VALUES($1,$2,$3,100,$4,now()-$5*interval '1 minute') RETURNING id`,
			eid, sid, inst, state, ageMin).Scan(&pid); err != nil {
			t.Fatal(err)
		}
		return pid
	}
	posFlat := mk("dir_perp_mom", "CRML-USDT-SWAP", "open", 10)     // venue 零仓→应翻
	posDrill := mk("simdrill_dir", "PONS-USDT-SWAP", "open", 10)    // 演习行→免翻
	posLive := mk("dir_perp_mom", "BTC-USDT-SWAP", "open", 10)      // venue 实持→免翻
	posFresh := mk("dir_perp_mom", "CORE-USDT-SWAP", "open", 0)     // 宽限内→免翻
	posOpt := mk("dircarry", "BTC-USDT-261204-66000-P", "open", 10) // 非 SWAP→免翻
	posTwin1 := mk("dir_perp_mom", "SHIB-USDT-SWAP", "open", 10)    // 同inst多行→对敲净额边例免翻
	posTwin2 := mk("dircarry", "SHIB-USDT-SWAP", "open", 10)
	fn := func(context.Context) ([]okxexec.Position, error) {
		return []okxexec.Position{okxPos("BTC-USDT-SWAP", "net", "-0.5", "pos-x", "1.0")}, nil
	}
	flatSeen := map[string]bool{}
	if err := venuePosOnce(ctx, pool, fn, flatSeen); err != nil {
		t.Fatal(err)
	}
	var st0 string // 首拍=瞬读毛刺嫌疑期——真外结也须等连拍,一律不翻
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_position WHERE id=$1`, posFlat).Scan(&st0); err != nil || st0 != "open" {
		t.Fatalf("单拍即翻=毛刺易感 st=%s err=%v", st0, err)
	}
	if err := venuePosOnce(ctx, pool, fn, flatSeen); err != nil { // 二拍确认
		t.Fatal(err)
	}
	states := map[int64]string{}
	for _, id := range []int64{posFlat, posDrill, posLive, posFresh, posOpt, posTwin1, posTwin2} {
		var st string
		if err := pool.QueryRow(ctx, `SELECT state FROM fin_position WHERE id=$1`, id).Scan(&st); err != nil {
			t.Fatal(err)
		}
		states[id] = st
	}
	if states[posFlat] != "orphaned" {
		t.Fatalf("外结仓应 orphaned，got %q", states[posFlat])
	}
	for id, want := range map[int64]string{posDrill: "open", posLive: "open", posFresh: "open",
		posOpt: "open", posTwin1: "open", posTwin2: "open"} {
		if states[id] != want {
			t.Fatalf("仓 %d 应 %s，got %q", id, want, states[id])
		}
	}
	var ev int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE seat='仓巡' AND event='外结'`).Scan(&ev); err != nil || ev != 1 {
		t.Fatalf("外结载明行应恰 1，got %d err=%v", ev, err)
	}
}

// TestVenuePosStaleClear 快照消失→stale 清出 mtm；读败跳拍不清场。
func TestVenuePosStaleClear(t *testing.T) {
	pool := venuePosPool(t)
	ctx := context.Background()
	mk := func(upl string) func(context.Context) ([]okxexec.Position, error) {
		return func(context.Context) ([]okxexec.Position, error) {
			return []okxexec.Position{okxPos("ETH-USDT-SWAP", "net", "1", "pos-2", upl)}, nil
		}
	}
	if err := venuePosOnce(ctx, pool, mk("1"), map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	// 空快照=全平→stale
	empty := func(context.Context) ([]okxexec.Position, error) { return nil, nil }
	if err := venuePosOnce(ctx, pool, empty, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	var st string
	if err := pool.QueryRow(ctx,
		`SELECT state FROM fin_venue_position WHERE ticket='pos-2'`).Scan(&st); err != nil || st != "stale" {
		t.Fatalf("消失仓未 stale st=%s err=%v", st, err)
	}
	// 读败→err 上抛且不清场（fail-closed——在册行原样）
	bad := func(context.Context) ([]okxexec.Position, error) {
		return nil, context.DeadlineExceeded
	}
	if err := venuePosOnce(ctx, pool, bad, map[string]bool{}); err == nil {
		t.Fatal("读败未上抛")
	}
}
