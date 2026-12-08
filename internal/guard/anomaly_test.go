package guard

// anomaly_test.go —— 票抑单源锚（工单#52625/A007）：
// ①无票=基线照火（探针活性证）；②开工单在案=抑零火；
// ③补载类处置行（act='note' 纯注）不杀抑——词面轨复火病灶回归钉
//   （52454 实证：词面轨把任意处置行当销票，act 语义层只认 close）；
// ④销票后抑撤复火（自然复火径——销而未修再发照火契）。

import (
	"context"
	"strconv"
	"testing"
)

func anomalyEscCount(t *testing.T, ctx context.Context, w *Warden, posID int64) int {
	t.Helper()
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope='guard_leg_anomaly'
		AND note ~ ('仓 #'||$1::text||'([^0-9]|$)')`, strconv.FormatInt(posID, 10)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func seedScopeTicket(t *testing.T, ctx context.Context, w *Warden) int64 {
	t.Helper()
	var id int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('自我','工单','','工单/anomaly-suppress-test: 票抑锚测 scope=guard_leg_anomaly——证=fixture-52625')
		 RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestMarkLegAnomalyTicketSuppress(t *testing.T) {
	ctx, w, _ := setup(t)

	// ① 无票基线——照火（探针活性证）
	w.markLegAnomaly(ctx, 900001, "test_trig")
	if n := anomalyEscCount(t, ctx, w, 900001); n != 1 {
		t.Fatalf("①无票基线升件=%d 应1", n)
	}

	// ② 开工单在案——抑零火
	tid := seedScopeTicket(t, ctx, w)
	w.markLegAnomaly(ctx, 900002, "test_trig")
	if n := anomalyEscCount(t, ctx, w, 900002); n != 0 {
		t.Fatalf("②开工单在案仍升件=%d 应0", n)
	}

	// ③ 补载类处置行（act='note' 纯注非销非挂）——抑不杀（词面轨病灶回归钉）
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('施工席','处置','',$1)`,
		"工单#"+strconv.FormatInt(tid, 10)+" 时间锁补载 not-before=2099-01-01——模拟52454键载行"); err != nil {
		t.Fatal(err)
	}
	w.markLegAnomaly(ctx, 900003, "test_trig")
	if n := anomalyEscCount(t, ctx, w, 900003); n != 0 {
		t.Fatalf("③补载行杀抑复火升件=%d 应0（词面轨病灶回归）", n)
	}

	// ④ 销票后——抑撤复火
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('施工席','处置','',$1)`,
		"工单#"+strconv.FormatInt(tid, 10)+" 销——测试结案"); err != nil {
		t.Fatal(err)
	}
	w.markLegAnomaly(ctx, 900004, "test_trig")
	if n := anomalyEscCount(t, ctx, w, 900004); n != 1 {
		t.Fatalf("④销票后抑撤未复火升件=%d 应1", n)
	}
}
