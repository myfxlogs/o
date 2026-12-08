package earn

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// O-70470 tier2 分层停泊桩测：tier 预算核算/候选挑选/部署全径/备付保底
// 不动 tier1（验收案：「流动性拍抽 tier1 应战时 tier2 不被强平」——
// tier2 只部署 parked−reserve−committed 超部，tier1 保底恒留活期
// T+0；DCD 仓 venue 侧锁定至到期，赎回径只触活期不碰 tier2）。

func tier2CfgTest() tier2Cfg {
	return tier2Cfg{reserve: 2000, maxUSD: 4000, clip: 1000, minAPR: 0.05, minDist: 0.08}
}

func TestTier2HeadroomBudget(t *testing.T) {
	c := tier2CfgTest()
	// parked=8356 reserve=2000 → tier2 额度=min(4000,6356)=4000 再 clip=1000
	if h := tier2Headroom(8356, 0, c); h != 1000 {
		t.Fatalf("headroom=%.2f want 1000", h)
	}
	// committed 吃额度——已部署 3500 → 余 500
	if h := tier2Headroom(8356, 3500, c); h != 500 {
		t.Fatalf("headroom=%.2f want 500", h)
	}
	// committed≥cap → 0 不双注
	if h := tier2Headroom(8356, 4000, c); h != 0 {
		t.Fatalf("headroom=%.2f want 0", h)
	}
	// parked≤reserve → tier1 保底全额留活期，tier2 零部署
	if h := tier2Headroom(2000, 0, c); h != 0 {
		t.Fatalf("headroom=%.2f want 0（tier1 保底不动）", h)
	}
	if h := tier2Headroom(1500, 0, c); h != 0 {
		t.Fatalf("headroom=%.2f want 0", h)
	}
}

func TestTier2PickFilters(t *testing.T) {
	c := tier2CfgTest()
	mk := func(id, uly string, strike, spot, apr float64) tier2Cand {
		return tier2Cand{ProductID: id, Uly: uly, Strike: strike, Spot: spot, APR: apr,
			MinSize: 10, MaxSize: 5000, TermDays: 10,
			DistPct: (spot - strike) / spot}
	}
	cands := []tier2Cand{
		mk("P-HIGH-APR", "BTC-USDT", 90000, 100000, 0.60), // APR 最高但 uly 被占
		mk("P-OK", "ETH-USDT", 3000, 3500, 0.20),
		mk("P-THIN-DIST", "SOL-USDT", 195, 200, 0.50), // dist=2.5%<8% 拒
		mk("P-ITM", "XRP-USDT", 2.2, 2.0, 0.90),       // strike>spot→dist<0 拒（接盘必亏面）
	}
	busy := map[string]bool{"BTC-USDT": true}
	pick, ok := pickTier2(cands, busy, c.minDist, 1000, c.clip)
	if !ok || pick.ProductID != "P-OK" {
		t.Fatalf("pick=%+v ok=%v want P-OK（高 APR uly 占+dist/ITM 拒后次优）", pick, ok)
	}
	if pick.NotionalUSD != 1000 {
		t.Fatalf("notional=%.2f want clip=1000", pick.NotionalUSD)
	}
	// 全占 → 无可行
	if _, ok := pickTier2(cands, map[string]bool{"BTC-USDT": true, "ETH-USDT": true, "SOL-USDT": true, "XRP-USDT": true}, c.minDist, 1000, c.clip); ok {
		t.Fatal("全 uly 占应无可行")
	}
	// max_size 截量——产品上限 300 < clip
	small := mk("P-SMALL", "ADA-USDT", 0.8, 1.0, 0.30)
	small.MaxSize = 300
	pick, ok = pickTier2([]tier2Cand{small}, nil, c.minDist, 1000, c.clip)
	if !ok || pick.NotionalUSD != 300 {
		t.Fatalf("pick=%+v ok=%v want notional=300（max_size 截量）", pick, ok)
	}
	// headroom 低于 min_size → 跳过无可行
	tiny := mk("P-TINY", "DOGE-USDT", 0.1, 0.12, 0.40)
	tiny.MinSize, tiny.MaxSize = 500, 900
	if _, ok := pickTier2([]tier2Cand{tiny}, nil, c.minDist, 300, c.clip); ok {
		t.Fatal("headroom=300→n=300<min_size=500 应无可行")
	}
	pick, ok = pickTier2([]tier2Cand{tiny}, nil, c.minDist, 1000, c.clip)
	if !ok || pick.NotionalUSD != 900 {
		t.Fatalf("pick=%+v ok=%v want notional=900（max_size 截量后≥min_size 可行）", pick, ok)
	}
}

// seedDCDProduct md_dcd_product 夹具行（venue=tstearn 键域隔离）。
func seedDCDProduct(t *testing.T, ctx context.Context, w *Worker, pid, uly string, strike, spot, apr float64) {
	t.Helper()
	if _, err := w.pool.Exec(ctx, `INSERT INTO md_dcd_product(ts,venue,surface,uly,product_id,direction,
		strike,expiry,annualized_yield,min_size,max_size,spot,raw)
		VALUES(now(),$1,'dcd',$2,$3,'P',$4,now()+interval '10 days',$5,10,5000,$6,
		'{"notionalCcy":"USDT"}')`, w.venue, uly, pid, strike, apr, spot); err != nil {
		t.Fatal(err)
	}
}

func tier2Keys() map[string]string {
	return map[string]string{
		"earn.auto_purchase_enabled": "true",
		"earn.tier2_enabled":         "true",
		"earn.tier1_reserve_usd":     "2000",
		"earn.tier2_max_usd":         "4000",
		"earn.tier2_clip_usd":        "1000",
		"earn.tier2_min_apr":         "0.05",
		"earn.tier2_min_dist_pct":    "0.08",
		// 闸帽夹原料放宽——clip=1000 有效值不被 risk.max_notional_usd=500
		// 种子值截（夹行为另案专测）。
		"risk.max_notional_usd": "10000",
	}
}

// tier2StrategyID 伞策略行 id（fin_0357 迁移种子——template_ref 键域解析
// 同产线径；缺席=t.Fatal 因部署面依赖它）。
func tier2StrategyID(t *testing.T, ctx context.Context, w *Worker) int64 {
	t.Helper()
	var id int64
	if err := w.pool.QueryRow(ctx,
		`SELECT id FROM fin_strategy WHERE template_ref='earn_tier2' ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		t.Fatalf("伞策略行缺席（fin_0357 种子未落）: %v", err)
	}
	return id
}

func TestTier2YieldDeploy(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{balance: 8000}, tier2Keys())
	seedDCDProduct(t, ctx, w, "BTC-USDT-T1-P", "BTC-USDT", 90000, 100000, 0.5)
	sref := tier2StrategyID(t, ctx, w)
	var got []Tier2Spec
	w.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		got = append(got, s)
		return 777, nil
	})
	if err := w.tier2Yield(ctx); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("opens=%d want 1", len(got))
	}
	s := got[0]
	if s.ProductID != "BTC-USDT-T1-P" || s.Template != "dcd_put" || s.Direction != "P" {
		t.Fatalf("spec=%+v", s)
	}
	if s.StrategyRef != sref {
		t.Fatalf("strategy_ref=%d want 伞行 id=%d（闸 intent_incomplete 硬要件）", s.StrategyRef, sref)
	}
	if s.NotionalUSD != 1000 { // headroom=min(4000,8000-2000)=4000→clip 1000
		t.Fatalf("notional=%.2f want 1000", s.NotionalUSD)
	}
	// 留痕双行：decision(intent 量化字段)+ops_event 量表
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM fin_risk_decision
		WHERE intent->>'kind'='earn_tier2' AND intent->>'exec_id'='777'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("decision 行 n=%d err=%v", n, err)
	}
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE ticket='earn_tier2'`).Scan(&n); err != nil || n < 1 {
		t.Fatalf("量表行 n=%d err=%v", n, err)
	}
	// 决策行载接盘风险量化（spec 禁线：不许当无风险息差卖）
	var intent []byte
	if err := w.pool.QueryRow(ctx, `SELECT intent FROM fin_risk_decision
		WHERE intent->>'kind'='earn_tier2'`).Scan(&intent); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(intent, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"strike", "spot", "dist_pct", "worst_loss_usd", "assign_cost_usd_per_btc"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("intent 缺风险量化字段 %s: %s", k, intent)
		}
	}
}

// TestTier2OpenFailCooldownRotate O-70570：开仓败产品冷却轮换——venue
// 恒拒产品（52927 无报价）占位首候选会确定性空转饿死次优（生产实证
// 同产 5min 周期锤 quote 至到期）；败后冷却窗内滤出让位次优，窗外
// 复位重试（瞬时拒自愈径不误杀），全员冷却=整层让位不空转。
func TestTier2OpenFailCooldownRotate(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{balance: 8000}, tier2Keys())
	w.venue = "tstearnrot" // venue 键域再隔离——全局 APR 序挑选防同件残留夹具互踩
	seedDCDProduct(t, ctx, w, "BTC-USDT-TOP-P", "BTC-USDT", 90000, 100000, 0.9)
	seedDCDProduct(t, ctx, w, "ETH-USDT-NXT-P", "ETH-USDT", 3000, 3500, 0.5)
	// 高 APR 夹具会污染同 venue 后续测试的全局挑选——测毕清场。
	t.Cleanup(func() {
		_, _ = w.pool.Exec(context.Background(),
			`DELETE FROM md_dcd_product WHERE venue=$1 AND product_id IN ('BTC-USDT-TOP-P','ETH-USDT-NXT-P')`, w.venue)
	})
	var tried []string
	w.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		tried = append(tried, s.ProductID)
		return 0, fmt.Errorf("okx code=52927 quote provider returned no quote")
	})
	throttle := func() { w.lastTier2FailAt = time.Time{} } // 模拟全局 5min 节流窗已过
	if err := w.tier2Yield(ctx); err != nil {
		t.Fatal(err)
	}
	throttle()
	if err := w.tier2Yield(ctx); err != nil {
		t.Fatal(err)
	}
	throttle()
	if err := w.tier2Yield(ctx); err != nil {
		t.Fatal(err)
	}
	// 拍1=TOP 败冷却→拍2=次优 NXT 败冷却→拍3 全员冷却让位零调用
	if got, want := fmt.Sprint(tried), "[BTC-USDT-TOP-P ETH-USDT-NXT-P]"; got != want {
		t.Fatalf("tried=%s want %s（败冷却轮换+全冷却让位）", got, want)
	}
	// 冷却窗外复位：老化 TOP 败时点→下拍重试 TOP（瞬时拒自愈径）
	w.tier2FailAt["BTC-USDT-TOP-P"] = time.Now().Add(-tier2OpenFailCooldown - time.Minute)
	throttle()
	if err := w.tier2Yield(ctx); err != nil {
		t.Fatal(err)
	}
	if got, want := tried[len(tried)-1], "BTC-USDT-TOP-P"; got != want {
		t.Fatalf("窗外复位后末试=%s want %s", got, want)
	}
}

// TestTier2ReserveLiquidityAcceptance 验收案：tier1 保底=活期 T+0 应战
// 硬约束——tier2 只部署 parked−reserve 超部；committed 已部署额继续
// 扣额度；单 uly 不叠；抽走 tier1 应战不影响已锁 tier2（venue 侧持仓
// 独立，赎回径只触活期——本测试核 tier 预算不反噬）。
func TestTier2ReserveLiquidityAcceptance(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{balance: 8356}, tier2Keys())
	seedDCDProduct(t, ctx, w, "BTC-USDT-T2-P", "BTC-USDT", 90000, 100000, 0.5)
	sref := tier2StrategyID(t, ctx, w)
	var calls int
	w.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		calls++
		// 模拟 dcdexec 已建 fin_execution 非终态行（committed 计入原料；
		// 'legged'=成交后非终态——'open' 会撞在途让位闸非本案标的；
		// strategy_ref=伞行 id——committed JOIN template_ref 键域）
		if _, err := w.pool.Exec(ctx, `INSERT INTO fin_execution(strategy_ref,decision_id,inst_id,notional_usd,state)
			VALUES($1,NULL,$2,$3,'legged')`, sref, s.ProductID, s.NotionalUSD); err != nil {
			t.Error(err)
		}
		return 778, nil
	})
	if err := w.tier2Yield(ctx); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("首拍 calls=%d want 1", calls)
	}
	// 第二拍：committed=1000→headroom 余量照算，但同 uly BTC-USDT 已占
	// →单 uly 方向不叠应让位（仅一产品在册）。
	calls = 0
	if err := w.tier2Yield(ctx); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("同 uly 二拍应让位（单 uly 方向不叠），calls=%d", calls)
	}
	// 模拟流动性拍抽 tier1 应战：parked 降至 6356（赎 2000 应战）——
	// headroom=min(4000,6356-2000)=4000−committed 1000→clip 1000；
	// tier1=2000 保底分文不挤兑（预算式先扣 reserve 后扣 committed）。
	if h := tier2Headroom(6356, 1000, tier2CfgTest()); h != 1000 {
		t.Fatalf("抽 tier1 后 headroom=%.2f want 1000（clip 截量，tier1 不动）", h)
	}
	// parked 跌破 reserve+committed 需求 → tier2 只缩不强平
	if h := tier2Headroom(2500, 1000, tier2CfgTest()); h != 0 {
		t.Fatalf("parked=2500 headroom=%.2f want 0（reserve+cap 耗尽）", h)
	}
}

func TestTier2DisabledAndGuards(t *testing.T) {
	// enabled=false → 零调用
	ctx, w, _ := setupW(t, &fakeAPI{balance: 8000}, map[string]string{
		"earn.auto_purchase_enabled": "true",
		"earn.tier2_enabled":         "false"})
	seedDCDProduct(t, ctx, w, "BTC-USDT-T3-P", "BTC-USDT", 90000, 100000, 0.5)
	called := false
	w.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		called = true
		return 1, nil
	})
	if err := w.tier2Yield(ctx); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("enabled=false 不应部署")
	}
	// opener 缺席 → 让位不炸
	ctx2, w2, _ := setupW(t, &fakeAPI{balance: 8000}, tier2Keys())
	if err := w2.tier2Yield(ctx2); err != nil {
		t.Fatal(err)
	}
	// 在途执行让位：state=open<1h → 不部署
	ctx3, w3, _ := setupW(t, &fakeAPI{balance: 8000}, tier2Keys())
	seedDCDProduct(t, ctx3, w3, "BTC-USDT-T4-P", "BTC-USDT", 90000, 100000, 0.5)
	if _, err := w3.pool.Exec(ctx3, `INSERT INTO fin_execution(strategy_ref,decision_id,inst_id,notional_usd,state)
		VALUES(1,NULL,'BTC-USDT-SWAP',50,'open')`); err != nil {
		t.Fatal(err)
	}
	called3 := false
	w3.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		called3 = true
		return 1, nil
	})
	if err := w3.tier2Yield(ctx3); err != nil {
		t.Fatal(err)
	}
	if called3 {
		t.Fatal("在途执行在案不应部署")
	}
}

// TestTier2StrategyRefMissing 伞策略行缺席=fail-closed 不部署
// （复审驳回根修验收面：strategy_ref 非零是 Gate.Check 硬要件——
// 行缺席时宁可让位不臆造 ref 开仓）。
func TestTier2StrategyRefMissing(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{balance: 8000}, tier2Keys())
	seedDCDProduct(t, ctx, w, "BTC-USDT-T5-P", "BTC-USDT", 90000, 100000, 0.5)
	if _, err := w.pool.Exec(ctx,
		`DELETE FROM fin_strategy WHERE template_ref='earn_tier2'`); err != nil {
		t.Fatal(err)
	}
	// 包共享 schema——测尾复原种子行（后续 tier2 测依赖迁移种子在案）。
	t.Cleanup(func() {
		_, _ = w.pool.Exec(context.Background(), `INSERT INTO fin_strategy
			(inst_id,template_ref,state,notional_usd,venue,direction,criteria)
			SELECT 'EARN-TIER2','earn_tier2','retired',0,'okx','dcd_put','{}'::jsonb
			WHERE NOT EXISTS (SELECT 1 FROM fin_strategy WHERE template_ref='earn_tier2')`)
	})
	called := false
	w.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		called = true
		return 1, nil
	})
	if err := w.tier2Yield(ctx); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("伞策略行缺席不应部署（strategy_ref 无合法身份=闸恒拒）")
	}
}

// TestTier2ClipGateCapClamp 闸帽夹：clip 配置>risk.max_notional_usd
// 时有效 clip 截到闸帽——单笔不超闸帽不遭 notional_cap 白拒。
func TestTier2ClipGateCapClamp(t *testing.T) {
	keys := tier2Keys()
	keys["risk.max_notional_usd"] = "500" // 种子真值——clip=1000→有效 500
	ctx, w, _ := setupW(t, &fakeAPI{balance: 8000}, keys)
	seedDCDProduct(t, ctx, w, "BTC-USDT-T6-P", "BTC-USDT", 90000, 100000, 0.5)
	tier2StrategyID(t, ctx, w)
	var got []Tier2Spec
	w.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		got = append(got, s)
		return 779, nil
	})
	if err := w.tier2Yield(ctx); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].NotionalUSD != 500 {
		t.Fatalf("opens=%+v want notional=500（闸帽夹）", got)
	}
}

// TestTier2FeedStaleDirectionScope O-70570：鲜度判域收窄 direction='P'——
// C 向鲜行不得掩蔽 P 向断供（qDcd 缺臂实证形：C 流 P 冻 38 天报
// no_product 非 stale_feed=断供信号失明）；P 向缺/C 鲜=陈、
// P 向陈+C 鲜=陈、P 向鲜行落地=不陈。
func TestTier2FeedStaleDirectionScope(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{balance: 8000}, tier2Keys())
	// 包级共享表——先把 tstearn 域存量行全数老化（他测种子 P 行不残留
	// 新鲜度，断言域=本测显式摆的行）。
	if _, err := w.pool.Exec(ctx,
		`UPDATE md_dcd_product SET ts=now()-interval '200 hours' WHERE venue=$1`, w.venue); err != nil {
		t.Fatal(err)
	}
	var seq int
	ins := func(dir, age string) {
		t.Helper()
		seq++
		if _, err := w.pool.Exec(ctx, `INSERT INTO md_dcd_product(ts,venue,surface,uly,product_id,direction,
			strike,expiry,annualized_yield,min_size,max_size,spot,raw)
			VALUES(now()-$4::interval,$1,'dcd','BTC-USD',$2,$3,90000,now()+interval '10 days',0.5,10,5000,100000,
			'{"notionalCcy":"USDT"}')`, w.venue, fmt.Sprintf("STALE-%d", seq), dir, age); err != nil {
			t.Fatal(err)
		}
	}
	ins("C", "0 seconds")
	if !w.tier2FeedStale(ctx) {
		t.Fatal("P 向零行应判陈（C 向鲜行不得掩蔽——O-70570 回归锚）")
	}
	ins("P", "80 hours")
	if !w.tier2FeedStale(ctx) {
		t.Fatal("P 向 80h 陈行应判陈")
	}
	ins("P", "1 hours")
	if w.tier2FeedStale(ctx) {
		t.Fatal("P 向鲜行落地应不陈（max(ts) 取最新）")
	}
}
