package main

// perfnav_strike_test.go —— O-100003 B1/B6 接线验收：stub 读件束
// →perfnavAssembleReq→Assemble→WriteStrike→GetStrike 全链 PG 实证
// （shadow 落账+腿明细+units 对账源）。真 capscope 种子/真迁移
// 种子基准 epoch:2026-12-10——禁桩 SSOT/基准面。

import (
	"context"
	"testing"
	"time"

	"o/internal/ledger/perfnav"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
	"o/internal/trading/okxexec"
)

func TestPerfnavStrikeShadowWrite(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	svc := coreService{pool: pool,
		perfnavReads: &perfnavReads{
			tradingBal: func(context.Context) ([]okxexec.BalanceDetail, error) {
				return []okxexec.BalanceDetail{
					{Ccy: "USDT", CashBal: "1000.5", Eq: "1000.5"},
				}, nil
			},
			fundingBal: func(context.Context) ([]okxAssetBal, error) {
				return []okxAssetBal{{Ccy: "USDT", Bal: "200"}}, nil
			},
			earnBal: func(context.Context) ([]okxEarnBal, error) {
				return []okxEarnBal{{Ccy: "USDT", Amt: "7800"}}, nil
			},
			dcdAll: func(context.Context) ([]okxexec.DcdOrder, error) {
				return []okxexec.DcdOrder{{
					OrdID: "t-dcd-1", State: "live",
					NotionalCcy: "USDT", NotionalSz: "450",
				}}, nil
			},
		},
		posLive: func(context.Context) ([]okxexec.Position, error) {
			return []okxexec.Position{{
				InstID: "SATS-USDT-SWAP", Pos: "-399", PosSide: "short",
				PosID: "p-sats-1", Ccy: "USDT", Upl: "0.1598",
			}}, nil
		},
		mt5Live: func(context.Context) ([]mt5Acct, error) {
			return []mt5Acct{{Login: "110660304", Venue: "xmglobal", Equity: 5000}}, nil
		},
	}
	navDate := time.Now().UTC().Truncate(24 * time.Hour)
	req, nLegs, nMiss, err := svc.perfnavAssembleReq(ctx, navDate, time.Now(), true)
	if err != nil {
		t.Fatal(err)
	}
	if nLegs < 6 {
		t.Fatalf("腿数过少 legs=%d missing=%d req=%+v", nLegs, nMiss, req.Missing)
	}
	a, err := perfnav.Assemble(req)
	if err != nil {
		t.Fatal(err)
	}
	if a.State != perfnav.StrikeShadow {
		t.Fatalf("state=%s missing=%+v——shadow 应全腿计价落账", a.State, a.MissingLegs)
	}
	if a.NavPerUnit == nil || a.NavPerUnit.Sign() <= 0 {
		t.Fatalf("nav_per_unit=%v", a.NavPerUnit)
	}
	if err := perfnav.WriteStrike(ctx, pool, req, a); err != nil {
		t.Fatalf("WriteStrike: %v", err)
	}
	row, err := perfnav.GetStrike(ctx, pool, navDate)
	if err != nil || row == nil {
		t.Fatalf("GetStrike: %v row=%v", err, row)
	}
	if row.State != perfnav.StrikeShadow {
		t.Fatalf("落账 state=%s", row.State)
	}
	// 腿级明细在册——input 行数=Counted 数（含列示腿）。
	var nInput int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_perf_nav_input WHERE nav_date=$1`,
		navDate.Format("2006-01-02")).Scan(&nInput); err != nil {
		t.Fatal(err)
	}
	if nInput != len(a.Counted) {
		t.Fatalf("input 行数=%d counted=%d", nInput, len(a.Counted))
	}
	// MT5 权益腿+mt5eq 键形+hedge 不标组（无 SATS 现货侧）。
	var mt5Key, satsGrp string
	if err := pool.QueryRow(ctx, `SELECT leg_key, COALESCE(net_group,'')
		FROM fin_perf_nav_input WHERE nav_date=$1 AND leg_key LIKE 'mt5eq:%'`,
		navDate.Format("2006-01-02")).Scan(&mt5Key, &satsGrp); err != nil {
		t.Fatalf("mt5eq 腿缺席: %v", err)
	}
	if mt5Key != "mt5eq:xmglobal:110660304" {
		t.Fatalf("mt5eq 键=%q", mt5Key)
	}
	var posGrp string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(net_group,'')
		FROM fin_perf_nav_input WHERE nav_date=$1 AND asset='SATS-USDT-SWAP'`,
		navDate.Format("2006-01-02")).Scan(&posGrp); err != nil {
		t.Fatal(err)
	}
	if posGrp != "" {
		t.Fatalf("无现货侧 SATS 腿被误标组 %q", posGrp)
	}
}

// 读件败→MissingLeg→rejected_incomplete（fail-closed 不假零）。
func TestPerfnavStrikeReadFailRejected(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	svc := coreService{pool: pool,
		perfnavReads: &perfnavReads{
			tradingBal: func(context.Context) ([]okxexec.BalanceDetail, error) {
				return nil, context.DeadlineExceeded
			},
			fundingBal: func(context.Context) ([]okxAssetBal, error) { return nil, nil },
			earnBal:    func(context.Context) ([]okxEarnBal, error) { return nil, nil },
			dcdAll:     func(context.Context) ([]okxexec.DcdOrder, error) { return nil, nil },
		},
		posLive: func(context.Context) ([]okxexec.Position, error) { return nil, nil },
		mt5Live: func(context.Context) ([]mt5Acct, error) { return nil, nil },
	}
	navDate := time.Now().UTC().Truncate(24 * time.Hour)
	req, _, nMiss, err := svc.perfnavAssembleReq(ctx, navDate, time.Now(), true)
	if err != nil {
		t.Fatal(err)
	}
	if nMiss == 0 {
		t.Fatal("读败应产 MissingLeg")
	}
	a, err := perfnav.Assemble(req)
	if err != nil {
		t.Fatal(err)
	}
	if a.State != perfnav.StrikeRejectedIncomplete {
		t.Fatalf("state=%s——active 缺腿应 rejected", a.State)
	}
}
