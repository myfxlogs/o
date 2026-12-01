package ledger

// bucket_mirror_test.go —— O-49025 搬移腿发起时簿记锚（spec 验收④）：
//   - 三桶 venue 读变→acct_transfer 腿当拍出（amount=eq−net 有符号，
//     account_id 直发，source_table=md_account_events 镜像帧锚）；
//   - 幂等：同读重拍 reconcile 零新增腿（收敛幂等——net=eq 后 delta≈0）；
//   - 边界：okx:dcd/exness 非 USDT 行零腿（spec 三桶钉死面）；
//   - 搬移腿不碰损益口径：realizedKinds 外（report.caliber 同源断言）。

import (
	"context"
	"testing"
)

// mirrorVen 三桶+对照组 venue 实读桩：earn 读降/funding 读升/trading 读升
// （阶梯赎回在飞形）；dcd/exness 大差在案=边界零腿对照。
func mirrorVen() map[[2]string]float64 {
	return map[[2]string]float64{
		{"okx:earn", "USDT"}:      0,   // 账 100→读 0=降读腿 -100
		{"okx:funding", "USDT"}:   50,  // 账 10→读 50=增读腿 +40
		{"okx:trading", "USDT"}:   560, // 账 500→读 560=增读腿 +60（三桶Σ=0 守恒组——O-53018 闸后唯守恒形入镜）
		{"okx:dcd", "USDT"}:       0,   // dcd 户入镜像面（O-53334）但零差不入组
		{"exness:3001157", "USD"}: 999, // 边界——异 venue/异币
	}
}

func mirrorLegs(t *testing.T, ctx context.Context, r *Runner) map[string]float64 {
	t.Helper()
	rows, err := r.pool.Query(ctx,
		`SELECT account_id, sum(amount) FROM fin_cashflow
			WHERE kind='acct_transfer' GROUP BY account_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var a string
		var v float64
		if err := rows.Scan(&a, &v); err != nil {
			t.Fatal(err)
		}
		out[a] = v
	}
	return out
}

func TestBucketMirrorBooksLegs(t *testing.T) {
	ctx, r := setup(t)
	// 账本底仓：三桶各存底（venue 读=镜像目标——差=未簿搬移）。
	for _, e := range []Entry{
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 100, AccountID: "okx:earn", SourceRef: 1, SourceTable: "t"},
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 10, AccountID: "okx:funding", SourceRef: 1, SourceTable: "t"},
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 500, AccountID: "okx:trading", SourceRef: 1, SourceTable: "t"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return mirrorVen(), nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	// 三桶各落一腿 delta=eq−net；dcd/exness 边界零腿。
	got := mirrorLegs(t, ctx, r)
	want := map[string]float64{
		"okx:earn": -100, "okx:funding": 40, "okx:trading": 60,
	}
	for acct, w := range want {
		if d := got[acct] - w; d > 1e-6 || d < -1e-6 {
			t.Fatalf("%s 搬移腿=%.4f 应=%.4f（全量 %v）", acct, got[acct], w, got)
		}
	}
	for _, acct := range []string{"okx:dcd", "exness:3001157", "okx:legacy"} {
		if v, ok := got[acct]; ok && v != 0 {
			t.Fatalf("边界账户 %s 不应落搬移腿 got=%.4f", acct, v)
		}
	}
	// 镜像后净额=venue 实读（对拍行集重算核验）。
	for _, k := range [][2]string{{"okx:earn", "USDT"}, {"okx:funding", "USDT"}, {"okx:trading", "USDT"}} {
		var net float64
		if err := r.pool.QueryRow(ctx,
			`SELECT COALESCE(sum(amount),0) FROM fin_cashflow
				WHERE account_id=$1 AND ccy=$2 AND kind NOT IN ('earn_in','earn_out')`,
			k[0], k[1]).Scan(&net); err != nil {
			t.Fatal(err)
		}
		if d := net - mirrorVen()[k]; d > 1e-6 || d < -1e-6 {
			t.Fatalf("%s 镜像后 net=%.4f 应=eq=%.4f", k[0], net, mirrorVen()[k])
		}
	}
	// 镜像帧行=读值快照锚（三桶各一 upsert 末帧）。
	var frames int
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM md_account_events WHERE channel='bucket_mirror'`).Scan(&frames); err != nil {
		t.Fatal(err)
	}
	if frames != 3 {
		t.Fatalf("bucket_mirror 帧行应=3 got=%d", frames)
	}
	// 搬移腿不碰损益口径——realizedKinds 闭集外（report.caliber 同源词表）。
	for _, rk := range []string{"interest", "funding_settle", "trade_pnl", "fee", "rollback_cost"} {
		var n int
		if err := r.pool.QueryRow(ctx,
			`SELECT count(*) FROM fin_cashflow WHERE kind=$1 AND source_table='md_account_events'`, rk).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("搬移腿不得落损益 kind=%s got=%d", rk, n)
		}
	}
}

func TestBucketMirrorIdempotent(t *testing.T) {
	ctx, r := setup(t)
	for _, e := range []Entry{
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 100, AccountID: "okx:earn", SourceRef: 1, SourceTable: "t"},
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 10, AccountID: "okx:funding", SourceRef: 1, SourceTable: "t"},
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 500, AccountID: "okx:trading", SourceRef: 1, SourceTable: "t"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return mirrorVen(), nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	first := mirrorLegs(t, ctx, r)
	// 同读重拍——venue 桶读不变→delta≈0→零新增腿（幂等收敛锚）。
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	second := mirrorLegs(t, ctx, r)
	for acct, v := range first {
		if second[acct] != v {
			t.Fatalf("重拍不应新增腿 %s: %.4f→%.4f", acct, v, second[acct])
		}
	}
	var legs int
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_cashflow WHERE kind='acct_transfer'`).Scan(&legs); err != nil {
		t.Fatal(err)
	}
	if legs != 3 {
		t.Fatalf("幂等重拍后搬移腿总数应=3 got=%d", legs)
	}
}

func TestBucketMirrorVenueMoveRelegs(t *testing.T) {
	ctx, r := setup(t)
	// 跨拍收敛锚（O-53018 守恒闸）：earn/funding 各存底——在飞首拍
	// earn 孤降读零和不成=让位零腿；次拍 funding 增读到齐=守恒成组
	// 双腿同落（venue 真搬移终态守恒——闸杀孤差不杀真搬移）。
	for _, e := range []Entry{
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 100, AccountID: "okx:earn", SourceRef: 1, SourceTable: "t"},
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 10, AccountID: "okx:funding", SourceRef: 1, SourceTable: "t"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	ven := map[[2]string]float64{
		{"okx:earn", "USDT"}:    60, // 账 100→读 60=孤 -40（对家未动）
		{"okx:funding", "USDT"}: 10, // 账读齐零差
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return ven, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := mirrorLegs(t, ctx, r); len(got) != 0 {
		t.Fatalf("在飞首拍孤差应零腿（守恒闸拒——真钱差形让位告警径）got=%v", got)
	}
	// 次拍 funding +40 到齐——earn -40 持续（net 未变重算）+funding +40
	// 零和成组→双腿同拍落。
	ven = map[[2]string]float64{
		{"okx:earn", "USDT"}:    60,
		{"okx:funding", "USDT"}: 50,
	}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	got := mirrorLegs(t, ctx, r)
	for acct, w := range map[string]float64{"okx:earn": -40, "okx:funding": 40} {
		if d := got[acct] - w; d > 1e-6 || d < -1e-6 {
			t.Fatalf("守恒成组后 %s 搬移腿=%.4f 应=%.4f（全量 %v）", acct, got[acct], w, got)
		}
	}
}
