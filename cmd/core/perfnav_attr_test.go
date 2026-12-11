package main

// perfnav_attr_test.go —— O-100003 B6 attribution net_group 维验收：
// perfnavGroupDeltas 两期 official 腿组净值变动分解 PG 实证——
// 组内多腿求和/net_counted=false component 不入分解/新现组全额
// 进/消亡组全额出/无组腿落 '(ungrouped)' 桶（对账语义锚）。

import (
	"context"
	"math/big"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestPerfnavGroupDeltas(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	d0, d1 := "2026-01-05", "2026-01-06"
	// 腿夹具：(nav_date, leg_key, net_group, net_value, counted)
	// net_value>0=asset_value_usd；<0=−liability_value_usd。
	type leg struct {
		nd, key, grp string
		val          string
		counted      bool
		scope        string // 空=active
	}
	legs := []leg{
		// g1 对冲组——d0 净 50（100 多腿−50 空腿），d1 净 70→Δ+20
		{d0, "g1-spot", "g1", "100", true, ""},
		{d0, "g1-swap", "g1", "-50", true, ""},
		{d0, "g1-comp", "g1", "7", false, ""}, // component 去重腿不入分解
		{d1, "g1-spot", "g1", "120", true, ""},
		{d1, "g1-swap", "g1", "-50", true, ""},
		{d1, "g1-comp", "g1", "9", false, ""},
		// g2 仅 d0——消亡组 Δ=−30
		{d0, "g2-a", "g2", "30", true, ""},
		// g3 仅 d1——新现组 Δ=+5
		{d1, "g3-a", "g3", "5", true, ""},
		// 无组腿（cash 类）——d0 1000→d1 1010，Δ+10 落 (ungrouped)
		{d0, "cash-a", "", "1000", true, ""},
		{d1, "cash-a", "", "1010", true, ""},
		// scope_state≠active 腿不入分解（计费口径同 strike）——
		// 若漏闸此 999 会污染 g1 组值
		{d1, "g1-excl", "g1", "999", true, "excluded"},
	}
	for _, l := range legs {
		var av, lv string
		if l.val[0] == '-' {
			lv = l.val[1:]
			av = "0"
		} else {
			av = l.val
			lv = "0"
		}
		sc := l.scope
		if sc == "" {
			sc = "active"
		}
		if _, err := pool.Exec(ctx, `INSERT INTO fin_perf_nav_input
			(nav_date,venue,account_id,asset,asset_qty,price_usd,
			 asset_value_usd,liability_value_usd,source_type,
			 scope_state,leg_key,net_group,net_counted)
			VALUES ($1,'okx','acct','T',1,1,$2,$3,'balance',
				$7,$4,$5,$6)`,
			l.nd, av, lv, l.key, l.grp, l.counted, sc); err != nil {
			t.Fatalf("seed %s/%s: %v", l.nd, l.key, err)
		}
	}
	got, err := perfnavGroupDeltas(ctx, pool, d0, d1)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"g1": "20", "g2": "-30", "g3": "5", "(ungrouped)": "10",
	}
	if len(got) != len(want) {
		t.Fatalf("组数=%d want=%d got=%+v", len(got), len(want), got)
	}
	for _, g := range got {
		w, ok := want[g.key]
		if !ok {
			t.Fatalf("意外组键 %q", g.key)
		}
		wr, _ := new(big.Rat).SetString(w)
		if g.delta.Cmp(wr) != 0 {
			t.Fatalf("组 %s Δ=%v want=%s", g.key, g.delta, w)
		}
		if g.ungrouped != (g.key == "(ungrouped)") {
			t.Fatalf("组 %s ungrouped 标志错", g.key)
		}
	}
	// 对账不变量：Σ全组Δ = portfolio 口径 Δnet（组分解完备不重不漏）。
	// d0 counted 净 = g1(100−50)+g2(30)+ungrouped(1000) = 1080；
	// d1 counted 净 = g1(120−50)+g3(5)+ungrouped(1010) = 1085；Δ=5。
	sum := new(big.Rat)
	for _, g := range got {
		sum.Add(sum, g.delta)
	}
	if sum.Cmp(big.NewRat(5, 1)) != 0 {
		t.Fatalf("Σ组Δ=%v want=5（完备性对账）", sum)
	}
}

// TestPerfnavScopeTransfer 增补②探测器双面验收——面A腿身份
// 计费态翻转/面B余额族净流入（bill 闸+外部注资对账）PG 实证。
func TestPerfnavScopeTransfer(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	d0, d1 := "2026-02-02", "2026-02-03"
	// 腿身份元组：(acct, asset, source_type, leg_key, grp)
	type leg struct {
		nd, acct, asset, st, lk, grp, scope string
		cnt                                 bool
		net                                 string
	}
	legs := []leg{
		// 面A：custody:BTC 两期皆在，excluded→active 翻转 +63
		{d0, "a1", "BTC", "venue_api", "custody:BTC", "", "excluded", false, "63"},
		{d1, "a1", "BTC", "venue_api", "custody:BTC", "", "active", true, "63"},
		// 面B：cash:USDT@trading 两期皆无→新现 +100（无腿新生源）
		{d1, "trading", "USDT", "venue_api", "cash:USDT", "", "active", true, "100"},
		// 对照：cash:USDT@funding 500→450（常规余额变动 Δ−50 负侧）
		{d0, "funding", "USDT", "venue_api", "cash:USDT", "", "active", true, "500"},
		{d1, "funding", "USDT", "venue_api", "cash:USDT", "", "active", true, "450"},
		// 对照：pos 腿市值漂移 +10/−10（非余额族正delta不入posBal，
		// 负delta入negOut——与面B量子对账）
		{d0, "trading", "BTC", "venue_api", "pos:p1", "g1", "active", true, "200"},
		{d1, "trading", "BTC", "venue_api", "pos:p1", "g1", "active", true, "210"},
		{d0, "trading", "ETH", "venue_api", "pos:p2", "g1", "active", true, "200"},
		{d1, "trading", "ETH", "venue_api", "pos:p2", "g1", "active", true, "190"},
	}
	for _, l := range legs {
		if _, err := pool.Exec(ctx, `INSERT INTO fin_perf_nav_input
			(nav_date,venue,account_id,asset,asset_qty,price_usd,
			 asset_value_usd,liability_value_usd,source_type,
			 scope_state,leg_key,net_group,net_counted)
			VALUES ($1,'okx',$2,$3,1,1,$4,0,$5,$6,$7,$8,$9)`,
			l.nd, l.acct, l.asset, l.net, l.st, l.scope, l.lk, l.grp, l.cnt); err != nil {
			t.Fatalf("seed %s %s/%s: %v", l.nd, l.acct, l.lk, err)
		}
	}
	// 迁移型 bill 证据（type28 easy-convert 对）——窗=(d0,d1]
	if _, err := pool.Exec(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,raw)
		VALUES ('t-bill-1',$1,'BTC-USDT','SPOT','USDT','28','236',63,'{}')`,
		"2026-02-02 12:00+00"); err != nil {
		t.Fatal(err)
	}
	prevND := time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC)
	curND := time.Date(2026, 2, 3, 0, 0, 0, 0, time.UTC)
	svc := coreService{pool: pool}

	// 案1：extCapital=0——面A +63 + 面B(100−50−10=40) = 103
	total, byGroup, err := svc.perfnavScopeTransfer(ctx, prevND, curND, new(big.Rat))
	if err != nil {
		t.Fatal(err)
	}
	if total.Cmp(big.NewRat(103, 1)) != 0 {
		t.Fatalf("scope_transfer=%v want=103（面A63+面B40）byGroup=%v", total, byGroup)
	}
	if byGroup["(ungrouped)"].Cmp(big.NewRat(103, 1)) != 0 {
		t.Fatalf("ungrouped 桶=%v want=103", byGroup["(ungrouped)"])
	}

	// 案2：extCapital=30——面B unexplained=100−60−30=10 → 总 73
	ext := big.NewRat(30, 1)
	total2, _, err := svc.perfnavScopeTransfer(ctx, prevND, curND, ext)
	if err != nil {
		t.Fatal(err)
	}
	if total2.Cmp(big.NewRat(73, 1)) != 0 {
		t.Fatalf("extCapital=30 时 scope_transfer=%v want=73", total2)
	}

	// 案3：无迁移 bill 闸——删 bill 后面B=0 只剩面A 63
	if _, err := pool.Exec(ctx,
		`DELETE FROM fin_venue_bill WHERE bill_id='t-bill-1'`); err != nil {
		t.Fatal(err)
	}
	total3, _, err := svc.perfnavScopeTransfer(ctx, prevND, curND, new(big.Rat))
	if err != nil {
		t.Fatal(err)
	}
	if total3.Cmp(big.NewRat(63, 1)) != 0 {
		t.Fatalf("无 bill 闸 scope_transfer=%v want=63（面B闭闸）", total3)
	}
}
