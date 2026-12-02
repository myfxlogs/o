// hypothesis_recall_test.go —— O-54617 回访闸三态锚：
// ①无实例→降回 parked+标记+升件（reason=no_instance）
// ②有血缘实例（现役）→静默不动
// ③实例全退役且零平仓→降回但 reason=all_retired_zero_close 分列
// 另锚：恩期内卡不判（grace）+五键缺键机读标。
package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func recallSetup(t *testing.T) (context.Context, coreService) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal("fin migrate:", err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"DELETE FROM fin_opp_hypothesis", "DELETE FROM fin_strategy",
		"DELETE FROM fin_position", "DELETE FROM fin_hypothesis_recall_mark",
		"DELETE FROM ops_event WHERE ticket='hypothesis_recall' OR esc_class='hypothesis_recall'"} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return ctx, coreService{pool: pool, cfg: cfg}
}

func mkCard(t *testing.T, ctx context.Context, c coreService, id int64, ageDays int, evidence string) {
	t.Helper()
	if _, err := c.pool.Exec(ctx, `INSERT INTO fin_opp_hypothesis(id,ts,venue,surface,family,leg_primitives,requirements,state,evidence)
		VALUES($1,now()-make_interval(days=>$2),'okx',$3,'testfam','{}','{}','adopted',$4::jsonb)
		ON CONFLICT (id) DO NOTHING`, id, ageDays, fmt.Sprintf("surf-%d", id), evidence); err != nil {
		t.Fatal("卡桩:", err)
	}
}

func cardState(t *testing.T, ctx context.Context, c coreService, id int64) string {
	t.Helper()
	var s string
	if err := c.pool.QueryRow(ctx, `SELECT state FROM fin_opp_hypothesis WHERE id=$1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// ①无实例→降回+标记+升件 reason=no_instance。
func TestRecallNoInstanceDemotes(t *testing.T) {
	ctx, c := recallSetup(t)
	mkCard(t, ctx, c, 901, 30, `{"ev_formula":"x","falsify":"y"}`)
	c.hypothesisRecallBeat(ctx)
	if s := cardState(t, ctx, c, 901); s != "parked" {
		t.Fatalf("无实例卡应降回 parked got %s", s)
	}
	var reason string
	if err := c.pool.QueryRow(ctx, `SELECT reason FROM fin_hypothesis_recall_mark WHERE hypothesis_id=901`).
		Scan(&reason); err != nil || reason != "no_instance" {
		t.Fatalf("标记应 no_instance got %q err=%v", reason, err)
	}
	var note string
	if err := c.pool.QueryRow(ctx, `SELECT note FROM ops_event WHERE esc_class='hypothesis_recall'
		AND esc_scope='card=901'`).Scan(&note); err != nil {
		t.Fatal("升件行应落:", err)
	}
	for _, want := range []string{"adopted 未消费降回", "reason=no_instance", "cost_formula", "data_needs", "provenance", "血缘覆盖="} {
		if !strings.Contains(note, want) {
			t.Fatalf("升件行缺 %q: %s", want, note)
		}
	}
}

// ②有现役血缘实例→静默不判。
func TestRecallConsumedSkips(t *testing.T) {
	ctx, c := recallSetup(t)
	mkCard(t, ctx, c, 902, 60, `{"ev_formula":"x","cost_formula":"c","data_needs":"d","falsify":"f","provenance":"p"}`)
	if _, err := c.pool.Exec(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,entered_at,criteria,venue,direction,hypothesis_ref)
		VALUES('X-USDT-SWAP','tmpl-x','live',10,now()-interval '40 days','{}','okx','long_perp_short_spot',902)`); err != nil {
		t.Fatal(err)
	}
	c.hypothesisRecallBeat(ctx)
	if s := cardState(t, ctx, c, 902); s != "adopted" {
		t.Fatalf("有实例卡应留 adopted got %s", s)
	}
	var n int
	c.pool.QueryRow(ctx, `SELECT count(*) FROM fin_hypothesis_recall_mark WHERE hypothesis_id=902`).Scan(&n)
	if n != 0 {
		t.Fatal("被消费卡不得落标记")
	}
}

// ③实例全退役且零平仓→降回 reason=all_retired_zero_close。
func TestRecallAllRetiredZeroCloseDemotes(t *testing.T) {
	ctx, c := recallSetup(t)
	mkCard(t, ctx, c, 903, 60, `{"ev_formula":"x","cost_formula":"c","data_needs":"d","falsify":"f","provenance":"p"}`)
	var sid int64
	if err := c.pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,entered_at,criteria,venue,direction,hypothesis_ref)
		VALUES('Y-USDT-SWAP','tmpl-y','retired',10,now()-interval '60 days','{}','okx','long_perp_short_spot',903) RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	var eid int64
	if err := c.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('Y-USDT-SWAP',10,'legged') RETURNING id`).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	// 开过仓但未平（closed_at NULL）——零平仓证。
	if _, err := c.pool.Exec(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at,closed_at)
		VALUES($1,$2,'Y-USDT-SWAP',10,now()-interval '60 days',NULL)`, eid, sid); err != nil {
		t.Fatal(err)
	}
	c.hypothesisRecallBeat(ctx)
	if s := cardState(t, ctx, c, 903); s != "parked" {
		t.Fatalf("全退役零平仓应降回 got %s", s)
	}
	var reason string
	if err := c.pool.QueryRow(ctx, `SELECT reason FROM fin_hypothesis_recall_mark WHERE hypothesis_id=903`).
		Scan(&reason); err != nil || reason != "all_retired_zero_close" {
		t.Fatalf("标记应 all_retired_zero_close got %q err=%v", reason, err)
	}
}

// 退役但有平仓史=消费过——不判。
func TestRecallRetiredWithCloseSkips(t *testing.T) {
	ctx, c := recallSetup(t)
	mkCard(t, ctx, c, 904, 60, `{}`)
	var sid int64
	if err := c.pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,entered_at,criteria,venue,direction,hypothesis_ref)
		VALUES('Z-USDT-SWAP','tmpl-z','retired',10,now()-interval '60 days','{}','okx','long_perp_short_spot',904) RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	var eid int64
	if err := c.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('Z-USDT-SWAP',10,'legged') RETURNING id`).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if _, err := c.pool.Exec(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at,closed_at)
		VALUES($1,$2,'Z-USDT-SWAP',10,now()-interval '60 days',now()-interval '55 days')`, eid, sid); err != nil {
		t.Fatal(err)
	}
	c.hypothesisRecallBeat(ctx)
	if s := cardState(t, ctx, c, 904); s != "adopted" {
		t.Fatalf("退役有平仓=消费过应静默 got %s", s)
	}
}

// 恩期内卡不判（grace——采纳即判=新卡冤杀防）。
func TestRecallGraceSkipsFresh(t *testing.T) {
	ctx, c := recallSetup(t)
	mkCard(t, ctx, c, 905, 2, `{}`) // 2d 龄 < 恩期 7d
	c.hypothesisRecallBeat(ctx)
	if s := cardState(t, ctx, c, 905); s != "adopted" {
		t.Fatalf("恩期内卡不判 got %s", s)
	}
}
