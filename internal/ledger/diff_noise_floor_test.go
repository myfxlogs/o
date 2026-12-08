package ledger

// diff_noise_floor_test.go —— O-53413 噪声滞回闸锚：费尘残差振荡复火
// （实证链 #53306 $1.54→#53332 $0.55→#53384 $0.50→#53396 $0.92 二时四火）
// 根修语义=带内振荡不火/增长越带才升/无史照火/超窗史不带。
// 夹具关键：史行须销案态（引证行「升件#<id> 销」）——未销史行触发
// escpost dedup 24h 去重=压火归因不可辨（dedup 与滞回双闸叠面）。

import (
	"context"
	"fmt"
	"testing"
)

// seedResolvedEsc 栽销案态史升件行（amt=机读幅度段；age小时偏移——
// 0=当拍）。返回行 id。
func seedResolvedEsc(t *testing.T, ctx context.Context, r *Runner, amt float64, ageH int) {
	t.Helper()
	var id int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope,ts)
		VALUES('探测席','升件','',$1,'对账','ledger_diff_okx_USDT',now()-$2::interval) RETURNING id`,
		fmt.Sprintf("对账/ledger_diff_okx_USDT: OKX USDT 账实差 $%.2f——史行", amt),
		fmt.Sprintf("%d hours", ageH)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('施工席','处置','',$1)`,
		fmt.Sprintf("升件#%d 销——费捕粒度残差定性在案", id)); err != nil {
		t.Fatal(err)
	}
}

// noiseDiffFixture 造 dcd 户 USDT 差（镜像域外——守恒闸不涉）：
// 账 100 存 vs venue 读 eq。
func noiseDiffFixture(t *testing.T, ctx context.Context, r *Runner, eq float64) {
	t.Helper()
	if _, err := Post(ctx, r.pool, Entry{Kind: "deposit", Venue: "okx", Ccy: "USDT",
		Amount: 100, AccountID: "okx:dcd", SourceRef: 1, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{{"okx:dcd", "USDT"}: eq}, nil, nil
	})
}

func escCount(t *testing.T, ctx context.Context, r *Runner) int {
	t.Helper()
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_scope='ledger_diff_okx_USDT'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDiffNoiseFloorBandSuppress(t *testing.T) {
	ctx, r := setup(t)
	// 史带峰 $1.54（销案态）——当拍 diff $0.92 带内：压火零新升件。
	seedResolvedEsc(t, ctx, r, 1.54, 2)
	before := escCount(t, ctx, r)
	noiseDiffFixture(t, ctx, r, 99.08) // |100−99.08|=0.92 ≤ 1.54×1.2
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := escCount(t, ctx, r); got != before {
		t.Fatalf("带内振荡升件数变 %d→%d——滞回闸压火失效（噪声复火病）", before, got)
	}
	if r.rej.Snapshot()["ledger/diff_noise_floor"] == 0 {
		t.Fatal("压火未计数——diff_noise_floor 拒因缺")
	}
}

func TestDiffNoiseFloorGrowthFires(t *testing.T) {
	ctx, r := setup(t)
	seedResolvedEsc(t, ctx, r, 1.54, 2)
	noiseDiffFixture(t, ctx, r, 97.90) // |100−97.90|=2.10 > 1.848 越带
	before := escCount(t, ctx, r)
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := escCount(t, ctx, r); got != before+1 {
		t.Fatalf("增长越带应升 1 件 got %d→%d——visibility 被杀（滞回过度）", before, got)
	}
}

func TestDiffNoiseFloorNoHistoryFires(t *testing.T) {
	ctx, r := setup(t)
	noiseDiffFixture(t, ctx, r, 99.08)
	before := escCount(t, ctx, r)
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := escCount(t, ctx, r); got != before+1 {
		t.Fatalf("无史行应照火 got %d→%d——滞回闸误压首报", before, got)
	}
}

func TestDiffNoiseFloorStaleHistoryNoBand(t *testing.T) {
	ctx, r := setup(t)
	// 史行龄 80h 超 72h 窗——不带入带，当拍照火。
	seedResolvedEsc(t, ctx, r, 1.54, 80)
	noiseDiffFixture(t, ctx, r, 99.08)
	before := escCount(t, ctx, r)
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := escCount(t, ctx, r); got != before+1 {
		t.Fatalf("超窗史行不应成带——照火 got %d→%d", before, got)
	}
}

func TestDiffNoiseFloorSpikeHistoryExcluded(t *testing.T) {
	ctx, r := setup(t)
	// 双侧噪声顶界（tol×10=$5@tol0.5）——史行 $43837 幻峰不带入带
	// （产线实证洞：裸峰值会压死 $52k 以下一切真差）；小额史 $1.54
	// 仍成带——当拍 $0.92 带内照压。
	seedResolvedEsc(t, ctx, r, 43837.23, 3)
	seedResolvedEsc(t, ctx, r, 1.54, 2)
	noiseDiffFixture(t, ctx, r, 99.08)
	before := escCount(t, ctx, r)
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := escCount(t, ctx, r); got != before {
		t.Fatalf("小额史带内仍应压火 got %d→%d", before, got)
	}
}

func TestDiffNoiseFloorBigDiffAlwaysFires(t *testing.T) {
	ctx, r := setup(t)
	// 本次额超顶（$6 > tol×10=$5）恒照火——滞回是噪声底机制非信号
	// 阻尼，纵有巨额史带亦不压。
	seedResolvedEsc(t, ctx, r, 4.90, 2)
	noiseDiffFixture(t, ctx, r, 94.00) // |100−94|=6.00 超顶
	before := escCount(t, ctx, r)
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := escCount(t, ctx, r); got != before+1 {
		t.Fatalf("超顶大额差应照火 got %d→%d——滞回越权成信号阻尼", before, got)
	}
}
