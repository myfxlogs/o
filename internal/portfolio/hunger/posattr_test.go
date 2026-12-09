package hunger

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-70600 锚桩（订单归因守望——cutoff 后开/平侧归因缺席→
// reason_missing 升件）：
// ①cutoff 后开仓 reason_kv 缺 open→升件载 #id+开侧；
// ②cutoff 后开仓归因齐（open+close 双侧）→零升件；
// ③cutoff 前开仓双侧 NULL=前史豁免→零升件（spec 不追溯钉死）；
// ④前史仓 cutoff 后平仓缺 close 侧→平侧缺席仍报（open 侧豁免
//   不误报——markClosed 合并径应照常落平侧码）；
// ⑤二次拍窗内去重零新增。

func posattrFixture(t *testing.T) (*Sensor, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return New(pool, cfg), pool
}

// seedPosAttr 落 fin_position 行：先备 fin_execution 父行（FK
// 实证在案），openedAt/closedAt 可空回拨，reason_kv 直通
// （nil=全 NULL 前史形）。
func seedPosAttr(t *testing.T, pool *pgxpool.Pool, inst string, openedAt time.Time,
	closedAt *time.Time, kv *string) int64 {
	t.Helper()
	ctx := context.Background()
	var eid int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO fin_execution(inst_id,notional_usd,state)
		 VALUES($1,50,'closed') RETURNING id`, inst).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	var id int64
	var kvArg any
	if kv != nil {
		kvArg = *kv
	}
	err := pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,inst_id,notional_usd,opened_at,closed_at,state,reason_kv)
		 VALUES($1,$2,50,$3,$4,CASE WHEN $4::timestamptz IS NULL THEN 'open' ELSE 'closed' END,$5::jsonb) RETURNING id`,
		eid, inst, openedAt, closedAt, kvArg).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func posAttrEscRows(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT note FROM ops_event WHERE event IN ('升件','候票','观测')
		 AND esc_class='订单归因' AND esc_scope='reason_missing' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

func TestPosAttrOpenMissing(t *testing.T) {
	s, pool := posattrFixture(t)
	ctx := context.Background()
	id := seedPosAttr(t, pool, "TST-USDT-SWAP", time.Now(), nil, nil) // cutoff后开仓无归因
	if err := s.ProbePositionAttr(ctx); err != nil {
		t.Fatal(err)
	}
	esc := posAttrEscRows(t, pool)
	if len(esc) != 1 {
		t.Fatalf("升件行数=%d 期望1：%v", len(esc), esc)
	}
	if !strings.Contains(esc[0], "#"+itoa(id)+"(") || !strings.Contains(esc[0], "开侧") {
		t.Fatalf("升件 note 缺票位/缺席侧：%s", esc[0])
	}
}

func TestPosAttrFullAttributionSilent(t *testing.T) {
	s, pool := posattrFixture(t)
	ctx := context.Background()
	kv := `{"open":{"code":"dir_perp_mom"},"close":{"code":"stop_loss"}}`
	closed := time.Now()
	seedPosAttr(t, pool, "TST-USDT-SWAP", time.Now().Add(-time.Hour), &closed, &kv)
	if err := s.ProbePositionAttr(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(posAttrEscRows(t, pool)); n != 0 {
		t.Fatalf("归因齐仓误报升件 %d 行", n)
	}
}

func TestPosAttrPreCutoffExempt(t *testing.T) {
	s, pool := posattrFixture(t)
	ctx := context.Background()
	// cutoff(2026-12-08T01:00Z) 前开仓双侧 NULL=前史豁免
	old := time.Date(2026, 12, 7, 16, 7, 28, 0, time.UTC)
	closed := time.Date(2026, 12, 7, 16, 8, 0, 0, time.UTC)
	seedPosAttr(t, pool, "TST-USDT-SWAP", old, &closed, nil)
	if err := s.ProbePositionAttr(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(posAttrEscRows(t, pool)); n != 0 {
		t.Fatalf("前史仓误报升件 %d 行（spec 不追溯钉死）", n)
	}
}

func TestPosAttrCloseSideMissing(t *testing.T) {
	s, pool := posattrFixture(t)
	ctx := context.Background()
	// 前史仓（cutoff前开仓）cutoff后平仓但 reason_kv 无 close 侧——
	// markClosed 合并径断实证仍报平侧（open 侧前史豁免不误报）
	old := time.Date(2026, 12, 7, 16, 7, 28, 0, time.UTC)
	closed := time.Now()
	seedPosAttr(t, pool, "TST-USDT-SWAP", old, &closed, nil)
	if err := s.ProbePositionAttr(ctx); err != nil {
		t.Fatal(err)
	}
	esc := posAttrEscRows(t, pool)
	if len(esc) != 1 {
		t.Fatalf("升件行数=%d 期望1：%v", len(esc), esc)
	}
	if !strings.Contains(esc[0], "平侧") || strings.Contains(esc[0], "开侧") {
		t.Fatalf("缺席侧分列错——应只载平侧：%s", esc[0])
	}
}

func TestPosAttrDedup(t *testing.T) {
	s, pool := posattrFixture(t)
	ctx := context.Background()
	seedPosAttr(t, pool, "TST-USDT-SWAP", time.Now(), nil, nil)
	if err := s.ProbePositionAttr(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbePositionAttr(ctx); err != nil { // 二拍窗内去重
		t.Fatal(err)
	}
	if n := len(posAttrEscRows(t, pool)); n != 1 {
		t.Fatalf("窗内复拍重复升件 %d 行（期望1）", n)
	}
}
