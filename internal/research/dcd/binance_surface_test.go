// binance_surface_test.go —— O-49818 binance/dci 面桩测：注册面枚举→
// venue 分派 coins→评估证据 venue/surface→业主域 condreq venue 键。
package dcd

import (
	"context"
	"testing"
	"time"
)

// seedBinanceSurface 面注册重种（setup() 隔离删行——本测自持恢复）。
func seedBinanceSurface(t *testing.T, ctx context.Context, r *Runner) {
	t.Helper()
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_capability_surface
		(venue,surface,endpoint_family,product_family,rw_class,enabled)
		VALUES('binance','dci','/sapi/v1/dci','dual-investment','read',true)
		ON CONFLICT (venue,surface) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_opp_template
		(template,venue,surface,params,enabled,state,disabled_reason,ban_premise_kind)
		VALUES('dcd_call','binance','dci','{}',false,'candidate','t','none'),
		      ('dcd_put','binance','dci','{}',false,'candidate','t','none')
		ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
}

// BTC-C 夹具（bnd-dci- 命名空间+Uly/QuoteCcy 归一形——feed 投影同款）。
func binanceFixtureProducts() []Product {
	d7 := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Second)
	return []Product{
		{ProductID: "bnd-dci-9001", Uly: "BTC-USDT", QuoteCcy: "USDT",
			Direction: "C", Strike: 92000, Expiry: d7,
			AnnualizedYield: 0.13, MinSize: 0.01},
		{ProductID: "bnd-dci-9002", Uly: "BTC-USDT", QuoteCcy: "USDT",
			Direction: "P", Strike: 68000, Expiry: d7,
			AnnualizedYield: 0.11, MinSize: 100},
	}
}

// 面枚举→产品落 md_dcd_product(venue=binance)→评估卡 evidence 载
// venue/surface→BTC-C proposed 业主域分流 condreq(venue=binance,
// surface=dci)——模板 candidate 态不阻业主域径（路由在提案闸前）。
func TestBinanceDCISurfaceVenueEvidence(t *testing.T) {
	ctx, r := setup(t)
	seedBinanceSurface(t, ctx, r)
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,inst_id,last) VALUES(now(),'BTC-USDT',80000)`); err != nil {
		t.Fatal(err)
	}
	var coinVenue string
	r.AttachFeed(func(_ context.Context, s Surface) ([]Product, error) {
		if s.Venue == "binance" {
			return binanceFixtureProducts(), nil
		}
		return nil, nil // okx 面空——本测隔离 binance 径
	})
	r.AttachCoins(func(_ context.Context, venue string) (map[string]float64, error) {
		coinVenue = venue
		return map[string]float64{"BTC": 1, "USDT": 500}, nil
	})
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if coinVenue != "binance" {
		t.Fatalf("coins venue 分派未达 binance 面: %q", coinVenue)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM md_dcd_product
		WHERE venue='binance' AND surface='dci'`); n != 2 {
		t.Fatalf("binance 产品快照应 2 行: %d", n)
	}
	var evVenue, evSurface, proposalPath string
	if err := r.pool.QueryRow(ctx, `SELECT evidence->>'venue',evidence->>'surface',
		evidence->>'proposal_path' FROM fin_opp_eval
		WHERE inst_id='bnd-dci-9001' AND template='dcd_call'
		  AND evidence->>'arm' IS NULL
		ORDER BY id DESC LIMIT 1`).Scan(&evVenue, &evSurface, &proposalPath); err != nil {
		t.Fatalf("binance eval 行缺: %v", err)
	}
	if evVenue != "binance" || evSurface != "dci" {
		t.Fatalf("evidence 面归属错: venue=%s surface=%s", evVenue, evSurface)
	}
	// O-50205：binance 面=业主令自动申购——执行件径（评估卡即提案
	// 载体），owner_domain condreq/fin_proposal 双旁路（49818 时代
	// condreq 断言随执行件上线改判）。
	if proposalPath != "binance_exec_direct" {
		t.Fatalf("BTC-C 执行件径路由标记错（应 binance_exec_direct）: %s", proposalPath)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_condition_gap
		WHERE kind='holding' AND venue='binance' AND surface='dci'`); n != 0 {
		t.Fatalf("binance 执行件径应零 condreq: %d", n)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_proposal
		WHERE inst_id LIKE 'bnd-dci-%'`); n != 0 {
		t.Fatalf("binance candidate 模板态应零提案行: %d", n)
	}
}

// 分源隔离锚：binance 面 feed 败不连坐 okx 面产出（首个败因上抛但
// 余面照常——全灭才判臂败）。
func TestBinanceSurfaceFailureIsolation(t *testing.T) {
	ctx, r := setup(t)
	seedBinanceSurface(t, ctx, r)
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,inst_id,last) VALUES(now(),'BTC-USDT',80000)`); err != nil {
		t.Fatal(err)
	}
	// okx 面注册补回（setup 只删 binance——okx/dcd 种子在册）。
	r.AttachFeed(func(_ context.Context, s Surface) ([]Product, error) {
		if s.Venue == "binance" {
			return nil, context.DeadlineExceeded // binance 面败
		}
		return fixtureProducts(), nil // okx 面产出照常
	})
	r.AttachCoins(func(context.Context, string) (map[string]float64, error) {
		return map[string]float64{"BTC": 1, "USDT": 500}, nil
	})
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatalf("部分面败不应上抛（okx 产出在案）: %v", err)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM md_dcd_product
		WHERE surface='dcd'`); n != 6 {
		t.Fatalf("okx 面应照常落 6 行产品快照: %d", n)
	}
}
