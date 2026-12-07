package hunger

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// O-70530 订单归因扫描源桩测：同 reason_code 簇≥3→「订单归因:<code>」
// 签名升件；<3 零产；simdrill 演习仓排除；reason_code NULL 行不入簇；
// 跨码簇互不染（stop_loss×3 与 ttl_guard×2 并存只产前者）。

// seedAttrPos 归因仓 fixture：fin_strategy→fin_execution→fin_position
// （closed_at 置位=state 恒随 closed——fin_0218 FSM 触发器自愈归位）。
func seedAttrPos(t *testing.T, pool *pgxpool.Pool, tmpl, code string,
	ageDays float64, uniq int) {
	t.Helper()
	ctx := context.Background()
	var sid, eid int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd)
		 VALUES('BTC-USDT-SWAP',$1,'paper',100) RETURNING id`, fmt.Sprintf("%s_u%d", tmpl, uniq)).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		 VALUES($1,'BTC-USDT-SWAP',100,'closed') RETURNING id`, sid).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	var codeArg, rkv any
	if code != "" {
		codeArg = code
		rkv = `{"close":{"code":"` + code + `"}}`
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,
			opened_at,closed_at,reason_code,reason_kv)
		 VALUES($1,$2,'BTC-USDT-SWAP',100,
			now()-make_interval(days=>$3)-interval '1 hour',
			now()-make_interval(days=>$3),$4,$5::jsonb)`,
		eid, sid, ageDays, codeArg, rkv); err != nil {
		t.Fatal(err)
	}
}

func attrLessonCount(t *testing.T, pool *pgxpool.Pool, sig string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM fin_eng_lesson WHERE signature=$1`, sig).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMinerAttrClusterEscalates(t *testing.T) {
	s, pool := minerFixture(t)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		seedAttrPos(t, pool, "basis_fade", "stop_loss", 0.5, i)
	}
	// 对照簇：ttl_guard×2 未达阈零产；reason_code NULL 仓不入簇。
	seedAttrPos(t, pool, "basis_fade", "ttl_guard", 0.5, 3)
	seedAttrPos(t, pool, "basis_fade", "ttl_guard", 0.5, 4)
	seedAttrPos(t, pool, "basis_fade", "", 0.5, 9)

	produced, err := s.MineLessons(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if produced != 1 {
		t.Fatalf("produced=%d want 1（仅 stop_loss 簇达阈）", produced)
	}
	if n := attrLessonCount(t, pool, "订单归因:stop_loss"); n != 1 {
		t.Fatalf("订单归因:stop_loss 行=%d want 1", n)
	}
	for _, sig := range []string{"订单归因:ttl_guard", "订单归因:"} {
		if n := attrLessonCount(t, pool, sig); n != 0 {
			t.Fatalf("签名 %q 行=%d want 0（未达阈/NULL 不产）", sig, n)
		}
	}
	// pending 态+证据锚=fin_position.id 簇（numbers.evidence_ids 载荷）。
	var status string
	var nums []byte
	if err := pool.QueryRow(ctx,
		`SELECT status,numbers FROM fin_eng_lesson WHERE signature='订单归因:stop_loss'`).
		Scan(&status, &nums); err != nil {
		t.Fatal(err)
	}
	if status != "pending" {
		t.Fatalf("status=%q want pending", status)
	}
	if len(nums) == 0 || string(nums) == "null" {
		t.Fatal("numbers 载荷空——证据锚缺失")
	}
}

func TestMinerAttrSimdrillExcluded(t *testing.T) {
	s, pool := minerFixture(t)
	ctx := context.Background()
	// simdrill 演习仓×4 同码——演习死法非实战教训须排除零产；
	// 另补 1 实战仓凑不齐 3 阈——双排除面同验。
	for i := 0; i < 4; i++ {
		seedAttrPos(t, pool, "simdrill_funding", "funding_flip", 0.5, i)
	}
	seedAttrPos(t, pool, "basis_fade", "funding_flip", 0.5, 9)
	if _, err := s.MineLessons(ctx); err != nil {
		t.Fatal(err)
	}
	if n := attrLessonCount(t, pool, "订单归因:funding_flip"); n != 0 {
		t.Fatalf("simdrill 排除后实战仅1行——簇=%d want 0", n)
	}
}

func TestMinerAttrBelowThresholdZero(t *testing.T) {
	s, pool := minerFixture(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		seedAttrPos(t, pool, "basis_fade", "signal_flip", 0.5, i)
	}
	produced, err := s.MineLessons(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if produced != 0 {
		t.Fatalf("produced=%d want 0（同码×2 未达 ≥3 阈）", produced)
	}
	if n := attrLessonCount(t, pool, "订单归因:signal_flip"); n != 0 {
		t.Fatalf("簇行=%d want 0", n)
	}
	_ = ctx
}
