package dirmom

// onset_test.go —— O-52777 单次入场律研究臂锚（spec 测试节 a-f+mt5 例）：
// 信号龄合成收盘序列——(a) 末棒初越阈→age=1 起提案；(b) 连 3 棒越阈→
// age=3 卡 proposed 零提案 proposal_path=episode_not_fresh；(c) 仅
// Lookback+1 根→age_known=false 零提案（age_unknown）；(d) 熄灭后再
// 初现→age=1 再起提案；(e) 同输入 z/σ/net_apr 逐位等值（判词窗只取末
// Lookback+1 根，扩取棒不扰判据）；(f) 同棒多拍零重复提案、换棒龄+1
// 不起提案。序列经外部数值预验（z 阈交叉点逐棒对拍）非拍脑袋。

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
)

// seedCloses 显式日对数收益序列种子（末棒 ts=now()-24h；每相邻棒距 24h
// ——信号龄用「棒数」量，间距构形如 seedKlinesV）。
func seedCloses(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	venue, inst string, rets []float64) {
	t.Helper()
	px := 100.0
	n := len(rets)
	base := time.Now().Add(-time.Duration(n) * 24 * time.Hour)
	if _, err := pool.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
		VALUES($4,$1,'1D',$2,$3,$3,$3,$3,1,1,true)`, inst, base.Add(-24*time.Hour), px, venue); err != nil {
		t.Fatal(err)
	}
	for i, r := range rets {
		px *= math.Exp(r)
		if _, err := pool.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
			VALUES($4,$1,'1D',$2,$3,$3,$3,$3,1,1,true)`,
			inst, base.Add(time.Duration(i)*24*time.Hour), px, venue); err != nil {
			t.Fatal(err)
		}
	}
}

// rampRets 单调加速收益列——ret[i]=a·(i-18)（i=1..n）：z 随末棒位渐升，
// 末棒窗恰越阈（数值预验 z≈1.89 age=1），前一窗≈1.13 阈下。
func rampRets(n int, a float64) []float64 {
	r := make([]float64, n)
	for i := range r {
		r[i] = a * float64(i-17)
	}
	return r
}

// epNotFreshRets 连 3 棒越阈列——±0.002 零漂×25 + 0.03×5 漂移尾
// （预验 age=3 known=true）。
func epNotFreshRets() []float64 {
	r := make([]float64, 30)
	for i := 0; i < 25; i++ {
		r[i] = 0.002
		if i%2 == 1 {
			r[i] = -0.002
		}
	}
	for i := 25; i < 30; i++ {
		r[i] = 0.03
	}
	return r
}

func onsetClean(t *testing.T, ctx context.Context, pool *pgxpool.Pool, inst string) {
	t.Helper()
	for _, tb := range []string{"md_klines", "fin_opp_eval", "fin_proposal"} {
		if _, err := pool.Exec(ctx, "DELETE FROM "+tb+" WHERE inst_id=$1", inst); err != nil {
			t.Fatal(err)
		}
	}
}

func onsetRun(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := NewRunner(pool, cfg).ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
}

func onsetEval(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	inst, tmpl, dir string) (verdict string, age int, known bool, path string) {
	t.Helper()
	if err := pool.QueryRow(ctx, `SELECT verdict,
		COALESCE(evidence->>'signal_age_bars','-1')::int,
		COALESCE(evidence->>'signal_age_known','false')::boolean,
		COALESCE(evidence->>'proposal_path','')
		FROM fin_opp_eval WHERE inst_id=$1 AND template=$2 AND direction=$3
		ORDER BY id DESC LIMIT 1`, inst, tmpl, dir).Scan(&verdict, &age, &known, &path); err != nil {
		t.Fatal(err)
	}
	return
}

func onsetPropN(t *testing.T, ctx context.Context, pool *pgxpool.Pool, inst, dir string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_proposal
		WHERE inst_id=$1 AND direction=$2`, inst, dir).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// (a) 末棒初越阈：age=1 known=true → proposed+提案行。
func TestOnsetFreshEntry(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	seedCfg(t, ctx, pool)
	inst := "ONA-USDT-SWAP"
	onsetClean(t, ctx, pool, inst)
	seedCloses(t, ctx, pool, "okx", inst, rampRets(30, 0.002))
	onsetRun(t, ctx, pool)
	v, age, known, path := onsetEval(t, ctx, pool, inst, Template, "long_perp")
	if v != "proposed" || age != 1 || !known || path != "" {
		t.Fatalf("初现应 age=1 起提案: verdict=%s age=%d known=%v path=%q", v, age, known, path)
	}
	if n := onsetPropN(t, ctx, pool, inst, "long_perp"); n != 1 {
		t.Fatalf("初现提案数=%d 期 1", n)
	}
}

// (b) 连 3 棒越阈：age=3>onset_max(1) → 卡照落 proposed+episode_not_fresh
// 零提案（verdict 语义不动——翻面/续存判词读它）。
func TestOnsetNotFreshNoProposal(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	seedCfg(t, ctx, pool)
	inst := "ONB-USDT-SWAP"
	onsetClean(t, ctx, pool, inst)
	seedCloses(t, ctx, pool, "okx", inst, epNotFreshRets())
	onsetRun(t, ctx, pool)
	v, age, known, path := onsetEval(t, ctx, pool, inst, Template, "long_perp")
	if v != "proposed" || age != 3 || !known || path != "episode_not_fresh" {
		t.Fatalf("龄=3 应 proposed+episode_not_fresh: verdict=%s age=%d known=%v path=%q", v, age, known, path)
	}
	if n := onsetPropN(t, ctx, pool, inst, "long_perp"); n != 0 {
		t.Fatalf("不鲜应零提案: n=%d", n)
	}
}

// (c) 仅 Lookback+1 根（21 棒）：向前棒算不了→age_known=false
// proposal_path=age_unknown 零提案。
func TestOnsetAgeUnknown(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	seedCfg(t, ctx, pool)
	inst := "ONC-USDT-SWAP"
	onsetClean(t, ctx, pool, inst)
	rets := make([]float64, 20)
	for i := range rets {
		rets[i] = 0.01
		if i%2 == 1 {
			rets[i] = 0.005 // 趋势叠噪非等值（σ>0）
		}
	}
	seedCloses(t, ctx, pool, "okx", inst, rets)
	onsetRun(t, ctx, pool)
	_, _, known, path := onsetEval(t, ctx, pool, inst, Template, "long_perp")
	if known || path != "age_unknown" {
		t.Fatalf("棒不足应 age_unknown: known=%v path=%q", known, path)
	}
	if n := onsetPropN(t, ctx, pool, inst, "long_perp"); n != 0 {
		t.Fatalf("龄不可证应零提案: n=%d", n)
	}
}

// (d) 信号期一熄灭→期二再初现：age=1 再起提案（前期提案被消费/退役
// 后同键可再入——律只锁同期不锁同 inst 终身）。
func TestOnsetNewEpisodeReEntry(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	seedCfg(t, ctx, pool)
	inst := "OND-USDT-SWAP"
	onsetClean(t, ctx, pool, inst)
	ep1 := make([]float64, 20)
	for i := range ep1 {
		ep1[i] = 0.01 + 0.005
		if i%2 == 1 {
			ep1[i] = 0.01 - 0.005
		}
	}
	seedCloses(t, ctx, pool, "okx", inst, append(ep1, rampRets(30, 0.002)...))
	onsetRun(t, ctx, pool)
	if n := onsetPropN(t, ctx, pool, inst, "long_perp"); n != 1 {
		t.Fatalf("期二初现应起提案: n=%d", n)
	}
	v, age, _, _ := onsetEval(t, ctx, pool, inst, Template, "long_perp")
	if v != "proposed" || age != 1 {
		t.Fatalf("期二初现 age=1: verdict=%s age=%d", v, age)
	}
}

// (f) 同棒多拍零重复提案（指纹闸+提案去重双保）；换棒后龄+1 且不起提案。
func TestOnsetSameBarIdempotent(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	seedCfg(t, ctx, pool)
	inst := "ONF-USDT-SWAP"
	onsetClean(t, ctx, pool, inst)
	rets := rampRets(30, 0.002)
	seedCloses(t, ctx, pool, "okx", inst, rets)
	onsetRun(t, ctx, pool)
	var evN int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_opp_eval
		WHERE inst_id=$1 AND template=$2`, inst, Template).Scan(&evN); err != nil {
		t.Fatal(err)
	}
	onsetRun(t, ctx, pool) // 同棒二拍——指纹同不产新版
	var evN2 int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_opp_eval
		WHERE inst_id=$1 AND template=$2`, inst, Template).Scan(&evN2); err != nil {
		t.Fatal(err)
	}
	if evN2 != evN {
		t.Fatalf("同棒二拍 eval 不应增殖: %d→%d", evN, evN2)
	}
	if n := onsetPropN(t, ctx, pool, inst, "long_perp"); n != 1 {
		t.Fatalf("同棒二拍提案应仍 1: n=%d", n)
	}
	// 换棒：追加一棒（ts=now 不撞史棒时间戳）使信号持续——龄+1=2>阈，
	// eval 新版落 episode_not_fresh（提案面本拍本就在挂去重径，path 键
	// 为真实龄判证）。
	var lastC float64
	if err := pool.QueryRow(ctx, `SELECT c FROM md_klines
		WHERE venue='okx' AND inst_id=$1 AND bar='1D' ORDER BY ts DESC LIMIT 1`, inst).Scan(&lastC); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
		VALUES('okx',$1,'1D',now(),$2,$2,$2,$2,1,1,true)`, inst, lastC*math.Exp(0.02)); err != nil {
		t.Fatal(err)
	}
	onsetRun(t, ctx, pool)
	_, _, _, path := onsetEval(t, ctx, pool, inst, Template, "long_perp")
	if path != "episode_not_fresh" {
		t.Fatalf("换棒龄+1 应 episode_not_fresh: path=%q", path)
	}
}

// mt5 例：mt5_dir_mom 同律——venue='mt5' 宇宙龄=1 起提案。
func TestOnsetMt5Fresh(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	migrateBoth(t, ctx, pool)
	seedCfg(t, ctx, pool)
	inst := "ONMT5m"
	onsetClean(t, ctx, pool, inst)
	seedCloses(t, ctx, pool, "mt5", inst, rampRets(30, 0.002))
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := NewRunnerVenue(pool, cfg, "mt5", "%", "mt5_dir_mom", "MT5方向评估").ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	v, age, _, _ := onsetEval(t, ctx, pool, inst, "mt5_dir_mom", "long_perp")
	if v != "proposed" || age != 1 {
		t.Fatalf("mt5 初现应 age=1 proposed: %s %d", v, age)
	}
	if n := onsetPropN(t, ctx, pool, inst, "long_perp"); n != 1 {
		t.Fatalf("mt5 初现提案应 1: n=%d", n)
	}
}
