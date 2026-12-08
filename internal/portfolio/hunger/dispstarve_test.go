package hunger

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// O-48093 锚桩（派发超时哨——dispatchable票龄>阈→dispatch_starved升件）：
// ①P2 票龄>2h→升件落且 note 载票号；②P2 票龄<2h→零升件；
// ③P3 阈=6h（3h 不响/7h 响）；④二次拍窗内去重零新增；
// ⑤无证=票（manual 面）超龄不误报——派发域边界钉死；
// ⑥阈键缺=fail-closed 上抛（缺键不静默放行）。

func dispstarveFixture(t *testing.T) (*Sensor, *pgxpool.Pool, *config.Client) {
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
	return New(pool, cfg), pool, cfg
}

// seedDispTicket 落一张 desk 工单票：note 头 '工单/' 定 tkind、
// '级=P<d>' 定 level、'证=' 入派发窗；ageHours 回拨 filed_ts。
func seedDispTicket(t *testing.T, pool *pgxpool.Pool, level int, ageHours float64, withZheng bool) int64 {
	t.Helper()
	note := "工单/dispstarve-anchor-" + strconv.FormatInt(time.Now().UnixNano(), 36) + ": 级=P" + string(rune('0'+level)) + " 派发超时锚测"
	if withZheng {
		note += "——证=fixture-48093"
	}
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('自我','工单','', $1, now()-make_interval(hours=>$2)) RETURNING id`,
		note, ageHours).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func dispEscRows(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT note FROM ops_event WHERE event IN ('升件','候票','观测')
		 AND esc_class='派发' AND esc_scope='dispatch_starved' ORDER BY id`)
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

func TestDispStarveP2OverThreshold(t *testing.T) {
	s, pool, _ := dispstarveFixture(t)
	ctx := context.Background()
	id := seedDispTicket(t, pool, 2, 3, true) // P2 阈 2h，龄 3h=超时
	if err := s.ProbeDispatchStarve(ctx); err != nil {
		t.Fatal(err)
	}
	esc := dispEscRows(t, pool)
	if len(esc) != 1 {
		t.Fatalf("升件行数=%d 期望1：%v", len(esc), esc)
	}
	want := "#" + itoa(id) + "(P2,"
	if !strings.Contains(esc[0], want) {
		t.Fatalf("升件 note 缺票号/级别：%s", esc[0])
	}
}

func TestDispStarveUnderThreshold(t *testing.T) {
	s, pool, _ := dispstarveFixture(t)
	ctx := context.Background()
	seedDispTicket(t, pool, 2, 1, true) // P2 龄 1h<2h 阈
	if err := s.ProbeDispatchStarve(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(dispEscRows(t, pool)); n != 0 {
		t.Fatalf("阈内票误报升件 %d 行", n)
	}
}

func TestDispStarveP3Threshold(t *testing.T) {
	s, pool, _ := dispstarveFixture(t)
	ctx := context.Background()
	fresh := seedDispTicket(t, pool, 3, 3, true) // P3 龄 3h<6h 阈=不响
	id := seedDispTicket(t, pool, 3, 7, true)    // P3 龄 7h>6h 阈=响
	if err := s.ProbeDispatchStarve(ctx); err != nil {
		t.Fatal(err)
	}
	esc := dispEscRows(t, pool)
	if len(esc) != 1 {
		t.Fatalf("升件行数=%d 期望1：%v", len(esc), esc)
	}
	if !strings.Contains(esc[0], "#"+itoa(id)+"(") || strings.Contains(esc[0], "#"+itoa(fresh)+"(") {
		t.Fatalf("升件 note 应只载超龄 P3 票：%s", esc[0])
	}
}

func TestDispStarveDedup(t *testing.T) {
	s, pool, _ := dispstarveFixture(t)
	ctx := context.Background()
	seedDispTicket(t, pool, 2, 3, true)
	if err := s.ProbeDispatchStarve(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDispatchStarve(ctx); err != nil { // 二拍窗内去重
		t.Fatal(err)
	}
	if n := len(dispEscRows(t, pool)); n != 1 {
		t.Fatalf("窗内复拍重复升件 %d 行（期望1）", n)
	}
}

func TestDispStarveNonDispatchable(t *testing.T) {
	s, pool, _ := dispstarveFixture(t)
	ctx := context.Background()
	seedDispTicket(t, pool, 2, 10, false) // 无证=票 manual 面——派发域外
	if err := s.ProbeDispatchStarve(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(dispEscRows(t, pool)); n != 0 {
		t.Fatalf("无证=票误入派发域升件 %d 行", n)
	}
}

func TestDispStarveMissingKeyFailClosed(t *testing.T) {
	s, pool, cfg := dispstarveFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`DELETE FROM app_config WHERE key IN
		 ('dm.hunger.dispstarve_p2_hours','dm.hunger.dispstarve_p3_hours')`); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ProbeDispatchStarve(ctx); err == nil {
		t.Fatal("阈键缺席=fail-closed 上抛期望，实得 nil")
	}
}
