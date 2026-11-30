// oppsurface_test.go —— O-49732 锚测：五面折算（funding 年化/earn 直读/
// DCD 净息/价差可执行边/假想卡 unevaluable）+排序律+端到端 scan→
// ops_event 量表行（spec 验收：率缺位 unevaluable 实证+幂等=每拍独立
// append-only 行无状态污染）。
package oppsurface

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func f(v float64) *float64 { return &v }

func TestBuildFundingAnnualize(t *testing.T) {
	ts := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	rows := BuildFunding([]FundingPrint{
		{Venue: "okx", InstID: "BTC-USDT-SWAP", Rate: f(0.0001), IntervalH: 8, Ts: ts},
		{Venue: "okx", InstID: "ETH-USDT-SWAP", Rate: f(-0.0002), IntervalH: 4, Ts: ts},
		{Venue: "okx", InstID: "SOL-USDT-SWAP", Rate: nil, IntervalH: 8, Ts: ts},
	})
	if len(rows) != 3 {
		t.Fatalf("rows=%d", len(rows))
	}
	// 8h 档=spec 钦定 ×3×365=×1095：0.0001×1095=0.1095
	if got := *rows[0].ExpectedAPR; math.Abs(got-0.1095) > 1e-9 {
		t.Fatalf("8h 年化=%v 期望 0.1095", got)
	}
	if *rows[0].NetAPR != *rows[0].ExpectedAPR || *rows[0].CostAPR != 0 {
		t.Fatalf("funding net=expected cost=0 期望同值")
	}
	if rows[0].RiskLabel != "short_collect_needs_delta_hedge" {
		t.Fatalf("正率 risk=%q", rows[0].RiskLabel)
	}
	// 4h 档=×2190：0.0002×2190=0.438；负率=多头收
	if got := *rows[1].ExpectedAPR; math.Abs(got-0.438) > 1e-9 {
		t.Fatalf("4h 年化=%v 期望 0.438", got)
	}
	if rows[1].RiskLabel != "long_collect_needs_delta_hedge" {
		t.Fatalf("负率 risk=%q", rows[1].RiskLabel)
	}
	// 率缺位=unevaluable rate_absent（spec 验收③实证面）
	if !rows[2].Unevaluable || rows[2].Reason != "rate_absent" || rows[2].NetAPR != nil {
		t.Fatalf("率缺位行=%+v", rows[2])
	}
}

func TestBuildEarnBaseline(t *testing.T) {
	rows := BuildEarn([]EarnQuote{{Venue: "okx", Ccy: "USDT", Rate: 0.035}})
	if len(rows) != 1 || *rows[0].NetAPR != 0.035 || *rows[0].CostAPR != 0 ||
		rows[0].RiskLabel != "baseline_floor" || rows[0].CapacityUSD != nil {
		t.Fatalf("earn 行=%+v", rows)
	}
}

func TestBuildDCDNetIsAPRMinusEarn(t *testing.T) {
	rows := BuildDCD([]DCDScreened{{
		Venue: "okx", ProductID: "BTC-USDT-261101-92000-C", Direction: "C",
		APR: 0.20, MaxSize: 5000, EarnAPY: 0.035,
		Ts: time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC),
	}})
	if len(rows) != 1 {
		t.Fatalf("rows=%d", len(rows))
	}
	r := rows[0]
	if math.Abs(*r.NetAPR-0.165) > 1e-9 || math.Abs(*r.CostAPR-0.035) > 1e-9 {
		t.Fatalf("dcd net=%v cost=%v 期望 0.165/0.035", *r.NetAPR, *r.CostAPR)
	}
	if *r.CapacityUSD != 5000 || r.Kind != "dcd_c" || r.Surface != "dcd" {
		t.Fatalf("dcd 行=%+v", r)
	}
}

func TestCanonKeyDialect(t *testing.T) {
	okxSet := map[string]bool{"BTC": true, "ETH": true, "SOL": true}
	cases := []struct{ inst, want string }{
		{"BTC-USDT-SWAP", "BTC"},
		{"BTC-USDT", "BTC"},
		{"ETH-USD-SWAP", "ETH"},
		{"BTCUSD#", "BTC"}, // XM 方言 # 尾
		{"BTCUSDm", "BTC"}, // Exness m 尾
		{"ETHUSD#", "ETH"},
		{"EURUSD#", "EURUSD"}, // USD 尾剥后 EUR∉okx 集→保原键不误配
		{"XAUUSDm", "XAUUSD"}, // XAU∉okx 集（okx 侧 XAUT）→保原键
	}
	for _, c := range cases {
		if got := CanonKey(c.inst, okxSet); got != c.want {
			t.Fatalf("CanonKey(%q)=%q 期望 %q", c.inst, got, c.want)
		}
	}
}

func TestBuildSpreadExecEdge(t *testing.T) {
	now := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	fresh := now.Add(-time.Minute)
	// okx ask=80010 / exness(BTCUSD#) bid=80300 → 可执行边买 okx 卖 exness
	// edge=(80300-80010)/80155≈0.00362；cost=2×10bps=0.002 → net>0 产行
	ticks := []VenueTick{
		{Venue: "okx", InstID: "BTC-USDT-SWAP", Bid: 80000, Ask: 80010, Last: 80005, RecvTS: fresh, Canon: "BTC"},
		{Venue: "exness", InstID: "BTCUSD#", Bid: 80300, Ask: 80310, Last: 80305, RecvTS: fresh, Canon: "BTC"},
		// 同 venue 第二 inst 不产生跨所对（rep 取代表后单 venue 组<2 跳过）
		{Venue: "okx", InstID: "BTC-USDT", Bid: 79900, Ask: 79910, Last: 79905, RecvTS: fresh, Canon: "BTC"},
		// 陈 tick>3h 不入
		{Venue: "binance", InstID: "BTCUSDT", Bid: 81000, Ask: 81010, Last: 81005, RecvTS: now.Add(-4 * time.Hour), Canon: "BTCUSDT"},
	}
	rows := BuildSpread(ticks, 10, 7, now)
	if len(rows) != 1 {
		t.Fatalf("spread rows=%d 期望 1（仅 okx↔exness 净边正）", len(rows))
	}
	r := rows[0]
	// ann=365/7≈52.14；expected=edge×ann≈0.00362×52.14≈0.1888
	if r.ExpectedAPR == nil || *r.ExpectedAPR < 0.15 || *r.ExpectedAPR > 0.25 {
		t.Fatalf("spread expected=%v 期望 ~0.19 年化", r.ExpectedAPR)
	}
	// net=expected−cost（年化同尺）且>0——费后阈已在 BuildSpread 内滤，
	// 产出行恒 net>0；此处锚恒等式+正值。
	if *r.NetAPR <= 0 || math.Abs(*r.NetAPR-(*r.ExpectedAPR-*r.CostAPR)) > 1e-9 {
		t.Fatalf("spread net=%v expected=%v cost=%v——net=exp−cost>0 期望",
			*r.NetAPR, *r.ExpectedAPR, *r.CostAPR)
	}
	if r.Kind != "cross_venue_disloc" || r.CapacityUSD != nil {
		t.Fatalf("spread 行=%+v", r)
	}
}

func TestBuildSpreadFeeThreshold(t *testing.T) {
	now := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	fresh := now.Add(-time.Minute)
	// 中间价有差但盘口不可吃：okx bid=ask 紧贴，exness 同价 → execEdge=0
	ticks := []VenueTick{
		{Venue: "okx", InstID: "BTC-USDT-SWAP", Bid: 80000, Ask: 80010, Last: 80005, RecvTS: fresh, Canon: "BTC"},
		{Venue: "exness", InstID: "BTCUSD#", Bid: 80004, Ask: 80014, Last: 80009, RecvTS: fresh, Canon: "BTC"},
	}
	if rows := BuildSpread(ticks, 10, 7, now); len(rows) != 0 {
		t.Fatalf("盘口不可吃中间价差应零行，得 %d", len(rows))
	}
	// 边正但<双边费：edge=0.001<cost 0.002 → 费后阈滤
	ticks[1].Bid, ticks[1].Ask, ticks[1].Last = 80090, 80100, 80095
	if rows := BuildSpread(ticks, 10, 7, now); len(rows) != 0 {
		t.Fatalf("费后净边≤0 应零行，得 %d", len(rows))
	}
	// 单边盘口缺（okx ask=0）买入方向不计——零 ask=无报价非免费边；
	// 反向卖边 b.bid−a.ask 缺本方买价同样不成立→零行
	ticks[0].Ask = 0
	if rows := BuildSpread(ticks, 10, 7, now); len(rows) != 0 {
		t.Fatalf("单边缺盘口应零行（零 ask 不得产免费边），得 %d", len(rows))
	}
}

func TestBuildHypothesisUnevaluable(t *testing.T) {
	rows := BuildHypothesis([]HypothesisCard{
		{ID: 42, Venue: "okx", Surface: "earn-flex", Family: "earn_flex"},
	})
	if len(rows) != 1 || !rows[0].Unevaluable || rows[0].Reason != "apr_not_computable" ||
		rows[0].NetAPR != nil || rows[0].EvidenceRef != "fin_opp_hypothesis:#42" {
		t.Fatalf("hypothesis 行=%+v", rows)
	}
}

func TestSortRowsOrder(t *testing.T) {
	net := func(v float64) *float64 { return &v }
	rows := []Row{
		{Surface: "earn", Kind: "earn_flex", NetAPR: net(0.035), EvidenceRef: "b"},
		{Surface: "dcd", Kind: "dcd_c", NetAPR: net(0.50), CapacityUSD: net(100), EvidenceRef: "a"},
		{Surface: "funding", Kind: "funding_carry", Unevaluable: true, Reason: "rate_absent", EvidenceRef: "c"},
		{Surface: "spread", Kind: "cross_venue_disloc", NetAPR: net(0.10), EvidenceRef: "d"},
	}
	SortRows(rows)
	if rows[0].Kind != "dcd_c" || rows[1].Kind != "cross_venue_disloc" ||
		rows[2].Kind != "earn_flex" || rows[3].Kind != "funding_carry" {
		t.Fatalf("排序=%v", []string{rows[0].Kind, rows[1].Kind, rows[2].Kind, rows[3].Kind})
	}
}

// ── 端到端：seed→scan→ops_event 量表行 ───────────────────────────────
func setup(t *testing.T) (context.Context, *Runner) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatal(err)
	}
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return ctx, NewRunner(pool, cfg).AttachFin(pool)
}

func TestScanEmitsOppSurface(t *testing.T) {
	ctx, r := setup(t)
	// earn 基准率（md_earn_rate PK venue+ccy——upsert 幂等）。
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_earn_rate(ts,venue,ccy,rate)
		VALUES(now(),'okx','USDT',0.035) ON CONFLICT (venue,ccy) DO UPDATE SET rate=0.035`); err != nil {
		t.Fatal(err)
	}
	// funding 行（8h 周期 next_funding−ts=8h）。
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_funding(ts,venue,inst_id,funding_rate,next_funding_ts)
		VALUES(now(),'okx','BTC-USDT-SWAP',0.0001,now()+interval '8 hours')`); err != nil {
		t.Fatal(err)
	}
	// md_ticks：okx 现货腿（dcd spot 源）+exness CFD 腿（价差对）。
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last,bid,ask,recv_ts)
		VALUES(now(),'okx','BTC-USDT-SWAP',80000,79990,80010,now()),
		      (now(),'exness','BTCUSD#',80300,80290,80310,now())
		ON CONFLICT (venue,inst_id) DO UPDATE SET last=EXCLUDED.last,bid=EXCLUDED.bid,
			ask=EXCLUDED.ask,recv_ts=EXCLUDED.recv_ts`); err != nil {
		t.Fatal(err)
	}
	// dcd 在架品：C 向 strike=95000≥spot×1.15=92000 ∧ APR=0.20≥0.035×3
	// →双条件过闸（uly=BTC-USD→spot 归一 BTC-USD→BTC-USDT 命中
	// md_ticks 腿——uly+"T"="BTC-USDT"）。
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_dcd_product(ts,venue,surface,uly,
		product_id,direction,strike,expiry,annualized_yield,min_size,max_size,raw)
		VALUES(now(),'okx','dcd','BTC-USD','BTC-USDT-261130-95000-C','C',
		95000,now()+interval '30 days',0.20,100,5000,'{"quoteCcy":"USDT"}')
		ON CONFLICT (venue,product_id) DO UPDATE SET ts=now()`); err != nil {
		t.Fatal(err)
	}
	// hypothesis 未决卡（unevaluable 面）。
	if _, err := r.fin.Exec(ctx, `INSERT INTO fin_opp_hypothesis(ts,venue,surface,
		family,state) VALUES(now(),'okx','opp-test-scan','testfam','proposed')
		ON CONFLICT (venue,surface) DO NOTHING`); err != nil {
		t.Fatal(err)
	}

	if err := r.scan(ctx); err != nil {
		t.Fatalf("scan: %v", err)
	}
	var note string
	if err := r.fin.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE seat='research/oppsurface' AND ticket='opp_surface'
		ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatalf("ops_event 行缺席: %v", err)
	}
	var body struct {
		Total       int `json:"total"`
		Unevaluable int `json:"unevaluable"`
		Surfaces    map[string]struct {
			Scanned int `json:"scanned"`
			Emitted int `json:"emitted"`
			Pass    int `json:"pass"`
		} `json:"surfaces"`
		Rows []Row `json:"rows"`
	}
	if err := json.Unmarshal([]byte(note), &body); err != nil {
		t.Fatalf("note JSON 解析: %v\n%s", err, note[:min(400, len(note))])
	}
	if body.Surfaces["dcd"].Pass != 1 {
		t.Fatalf("dcd pass=%v 期望 1（双条件过闸实证）", body.Surfaces["dcd"])
	}
	if body.Unevaluable < 1 {
		t.Fatalf("unevaluable=%d 期望≥1（hypothesis/rate_absent 实证）", body.Unevaluable)
	}
	// 排序律：net_apr 降序在前、unevaluable 沉底。
	for i := 1; i < len(body.Rows); i++ {
		a, b := body.Rows[i-1], body.Rows[i]
		if a.Unevaluable && !b.Unevaluable {
			t.Fatalf("unevaluable 行未沉底: idx=%d", i)
		}
	}
	// 幂等=每拍独立 append-only 行——重扫再产一行不互染（spec 验收幂等面）。
	if err := r.scan(ctx); err != nil {
		t.Fatalf("rescan: %v", err)
	}
	var n int
	if err := r.fin.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE seat='research/oppsurface' AND ticket='opp_surface'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("ops_event 行数=%d 期望 2（每拍一行 append-only）", n)
	}
}
