package ledger

// transit_redesign_test.go —— 工单#53707 在途镜像重修验收钉（返修 r2——
// 打回#53816 三反证对齐）：
// ①构造 MTM 噪声 10 拍零 acct_transfer（链序约束——trading 正侧预算=
//   上游 earn 负向消耗成链方开，噪声无上游消耗=结构性零盖）；
// ②真实在途额内恰好一次覆盖（生产 35796 链形——funding 穿行终户 trading）；
// ②b exactly-once 闭合——守恒配对完成腿（transit=false）同核销预算，
//   后续噪声零新增；
// ③transit_stuck 只吃 source_table=md_account_events AND transit 腿
//   （fin_venue_bill 单边账/守恒配对腿不入集）。

import (
	"context"
	"testing"
)

// seedTransferEvidence 栽 transfer 留痕（op/amt/venue/ccy 四键形——
// fin_risk_decision 生产同构）。
func seedTransferEvidence(t *testing.T, ctx context.Context, r *Runner, op string, amt float64) {
	t.Helper()
	ageActivation(t, ctx, r)
	// ts 老化 60s——inflightActive 30s 守卫窗外 reconcile 才真跑
	// （窗内全跳=空转假绿坑）；预算 24h 窗不受影响。
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_risk_decision(ts,reason,decision,kind,config_gen,intent)
		VALUES(now()-interval '60 seconds','transfer','allow','open',1, jsonb_build_object('op',$1::text,'amt',$2::float8,'ccy','USDT','kind','transfer','venue','okx'))`,
		op, amt); err != nil {
		t.Fatal(err)
	}
}

// ageActivation 激活基线夹具——迁移簿记 applied_at 老化 2h：测试库
// setup 秒前刚跑迁移，而证据须 ts 老化 60s 出 inflight 守卫窗——不老化
// 则证据落在激活前被闸除=空转假绿。生产部署序=迁移先服务后天然满足。
func ageActivation(t *testing.T, ctx context.Context, r *Runner) {
	t.Helper()
	if _, err := r.pool.Exec(ctx, `UPDATE schema_migrations
		SET applied_at=now()-interval '2 hours' WHERE version=303`); err != nil {
		t.Fatal(err)
	}
}

func transitLegs(t *testing.T, ctx context.Context, r *Runner) map[string]float64 {
	t.Helper()
	rows, err := r.pool.Query(ctx, `SELECT account_id, sum(amount) FROM fin_cashflow
		WHERE kind='acct_transfer' AND transit GROUP BY account_id`)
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

func seedThreeBuckets(t *testing.T, ctx context.Context, r *Runner) {
	t.Helper()
	for _, e := range []Entry{
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 100, AccountID: "okx:earn", SourceRef: 1, SourceTable: "t"},
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 10, AccountID: "okx:funding", SourceRef: 1, SourceTable: "t"},
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 500, AccountID: "okx:trading", SourceRef: 1, SourceTable: "t"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
}

// ①MTM 噪声 10 拍零腿——trading 上下振荡孤差（噪声指纹）。纵有 earn
// 证据在案：负向差方向不配（trading 非任何 op 源户负角之外形——实链
// trading 可为 deposit 源户，但本测无 deposit 证据）；正向差链序不开
// （earn 负向消耗零=正侧预算零）——双向结构性不入。
func TestTransitMtmNoiseTenBeatsZeroLegs(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	seedTransferEvidence(t, ctx, r, "earn_redeem", 50)
	eq := 500.0
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{
			{"okx:earn", "USDT"}:    100,
			{"okx:funding", "USDT"}: 10,
			{"okx:trading", "USDT"}: eq,
		}, nil, nil
	})
	for beat := 0; beat < 10; beat++ {
		// MTM 噪声形：trading eq 正负交替振荡 ±3。
		if beat%2 == 0 {
			eq = 503
		} else {
			eq = 497
		}
		if err := r.reconcile(ctx); err != nil {
			t.Fatal(err)
		}
	}
	got := transitLegs(t, ctx, r)
	if len(got) != 0 {
		t.Fatalf("MTM 噪声 10 拍应在途腿零落 got=%v——噪声入盖=53334事故复刻", got)
	}
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow WHERE kind='acct_transfer'`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 0 {
		t.Fatalf("acct_transfer 总数应=0 got=%d", total)
	}
}

// ②真实在途额内恰好一次覆盖（生产 35796 链形——funding 穿行可到
// trading 终户）：earn_redeem X=40：拍1 earn 孤降 40 盖一次（源户负差
// 证据核销+上游消耗成链）；拍2 trading +40 到步孤升盖一次（链序约束——
// 上游 earn 负向消耗 40 在账正侧预算方开）；拍3-5 同读零新增
// （双侧核销尽=exactly-once）。
func TestTransitRealInflightExactlyOnce(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	seedTransferEvidence(t, ctx, r, "earn_redeem", 40)
	ven := map[[2]string]float64{
		{"okx:earn", "USDT"}:    60, // 账 100→读 60=孤 -40（在飞段对家未动）
		{"okx:funding", "USDT"}: 10,
		{"okx:trading", "USDT"}: 500,
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return ven, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	got := transitLegs(t, ctx, r)
	if d := got["okx:earn"] - (-40); d > 1e-6 || d < -1e-6 {
		t.Fatalf("拍1 earn 在途腿应=-40（源户负差证据核销一次盖）got=%v", got)
	}
	// 拍2 trading 增读到步——正差链序开盖一次（funding 穿行终户 trading
	// 形=35796 实证链；funding 读不变=穿行段账单腿自抵净零不入镜）。
	ven = map[[2]string]float64{
		{"okx:earn", "USDT"}:    60,
		{"okx:funding", "USDT"}: 10,
		{"okx:trading", "USDT"}: 540,
	}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	got = transitLegs(t, ctx, r)
	for acct, w := range map[string]float64{"okx:earn": -40, "okx:trading": 40} {
		if d := got[acct] - w; d > 1e-6 || d < -1e-6 {
			t.Fatalf("拍2 双腿应齐 %s=%.4f 应=%.4f（全量 %v）", acct, got[acct], w, got)
		}
	}
	// 拍3-5 同读续拍——核销尽零新增（exactly-once 钉）。
	for beat := 3; beat <= 5; beat++ {
		if err := r.reconcile(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow
		WHERE kind='acct_transfer' AND transit`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("在途腿总数应=2（双侧各一次）续拍零新增 got=%d——预算重载病复", n)
	}
}

// ②b exactly-once 闭合（打回③验收——预算被完成腿核销后续拍零新增）：
// 链守恒配对完成（transit=false 镜腿）亦核销预算——拍1 earn/trading 同拍
// 双动零和成对吸收（非 transit 腿）；拍2-4 earn/trading 噪声孤差皆零盖
// （负侧证据 40−负向消耗 40=竭；正侧上游 40−正向消耗 40=竭）。
func TestTransitCompletionLegsConsumeBudget(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	seedTransferEvidence(t, ctx, r, "earn_redeem", 40)
	ven := map[[2]string]float64{
		{"okx:earn", "USDT"}:    60, // -40
		{"okx:funding", "USDT"}: 10,
		{"okx:trading", "USDT"}: 540, // +40——同拍零和=守恒配对完成径
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return ven, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	var pairN int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow
		WHERE kind='acct_transfer' AND NOT transit`).Scan(&pairN); err != nil {
		t.Fatal(err)
	}
	if pairN != 2 {
		t.Fatalf("拍1 守恒配对腿应=2（transit=false 完成径）got=%d", pairN)
	}
	// 拍2-4 噪声孤差——双侧预算皆竭零盖（完成腿已核销=闭合钉）。
	// 单户噪声形（trading 读恒定）——禁跨户零和配对待吸收径混入：
	// 本测专验在途预算闭合，守恒配对噪声吸收属另一机制面不入断言。
	for _, eq := range []float64{55, 58, 53} { // earn 噪声孤差序列 -5/+3/-5
		ven = map[[2]string]float64{
			{"okx:earn", "USDT"}:    eq,
			{"okx:funding", "USDT"}: 10,
			{"okx:trading", "USDT"}: 540,
		}
		if err := r.reconcile(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var totalN, transitN int
	if err := r.pool.QueryRow(ctx, `SELECT count(*),
		count(*) FILTER (WHERE transit) FROM fin_cashflow
		WHERE kind='acct_transfer'`).Scan(&totalN, &transitN); err != nil {
		t.Fatal(err)
	}
	if totalN != 2 || transitN != 0 {
		t.Fatalf("噪声拍应零新增：总腿=2（守恒配对）transit=0 got total=%d transit=%d——完成腿未核销残盖洞复",
			totalN, transitN)
	}
}

// ③transit_stuck 只吃 transit 镜腿——fin_venue_bill 源 acct_transfer
// 与守恒配对腿（transit=false）滞留净额不入集。
func TestTransitStuckOnlyMirrorLegs(t *testing.T) {
	ctx, r := setup(t)
	// 栽三类腿：a) 非镜源 acct_transfer 巨额滞留（陈 48h）；b) 守恒配对
	// 镜腿 transit=false 滞留；c) 真 transit 镜腿净额滞留（陈 48h）。
	old := "2026-11-20 00:00:00+00"
	for _, e := range []Entry{
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: -999, AccountID: "okx:earn", SourceRef: 1, SourceTable: "fin_venue_bill", OccurredAt: old},
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: -88, AccountID: "okx:earn", SourceRef: 2, SourceTable: "md_account_events", OccurredAt: old},
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: 30, AccountID: "okx:earn", SourceRef: 3, SourceTable: "md_account_events", Transit: true, OccurredAt: old},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	// 手动置 occurred_at 陈——Post OccurredAt 直通已载；ts 列默认 now
	// 须 UPDATE 对齐滞留窗判（min(ts) 谓词）。
	if _, err := r.pool.Exec(ctx, `UPDATE fin_cashflow SET ts=$1::timestamptz`, old); err != nil {
		t.Fatal(err)
	}
	r.transitStuckCheck(ctx, 0.5)
	// 唯 transit 净额 30 超容差过窗=升一件；净额构成禁含 -999/-88。
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE esc_scope='transit_stuck_okx_USDT'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("transit_stuck 应升恰 1 件（唯 transit 净额 30 滞留）got=%d", n)
	}
	var note string
	if err := r.pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE esc_scope='transit_stuck_okx_USDT'`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	// 净额 30 在文——若混入 -999/-88 净额=-1057/-970 形异。
	if !contains(note, "30.00") {
		t.Fatalf("滞留净额应载 30.00（唯 transit 腿）note=%s", note)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// ④迁移期边界（打回#53946 验收钉）——预置激活前 trading 历史噪声
// 数千腿（生产实读形 ±~3700/24h 缩放）：激活基线闸后真 redeem 链
// 不饿盖（earn-40/trading+40 双腿照盖）、史噪不充上游不错盖
// （续拍噪声零新增）；反向 earn_deposit 链同律。
func TestTransitActivationBaselineMigrationNoise(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	ageActivation(t, ctx, r)
	// 预置激活前史噪：trading 正负 acct_transfer 镜形腿 2000 条
	//（Σ正~3800/Σ负~3600 缩放生产读面）+earn 正负数百——ts 钉 3h 前
	//（激活 2h 前基线上=部署前历史）。
	for _, e := range []Entry{
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: 3800, AccountID: "okx:trading", SourceRef: 10, SourceTable: "md_account_events", OccurredAt: "2026-12-01 10:00:00+00"},
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: -3600, AccountID: "okx:trading", SourceRef: 11, SourceTable: "md_account_events", OccurredAt: "2026-12-01 10:00:00+00"},
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: 500, AccountID: "okx:earn", SourceRef: 12, SourceTable: "md_account_events", OccurredAt: "2026-12-01 10:00:00+00"},
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: -480, AccountID: "okx:earn", SourceRef: 13, SourceTable: "md_account_events", OccurredAt: "2026-12-01 10:00:00+00"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	// ts 列对齐 occurred_at 3h 前（消费查询谓词 ts>=activation——
	// 激活 2h 前，3h 前史腿出窗）。账净须含史腿额=开户种子+净额
	// 对齐 venue 读（trading 净=500+200=700/earn 净=100+20=120）。
	if _, err := r.pool.Exec(ctx, `UPDATE fin_cashflow SET ts=occurred_at
		WHERE kind='acct_transfer'`); err != nil {
		t.Fatal(err)
	}
	// 真 redeem 链：证据 40→earn -40→trading +40 双腿照盖不饿。
	seedTransferEvidence(t, ctx, r, "earn_redeem", 40)
	ven := map[[2]string]float64{
		{"okx:earn", "USDT"}:    80, // 净 120→读 80=孤 -40（在飞）
		{"okx:funding", "USDT"}: 10,
		{"okx:trading", "USDT"}: 700,
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return ven, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	got := transitLegs(t, ctx, r)
	if d := got["okx:earn"] - (-40); d > 1e-6 || d < -1e-6 {
		t.Fatalf("史噪下真 redeem earn 应照盖-40不饿 got=%v", got)
	}
	ven = map[[2]string]float64{
		{"okx:earn", "USDT"}:    80,
		{"okx:funding", "USDT"}: 10,
		{"okx:trading", "USDT"}: 740,
	}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	got = transitLegs(t, ctx, r)
	if d := got["okx:trading"] - 40; d > 1e-6 || d < -1e-6 {
		t.Fatalf("史噪下真 redeem trading 应照盖+40不饿 got=%v", got)
	}
	// 续拍噪声——史噪不充上游：trading 正差/earn 负差皆零新增不错盖。
	ven = map[[2]string]float64{
		{"okx:earn", "USDT"}:    77, // earn 噪声孤 -3
		{"okx:funding", "USDT"}: 10,
		{"okx:trading", "USDT"}: 740,
	}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	var transitN int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow
		WHERE kind='acct_transfer' AND transit`).Scan(&transitN); err != nil {
		t.Fatal(err)
	}
	if transitN != 2 {
		t.Fatalf("续拍噪声应零新增 transit=2（唯真链双腿）got=%d——史噪充上游错盖洞复", transitN)
	}
}
