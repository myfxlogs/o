package earn

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// O-70630 BTC 本位 tier2-C 臂桩测：covered call 收益层——BTC 本金峰值
// 部署面（COS 裁定：C 向 covered call 正解+守 research.dcd.yield_anchor_px
// 业主锚 strike<82k 一律禁）。验收面=BTC 计 DCD-C 真持仓双侧对账+锚守
// 实证——本文件锚=臂径全链（候选谓词/锚守/币种折算/泊行载荷/分桶
// 预算/让位闸），dcdexec 侧币本位执行径锚在 ccy_test.go。

// tier2BtcKeys BTC 臂全配置键（迁移 fin_0375 种子同键域——缺一
// =fail-closed 不部署律的桩测对照面）。
func tier2BtcKeys() map[string]string {
	return map[string]string{
		"earn.auto_purchase_enabled":   "true",
		"earn.tier2_btc_enabled":       "true",
		"earn.tier2_btc_max_usd":       "6000",
		"earn.tier2_btc_clip_usd":      "450",
		"earn.tier2_btc_min_apr":       "0.03",
		"earn.tier2_btc_min_dist_pct":  "0.05",
		"earn.tier2_btc_term_max_days": "400",
		"earn.tier2_btc_usable_frac":   "0.3333333333",
		"research.dcd.yield_anchor_px": "82000",
		"risk.max_notional_usd":        "10000",
	}
}

// setupBtcW BTC 臂 worker 装配（venue 键域逐测唯一——md_dcd_product/
// md_ticks 包级共享表不清场，venue 隔离防跨测候选串扰；fake 注 BTC
// 户余）。
func setupBtcW(t *testing.T, api *fakeAPI, keys map[string]string, venue string) (context.Context, *Worker, *fakeAPI) {
	t.Helper()
	ctx, w, fake := setupW(t, api, keys)
	w.venue = venue
	return ctx, w, fake
}

// seedBtcSpot md_ticks BTC-USDT 现价行（tier2BtcSpot 读面——venue
// 键域=w.venue 同产线径；陈 tick>1h=断供 fail-closed 另案）。
func seedBtcSpot(t *testing.T, ctx context.Context, w *Worker, px float64) {
	t.Helper()
	if _, err := w.pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
		VALUES(now(),$1,'BTC-USDT',$2)`, w.venue, px); err != nil {
		t.Fatal(err)
	}
}

// seedDCDProductBtc md_dcd_product BTC 臂候选行（direction/notionalCcy/
// quoteCcy 全参——锚守+本位+结算本位谓词下推的桩测原料；min/max_size
// BTC 本位额）。
func seedDCDProductBtc(t *testing.T, ctx context.Context, w *Worker, pid, uly, dir, notionalCcy, quoteCcy string,
	strike, spot, apr, minSz, maxSz float64) {
	t.Helper()
	raw := fmt.Sprintf(`{"notionalCcy":%q,"quoteCcy":%q}`, notionalCcy, quoteCcy)
	if _, err := w.pool.Exec(ctx, `INSERT INTO md_dcd_product(ts,venue,surface,uly,product_id,direction,
		strike,expiry,annualized_yield,min_size,max_size,spot,raw)
		VALUES(now(),$1,'dcd',$2,$3,$4,$5,now()+interval '51 days',$6,$7,$8,$9,$10::jsonb)`,
		w.venue, uly, pid, dir, strike, apr, minSz, maxSz, spot, raw); err != nil {
		t.Fatal(err)
	}
}

// seedBtcUmbrellaExec 伞策略下 BTC 臂在持执行行（committed 计入原料——
// state='legged' 非终态不撞在途让位闸）。
func seedBtcUmbrellaExec(t *testing.T, ctx context.Context, w *Worker, sref int64, pid string, notional float64) {
	t.Helper()
	if _, err := w.pool.Exec(ctx, `INSERT INTO fin_execution(strategy_ref,decision_id,inst_id,notional_usd,state)
		VALUES($1,NULL,$2,$3,'legged')`, sref, pid, notional); err != nil {
		t.Fatal(err)
	}
}

func TestTier2BtcHeadroom(t *testing.T) {
	// parked=4800（0.1BTC×48000）max=6000 clip=450 committed=0→clip 截量
	if h := tier2BtcHeadroom(4800, 0, 6000, 450); h != 450 {
		t.Fatalf("headroom=%.2f want 450", h)
	}
	// committed 吃额度——min(6000,4800)=4800−4600=200<clip
	if h := tier2BtcHeadroom(4800, 4600, 6000, 450); h != 200 {
		t.Fatalf("headroom=%.2f want 200", h)
	}
	// committed≥cap→0 不双注
	if h := tier2BtcHeadroom(4800, 4800, 6000, 450); h != 0 {
		t.Fatalf("headroom=%.2f want 0", h)
	}
	// parked 小于 clip→parked 截量（BTC 本金不足不臆放大）
	if h := tier2BtcHeadroom(300, 0, 6000, 450); h != 300 {
		t.Fatalf("headroom=%.2f want 300", h)
	}
	// maxUSD 帽低于 parked→max 截量
	if h := tier2BtcHeadroom(4800, 0, 2000, 450); h != 450 {
		t.Fatalf("headroom=%.2f want 450（min(2000,4800)=2000→clip）", h)
	}
	if h := tier2BtcHeadroom(4800, 1900, 2000, 450); h != 100 {
		t.Fatalf("headroom=%.2f want 100", h)
	}
}

// TestTier2BtcYieldDeploy 全径锚：BTC 户余×spot=parked→候选锚守下推→
// pick→BTC 额=notionalUSD/spot 截 8dp→spec 币本位字段全载→泊行
// btc_amount/anchor_px 实证载荷落 ops_event。
func TestTier2BtcYieldDeploy(t *testing.T) {
	api := &fakeAPI{btcFund: 0.06, btcTrad: 0.04} // 0.1 BTC×48000=$4800 parked
	ctx, w, _ := setupBtcW(t, api, tier2BtcKeys(), "tstbtcdep")
	seedBtcSpot(t, ctx, w, 48000)
	seedDCDProductBtc(t, ctx, w, "BTC-USDT-261218-85000-C", "BTC-USDT", "C", "BTC", "USDT",
		85000, 48000, 0.04, 0.001, 0.05)
	sref := tier2StrategyID(t, ctx, w)
	var got []Tier2Spec
	w.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		got = append(got, s)
		return 888, nil
	})
	if err := w.tier2BtcYield(ctx); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("opens=%d want 1", len(got))
	}
	s := got[0]
	if s.ProductID != "BTC-USDT-261218-85000-C" || s.Direction != "C" || s.Template != "dcd_call" {
		t.Fatalf("spec id/dir/tpl=%s/%s/%s", s.ProductID, s.Direction, s.Template)
	}
	if s.StrategyRef != sref {
		t.Fatalf("strategy_ref=%d want 伞行 id=%d", s.StrategyRef, sref)
	}
	if s.NotionalUSD != 450 { // headroom=min(6000,4800)=4800→clip 450
		t.Fatalf("notional=%.2f want 450", s.NotionalUSD)
	}
	// BTC 名义折算锚：450/48000=0.009375 BTC 截 8dp
	if s.NotionalCcy != "BTC" || s.NotionalAmt != 0.009375 || s.NotionalSz != "0.009375" {
		t.Fatalf("币本位字段 ccy=%s amt=%v sz=%q want BTC/0.009375/\"0.009375\"",
			s.NotionalCcy, s.NotionalAmt, s.NotionalSz)
	}
	if s.AnchorPx != 82000 {
		t.Fatalf("anchor_px=%v want 82000（锚守实证载荷）", s.AnchorPx)
	}
	if s.Strike != 85000 || s.WorstLoss != 450 {
		t.Fatalf("strike=%v worst=%v", s.Strike, s.WorstLoss)
	}
	// 泊行载荷锚：ops_event 量表 btc_amount=锁仓币数量+anchor_px 守锚值
	var note []byte
	if err := w.pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE ticket='earn_tier2' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(note, &m); err != nil {
		t.Fatal(err)
	}
	if m["btc_amount"] != 0.009375 || m["anchor_px"] != 82000.0 || m["notional_ccy"] != "BTC" {
		t.Fatalf("泊行载荷=%s", note)
	}
	// decision 行同载币本位字段（对账双侧锚）
	var intent []byte
	if err := w.pool.QueryRow(ctx, `SELECT intent FROM fin_risk_decision
		WHERE intent->>'kind'='earn_tier2' ORDER BY id DESC LIMIT 1`).Scan(&intent); err != nil {
		t.Fatal(err)
	}
	var im map[string]any
	if err := json.Unmarshal(intent, &im); err != nil {
		t.Fatal(err)
	}
	if im["notional_sz"] != "0.009375" || im["direction"] != "C" {
		t.Fatalf("decision intent=%s", intent)
	}
}

// TestTier2BtcAnchorAndFilterGuards 谓词下推锚：strike<anchor（82k 业主
// 底价锚一律禁）/direction≠C/notionalCcy≠BTC/quoteCcy≠USDT 四类诱饵
// 全滤——高 APR 诱饵在前仍只开合规档（深 ITM/C 反向/他本位=接盘
// 必亏面+结算本位错配全拒）。
func TestTier2BtcAnchorAndFilterGuards(t *testing.T) {
	api := &fakeAPI{btcFund: 0.06, btcTrad: 0.04}
	ctx, w, _ := setupBtcW(t, api, tier2BtcKeys(), "tstbtcanch")
	seedBtcSpot(t, ctx, w, 48000)
	// 诱饵族（APR 全高于合规档——若谓词漏放必被先挑）：
	seedDCDProductBtc(t, ctx, w, "BTC-C-BELOW-ANCHOR", "BTC-USDT", "C", "BTC", "USDT",
		81000, 48000, 0.90, 0.001, 0.05) // strike<82000 锚下=禁
	seedDCDProductBtc(t, ctx, w, "BTC-P-WRONG-DIR", "BTC-USDT", "P", "BTC", "USDT",
		90000, 48000, 0.80, 0.001, 0.05) // P 向=备付本位不匹
	seedDCDProductBtc(t, ctx, w, "USDT-C-WRONG-CCY", "BTC-USDT", "C", "USDT", "USDT",
		90000, 100000, 0.70, 10, 5000) // USDT 锁仓=USDT 臂域
	seedDCDProductBtc(t, ctx, w, "BTC-C-WRONG-QUOTE", "BTC-USDT", "C", "BTC", "BTC",
		90000, 48000, 0.60, 0.001, 0.05) // quoteCcy≠USDT=结算本位错配
	// 合规档（APR 最低仍被选=证明诱饵全滤）：
	seedDCDProductBtc(t, ctx, w, "BTC-C-OK", "BTC-USDT", "C", "BTC", "USDT",
		85000, 48000, 0.04, 0.001, 0.05)
	tier2StrategyID(t, ctx, w)
	var got []Tier2Spec
	w.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		got = append(got, s)
		return 889, nil
	})
	if err := w.tier2BtcYield(ctx); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ProductID != "BTC-C-OK" {
		t.Fatalf("opens=%+v want 仅合规档 BTC-C-OK", got)
	}
	// 全诱饵无合规档=让位不臆开（锚守下 82k 下档全灭=正常市况让位）
	ctx2, w2, _ := setupBtcW(t, &fakeAPI{btcFund: 0.06, btcTrad: 0.04}, tier2BtcKeys(), "tstbtcanch2")
	seedBtcSpot(t, ctx2, w2, 48000)
	seedDCDProductBtc(t, ctx2, w2, "BTC-C-ONLY-LOW", "BTC-USDT", "C", "BTC", "USDT",
		81000, 48000, 0.90, 0.001, 0.05)
	called := false
	w2.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		called = true
		return 1, nil
	})
	if err := w2.tier2BtcYield(ctx2); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("锚下唯一候选不应开仓（strike<82k 一律禁）")
	}
}

// TestTier2BtcCommittedBucketing 币种分桶预算锚：伞策略下 BTC 锁仓名义
// 只计 BTC 桶、USDT 锁仓只计 USD 桶、他 crypto/缺位保守双边计 Other
// ——跨臂同 uly（BTC-USDT 的 C 臂与 P 臂）不互斥=collar 并存结构；
// BTC 臂 headroom 只被 BTC+Other 桶挤占不被 USDT 臂假账误伤。
func TestTier2BtcCommittedBucketing(t *testing.T) {
	ctx, w, _ := setupBtcW(t, &fakeAPI{}, tier2BtcKeys(), "tstbtcbuk")
	sref := tier2StrategyID(t, ctx, w)
	// 三产品同票在册（BTC-C/USDT-P 同 uly=跨臂并存原料；ETH-C=Other 桶）：
	seedDCDProductBtc(t, ctx, w, "BTC-C-HELD", "BTC-USDT", "C", "BTC", "USDT",
		85000, 48000, 0.04, 0.001, 0.05)
	seedDCDProductBtc(t, ctx, w, "USDT-P-HELD", "BTC-USDT", "P", "USDT", "USDT",
		90000, 100000, 0.5, 10, 5000)
	seedDCDProductBtc(t, ctx, w, "ETH-C-HELD", "ETH-USDT", "C", "ETH", "USDT",
		4000, 3000, 0.04, 0.01, 5)
	seedBtcUmbrellaExec(t, ctx, w, sref, "BTC-C-HELD", 450)
	seedBtcUmbrellaExec(t, ctx, w, sref, "USDT-P-HELD", 2000)
	seedBtcUmbrellaExec(t, ctx, w, sref, "ETH-C-HELD", 300)
	book, err := w.tier2Committed(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if book.BTC != 450 || book.USD != 2000 || book.Other != 300 {
		t.Fatalf("book=%+v want BTC=450 USD=2000 Other=300", book)
	}
	if !book.UlyBTC["BTC-USDT"] || !book.UlyUSD["BTC-USDT"] || !book.UlyOther["ETH-USDT"] {
		t.Fatalf("uly 桶=%v/%v/%v", book.UlyBTC, book.UlyUSD, book.UlyOther)
	}
	// BTC 臂消费面：committed=BTC+Other=750（USDT 臂 2000 不挤占本臂）
	// →headroom=min(6000,4800)−750=4050→clip 450；uly 忙=BTC+Other 桶并集
	// （BTC-USDT 在 UlyBTC 已占→同 uly BTC-C 不叠；ETH-USDT 在 UlyOther 占）。
	busy := mergeUlySet(book.UlyBTC, book.UlyOther)
	if !busy["BTC-USDT"] || !busy["ETH-USDT"] {
		t.Fatalf("BTC 臂 busyUly=%v", busy)
	}
	if h := tier2BtcHeadroom(4800, book.BTC+book.Other, 6000, 450); h != 450 {
		t.Fatalf("BTC 臂 headroom=%.2f want 450（committed=750<cap）", h)
	}
}

// TestTier2BtcGuardsAndFailClosed 让位/闸族锚：enabled=false/缺配置键/
// 在途让位/现价缺位=全 fail-closed 零调用（半配置臆造参数禁同
// tier2Config 律）。
func TestTier2BtcGuardsAndFailClosed(t *testing.T) {
	// enabled=false → 零调用
	keys := tier2BtcKeys()
	keys["earn.tier2_btc_enabled"] = "false"
	ctx, w, _ := setupBtcW(t, &fakeAPI{btcFund: 0.06, btcTrad: 0.04}, keys, "tstbtcg1")
	seedBtcSpot(t, ctx, w, 48000)
	seedDCDProductBtc(t, ctx, w, "BTC-C-G1", "BTC-USDT", "C", "BTC", "USDT",
		85000, 48000, 0.04, 0.001, 0.05)
	called := false
	w.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		called = true
		return 1, nil
	})
	if err := w.tier2BtcYield(ctx); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("enabled=false 不应部署")
	}
	// 配置缺键（min_apr 缺席）=config_missing fail-closed——app_config
	// 全局热读，删键后下拍即失配（后续子案全键 upsert 复原）。
	ctx2, w2, _ := setupBtcW(t, &fakeAPI{btcFund: 0.06, btcTrad: 0.04}, tier2BtcKeys(), "tstbtcg2")
	if _, err := w2.pool.Exec(ctx2,
		`DELETE FROM app_config WHERE key='earn.tier2_btc_min_apr'`); err != nil {
		t.Fatal(err)
	}
	if err := w2.cfg.Load(ctx2); err != nil { // 快照重载=热启语义（同 TestSweepThresholdHot 径）
		t.Fatal(err)
	}
	seedBtcSpot(t, ctx2, w2, 48000)
	seedDCDProductBtc(t, ctx2, w2, "BTC-C-G2", "BTC-USDT", "C", "BTC", "USDT",
		85000, 48000, 0.04, 0.001, 0.05)
	called2 := false
	w2.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		called2 = true
		return 1, nil
	})
	if err := w2.tier2BtcYield(ctx2); err != nil {
		t.Fatal(err)
	}
	if called2 {
		t.Fatal("配置缺键不应部署（fail-closed）")
	}
	// 业主锚缺位=BTC 臂整体停（守锚是硬约束非可选）——同删键径。
	ctx3, w3, _ := setupBtcW(t, &fakeAPI{btcFund: 0.06, btcTrad: 0.04}, tier2BtcKeys(), "tstbtcg3")
	if _, err := w3.pool.Exec(ctx3,
		`DELETE FROM app_config WHERE key='research.dcd.yield_anchor_px'`); err != nil {
		t.Fatal(err)
	}
	if err := w3.cfg.Load(ctx3); err != nil {
		t.Fatal(err)
	}
	seedBtcSpot(t, ctx3, w3, 48000)
	seedDCDProductBtc(t, ctx3, w3, "BTC-C-G3", "BTC-USDT", "C", "BTC", "USDT",
		85000, 48000, 0.04, 0.001, 0.05)
	called3 := false
	w3.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		called3 = true
		return 1, nil
	})
	if err := w3.tier2BtcYield(ctx3); err != nil {
		t.Fatal(err)
	}
	if called3 {
		t.Fatal("锚键缺位不应部署（守锚硬约束）")
	}
	// 在途让位：fin_execution open<1h=钱在途不叠注（同 tier2Yield 律）
	ctx4, w4, _ := setupBtcW(t, &fakeAPI{btcFund: 0.06, btcTrad: 0.04}, tier2BtcKeys(), "tstbtcg4")
	seedBtcSpot(t, ctx4, w4, 48000)
	seedDCDProductBtc(t, ctx4, w4, "BTC-C-G4", "BTC-USDT", "C", "BTC", "USDT",
		85000, 48000, 0.04, 0.001, 0.05)
	if _, err := w4.pool.Exec(ctx4, `INSERT INTO fin_execution(strategy_ref,decision_id,inst_id,notional_usd,state)
		VALUES(1,NULL,'BTC-USDT-SWAP',50,'open')`); err != nil {
		t.Fatal(err)
	}
	called4 := false
	w4.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		called4 = true
		return 1, nil
	})
	if err := w4.tier2BtcYield(ctx4); err != nil {
		t.Fatal(err)
	}
	if called4 {
		t.Fatal("在途执行在案不应部署")
	}
	// 清场——open exec 全局计入在途闸，会罩住后续 spot_missing 子案。
	if _, err := w4.pool.Exec(ctx4, `DELETE FROM fin_execution WHERE inst_id='BTC-USDT-SWAP'`); err != nil {
		t.Fatal(err)
	}
	// 现价缺位=USD 折算无本 fail-closed（不臆价不部署）
	ctx5, w5, _ := setupBtcW(t, &fakeAPI{btcFund: 0.06, btcTrad: 0.04}, tier2BtcKeys(), "tstbtcg5")
	seedDCDProductBtc(t, ctx5, w5, "BTC-C-G5", "BTC-USDT", "C", "BTC", "USDT",
		85000, 48000, 0.04, 0.001, 0.05)
	called5 := false
	w5.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		called5 = true
		return 1, nil
	})
	if err := w5.tier2BtcYield(ctx5); err != nil {
		t.Fatal(err)
	}
	if called5 {
		t.Fatal("md_ticks 现价缺位不应部署（不臆价）")
	}
	if w5.rej.Snapshot()["earn/tier2_btc_spot_missing"] == 0 {
		t.Fatal("spot_missing 计数门未计")
	}
}

// TestTier2BtcUsableFrac 可用量硬约束锚（业主情报 2026-12-08：挖矿
// 现货 1/3 周期解锁≈0.034BTC 可用非全量）——parked×frac=可部署
// 备付；配置>1/3 码内顶夹不可上调、下调生效、缺键/非正 fail-closed。
func TestTier2BtcUsableFrac(t *testing.T) {
	// 案A 顶夹：frac=0.9 超 cap→夹 1/3——parked=0.1BTC×48000=$4800
	// →usable≈1600；clip 抬到 2000 使 usable 成为截量点（clip 450
	// 案下 frac 不可见）。
	keys := tier2BtcKeys()
	keys["earn.tier2_btc_usable_frac"] = "0.9"
	keys["earn.tier2_btc_clip_usd"] = "2000"
	ctx, w, _ := setupBtcW(t, &fakeAPI{btcFund: 0.06, btcTrad: 0.04}, keys, "tstbtcf1")
	seedBtcSpot(t, ctx, w, 48000)
	seedDCDProductBtc(t, ctx, w, "BTC-C-F1", "BTC-USDT", "C", "BTC", "USDT",
		85000, 48000, 0.04, 0.001, 0.05)
	tier2StrategyID(t, ctx, w)
	var got []Tier2Spec
	w.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		got = append(got, s)
		return 1, nil
	})
	if err := w.tier2BtcYield(ctx); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("opens=%d want 1", len(got))
	}
	// usable=4800×(1/3)=1600（float 0.3333333333→1599.9999998 容差判）
	if d := got[0].NotionalUSD - 1600; d > 0.01 || d < -0.01 {
		t.Fatalf("notional=%.4f want ≈1600（4800×1/3 顶夹——0.9 配置被压）", got[0].NotionalUSD)
	}
	// 案B 下调生效：frac=0.2→usable=960<clip
	keys2 := tier2BtcKeys()
	keys2["earn.tier2_btc_usable_frac"] = "0.2"
	keys2["earn.tier2_btc_clip_usd"] = "2000"
	ctx2, w2, _ := setupBtcW(t, &fakeAPI{btcFund: 0.06, btcTrad: 0.04}, keys2, "tstbtcf2")
	seedBtcSpot(t, ctx2, w2, 48000)
	seedDCDProductBtc(t, ctx2, w2, "BTC-C-F2", "BTC-USDT", "C", "BTC", "USDT",
		85000, 48000, 0.04, 0.001, 0.05)
	tier2StrategyID(t, ctx2, w2)
	var got2 []Tier2Spec
	w2.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		got2 = append(got2, s)
		return 1, nil
	})
	if err := w2.tier2BtcYield(ctx2); err != nil {
		t.Fatal(err)
	}
	if len(got2) != 1 {
		t.Fatalf("opens=%d want 1", len(got2))
	}
	if d := got2[0].NotionalUSD - 960; d > 0.01 || d < -0.01 {
		t.Fatalf("notional=%.4f want ≈960（4800×0.2 下调生效）", got2[0].NotionalUSD)
	}
	// 案C 键缺位=fail-closed（全键必需律同族）
	ctx3, w3, _ := setupBtcW(t, &fakeAPI{btcFund: 0.06, btcTrad: 0.04}, tier2BtcKeys(), "tstbtcf3")
	if _, err := w3.pool.Exec(ctx3,
		`DELETE FROM app_config WHERE key='earn.tier2_btc_usable_frac'`); err != nil {
		t.Fatal(err)
	}
	if err := w3.cfg.Load(ctx3); err != nil {
		t.Fatal(err)
	}
	seedBtcSpot(t, ctx3, w3, 48000)
	seedDCDProductBtc(t, ctx3, w3, "BTC-C-F3", "BTC-USDT", "C", "BTC", "USDT",
		85000, 48000, 0.04, 0.001, 0.05)
	called3 := false
	w3.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		called3 = true
		return 1, nil
	})
	if err := w3.tier2BtcYield(ctx3); err != nil {
		t.Fatal(err)
	}
	if called3 {
		t.Fatal("usable_frac 键缺位不应部署（fail-closed）")
	}
}

// TestTier2BtcOpenFailCooldown 开仓败冷却轮换同 USDT 臂律：venue 恒拒
// 产品冷却窗内滤出让位次优，窗外复位重试（瞬时拒自愈径不误杀）。
func TestTier2BtcOpenFailCooldown(t *testing.T) {
	api := &fakeAPI{btcFund: 0.06, btcTrad: 0.04}
	ctx, w, _ := setupBtcW(t, api, tier2BtcKeys(), "tstbtcco")
	seedBtcSpot(t, ctx, w, 48000)
	// 同 uly 双档（真实 BTC-C 产品形=同 underlying 多 strike/expiry；
	// 败仓不落 exec 行 uly 不占——冷却窗内轮换次优档）。
	seedDCDProductBtc(t, ctx, w, "BTC-C-TOP", "BTC-USDT", "C", "BTC", "USDT",
		85000, 48000, 0.09, 0.001, 0.05)
	seedDCDProductBtc(t, ctx, w, "BTC-C-NXT", "BTC-USDT", "C", "BTC", "USDT",
		90000, 48000, 0.05, 0.001, 0.05)
	tier2StrategyID(t, ctx, w)
	var tried []string
	w.AttachTier2Open(func(ctx context.Context, s Tier2Spec) (int64, error) {
		tried = append(tried, s.ProductID)
		return 0, fmt.Errorf("okx code=52927 quote provider returned no quote")
	})
	throttle := func() { w.lastTier2FailAt = time.Time{} }
	for i := 0; i < 3; i++ {
		throttle()
		if err := w.tier2BtcYield(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// 拍1=TOP 败冷却→拍2=NXT 败冷却→拍3 全员冷却让位零调用
	if got, want := fmt.Sprint(tried), "[BTC-C-TOP BTC-C-NXT]"; got != want {
		t.Fatalf("tried=%s want %s（败冷却轮换+全冷却让位）", got, want)
	}
}
