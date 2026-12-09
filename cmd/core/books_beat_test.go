package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestBooksNoteShape(t *testing.T) {
	p := time.Date(2026, 11, 10, 15, 0, 0, 0, time.UTC)
	n := p.Add(24 * time.Hour)
	note := booksNote("5000|-4792", 5008.21, 216.0, 12.34, 4779.87, p, n, "")
	if !strings.HasPrefix(note, "v=5000|-4792 账房对账:") {
		t.Fatalf("头形败: %s", note)
	}
	for _, seg := range []string{"ΔNAV+5008.21", "净流+216.00", "盈亏+12.34", "未释+4779.87", "24h", "nav_residual"} {
		if !strings.Contains(note, seg) {
			t.Fatalf("缺段 %s: %s", seg, note)
		}
	}
}

// 三桶守恒——Δ=净流+盈亏+残差 定义面（残差=Δ-流-盈 必使等式闭合）。
func TestBooksBucketsClose(t *testing.T) {
	cases := [][3]float64{{5008.21, 216, 12.34}, {-4808, 0, 0}, {35.4, 0, 35.4}}
	for _, c := range cases {
		delta, flow, earned := c[0], c[1], c[2]
		resid := delta - flow - earned
		if delta-(flow+earned+resid) > 1e-9 {
			t.Fatalf("桶不闭合: %+v", c)
		}
	}
}

// O-27665 残差透镜：未载类+腿差拼段；空段不产透镜尾（阈内零扰）。
func TestBooksLensText(t *testing.T) {
	if got := booksLensText("", ""); got != "" {
		t.Fatalf("双空应产空串: %q", got)
	}
	got := booksLensText("owner_in/okx 10000x2;deposit/okx 52658.73x11", "+okx/USDT")
	for _, seg := range []string{"残差透镜:", "未载类[owner_in/okx 10000x2", "腿差[+okx/USDT]"} {
		if !strings.Contains(got, seg) {
			t.Fatalf("透镜缺段 %s: %q", seg, got)
		}
	}
	// 透镜尾接 booksNote——owner_in ±10k 注入形可读释因
	p := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	n := p.Add(24 * time.Hour)
	note := booksNote("0|-10000", -55.0, 0, 0, -10055.0, p, n, got)
	if !strings.Contains(note, "未载类[owner_in/okx") || !strings.Contains(note, "未释-10055.00") {
		t.Fatalf("透镜尾未入账页: %s", note)
	}
}

// O-49404：升件指纹=腿差签名——同 legDiff 两拍异 resid 第二拍不火
// （窗滑残差漂不破纹），异 legDiff（新腿集差）仍火。
func TestBooksEscFingerprintLegDiff(t *testing.T) {
	ctx := context.Background()
	pool := testutil.PoolIsolated(t) // NAV/腿窗全表断言——逐测独占面防共享 schema 串行
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM ops_event
		WHERE esc_scope='nav_residual' OR ticket='books_daily'`); err != nil {
		t.Fatalf("clean: %v", err)
	}
	nav := func(hoursAgo float64, equity float64) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO md_equity_curve(ts,venue,ccy,equity,src)
			VALUES(now()-make_interval(hours=>$1),'okx','NAV',$2,'test')`, hoursAgo, equity); err != nil {
			t.Fatalf("nav: %v", err)
		}
	}
	leg := func(venue, ccy string, hoursAgo float64) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO md_equity_curve(ts,venue,ccy,equity,src)
			VALUES(now()-make_interval(hours=>$1),$2,$3,1,'test')`, hoursAgo, venue, ccy); err != nil {
			t.Fatalf("leg: %v", err)
		}
	}
	// 布景：NAV 三帧递进（A=-50h 基线 10000，B=-26h，C=-22h，D=-18h），
	// okx/USDT 腿只在 -60h（窗前有账窗内断→腿差签名 '-okx/USDT' 恒定）。
	nav(50, 10000)
	leg("okx", "USDT", 60)
	svc := coreService{pool: pool}
	dead := map[string]time.Time{}
	fires := func(want int, tag string) {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
			WHERE event IN ('升件','候票','观测') AND esc_scope='nav_residual'`).Scan(&n); err != nil || n != want {
			t.Fatalf("%s 升件数=%d err=%v 期 %d", tag, n, err, want)
		}
	}
	// 拍1：latest=B(-26h)，prev=A(-50h)，resid=+1000 鬼——首火。
	nav(26, 11000)
	svc.booksBeat(ctx, dead)
	fires(1, "拍1")
	var fp1 string
	var escID int64
	if err := pool.QueryRow(ctx, `SELECT id,note FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope='nav_residual' ORDER BY id DESC LIMIT 1`).
		Scan(&escID, &fp1); err != nil || !strings.HasPrefix(fp1, "v=legs:-okx/USDT ") {
		t.Fatalf("指纹应=腿差签名 note=%.80q err=%v", fp1, err)
	}
	// 首火被处置引证（票面落账同构——未销才抑闸按引证行判已决）。
	if _, err := pool.Exec(ctx, `INSERT INTO ops_event(seat,event,note)
		VALUES('处置席','处置',$1)`, fmt.Sprintf("升件#%d 同判词延续", escID)); err != nil {
		t.Fatalf("处置引证行: %v", err)
	}
	// 拍2：latest=C(-22h)，prev 仍 A——resid=+1500 异值同签→抑火。
	nav(22, 11500)
	svc.booksBeat(ctx, dead)
	fires(1, "拍2同签异值")
	// 拍3：latest=D(-18h)+binance/USDT 新腿入窗——腿差签名变→异签火。
	nav(18, 12000)
	leg("binance", "USDT", 20)
	svc.booksBeat(ctx, dead)
	fires(2, "拍3异签")
}
