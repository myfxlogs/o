package hunger

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-70580 锚桩（派发超龄守望——lifecycle dispatchable 未领票龄
// >阈→派发超龄升件，valence 随龄三档爬坡）：
// ①龄 5h>缺省 4h 阈→dispatch_stale 档升件落且 note 载 #tn；
// ②龄 2h<阈→零升件；③三档分档：5h/13h/25h→stale/aged/critical
// 三 scope 各一件 note 载对应票；④二次拍窗内去重零新增；
// ⑤无证=票（dispatchable=f）超龄不误报——派发域边界钉死；
// ⑥dispatch.stale_hours 热键覆盖缺省（=2 时 3h 票即响）；
// ⑦键缺席=回缺省 4h 不 fail-closed（验收守望径——stakecarry
// 同先例）。

func dispstaleFixture(t *testing.T) (*Sensor, *pgxpool.Pool, *config.Client) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	// 共享 schema 跨测残留防：阈键钉回缺省 4（他测 upsert 不回卷）。
	if _, err := pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('dispatch.stale_hours','4')
		 ON CONFLICT (key) DO UPDATE SET value='4'`); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return New(pool, cfg), pool, cfg
}

// seedStaleTicket 落 dispatchable 工单票（seedDispTicket 同径——
// '工单/' 定 tkind、'证=' 入派发窗）后 REFRESH lifecycle MV 令
// 投影面见票；返 desk 事件 id（=lifecycle desk_id 面）。
func seedStaleTicket(t *testing.T, pool *pgxpool.Pool, ageHours float64) int64 {
	t.Helper()
	id := seedDispTicket(t, pool, 2, ageHours, true)
	if _, err := pool.Exec(context.Background(),
		`REFRESH MATERIALIZED VIEW fin_ticket_lifecycle_mv`); err != nil {
		t.Fatal(err)
	}
	return id
}

// staleTnOf 经 desk_id 反查 lifecycle 投影 tn（note #簇号断言件）。
func staleTnOf(t *testing.T, pool *pgxpool.Pool, deskID int64) string {
	t.Helper()
	var tn string
	if err := pool.QueryRow(context.Background(),
		`SELECT tn FROM fin_ticket_lifecycle WHERE desk_id=$1`,
		deskID).Scan(&tn); err != nil {
		t.Fatalf("lifecycle 投影无 desk_id=%d 行: %v", deskID, err)
	}
	return tn
}

func dispStaleEscRows(t *testing.T, pool *pgxpool.Pool) map[string][]string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT esc_scope, note FROM ops_event WHERE event IN ('升件','候票','观测')
		 AND esc_class='派发超龄' ORDER BY esc_scope, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var sc, n string
		if err := rows.Scan(&sc, &n); err != nil {
			t.Fatal(err)
		}
		out[sc] = append(out[sc], n)
	}
	return out
}

func TestDispStaleOverThreshold(t *testing.T) {
	s, pool, _ := dispstaleFixture(t)
	ctx := context.Background()
	deskID := seedStaleTicket(t, pool, 5) // 缺省阈 4h，龄 5h=超时
	tn := staleTnOf(t, pool, deskID)
	if err := s.ProbeDispatchStale(ctx); err != nil {
		t.Fatal(err)
	}
	esc := dispStaleEscRows(t, pool)
	if len(esc["dispatch_stale"]) != 1 {
		t.Fatalf("dispatch_stale 升件行数=%d 期望1：%v", len(esc["dispatch_stale"]), esc)
	}
	if !strings.Contains(esc["dispatch_stale"][0], "#"+tn+"(") {
		t.Fatalf("升件 note 缺票号 tn=%s：%s", tn, esc["dispatch_stale"][0])
	}
}

func TestDispStaleUnderThreshold(t *testing.T) {
	s, pool, _ := dispstaleFixture(t)
	ctx := context.Background()
	seedStaleTicket(t, pool, 2) // 龄 2h<4h 阈
	if err := s.ProbeDispatchStale(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(dispStaleEscRows(t, pool)); n != 0 {
		t.Fatalf("阈内票误报升件 %d 行", n)
	}
}

func TestDispStaleBands(t *testing.T) {
	s, pool, _ := dispstaleFixture(t)
	ctx := context.Background()
	d1 := seedStaleTicket(t, pool, 5)  // ≥1T→stale
	d2 := seedStaleTicket(t, pool, 13) // ≥3T=12h→aged
	d3 := seedStaleTicket(t, pool, 25) // ≥6T=24h→critical
	tn1, tn2, tn3 := staleTnOf(t, pool, d1), staleTnOf(t, pool, d2), staleTnOf(t, pool, d3)
	if err := s.ProbeDispatchStale(ctx); err != nil {
		t.Fatal(err)
	}
	esc := dispStaleEscRows(t, pool)
	for scope, want := range map[string]string{
		"dispatch_stale":          tn1,
		"dispatch_stale_aged":     tn2,
		"dispatch_stale_critical": tn3,
	} {
		rows := esc[scope]
		if len(rows) != 1 {
			t.Fatalf("%s 升件行数=%d 期望1：%v", scope, len(rows), esc)
		}
		if !strings.Contains(rows[0], "#"+want+"(") {
			t.Fatalf("%s note 缺票号 tn=%s：%s", scope, want, rows[0])
		}
	}
	// 档间互不串票：stale note 不含 aged/critical 票号
	if strings.Contains(esc["dispatch_stale"][0], "#"+tn2+"(") ||
		strings.Contains(esc["dispatch_stale"][0], "#"+tn3+"(") {
		t.Fatalf("stale 档串档票：%s", esc["dispatch_stale"][0])
	}
}

func TestDispStaleDedup(t *testing.T) {
	s, pool, _ := dispstaleFixture(t)
	ctx := context.Background()
	seedStaleTicket(t, pool, 5)
	if err := s.ProbeDispatchStale(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDispatchStale(ctx); err != nil { // 二拍窗内去重
		t.Fatal(err)
	}
	for scope, rows := range dispStaleEscRows(t, pool) {
		if len(rows) != 1 {
			t.Fatalf("%s 窗内复拍重复升件 %d 行（期望1）", scope, len(rows))
		}
	}
}

func TestDispStaleNonDispatchable(t *testing.T) {
	s, pool, _ := dispstaleFixture(t)
	ctx := context.Background()
	seedDispTicket(t, pool, 2, 10, false) // 无证=票 manual 面——非 dispatchable
	if _, err := pool.Exec(ctx,
		`REFRESH MATERIALIZED VIEW fin_ticket_lifecycle_mv`); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDispatchStale(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(dispStaleEscRows(t, pool)); n != 0 {
		t.Fatalf("无证=票误入派发域升件 %d 行", n)
	}
}

func TestDispStaleThresholdOverride(t *testing.T) {
	s, pool, cfg := dispstaleFixture(t)
	ctx := context.Background()
	seedStaleTicket(t, pool, 3) // 缺省 4h 阈下龄 3h=阈内
	if _, err := pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('dispatch.stale_hours','2')
		 ON CONFLICT (key) DO UPDATE SET value='2'`); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDispatchStale(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(dispStaleEscRows(t, pool)["dispatch_stale"]); n != 1 {
		t.Fatalf("阈键=2h 时 3h 票应响，实得 %d 行", n)
	}
}

func TestDispStaleMissingKeyDefault(t *testing.T) {
	s, pool, cfg := dispstaleFixture(t)
	ctx := context.Background()
	seedStaleTicket(t, pool, 5) // 龄 5h——键缺席应回缺省 4h 仍响
	if _, err := pool.Exec(ctx,
		`DELETE FROM app_config WHERE key='dispatch.stale_hours'`); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDispatchStale(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(dispStaleEscRows(t, pool)["dispatch_stale"]); n != 1 {
		t.Fatalf("阈键缺席回缺省 4h 期望响，实得 %d 行", n)
	}
}
