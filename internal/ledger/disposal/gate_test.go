package disposal

// gate_test.go —— O-100015(c) 阈值闸 PG 验收：册别闸三态/阈值三档/
// ruling_ref 核验/歧义资产禁处置/ExecuteConvert fail-closed/strategy 派生。

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/ledger/assetbook"
	"o/internal/platform/testutil"
)

type fakeAPI struct {
	called bool
	path   string
}

func (f *fakeAPI) Post(_ context.Context, path string, _ []byte) (json.RawMessage, error) {
	f.called, f.path = true, path
	return json.RawMessage(`{"code":"0"}`), nil
}

func seedBook(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	for _, s := range []string{
		`INSERT INTO fin_asset_book(venue,account,asset,book,declared_by,owner_order_ref)
		 VALUES('okx','','PENGU','strategic','t','T-0080') ON CONFLICT DO NOTHING`,
		`INSERT INTO fin_asset_book(venue,account,asset,book,declared_by)
		 VALUES('okx','','OVR','disposal','t') ON CONFLICT DO NOTHING`,
	} {
		if _, err := pool.Exec(ctx, s); err != nil {
			t.Fatalf("seed: %v\n%s", err, s)
		}
	}
}

func TestDisposalGate(t *testing.T) {
	pool := testutil.Pool(t)
	seedBook(t, pool)
	g := New(pool)
	ctx := context.Background()

	// 册别闸：strategic 永禁（任意金额）
	if _, err := g.Authorize(ctx, Req{Venue: "okx", Asset: "PENGU", USDEst: 0.001}); err == nil {
		t.Error("strategic 应永禁")
	}
	// disposal 册+free 档放行
	p, err := g.Authorize(ctx, Req{Venue: "okx", Asset: "OVR", USDEst: 0.5})
	if err != nil || p.Tier != "free" {
		t.Errorf("disposal free 档应放行: p=%+v err=%v", p, err)
	}
	// disposal 册+brief 档放行（无 official strike→NAV=0→pct阈无穷→eff=$50）
	p, err = g.Authorize(ctx, Req{Venue: "okx", Asset: "OVR", USDEst: 10})
	if err != nil || p.Tier != "brief" {
		t.Errorf("disposal brief 档应放行: p=%+v err=%v", p, err)
	}
	// disposal 册+超阈无 ruling=fail-closed
	if _, err = g.Authorize(ctx, Req{Venue: "okx", Asset: "OVR", USDEst: 100}); err == nil {
		t.Error("超阈无 ruling_ref 应拒")
	}
	// 伪 ruling_ref=fail-closed
	if _, err = g.Authorize(ctx, Req{Venue: "okx", Asset: "OVR", USDEst: 100, RulingRef: "999999"}); err == nil {
		t.Error("伪 ruling_ref 应拒")
	}
	// 真裁决行放行——裁决行须含资产名
	var rid int64
	if err := pool.QueryRow(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('COS','裁决','','disposal_ruling OVR 100USD 处置授权') RETURNING id`).Scan(&rid); err != nil {
		t.Fatalf("ruling seed: %v", err)
	}
	p, err = g.Authorize(ctx, Req{Venue: "okx", Asset: "OVR", USDEst: 100, RulingRef: fmt.Sprint(rid)})
	if err != nil || p.Tier != "ruling" || p.RulingID != rid {
		t.Errorf("真裁决应放行: p=%+v err=%v", p, err)
	}
	// 裁决行不含资产名=域绑定拒（A裁决不授权B）
	var rid2 int64
	if err := pool.QueryRow(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('COS','裁决','','别的资产XYZ授权') RETURNING id`).Scan(&rid2); err != nil {
		t.Fatalf("ruling2 seed: %v", err)
	}
	if _, err = g.Authorize(ctx, Req{Venue: "okx", Asset: "OVR", USDEst: 100, RulingRef: fmt.Sprint(rid2)}); err == nil {
		t.Error("他资产裁决行应拒（域绑定）")
	}
	// 歧义资产超$1=禁处置（GHOST 宇宙外）
	if _, err = g.Authorize(ctx, Req{Venue: "okx", Asset: "GHOST", USDEst: 5}); err == nil {
		t.Error("未归类歧义资产超$1应拒")
	}
	// 歧义资产 <$1=放行（free 档先于歧义闸——章法只禁超$1处置）
	if _, err = g.Authorize(ctx, Req{Venue: "okx", Asset: "GHOST", USDEst: 0.5}); err != nil {
		t.Errorf("歧义<$1应放行: %v", err)
	}
	// ExecuteConvert：超阈无 ruling 在 Post 前 fail-closed（api 未被调）
	api := &fakeAPI{}
	if _, err = g.ExecuteConvert(ctx, api, "easy-convert",
		Req{Venue: "okx", Asset: "OVR", USDEst: 100}, []byte(`{}`)); err == nil {
		t.Error("ExecuteConvert 超阈无 ruling 应拒")
	}
	if api.called {
		t.Error("ExecuteConvert 拒后 venue 不应被调")
	}
	// ExecuteConvert 放行径——ruling 在案则转发正确端点
	if _, err = g.ExecuteConvert(ctx, api, "asset-convert",
		Req{Venue: "okx", Asset: "OVR", USDEst: 100, RulingRef: fmt.Sprint(rid)}, []byte(`{}`)); err != nil {
		t.Fatalf("ExecuteConvert 放行径败: %v", err)
	}
	if !api.called || api.path != "/api/v5/asset/convert/trade" {
		t.Errorf("放行后应转发 asset-convert 端点: %+v", api)
	}
}

// TestStrategyDerived 派生面：open fin_position 腿→strategy 册→闸拒。
func TestStrategyDerived(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	var eid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(token_id,inst_id,notional_usd,state)
		VALUES(gen_random_uuid(),'ZZZ-USDT-SWAP',1,'open') RETURNING id`).Scan(&eid); err != nil {
		t.Fatalf("exec seed: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state)
		VALUES($1,1,'t-ord','okx','buy','ZZZ-USDT-SWAP',1,'filled')`, eid); err != nil {
		t.Fatalf("leg seed: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd)
		VALUES($1,NULL,'ZZZ-USDT-SWAP',1)`, eid); err != nil {
		t.Fatalf("pos seed: %v", err)
	}
	idx, err := assetbook.Load(ctx, pool)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	book, _ := idx.Resolve("okx", "", "ZZZ")
	if book != assetbook.Strategy {
		t.Fatalf("open 仓位腿应派生 strategy 册: got %s", book)
	}
	g := New(pool)
	if _, err := g.Authorize(ctx, Req{Venue: "okx", Asset: "ZZZ", USDEst: 0.001}); err == nil {
		t.Error("strategy 册应禁处置（生命周期全权）")
	}
}
