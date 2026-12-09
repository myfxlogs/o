// driftqty_test.go —— O-70650 delta_drift 腿量口径根修锚（生存级）：
// 真漂移=腿量失衡（venue 现读 vs 台账期望 base 量差分）——价格/基差
// 噪声结构性零入量；判死链=幼仓宽赦→基线播种→band_eff→滞回确认。
// 实证病灶：#293-295 收租仓 <15min 三连处决（imb 41.5bps>band 20bps
// 但两腿开仓价差天生 21bps=出生即死刑）。
package guard

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// mkDriftPos 造 DQT 双腿仓（唯一 inst 域——跨包并发测不撞腿量池键；
// spot buy base 量 spotQty + perp sell 合约张数 perpCt）。
func mkDriftPos(t *testing.T, ctx context.Context, w *Warden, openedAt time.Time,
	spotQty, perpCt float64) int64 {
	t.Helper()
	var stratID, execID, posID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue)
		 VALUES('DQT-USDT-SWAP','guard-test','live',100,'okx') RETURNING id`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		 VALUES($1,'DQT-USDT-SWAP',100,'open') RETURNING id`, stratID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	for i, lg := range []struct {
		inst, side, unit string
		sz, qty          float64
	}{
		{"DQT-USDT", "buy", "base", spotQty, spotQty},
		{"DQT-USDT-SWAP", "sell", "contract", perpCt, 0},
	} {
		if _, err := w.pool.Exec(ctx,
			`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,sz_unit,qty_base)
			VALUES($1,$2,$3,'okx',$4,$5,$6,'filled',$7,NULLIF($8,0))`,
			execID, i+1, fmt.Sprintf("dq-%d-%d", execID, i), lg.side, lg.inst, lg.sz, lg.unit, lg.qty); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
		VALUES($1,$2,'DQT-USDT-SWAP',100,$3) RETURNING id`, execID, stratID, openedAt).Scan(&posID); err != nil {
		t.Fatal(err)
	}
	return posID
}

// attachDriftVenue 挂 DQT 域 venue 读面：ctVal=0.01（100 张合约=1.0 基量
// 与 spotQty=1.0 对齐成均衡仓）；sizer 可编程 avail/posDir。
func attachDriftVenue(t *testing.T, ctx context.Context, w *Warden, s fakeSizer) {
	t.Helper()
	instrCtVal["DQT-USDT-SWAP"] = 0.01
	t.Cleanup(func() { delete(instrCtVal, "DQT-USDT-SWAP") })
	w.AttachCtVal(func(_ context.Context, _, instID string) (float64, bool) {
		if v, ok := instrCtVal[instID]; ok {
			return v, true
		}
		return 0, false
	})
	w.AttachSizer(s)
}

// driftFastConfirm 判死链快进键（滞回确认窗压到 10ms——scanOnce 实间
// 隔>10ms 必然跨窗；宽赦期由 opened_at 直给不压）。
func driftFastConfirm(t *testing.T, ctx context.Context, w *Warden) {
	t.Helper()
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('guard.drift_confirm_s','0.01')
		 ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	reloadCfg(t, ctx, w)
}

// scanGap 两拍间让滞回确认窗真实跨过（10ms 窗+余量）。
// sched-exempt-ok：测试面滞回窗真实时序等待——非产线周期调度。
func scanGap() { time.Sleep(20 * time.Millisecond) } // sched-exempt-ok

// 主锚①：价格/基差噪声零入量——均衡腿量仓价暴走不杀（#293 病灶反演：
// 旧口径 imb=41.5bps>band20 <15min 处决；新口径价动结构性无从入量）。
func TestDriftPriceNoiseNoKill(t *testing.T) {
	ctx, w, fx := setup(t)
	attachDriftVenue(t, ctx, w, fakeSizer{avail: 1.0, posDir: -100}) // spot1.0+perp-1.0基量=均衡
	posID := mkDriftPos(t, ctx, w, time.Now().Add(-time.Hour), 1.0, 100)
	if err := w.scanOnce(ctx); err != nil { // 基线播种拍（宽赦后首拍）
		t.Fatal(err)
	}
	// 价格面暴走：tick 全谱翻倍/腰斩——drift 量口径根本不读价。
	for _, inst := range []string{"DQT-USDT", "DQT-USDT-SWAP"} {
		if _, err := w.pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
			VALUES(now(),'okx',$1,99999)
			ON CONFLICT(venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,last=EXCLUDED.last`, inst); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		if err := w.scanOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(fx.calls) != 0 {
		t.Fatalf("价格噪声入量误杀复发: %+v", fx.calls)
	}
	var seeded *float64
	if err := w.pool.QueryRow(ctx,
		"SELECT drift_open_bps FROM fin_position WHERE id=$1", posID).Scan(&seeded); err != nil || seeded == nil || *seeded > 1 {
		t.Fatalf("均衡仓基线应≈0 落列: %v err=%v", seeded, err)
	}
}

// 主锚②：腿量真损杀——perp 腿 venue 现读归零（清扫/漏单实锤）→
// relLoss 差分 10000bps>band→滞回确认过→delta_drift 处决。
func TestDriftLegLossKills(t *testing.T) {
	ctx, w, fx := setup(t)
	driftFastConfirm(t, ctx, w)
	attachDriftVenue(t, ctx, w, fakeSizer{avail: 1.0, posDir: -100})
	posID := mkDriftPos(t, ctx, w, time.Now().Add(-time.Hour), 1.0, 100)
	if err := w.scanOnce(ctx); err != nil { // 播种：venue 均衡 diff=0
		t.Fatal(err)
	}
	// 腿损：perp venue 仓归零（簿记仍 -1.0 基量期望）。venue TTL 缓存
	// 跨拍须清（30s TTL——测试面直清同 scanSeq 重建先例）。
	w.drift.venue = nil
	w.AttachSizer(fakeSizer{avail: 1.0, posDir: 0})
	if err := w.scanOnce(ctx); err != nil { // breach 首见
		t.Fatal(err)
	}
	scanGap()
	if err := w.scanOnce(ctx); err != nil { // 确认窗跨过=不可逆证据
		t.Fatal(err)
	}
	_, state, trig := posClosed(t, ctx, w, posID)
	if state != "closed" || trig != "delta_drift" {
		t.Fatalf("腿量真损应 closed/delta_drift，got %s/%s calls=%d", state, trig, len(fx.calls))
	}
}

// 主锚③：幼仓宽赦——opened<30min 腿损也不杀且基线不播种
// （开仓瞬时量不对称不入基线——#293 15min 处决案结构性免疫）。
func TestDriftYoungGraceNoKill(t *testing.T) {
	ctx, w, fx := setup(t)
	attachDriftVenue(t, ctx, w, fakeSizer{avail: 1.0, posDir: 0}) // venue 即示腿损
	posID := mkDriftPos(t, ctx, w, time.Now(), 1.0, 100)
	for i := 0; i < 3; i++ {
		if err := w.scanOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(fx.calls) != 0 {
		t.Fatalf("幼仓宽赦期腿损不应杀: %+v", fx.calls)
	}
	var seeded *float64
	if err := w.pool.QueryRow(ctx,
		"SELECT drift_open_bps FROM fin_position WHERE id=$1", posID).Scan(&seeded); err != nil || seeded != nil {
		t.Fatalf("宽赦期基线应 NULL 不播种: %v err=%v", seeded, err)
	}
}

// 主锚④：滞回确认——单拍 breach 回带内=证据链断不杀（venue 读抖/
// 外部瞬时态不杀——79253 误杀止血同哲学：guard 杀仓须不可逆证据）。
func TestDriftHysteresisNoKill(t *testing.T) {
	ctx, w, _ := setup(t)
	driftFastConfirm(t, ctx, w)
	attachDriftVenue(t, ctx, w, fakeSizer{avail: 1.0, posDir: -100})
	posID := mkDriftPos(t, ctx, w, time.Now().Add(-time.Hour), 1.0, 100)
	if err := w.scanOnce(ctx); err != nil { // 播种
		t.Fatal(err)
	}
	w.drift.venue = nil
	w.AttachSizer(fakeSizer{avail: 1.0, posDir: 0}) // 腿损 breach
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	scanGap()
	w.drift.venue = nil
	w.AttachSizer(fakeSizer{avail: 1.0, posDir: -100}) // 恢复——回带内清 breach
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	// 再损：breach 计时重启——确认窗须重新跨过（本拍不杀=滞回复位
	// 实证；跨窗后照杀=持续失衡仍是真漂移非误伤）。
	w.drift.venue = nil
	w.AttachSizer(fakeSizer{avail: 1.0, posDir: 0})
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	_, state, _ := posClosed(t, ctx, w, posID)
	if state == "closed" {
		t.Fatal("恢复后再 breach 单拍即杀——滞回确认窗被重启语义架空")
	}
	scanGap()
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	_, state, trig := posClosed(t, ctx, w, posID)
	if state != "closed" || trig != "delta_drift" {
		t.Fatalf("持续再失衡跨确认窗应照杀: %s/%s", state, trig)
	}
}

// 主锚⑤：band_eff 罩持续残差——venue 恒示 perp 只到 95%（粒度/费扣
// 持续残差）→基线=500bps→band_eff=1000bps 稳定不杀；残差恶化到 50%
// （diff 5000>1000）才走判死链。
func TestDriftBaselineBandCoversResidual(t *testing.T) {
	ctx, w, fx := setup(t)
	driftFastConfirm(t, ctx, w)
	attachDriftVenue(t, ctx, w, fakeSizer{avail: 1.0, posDir: -95}) // perp -0.95 基量
	posID := mkDriftPos(t, ctx, w, time.Now().Add(-time.Hour), 1.0, 100)
	for i := 0; i < 3; i++ { // 播种+稳定拍——diff 恒 500bps 入基线
		if err := w.scanOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(fx.calls) != 0 {
		t.Fatalf("持续残差被 band_eff 误杀: %+v", fx.calls)
	}
	var seeded *float64
	if err := w.pool.QueryRow(ctx,
		"SELECT drift_open_bps FROM fin_position WHERE id=$1", posID).Scan(&seeded); err != nil || seeded == nil || *seeded < 400 || *seeded > 600 {
		t.Fatalf("残差基线应≈500bps 落列: %v err=%v", seeded, err)
	}
	// 残差恶化：perp 只剩 50%——diff=5000bps>band_eff 1000→判死链。
	w.drift.venue = nil
	w.AttachSizer(fakeSizer{avail: 1.0, posDir: -50})
	for i := 0; i < 3; i++ {
		if err := w.scanOnce(ctx); err != nil {
			t.Fatal(err)
		}
		scanGap()
	}
	_, state, trig := posClosed(t, ctx, w, posID)
	if state != "closed" || trig != "delta_drift" {
		t.Fatalf("残差恶化超 band_eff 应杀: %s/%s", state, trig)
	}
}

// 主锚⑥：venue 读面缺席/读败=不可判跳判不杀（fail-closed 同旧径——
// facts_missing 计数面，禁估不杀）。
func TestDriftVenueReadFailSkip(t *testing.T) {
	ctx, w, _ := setup(t)
	attachDriftVenue(t, ctx, w, fakeSizer{avail: 1.0, posDir: -100})
	posID := mkDriftPos(t, ctx, w, time.Now().Add(-time.Hour), 1.0, 100)
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	w.drift.venue = nil
	w.AttachSizer(fakeSizer{errOn: "DQT"}) // venue 读败
	for i := 0; i < 2; i++ {
		if err := w.scanOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	_, state, _ := posClosed(t, ctx, w, posID)
	if state == "closed" {
		t.Fatal("venue 读败面被误杀——不可判应跳判")
	}
}

// 主锚⑦：现货 sell 腿=venue 无对应面（现货不可做空）→键入弃判集
// 整键跳判不估——under-count→假 relLoss 误杀同池仓的防再发面。
func TestDriftSpotSellBadKey(t *testing.T) {
	ctx, w, _ := setup(t)
	attachDriftVenue(t, ctx, w, fakeSizer{avail: 1.0, posDir: -100})
	// 手工造现货 sell 腿形（mkDriftPos 固定 buy——直改 leg 行）。
	posID := mkDriftPos(t, ctx, w, time.Now().Add(-time.Hour), 1.0, 100)
	if _, err := w.pool.Exec(ctx,
		`UPDATE fin_order_leg SET side='sell' WHERE inst_id='DQT-USDT'`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := w.scanOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	_, state, _ := posClosed(t, ctx, w, posID)
	if state == "closed" {
		t.Fatal("现货空腿键弃判失效被误杀")
	}
}

// driftCfg 键值直写+热载（driftFastConfirm 同款——app_config 播种）。
func driftCfg(t *testing.T, ctx context.Context, w *Warden, key, val string) {
	t.Helper()
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES($1,$2)
		 ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`, key, val); err != nil {
		t.Fatal(err)
	}
	reloadCfg(t, ctx, w)
}

// O-82061 主锚⑧：灾难性腿损绝对闸——宽赦后首拍 diff=10000bps（perp
// 腿 venue 全损实锤）绝不播种为基线：播种前绝对闸直通滞回确认链，
// 第二拍必杀且 drift_open_bps 永 NULL（复审#82804 驳回案反演——
// 旧码 seeded=10000→band_eff=20000→永不触发）。
func TestDriftCatastrophicNeverSeeded(t *testing.T) {
	ctx, w, fx := setup(t)
	driftFastConfirm(t, ctx, w)
	attachDriftVenue(t, ctx, w, fakeSizer{avail: 1.0, posDir: 0}) // 腿损态——宽赦后首拍即灾难
	posID := mkDriftPos(t, ctx, w, time.Now().Add(-31*time.Minute), 1.0, 100)
	if err := w.scanOnce(ctx); err != nil { // 灾难首拍——绝对闸 breach 起计
		t.Fatal(err)
	}
	scanGap()
	if err := w.scanOnce(ctx); err != nil { // 确认窗跨过=不可逆腿量证据
		t.Fatal(err)
	}
	_, state, trig := posClosed(t, ctx, w, posID)
	if state != "closed" || trig != "delta_drift" {
		t.Fatalf("灾难腿损第二拍应 closed/delta_drift，got %s/%s calls=%d", state, trig, len(fx.calls))
	}
	var seeded *float64
	if err := w.pool.QueryRow(ctx,
		"SELECT drift_open_bps FROM fin_position WHERE id=$1", posID).Scan(&seeded); err != nil || seeded != nil {
		t.Fatalf("灾难值绝不入基线（drift_open_bps 应 NULL）: %v err=%v", seeded, err)
	}
}

// O-82061 主锚⑨：污染基线绝对兜底——drift_open_bps 被人为写成
// 10000（O-70650 部署窗存量污染形）时 band_eff 受 mult×seed_max
// 上限钳制，持续 diff=3000bps 超钳后带宽照杀——播种值不再能把
// band_eff 撑成永不触发。
func TestDriftPollutedBaselineAbsoluteFloor(t *testing.T) {
	ctx, w, fx := setup(t)
	driftFastConfirm(t, ctx, w)
	attachDriftVenue(t, ctx, w, fakeSizer{avail: 1.0, posDir: -70}) // perp 腿损 30%→diff=3000bps
	posID := mkDriftPos(t, ctx, w, time.Now().Add(-time.Hour), 1.0, 100)
	if _, err := w.pool.Exec(ctx,
		"UPDATE fin_position SET drift_open_bps=10000 WHERE id=$1", posID); err != nil {
		t.Fatal(err)
	}
	if err := w.scanOnce(ctx); err != nil { // breach 首见（band_eff 钳后=2000）
		t.Fatal(err)
	}
	scanGap()
	if err := w.scanOnce(ctx); err != nil { // 确认窗跨过
		t.Fatal(err)
	}
	_, state, trig := posClosed(t, ctx, w, posID)
	if state != "closed" || trig != "delta_drift" {
		t.Fatalf("污染基线下持续超带应杀: %s/%s calls=%d", state, trig, len(fx.calls))
	}
}

// O-82061 主锚⑩：灾难阈边界——seed_max 配置上调使 band_eff 合法
// 达 9000bps：diff=8950（阈下）带内不杀；diff=9000 等值绝对闸优先
// 于 band_eff 内判（等值本属带内）照杀——闸不被任何 band 覆盖。
func TestDriftCatastrophicBoundary(t *testing.T) {
	ctx, w, fx := setup(t)
	driftFastConfirm(t, ctx, w)
	driftCfg(t, ctx, w, "guard.drift_seed_max_bps", "5000")
	attachDriftVenue(t, ctx, w, fakeSizer{avail: 1.0, posDir: -55}) // rl=0.45→diff=4500 播种
	posID := mkDriftPos(t, ctx, w, time.Now().Add(-time.Hour), 1.0, 100)
	if err := w.scanOnce(ctx); err != nil { // 播种拍 seed=4500→band_eff=9000
		t.Fatal(err)
	}
	var seeded *float64
	if err := w.pool.QueryRow(ctx,
		"SELECT drift_open_bps FROM fin_position WHERE id=$1", posID).Scan(&seeded); err != nil || seeded == nil || *seeded < 4400 || *seeded > 4600 {
		t.Fatalf("残差基线应≈4500bps 落列: %v err=%v", seeded, err)
	}
	// 阈下：perp venue -0.105→rl=0.895→diff=8950<9000 且 ≤band_eff=9000 带内。
	w.drift.venue = nil
	w.AttachSizer(fakeSizer{avail: 1.0, posDir: -10.5})
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if _, state, _ := posClosed(t, ctx, w, posID); state == "closed" {
		t.Fatal("diff=8950 阈下带内被误杀")
	}
	// 阈等值：perp venue -0.10→rl=0.90→diff=9000=cat 阈=band_eff——
	// 绝对闸优先：等值属带内亦照杀（闸不被 band_eff 覆盖实证）。
	w.drift.venue = nil
	w.AttachSizer(fakeSizer{avail: 1.0, posDir: -10})
	if err := w.scanOnce(ctx); err != nil { // cat breach 起计
		t.Fatal(err)
	}
	scanGap()
	if err := w.scanOnce(ctx); err != nil { // 确认窗跨过
		t.Fatal(err)
	}
	_, state, trig := posClosed(t, ctx, w, posID)
	if state != "closed" || trig != "delta_drift" {
		t.Fatalf("diff=9000 达灾难阈应杀（绝对闸优先于带内判）: %s/%s calls=%d", state, trig, len(fx.calls))
	}
}

// O-82061 主锚⑪：接近全损同闸——perp 腿 venue 仅余 5%（rl=0.95→
// diff=9500bps）宽赦后首拍即灾难域，第二拍必杀。
func TestDriftNearTotalLossKills(t *testing.T) {
	ctx, w, fx := setup(t)
	driftFastConfirm(t, ctx, w)
	attachDriftVenue(t, ctx, w, fakeSizer{avail: 1.0, posDir: -5}) // perp 腿余 5%
	posID := mkDriftPos(t, ctx, w, time.Now().Add(-31*time.Minute), 1.0, 100)
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	scanGap()
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	_, state, trig := posClosed(t, ctx, w, posID)
	if state != "closed" || trig != "delta_drift" {
		t.Fatalf("接近全损腿损应杀: %s/%s calls=%d", state, trig, len(fx.calls))
	}
}
