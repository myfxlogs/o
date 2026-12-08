// riskcap_test.go —— 帽约束矩阵锚（O-54613 B2 钦定验收格：超帽裁/低帽
// 不动/缺键照旧/nav 陈不生效/no_runit 跳过+margin 记行只记不闸）。
// 全测真库真跑零 skip（ops_event/app_config/md_equity_curve 三表
// 写读径——testdb 族库面）。
package riskcap

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
)

func seedNav(t *testing.T, pool *pgxpool.Pool, nav float64) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`DELETE FROM md_equity_curve WHERE venue='ledger'`); err != nil {
		t.Skipf("md_equity_curve 缺席: %v", err)
	}
	if nav > 0 {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO md_equity_curve(venue,ccy,equity,src,ts) VALUES('ledger','USDT',$1,'report_daily',now())`, nav); err != nil {
			t.Fatalf("nav 种败: %v", err)
		}
	}
}

func setCfg(t *testing.T, pool *pgxpool.Pool, key string, val float64) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO app_config(key,value) VALUES($1,$2)
		 ON CONFLICT(key) DO UPDATE SET value=$2`, key, fmt.Sprintf(`"%g"`, val)); err != nil {
		t.Fatalf("cfg 种败 %s: %v", key, err)
	}
}

func delCfg(t *testing.T, pool *pgxpool.Pool, key string) {
	t.Helper()
	_, _ = pool.Exec(context.Background(), `DELETE FROM app_config WHERE key=$1`, key)
}

func capRows(t *testing.T, pool *pgxpool.Pool, like string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT note FROM ops_event WHERE ticket='riskunit_cap' AND note LIKE $1 ORDER BY id`, like)
	if err != nil {
		t.Fatalf("量表读败: %v", err)
	}
	defer rows.Close()
	var ns []string
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		ns = append(ns, n)
	}
	return ns
}

// TestCapMatrix 帽约束五格+margin 记行——fam=captest 域测试键
// （riskunit.fam.captest.* 测试域键非生产族）。
func TestCapMatrix(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	fam := "captest"
	delCfg(t, pool, "riskunit.fam."+fam+".r_unit_usd")
	delCfg(t, pool, "riskunit.fam."+fam+".unit_notional_usd")
	delCfg(t, pool, "riskunit.fam."+fam+".f_active")
	e := New(pool, nil, nil)

	// 格① no_runit——三源皆空→跳过照旧。
	seedNav(t, pool, 1000)
	out := e.Eval(ctx, In{Fam: fam, Inst: "ZZZ", SID: "t#1", Want: 200, Active: true})
	if out.Eff != 200 || out.Src != "no_runit" {
		t.Fatalf("no_runit 格: %+v", out)
	}
	if len(capRows(t, pool, "sid=t#1%裁量=no_runit%")) != 1 {
		t.Fatal("no_runit 量表行缺")
	}

	// 种 R_unit=25/uNot=50/f=0.05 nav=1000 → n_cap=floor(50/25)=2。
	setCfg(t, pool, "riskunit.fam."+fam+".r_unit_usd", 25)
	setCfg(t, pool, "riskunit.fam."+fam+".unit_notional_usd", 50)

	// 格② 缺 f_active——照旧+反事实对照段在行。
	out = e.Eval(ctx, In{Fam: fam, Inst: "ZZZ", SID: "t#2", Want: 200, Active: true})
	if out.Eff != 200 || out.Src != "no_f_active" {
		t.Fatalf("no_f_active 格: %+v", out)
	}
	if len(capRows(t, pool, "sid=t#2%裁量=no_f_active%dry@f%")) != 1 {
		t.Fatal("no_f_active 反事实对照段缺")
	}

	// 格③ 超帽裁——want=300 欲 6 单位>n_cap=2→裁到 100。
	setCfg(t, pool, "riskunit.fam."+fam+".f_active", 0.05)
	out = e.Eval(ctx, In{Fam: fam, Inst: "ZZZ", SID: "t#3", Want: 300, Active: true})
	if out.Eff != 100 || !out.Enforced || out.NCap != 2 || out.NWant != 6 {
		t.Fatalf("超帽裁格: %+v", out)
	}

	// 格④ 低帽不动——want=80(1.6 单位)<帽 100。
	out = e.Eval(ctx, In{Fam: fam, Inst: "ZZZ", SID: "t#4", Want: 80, Active: true})
	if out.Eff != 80 {
		t.Fatalf("低帽不动格: %+v", out)
	}

	// 格⑤ 帽<1 单位拒开——want=200 f=0.005→n_cap=floor(5/25)=0→拒。
	setCfg(t, pool, "riskunit.fam."+fam+".f_active", 0.005)
	out = e.Eval(ctx, In{Fam: fam, Inst: "ZZZ", SID: "t#5", Want: 200, Active: true})
	if !out.Reject || out.Eff != 0 {
		t.Fatalf("拒开格: %+v", out)
	}

	// 格⑥ dry 不裁——同参 dry mode Eff 原样。
	out = e.Eval(ctx, In{Fam: fam, Inst: "ZZZ", SID: "t#6", Want: 300})
	if out.Eff != 300 || out.Enforced {
		t.Fatalf("dry 格: %+v", out)
	}

	// 格⑦ nav 陈——清 NAV 行→nav_stale 不生效照旧。
	seedNav(t, pool, 0)
	out = e.Eval(ctx, In{Fam: fam, Inst: "ZZZ", SID: "t#7", Want: 300, Active: true})
	if out.Eff != 300 || out.Src != "nav_stale" {
		t.Fatalf("nav_stale 格: %+v", out)
	}

	// margin 记行——nav=100 f=0.5 rUnit=25 want=900：margin_frac=9 >
	// U=(25/0.5)/900≈0.056 → margin_over_u 行落。
	seedNav(t, pool, 100)
	setCfg(t, pool, "riskunit.fam."+fam+".f_active", 0.5)
	e.Eval(ctx, In{Fam: fam, Inst: "ZZZ", SID: "t#8", Want: 900, Active: true})
	if len(capRows(t, pool, "sid=t#8%margin_over_u%")) != 1 {
		t.Fatal("margin_over_u 记行缺")
	}
}

// TestCapDedup 同窗幂等——同 sid+fam 24h 内第二拍不重落。
func TestCapDedup(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	fam := "capdup"
	delCfg(t, pool, "riskunit.fam."+fam+".r_unit_usd")
	e := New(pool, nil, nil)
	in := In{Fam: fam, Inst: "ZZZ", SID: "t#dup", Want: 100, Active: true}
	e.Eval(ctx, in)
	e.Eval(ctx, in)
	if n := len(capRows(t, pool, "sid=t#dup%")); n != 1 {
		t.Fatalf("dedup 失——n=%d", n)
	}
}

// TestCapDCD 有界族 UnitIsR 径——单位名义=R_unit 自身,n_cap=premium 计数。
func TestCapDCD(t *testing.T) {
	pool := testutil.Pool(t)
	fam := "capdcd"
	delCfg(t, pool, "riskunit.fam."+fam+".r_unit_usd")
	delCfg(t, pool, "riskunit.fam."+fam+".f_active")
	setCfg(t, pool, "riskunit.fam."+fam+".r_unit_usd", 30)
	setCfg(t, pool, "riskunit.fam."+fam+".f_active", 0.1)
	seedNav(t, pool, 900) // fE=90→n_cap=3 premium 份
	out := New(pool, nil, nil).Eval(context.Background(), In{
		Fam: fam, Inst: "BTC-P", SID: "t#dcd", Want: 200, UnitIsR: true, Active: true})
	if out.NCap != 3 || out.Eff != 90 {
		t.Fatalf("DCD 格: %+v", out)
	}
}
