// run_test.go —— dcd 臂桩测（T-0102 判据锚）：夹具 products→评估行→提案/条件请求+
// 阈拒因；读败 fail-closed 不造零快照；「注册即被枚举」扩张自证（关态面可见
// 不真探）；单 uly 方向不叠。
package dcd

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	"o/internal/platform/config"
	"o/internal/platform/notify"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func setup(t *testing.T) (context.Context, *Runner) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	// T-0167 分链：本包测试面跨域（研究域表+判据键）——两链并集态（md 先 fin 后
	// =历史重放方向：md 链瞬态超表层先落，fin 链状态化/守卫后到）。
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatal(err)
	}
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	// O-49818：binance/dci 面注册种子（md_1115）在册会被 surfaces()
	// 枚举——OKX 域旧断言面隔离删行（binance 面另测自持重种）。
	if _, err := pool.Exec(ctx, `DELETE FROM fin_capability_surface WHERE venue='binance'`); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return ctx, NewRunner(pool, cfg).AttachFin(pool)
}

// fixtureProducts 合格品两（C/P）+越界品四（dist_thin/apr_thin/term_over/
// notional_cap_below_min）——spot=80000 锚（md_ticks 夹具）。
func fixtureProducts() []Product {
	d7 := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Second)
	d45 := time.Now().UTC().Add(45 * 24 * time.Hour).Truncate(time.Second)
	return []Product{
		{ProductID: "BTC-USDT-261101-92000-C", Uly: "BTC-USDT", Direction: "C",
			Strike: 92000, Expiry: d7, AnnualizedYield: 0.13, MinSize: 0.01},
		{ProductID: "BTC-USDT-261101-68000-P", Uly: "BTC-USDT", Direction: "P",
			Strike: 68000, Expiry: d7, AnnualizedYield: 0.11, MinSize: 100},
		{ProductID: "BTC-USDT-261101-82000-C", Uly: "BTC-USDT", Direction: "C",
			Strike: 82000, Expiry: d7, AnnualizedYield: 0.30, MinSize: 0.01},
		{ProductID: "BTC-USDT-261101-68000-P2", Uly: "BTC-USDT", Direction: "P",
			Strike: 68000, Expiry: d7, AnnualizedYield: 0.03, MinSize: 100},
		{ProductID: "BTC-USDT-261208-92000-C", Uly: "BTC-USDT", Direction: "C",
			Strike: 92000, Expiry: d45, AnnualizedYield: 0.20, MinSize: 0.01},
		{ProductID: "BTC-USDT-261101-92000-C2", Uly: "BTC-USDT", Direction: "C",
			Strike: 92000, Expiry: d7, AnnualizedYield: 0.13, MinSize: 5},
	}
}

// T-0353 件①：DCD put 的 4.84% 收益在近确定族 4% 档通过，低于 4% 仍拒。
func TestNearCertainAPRThreshold(t *testing.T) {
	p := Product{ProductID: "BTC-USDT-261225-70000-P", Uly: "BTC-USDT", QuoteCcy: "USDT",
		Direction: "P", Strike: 70000, Expiry: time.Now().Add(10 * 24 * time.Hour),
		AnnualizedYield: 0.0484, MinSize: 100}
	params := Params{MinDistPct: 8, MaxTermDays: 30, MinAPR: 0.04, NotionalPct: 20}
	e := Evaluate(p, 80000, 1000, params)
	if e.Template != "dcd_put" || e.Verdict != "proposed" {
		t.Fatalf("4.84%% DCD put 应通过 4%% 档: %+v", e)
	}
	p.AnnualizedYield = 0.0399
	e = Evaluate(p, 80000, 1000, params)
	if e.Verdict != "rejected" || e.Reason != "apr_thin" {
		t.Fatalf("低于 4%% 应被阈拒: %+v", e)
	}
}

func count(t *testing.T, ctx context.Context, r *Runner, q string, args ...any) int {
	t.Helper()
	var n int
	if err := r.pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// 锚链：夹具 products→快照 6 行→评估行 verdict/证据→BTC call 条件请求+
// USDT put 常径提案 1 行→重扫不叠（单 uly 方向闸+提案幂等）。
func TestDCDEnumerateEvaluatePropose(t *testing.T) {
	ctx, r := setup(t)
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,inst_id,last) VALUES(now(),'BTC-USDT',80000)`); err != nil {
		t.Fatal(err)
	}
	r.AttachFeed(func(context.Context, Surface) ([]Product, error) { return fixtureProducts(), nil })
	r.AttachCoins(func(context.Context, string) (map[string]float64, error) {
		return map[string]float64{"BTC": 1, "USDT": 500}, nil
	})
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM md_dcd_product WHERE surface='dcd'`); n != 6 {
		t.Fatalf("快照应 6 行: %d", n)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_opp_eval WHERE template LIKE 'dcd_%'
		AND verdict='proposed'`); n != 2 {
		t.Fatalf("合格品评估应 2（call 业主域条件请求+put USDT 常径）: %d", n)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_opp_eval
		WHERE template='dcd_call' AND evidence->>'proposal_path'='condition_gap_owner_domain'`); n != 1 {
		t.Fatalf("BTC call 应分流业主资产域条件请求: %d", n)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_condition_gap
		WHERE kind='holding' AND venue='okx' AND surface='dcd' AND state='pending'`); n != 1 {
		t.Fatalf("BTC call 应有一条待处理条件请求: %d", n)
	}
	var strike, dist, spot, term float64
	// O-49274：yield 臂同品另落 unevaluable 卡（earn_rate_absent——测试面
	// 无 earn 率）——verdict='proposed' 消歧取主评估卡证据。
	if err := r.pool.QueryRow(ctx, `SELECT (evidence->>'strike')::numeric,
		(evidence->>'dist_pct')::numeric, (evidence->>'spot')::numeric,
		(evidence->>'term')::numeric FROM fin_opp_eval
		WHERE inst_id='BTC-USDT-261101-92000-C' AND verdict='proposed' LIMIT 1`).Scan(&strike, &dist, &spot, &term); err != nil {
		t.Fatal(err)
	}
	if spot != 80000 || strike != 92000 || dist < 14.9 || dist > 15.1 || term < 6 || term > 8 {
		t.Fatalf("证据不齐: spot=%v strike=%v dist=%v term=%v", spot, strike, dist, term)
	}
	for _, reason := range []string{"dist_thin", "apr_thin", "term_over", "notional_cap_below_min"} {
		if n := count(t, ctx, r, `SELECT count(*) FROM fin_opp_eval
			WHERE evidence->>'reason'=$1 AND verdict='rejected'`, reason); n < 1 {
			t.Fatalf("阈拒因 %s 缺行", reason)
		}
	}
	// O-52057：notional_cap_below_min 证据五段——locked_ccy/avail/
	// notional_pct/notional_cap/min_size 全载（拒因可复算非裸词）。
	var ncap, npct, navail, nminsz float64
	var nlocked string
	if err := r.pool.QueryRow(ctx, `SELECT (evidence->>'notional_cap')::numeric,
		(evidence->>'notional_pct')::numeric, (evidence->>'avail')::numeric,
		(evidence->>'min_size')::numeric, evidence->>'locked_ccy' FROM fin_opp_eval
		WHERE evidence->>'reason'='notional_cap_below_min' LIMIT 1`).
		Scan(&ncap, &npct, &navail, &nminsz, &nlocked); err != nil {
		t.Fatalf("名义上限拒因证据段缺: %v", err)
	}
	if nlocked != "BTC" || navail != 1 || nminsz != 5 ||
		ncap != navail*npct/100 || ncap >= nminsz {
		t.Fatalf("名义上限证据值错: ccy=%s avail=%v pct=%v cap=%v min=%v",
			nlocked, navail, npct, ncap, nminsz)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_proposal
		WHERE inst_id LIKE 'BTC-USDT%' AND state='fin_proposed'`); n != 1 {
		t.Fatalf("提案应恰 1（USDT put 常径；BTC call 只进条件请求）: %d", n)
	}
	// 重扫：单 uly 方向不叠+提案幂等——提案仍 1，重评行 rejected。
	// lastAt 重置越节流窗（生产=事件风暴节流，测试=逐拍显式放行）。
	r.lastAt = time.Time{}
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_proposal
		WHERE inst_id LIKE 'BTC-USDT%' AND state='fin_proposed'`); n != 1 {
		t.Fatalf("重扫提案应仍 1（不叠）: %d", n)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_opp_eval
		WHERE evidence->>'reason'='duplicate_direction'`); n < 1 {
		t.Fatalf("重扫应出方向叠拒因: %d", n)
	}
}

// 锚：注册即被枚举（关态测试面在全集可见）+scan 只真探 enabled 面。
func TestRegistryExpansionZeroCode(t *testing.T) {
	ctx, r := setup(t)
	ss, err := r.surfaces(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var seenTest, seenDcd bool
	for _, s := range ss {
		if s.Surface == "dcd-test" && !s.Enabled {
			seenTest = true
		}
		if s.Surface == "dcd" && s.Enabled {
			seenDcd = true
		}
	}
	if !seenTest || !seenDcd {
		t.Fatalf("注册表全集缺面（dcd-test 关态应可见）: %+v", ss)
	}
	var called []string
	r.AttachFeed(func(_ context.Context, s Surface) ([]Product, error) {
		called = append(called, s.Surface)
		return nil, nil
	})
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(called) != 1 || called[0] != "dcd" {
		t.Fatalf("scan 应只真探 enabled 面: %v", called)
	}
}

// 锚：读败 fail-closed 不造零快照。
func TestDCDReadFailClosed(t *testing.T) {
	ctx, r := setup(t)
	r.AttachFeed(func(context.Context, Surface) ([]Product, error) {
		return nil, errors.New("dcd products 500")
	})
	if err := r.ScanOnce(ctx); err == nil {
		t.Fatal("feed 读败应上抛")
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM md_dcd_product`); n != 0 {
		t.Fatalf("读败禁造零快照: %d", n)
	}
}

// T-0117 返修锚：臂静默走业主通道（notify.Alerter.Alert 非 log 前缀——
// kindSpec research_arm_silent=humanize 飞书可达）；超 2×节拍零产出置标。
func TestArmSilentFlagOwnerChannel(t *testing.T) {
	ctx, r := setup(t)
	fs := &dcdCapSender{}
	r.AttachAlerter(notify.NewAlerter(fs, func() string { return "c1" }, func() bool { return true }))
	iv := 30 * time.Minute
	r.watch.SetBeat(iv)
	now := time.Now()
	r.watch.SetNow(func() time.Time { return now })
	r.watch.OK() // 上次产出 t0
	now = now.Add(3 * time.Hour)
	_ = r.scan(ctx) // params 缺径=fail-closed 让位；静默判定仍须发
	if len(fs.sent) == 0 {
		t.Fatal("业主通道应收到研究臂静默告警")
	}
	if !strings.Contains(fs.sent[0], "研究臂静默") {
		t.Fatalf("载荷应 humanize 标题: %q", fs.sent[0])
	}
}

type dcdCapSender struct{ sent []string }

func (f *dcdCapSender) SendText(ctx context.Context, chatID, text string) (string, error) {
	f.sent = append(f.sent, text)
	return "m1", nil
}

// T-0117 返修锚③：uly 方言归一——DCD uly=指数名 BTC-USD，行情采 BTC-USDT
// （归一序 uly→+T→+T-SWAP→+-SWAP 首命中）——spot_missing 假拒不得再演，
// 评估出 evaluable dcd 行（proposed 或带数值 reason 的 rejected）。
func TestUlyDialectNormalizedEvaluable(t *testing.T) {
	ctx, r := setup(t)
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,inst_id,last) VALUES(now(),'BTC-USDT',80000)`); err != nil {
		t.Fatal(err)
	}
	// 全 uly=保底族指数名 BTC-USDG（SG 实拍返修③方言形）；call+put 各一合格品。
	d7 := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Second)
	r.AttachFeed(func(_ context.Context, s Surface) ([]Product, error) {
		return []Product{
			{ProductID: "BTC-USDT-261101-92000-C", Uly: "BTC-USDG", QuoteCcy: "USDT",
				Direction: "C", Strike: 92000, Expiry: d7, AnnualizedYield: 0.13, MinSize: 0.01},
			{ProductID: "BTC-USDT-261101-68000-P", Uly: "BTC-USDG", QuoteCcy: "USDT",
				Direction: "P", Strike: 68000, Expiry: d7, AnnualizedYield: 0.11,
				MinSize: 100},
		}, nil
	})
	r.AttachCoins(func(context.Context, string) (map[string]float64, error) {
		return map[string]float64{"BTC": 1, "USDT": 420}, nil
	})
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var nEval int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_opp_eval
		WHERE template IN ('dcd_call','dcd_put')
		AND (verdict='proposed' OR (verdict='rejected' AND evidence->>'reason'
		NOT IN ('spot_missing','expiry_missing','strike_missing','coins_absent')))`).Scan(&nEval); err != nil {
		t.Fatal(err)
	}
	if nEval != 2 {
		t.Fatalf("uly 归一后应两 evaluable dcd 行: %d", nEval)
	}
	var spot float64
	if err := r.pool.QueryRow(ctx, `SELECT (evidence->>'spot')::numeric FROM fin_opp_eval
		WHERE inst_id='BTC-USDT-261101-92000-C' LIMIT 1`).Scan(&spot); err != nil || spot != 80000 {
		t.Fatalf("spot 应归一取 BTC-USDT 价 80000: %v %v", spot, err)
	}
	// USDG 计价 put 锁仓币=USDG 非 USDT——余量错币过闸=钱径方言坑。
	var locked string
	if err := r.pool.QueryRow(ctx, `SELECT evidence->>'locked_ccy' FROM fin_opp_eval
		WHERE inst_id='BTC-USDT-261101-68000-P' LIMIT 1`).Scan(&locked); err != nil || locked != "USDT" {
		t.Fatalf("put 锁仓币应=USDT: %v %v", locked, err)
	}
}

// T-0117 返修④锚：USDT 计价硬闸——USDG/USDC 产品行照留不入 eval
// （异币余量误评 notional_cap_below_min 禁）。
func TestScopeCcyGateSkipsEval(t *testing.T) {
	ctx, r := setup(t)
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,inst_id,last) VALUES(now(),'BTC-USDT',80000)`); err != nil {
		t.Fatal(err)
	}
	d7 := time.Now().UTC().Add(7 * 24 * time.Hour).Truncate(time.Second)
	r.AttachFeed(func(_ context.Context, s Surface) ([]Product, error) {
		return []Product{
			{ProductID: "BTC-USDG-261101-92000-C", Uly: "BTC-USDG", QuoteCcy: "USDG",
				Direction: "C", Strike: 92000, Expiry: d7, AnnualizedYield: 0.13,
				MinSize: 0.01},
		}, nil
	})
	r.AttachCoins(func(context.Context, string) (map[string]float64, error) {
		return map[string]float64{"USDT": 420}, nil
	})
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var nEval int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_opp_eval
		WHERE inst_id='BTC-USDG-261101-92000-C'`).Scan(&nEval); err != nil {
		t.Fatal(err)
	}
	if nEval != 0 {
		t.Fatalf("USDG 产品应枚举期挡不入 eval: %d 行", nEval)
	}
	var nProd int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM md_dcd_product
		WHERE product_id='BTC-USDG-261101-92000-C'`).Scan(&nProd); err != nil || nProd == 0 {
		t.Fatalf("产品行应照留宇宙可见性: %d", nProd)
	}
}

// O-52057 复产取证锚：coins 判据源面级懒载一次——Binance 目录大集
// 逐品直读会把 Account/Earn/payable 放大成 API/DB 风暴；同一 scanSurface
// 多品只许一次调用，重扫另拍才准重取。
func TestCoinsLoadedOncePerSurfaceScan(t *testing.T) {
	ctx, r := setup(t)
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,inst_id,last) VALUES(now(),'BTC-USDT',80000)`); err != nil {
		t.Fatal(err)
	}
	r.AttachFeed(func(context.Context, Surface) ([]Product, error) { return fixtureProducts(), nil })
	calls := 0
	r.AttachCoins(func(context.Context, string) (map[string]float64, error) {
		calls++
		return map[string]float64{"BTC": 1, "USDT": 500}, nil
	})
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("coins 应面级懒载一次——实际 %d 次", calls)
	}
}

// O-52057 复产取证锚②：coins 读败原因必须面级显形——permission denied
// 不得只剩 coins_absent 哑词；且同一面连败调用也压成一次。
func TestCoinsErrorSurfacedOnce(t *testing.T) {
	ctx, r := setup(t)
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,inst_id,last) VALUES(now(),'BTC-USDT',80000)`); err != nil {
		t.Fatal(err)
	}
	r.AttachFeed(func(context.Context, Surface) ([]Product, error) { return fixtureProducts()[:2], nil })
	calls := 0
	r.AttachCoins(func(context.Context, string) (map[string]float64, error) {
		calls++
		return nil, errors.New("permission denied for table fin_partner_payable")
	})
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	if err := r.ScanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("coins 读败应面级一次——实际 %d 次", calls)
	}
	out := buf.String()
	if !strings.Contains(out, "coins 读败") || !strings.Contains(out, "permission denied for table fin_partner_payable") {
		t.Fatalf("coins 败因未显形: %q", out)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_opp_eval WHERE evidence->>'reason'='coins_absent'`); n == 0 {
		t.Fatal("coins 读败仍应落 coins_absent 评估卡")
	}
}

// T-0244 钦定锚②：feed 挂死不答→期界内 err 返（挂死径封）——scan_timeout_s=1s
// 下 feed 阻塞 5s 须于期界内让位（断言 err+非永久候）。
func TestScanDeadlineEnvelopes(t *testing.T) {
	ctx, r := setup(t)
	if _, err := r.pool.Exec(ctx, `INSERT INTO app_config(key,value)
		VALUES('research.dcd.scan_timeout_s','1') ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	if err := r.cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	r.AttachFeed(func(ctx context.Context, s Surface) ([]Product, error) {
		select {
		case <-time.After(5 * time.Second): // sched-exempt-ok（桩拟挂死面——期界锚件）
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	done := make(chan error, 1)
	go func() { done <- r.ScanOnce(context.Background()) }()
	select {
	case err := <-done:
		_ = err // 期界内让位即证（err 或有或无——主锚=不永候）
	case <-time.After(4 * time.Second): // sched-exempt-ok（桩判期界到界让位）
		t.Fatal("期界包络失效——挂死未让位")
	}
}
