package guard

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"o/internal/platform/config"
	"o/internal/platform/notify"
	"o/internal/platform/testutil"
	"o/internal/risk"
	"o/internal/store/pgstore"
)

func setup(t *testing.T) (context.Context, *Warden, *fakeExec) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	// 测试面隔离：只清本包自有面（fin_position 系 fixture 行按 guard-test 策略打标
	// 级联清——lifecycle/execution 等包并发共用库，无差别清=撞他包在途行；
	// simdrill% 同清——演习隔离锚测 fixture 打标域）。
	for _, stmt := range []string{
		`DELETE FROM fin_guard_close WHERE position_id IN
		   (SELECT id FROM fin_position WHERE strategy_ref IN
		     (SELECT id FROM fin_strategy WHERE (template_ref='guard-test' OR template_ref LIKE 'simdrill%' OR criteria->>'fixture'='guard')))`,
		`DELETE FROM fin_position WHERE strategy_ref IN
		   (SELECT id FROM fin_strategy WHERE (template_ref='guard-test' OR template_ref LIKE 'simdrill%' OR criteria->>'fixture'='guard'))`,
		`DELETE FROM fin_order_leg WHERE execution_id IN
		   (SELECT id FROM fin_execution WHERE strategy_ref IN
		     (SELECT id FROM fin_strategy WHERE (template_ref='guard-test' OR template_ref LIKE 'simdrill%' OR criteria->>'fixture'='guard')))`,
		`DELETE FROM fin_execution WHERE strategy_ref IN
		   (SELECT id FROM fin_strategy WHERE (template_ref='guard-test' OR template_ref LIKE 'simdrill%' OR criteria->>'fixture'='guard'))`,
		"DELETE FROM fin_strategy WHERE (template_ref='guard-test' OR template_ref LIKE 'simdrill%' OR criteria->>'fixture'='guard')",
		// T-0355：迁移种子 dcd_baseline 入 exposure_cap 闸后须配价——本包
		// 测面不涉产品仓，清场免无价 fail-closed 干扰闸语义断言。
		`DELETE FROM fin_risk_decision WHERE intent->>'op'='dcd_baseline'`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range map[string]string{
		"guard.flip_bps": "5", "guard.max_hold_hours": "72",
		"guard.retry_max_attempts": "3", "guard.retry_backoff_seconds": "0",
		"exec.hedge_band_bps": "20",
		"risk.kill_switch":    "false", "risk.max_notional_usd": "500",
		"risk.max_venue_pct": "0.35", "risk.max_exposure_usd": "1000",
		"risk.token_ttl_seconds": "30",
		"risk.max_dd_30d":        "0.03", "risk.dd_window_days": "30",
		"risk.dd_bar_seconds":       "300",
		"guard.dir_loss_budget_pct": "0.10"} { // 方向族亏损预算比（fin_0167 播种镜像——测面无迁移跑仍见键）
		if _, err := pool.Exec(ctx,
			"INSERT INTO app_config(key,value) VALUES($1,to_jsonb($2::text)) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value", k, v); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	instrCtVal["BTC-USDT-SWAP"] = 1 // 面值假件全局表复位（跨测渗漏实证——
	// 前测 seedInstr 改值后豁免测被假失衡误杀）
	fx := &fakeExec{}
	w := NewWarden(pool, cfg, risk.NewGate(pool, cfg).WithEquity(func(ctx context.Context, v string) (float64, error) { return 1000, nil }), fx)
	w.AttachSizer(fakeSizer{}) // T-0046 ②：现读面必接（缺=平仓 fail-closed）——默认直通量
	return ctx, w, fx
}

// fakeSizer 平仓量现读假件（默认直通：avail 巨量+无网格；可编程 avail/lot/err）。
type fakeSizer struct {
	avail    float64
	contract float64 // 合约实读（缺省随 avail）
	lot      float64
	errOn    string // instID 后缀命中=读败
}

func (f fakeSizer) SpotAvailBal(ctx context.Context, instID string) (float64, error) {
	if f.errOn != "" && strings.HasSuffix(instID, f.errOn) {
		return 0, errors.New("venue read down")
	}
	if f.avail > 0 {
		return f.avail, nil
	}
	return 1e9, nil
}

func (f fakeSizer) ContractPos(ctx context.Context, instID string) (float64, error) {
	if f.contract > 0 {
		return f.contract, nil
	}
	return f.SpotAvailBal(ctx, instID)
}

func (f fakeSizer) LotSz(ctx context.Context, instID string) (float64, error) {
	return f.lot, nil
}

// fakeExec 执行缝假件——录调用、可编程序失败（execID 定值 999 供衍生仓关闭断言；
// failFirstN=首 N 次瞬时败——dd 续平循环锚用）。
type fakeExec struct {
	calls      []CloseSpec
	fail       error
	failFirstN int
}

const fakeCloseExecID int64 = 999

func (f *fakeExec) ExecuteClose(_ context.Context, spec CloseSpec) (int64, error) {
	f.calls = append(f.calls, spec)
	if f.failFirstN > 0 && len(f.calls) <= f.failFirstN {
		return 0, errors.New("transient venue fail")
	}
	return fakeCloseExecID, f.fail
}

// mkPosition 造一仓双腿 fixture（spot 买+perp 卖=正 funding 收方；名义可调），
// 返 position id。
func mkPosition(t *testing.T, ctx context.Context, w *Warden, stratState string,
	perpSz float64, openedAt time.Time) int64 {
	t.Helper()
	var stratID, execID, posID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue,direction,criteria)
		VALUES('BTC-USDT-SWAP','funding-hedge',$1,100,'okx','short_perp_long_spot','{"fixture":"guard"}'::jsonb) RETURNING id`,
		stratState).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state) VALUES($1,'BTC-USDT-SWAP',100,'open') RETURNING id`,
		stratID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	for i, lg := range []struct {
		inst, side, unit string
		sz, qty          float64
	}{
		{"BTC-USDT", "buy", "base", 1, 1}, {"BTC-USDT-SWAP", "sell", "contract", perpSz, 0}} {
		if _, err := w.pool.Exec(ctx,
			`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,sz_unit,qty_base)
			VALUES($1,$2,$3,'okx',$4,$5,$6,'filled',$7,NULLIF($8,0))`,
			execID, i+1, fmt.Sprintf("cl-%d-%s", execID, lg.inst), lg.side, lg.inst, lg.sz, lg.unit, lg.qty); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
		VALUES($1,$2,'BTC-USDT-SWAP',100,$3) RETURNING id`, execID, stratID, openedAt).Scan(&posID); err != nil {
		t.Fatal(err)
	}
	return posID
}

func seedFacts(t *testing.T, ctx context.Context, w *Warden, rate float64) {
	t.Helper()
	for _, f := range []struct{ inst, last string }{
		{"BTC-USDT", "100"}, {"BTC-USDT-SWAP", "100"}} {
		if _, err := w.pool.Exec(ctx,
			`INSERT INTO md_ticks(ts,venue,inst_id,last) VALUES(now(),'okx',$1,$2)`, f.inst, f.last); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO md_funding(ts,venue,inst_id,funding_rate) VALUES(now(),'okx','BTC-USDT-SWAP',$1)`, rate); err != nil {
		t.Fatal(err)
	}
	// 乐器面值现读件（T-0046 ①：SWAP 名义=sz×ctVal×px——perp 腿分派依赖；
	// T-0048 后 facts 表废，注入假件同产线语义）。
	w.AttachCtVal(func(ctx context.Context, venue, instID string) (float64, bool) {
		if v, ok := instrCtVal[instID]; ok {
			return v, true
		}
		return 0, false
	})
}

// instrCtVal 面值假件表（测试可写——面值注入件测试源）。
var instrCtVal = map[string]float64{"BTC-USDT-SWAP": 1}

func seedInstr(t *testing.T, ctx context.Context, w *Warden, ctVal float64) {
	t.Helper()
	instrCtVal["BTC-USDT-SWAP"] = ctVal
}

func posClosed(t *testing.T, ctx context.Context, w *Warden, posID int64) (bool, string, string) {
	t.Helper()
	var closedAt *time.Time
	var state, trig *string
	if err := w.pool.QueryRow(ctx,
		`SELECT p.closed_at, g.state::text, g.trigger_kind::text
		 FROM fin_position p LEFT JOIN fin_guard_close g ON g.position_id=p.id
		 WHERE p.id=$1`, posID).Scan(&closedAt, &state, &trig); err != nil {
		t.Fatal(err)
	}
	if state == nil {
		return false, "open", "" // 无 guard 行=在仓未触发
	}
	return closedAt != nil, *state, *trig
}

func reloadCfg(t *testing.T, ctx context.Context, w *Warden) {
	t.Helper()
	if err := w.cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
}

// 锚①：funding 翻面——rate=−10bps 与 sell 腿（收方 +1）异号且 |10bps|>flip_bps(5)。
func TestFundingFlipTrigger(t *testing.T) {
	ctx, w, fx := setup(t)
	seedFacts(t, ctx, w, -0.001)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now())
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 1 {
		t.Fatalf("期望一次平仓执行，got %d", len(fx.calls))
	}
	// 反向腿锚：spot buy→sell、perp sell→buy，inst/sz 沿原仓。
	if fx.calls[0].Legs[0].Side != "sell" || fx.calls[0].Legs[1].Side != "buy" ||
		fx.calls[0].Legs[0].InstID != "BTC-USDT" || fx.calls[0].Legs[1].InstID != "BTC-USDT-SWAP" {
		t.Fatalf("双腿反向规格不符: %+v", fx.calls[0].Legs)
	}
	closed, state, trig := posClosed(t, ctx, w, posID)
	if !closed || state != "closed" || trig != "funding_flip" {
		t.Fatalf("仓应 closed/funding_flip，got closed=%v state=%q trig=%q", closed, state, trig)
	}
	var kind, decision string
	if err := w.pool.QueryRow(ctx,
		"SELECT kind::text,decision::text FROM fin_risk_decision ORDER BY id DESC LIMIT 1").Scan(&kind, &decision); err != nil {
		t.Fatal(err)
	}
	if kind != "close" || decision != "allow" {
		t.Fatalf("决策行应 close/allow，got %s/%s", kind, decision)
	}
}

// O-79253 域裁定锚：dir 方向族即使 latest funding 已翻面，guard 也不得以
// funding_flip 秒平——资金费是方向仓成本/记账分量，出场归 dirTrig/经济判据。
func TestFundingFlipDirectionDomainSkipped(t *testing.T) {
	ctx, w, _ := setup(t)
	seedFacts(t, ctx, w, -0.001)
	ls := legSet{single: true, a: leg{inst: "BTC-USDT-SWAP", side: "sell", venue: "okx"}}
	trig := w.evaluate(ctx, posRow{id: 999001, inst: "BTC-USDT-SWAP", opened: time.Now(), stratTmpl: "dir_perp_mom"}, ls)
	if trig.kind == "funding_flip" || trig.kind == "funding_flip_preempt" {
		t.Fatalf("dir 域外竟触发 funding 硬平: %+v", trig)
	}
	carry := w.evaluate(ctx, posRow{id: 999002, inst: "BTC-USDT-SWAP", opened: time.Now(), stratTmpl: "funding-hedge"},
		legSet{a: leg{inst: "BTC-USDT", side: "buy", venue: "okx"}, b: leg{inst: "BTC-USDT-SWAP", side: "sell", venue: "okx"}})
	if carry.kind != "funding_flip" {
		t.Fatalf("funding-hedge 收租命题族应仍触发 funding_flip: %+v", carry)
	}
}

// 锚②：delta 漂移——腿名义 100 vs 200（中差 6667bps>band 20bps），funding 正常不触发翻面。
func TestDeltaDriftTrigger(t *testing.T) {
	ctx, w, fx := setup(t)
	seedFacts(t, ctx, w, 0.0001)
	posID := mkPosition(t, ctx, w, "live", 2, time.Now())
	// 基线预播域内（升件#14117 播种态豁免修——NULL 基线首拍一律播种
	// 不杀;桩预播 0 表征「开仓近衡、基线已立」正形,漂移/abs-cap 照验）。
	if _, err := w.pool.Exec(ctx,
		"UPDATE fin_position SET open_imbalance_bps=0 WHERE id=$1", posID); err != nil {
		t.Fatal(err)
	}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	_, state, trig := posClosed(t, ctx, w, posID)
	if state != "closed" || trig != "delta_drift" {
		t.Fatalf("仓应 closed/delta_drift，got state=%q trig=%q calls=%d", state, trig, len(fx.calls))
	}
}

// 锚③：持仓超龄——100h>max_hold(72h)，facts 正常不先触发。
func TestMaxHoldTrigger(t *testing.T) {
	ctx, w, _ := setup(t)
	seedFacts(t, ctx, w, 0.0001)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now().Add(-100*time.Hour))
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	_, state, trig := posClosed(t, ctx, w, posID)
	if state != "closed" || trig != "max_hold" {
		t.Fatalf("仓应 closed/max_hold，got state=%q trig=%q", state, trig)
	}
}

// 锚④：策略降级联动——degraded 必平（facts 全正常也平）。
func TestStrategyDegradedTrigger(t *testing.T) {
	ctx, w, _ := setup(t)
	seedFacts(t, ctx, w, 0.0001)
	posID := mkPosition(t, ctx, w, "degraded", 1, time.Now())
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	_, state, trig := posClosed(t, ctx, w, posID)
	if state != "closed" || trig != "strategy_degraded" {
		t.Fatalf("仓应 closed/strategy_degraded，got state=%q trig=%q", state, trig)
	}
}

// 锚⑤：kill_switch=true 下 close 仍放行（E2E 过仓巡径）；失败→close_failed→节拍重试→closed。
func TestCloseRetryAfterFailure(t *testing.T) {
	ctx, w, fx := setup(t)
	seedFacts(t, ctx, w, -0.001)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now())
	if _, err := w.pool.Exec(ctx, `UPDATE app_config SET value='"true"' WHERE key='risk.kill_switch'`); err != nil {
		t.Fatal(err)
	}
	reloadCfg(t, ctx, w)
	fx.fail = errors.New("venue 歧义")
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	closed, state, _ := posClosed(t, ctx, w, posID)
	if closed || state != "close_failed" {
		t.Fatalf("执行败应 close_failed，got closed=%v state=%q", closed, state)
	}
	var attempts int
	if err := w.pool.QueryRow(ctx,
		"SELECT attempts FROM fin_guard_close WHERE position_id=$1", posID).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if attempts != 1 {
		t.Fatalf("attempts=1 期望，got %d", attempts)
	}
	fx.fail = nil
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	closed, state, trig := posClosed(t, ctx, w, posID)
	if !closed || state != "closed" || trig != "funding_flip" {
		t.Fatalf("重试应 closed，got closed=%v state=%q trig=%q", closed, state, trig)
	}
	if len(fx.calls) != 2 {
		t.Fatalf("两次执行调用期望，got %d", len(fx.calls))
	}
}

// 锚⑥：重试耗尽——attempts 达 guard.retry_max_attempts 后不再扫（升级不沉默）。
func TestCloseGiveUp(t *testing.T) {
	ctx, w, fx := setup(t)
	seedFacts(t, ctx, w, -0.001)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now())
	fx.fail = errors.New("venue 持续败")
	for i := 0; i < 3; i++ {
		if err := w.scanOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(fx.calls) != 3 {
		t.Fatalf("三次重试期望，got %d", len(fx.calls))
	}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 3 {
		t.Fatalf("耗尽后应停扫，got %d 次调用", len(fx.calls))
	}
	_, state, _ := posClosed(t, ctx, w, posID)
	if state != "close_failed" {
		t.Fatalf("耗尽仓应停留 close_failed 待人工，got %q", state)
	}
	if n := w.rej.Snapshot()["guard/close_gave_up"]; n != 1 {
		t.Fatalf("close_gave_up 计数=1 期望，got %d", n)
	}
}

// 锚⑦：判据键缺=fail-closed 跳过该触发面（仓不误平、循环不炸）。
func TestMissingKeyFailClosed(t *testing.T) {
	ctx, w, fx := setup(t)
	seedFacts(t, ctx, w, -0.001) // 翻面条件成立
	posID := mkPosition(t, ctx, w, "live", 1, time.Now())
	if _, err := w.pool.Exec(ctx, `DELETE FROM app_config WHERE key='guard.flip_bps'`); err != nil {
		t.Fatal(err)
	}
	reloadCfg(t, ctx, w)
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 0 {
		t.Fatalf("flip_bps 缺键应跳过触发不误平，got %+v", fx.calls)
	}
	closed, _, _ := posClosed(t, ctx, w, posID)
	if closed {
		t.Fatal("仓应仍在")
	}
	// 节拍键缺=整轮 fail-closed 报错不炸。
	if _, err := w.pool.Exec(ctx, `DELETE FROM app_config WHERE key='guard.retry_backoff_seconds'`); err != nil {
		t.Fatal(err)
	}
	reloadCfg(t, ctx, w)
	if err := w.scanOnce(ctx); err == nil {
		t.Fatal("retry 键缺应整轮报错 fail-closed")
	}
}

// T-0046 ①锚：SWAP 名义=sz×ctVal×px（0.03 张 ctVal=0.01 → ~$24 级非 $2421）；
// 两腿均衡名义（$25 vs $25）漂移 < band 不误触发。
func TestNotionalCtValDispatch(t *testing.T) {
	ctx, w, _ := setup(t)
	seedFacts(t, ctx, w, 0.0001) // tick=100
	seedInstr(t, ctx, w, 0.01)   // ctVal=0.01 BTC/张
	n, ok := w.notionalNow(ctx, leg{inst: "BTC-USDT-SWAP", venue: "okx", sz: 0.03, szUnit: "contract"})
	if !ok || n != 0.03*0.01*100 {
		t.Fatalf("SWAP 名义 sz×ctVal×px: got %v ok=%v want %v", n, ok, 0.03*0.01*100)
	}
	ns, ok := w.notionalNow(ctx, leg{inst: "BTC-USDT", venue: "okx", sz: 0.25, szUnit: "base"})
	if !ok || ns != 25 {
		t.Fatalf("SPOT base 名义 sz×px: got %v ok=%v want 25", ns, ok)
	}
	// T-0522 锚：datedFUT contract 腿 qty_base=实填张数（T-0483 钦定）——
	// 名义=张数×ctVal×px 非张数×px（修前按币量直乘 px=虚胖 1/ctVal 倍,
	// delta_drift 绝对兜底秒杀全谱 basis 仓——simdrill 截获产线病灶重放）。
	instrCtVal["BTC-USDT-260328"] = 0.001
	if _, err := w.pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
		VALUES(now(),'okx','BTC-USDT-260328',100)`); err != nil {
		t.Fatal(err)
	}
	nf, ok := w.notionalNow(ctx, leg{inst: "BTC-USDT-260328", venue: "okx",
		sz: 3.865, szUnit: "contract", qtyBase: 3.865})
	if !ok || nf < 0.3865-1e-9 || nf > 0.3865+1e-9 {
		t.Fatalf("datedFUT 名义 张数×ctVal×px: got %v ok=%v want ~0.3865", nf, ok)
	}
	// T-0107 锚：实填币量径（qty_base 优先——accFillSz 唯一真源；tick=100）。
	nq, ok := w.notionalNow(ctx, leg{inst: "BTC-USDT", venue: "okx", sz: 24.13, szUnit: "quote", qtyBase: 0.0003})
	if !ok || nq < 0.03-0.001 || nq > 0.03+0.001 {
		t.Fatalf("quote 腿实填币量×px: got %v ok=%v want ~0.03", nq, ok)
	}
	// T-0107 锚：quote 缺 base 量/量纲未消歧=fail-closed 不误读（病灶径）。
	if n, ok := w.notionalNow(ctx, leg{inst: "BTC-USDT", venue: "okx", sz: 24.13, szUnit: "quote"}); ok || n != 0 {
		t.Fatalf("quote 缺 qty_base 应 false: %v %v", n, ok)
	}
	if n, ok := w.notionalNow(ctx, leg{inst: "BTC-USDT", venue: "okx", sz: 24.13}); ok || n != 0 {
		t.Fatalf("量纲未消歧应 false: %v %v", n, ok)
	}
	// 均衡仓（spot 0.25 BTC=$25 vs perp 25 张×0.01×100=$25）——漂移 0 不触发。
	instrCtVal["BTC-USDT-SWAP"] = 1 // 面值假件全局表复位（跨测渗漏实证——
	// 前测 seedInstr 改值后豁免测被假失衡误杀）
	fx := &fakeExec{}
	w2 := NewWarden(w.pool, w.cfg, w.gate, fx)
	w2.AttachSizer(fakeSizer{})
	var stratID, execID, posID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue) VALUES('BTC-USDT-SWAP','guard-test','live',25,'okx') RETURNING id`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state) VALUES($1,'BTC-USDT-SWAP',25,'open') RETURNING id`, stratID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	for i, lg := range []struct {
		inst, side, unit string
		sz, qty          float64
	}{{"BTC-USDT", "buy", "base", 0.25, 0.25}, {"BTC-USDT-SWAP", "sell", "contract", 25, 0}} {
		if _, err := w.pool.Exec(ctx,
			`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,sz_unit,qty_base)
			VALUES($1,$2,$3,'okx',$4,$5,$6,'filled',$7,NULLIF($8,0))`, execID, i+1, fmt.Sprintf("cl-x-%d", i), lg.side, lg.inst, lg.sz, lg.unit, lg.qty); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
		VALUES($1,$2,'BTC-USDT-SWAP',25,now()) RETURNING id`, execID, stratID).Scan(&posID); err != nil {
		t.Fatal(err)
	}
	if err := w2.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 0 {
		t.Fatalf("均衡仓误触发平仓（量纲病灶体征）: %+v", fx.calls)
	}
	// ctVal 读不到=fail-closed 不误判（facts_missing 计数不触发）。
	w.AttachCtVal(nil)
	if n, ok := w.notionalNow(ctx, leg{inst: "BTC-USDT-SWAP", venue: "okx", sz: 1, szUnit: "contract"}); ok || n != 0 {
		t.Fatal("ctVal 缺行应 false")
	}
}

// T-0046 ②锚：平仓量 venue 实读对齐——avail<腿记录取 avail 落网格；读败=fail-closed。
func TestSizedCloseLegs(t *testing.T) {
	ctx, w, _ := setup(t)
	cls := [2]CloseLeg{ // SzKnown=腿账已定量字面量（T-0419 位——false=venue 备源径）
		{Venue: "okx", InstID: "BTC-USDT", Side: "sell", Sz: 0.00030897, SzKnown: true},
		{Venue: "okx", InstID: "BTC-USDT-SWAP", Side: "buy", Sz: 3, SzKnown: true}}
	// avail=0.00030866（taker 费内扣实持）、lot=0.0000001——0.00030897→0.0003086。
	w.AttachSizer(fakeSizer{avail: 0.00030866, contract: 1e9, lot: 0.0000001})
	got, settled, ok := w.sizedCloseLegs(ctx, cls)
	if !ok || len(settled) != 0 || math.Abs(got[0].Sz-0.0003086) > 1e-12 {
		t.Fatalf("spot 平仓量应对齐 avail 网格: ok=%v sz=%.8f settled=%v", ok, got[0].Sz, settled)
	}
	if got[1].Sz != 3 { // perp avail 直通（同 sizer avail>3）
		t.Fatalf("perp 平仓量应沿实读: %v", got[1].Sz)
	}
	w.AttachSizer(fakeSizer{errOn: "-USDT"})
	if _, _, ok := w.sizedCloseLegs(ctx, cls); ok {
		t.Fatal("venue 读败应 fail-closed 拒平")
	}
	// 工单#21745：对齐零=externally_settled 出列非整单拒——avail≈0 双腿皆
	// 外结→ok=true+双槽清空（调用侧全外结径直迁 closed）；读败仍拒。
	w.AttachSizer(fakeSizer{avail: 0.000000001, contract: 0.000000001, lot: 0.0000001})
	got, settled, ok = w.sizedCloseLegs(ctx, cls)
	if !ok || len(settled) != 2 || got[0].InstID != "" || got[1].InstID != "" {
		t.Fatalf("对齐零腿应出列为空槽: ok=%v settled=%d cls=%+v", ok, len(settled), got)
	}
}

// 工单#21745 锚：spot 腿 venue 实读≈0（residual_clear 外扫后）=externally_settled
// ——不构零量平腿不发残量单；幸存 SWAP 腿前置归并走 ExecuteDir 单腿径平仓
// 走完，guard_close 翻 closed，残量 bare_bag/fin_holding/事件行落账。
func TestCloseSpotLegExternallySettled(t *testing.T) {
	ctx, w, fx := setup(t)
	seedFacts(t, ctx, w, -0.001)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now())
	// 仓#86 形：spot avail=0.0012<lot=0.01 对齐零=外结；swap contract 健在。
	w.AttachSizer(fakeSizer{avail: 0.0012, contract: 10, lot: 0.01})
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 1 {
		t.Fatalf("期望一次平仓执行，got %d", len(fx.calls))
	}
	// 幸存腿前置：SWAP close 腿居槽0（ExecuteDir 径），外结 spot 腿不构单。
	if fx.calls[0].Legs[0].InstID != "BTC-USDT-SWAP" || fx.calls[0].Legs[0].Side != "buy" ||
		fx.calls[0].Legs[1].InstID != "" {
		t.Fatalf("外结腿应清空槽+幸存腿前置: %+v", fx.calls[0].Legs)
	}
	closed, state, trig := posClosed(t, ctx, w, posID)
	if !closed || state != "closed" || trig != "funding_flip" {
		t.Fatalf("仓应 closed/funding_flip，got closed=%v state=%q trig=%q", closed, state, trig)
	}
	// 残量挂账：bare_bag 列+fin_holding recon 行+裸袋事件行三事实落账。
	var ccy string
	var qty *float64
	if err := w.pool.QueryRow(ctx,
		`SELECT bare_bag_ccy,bare_bag_qty FROM fin_position WHERE id=$1`, posID).Scan(&ccy, &qty); err != nil {
		t.Fatal(err)
	}
	if ccy != "BTC" || qty == nil || math.Abs(*qty-0.0012) > 1e-9 {
		t.Fatalf("bare_bag 挂账应记外结残量 0.0012 BTC: ccy=%q qty=%v", ccy, qty)
	}
	var n int
	if err := w.pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_holding WHERE kind='spot_dust' AND ccy='BTC'
		   AND val_ref->>'bare_bag_position'=$1`, fmt.Sprint(posID)).Scan(&n); err != nil || n < 1 {
		t.Fatalf("fin_holding spot_dust recon 行应落账: n=%d err=%v", n, err)
	}
	if err := w.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event='裸袋' AND note LIKE $1`,
		fmt.Sprintf("仓#%d BTC-USDT %%", posID)).Scan(&n); err != nil || n < 1 {
		t.Fatalf("裸袋事件行应落账: n=%d err=%v", n, err)
	}
}

// T-0046 ④锚：getF 双型——20 / "20" / "20.5" 三形同值（裸数字废闸根修）。
func TestGetFDualType(t *testing.T) {
	ctx, w, _ := setup(t)
	for i, v := range []string{"20", "20.5", "0.5"} {
		k := "guard.test_dual"
		// 裸数字形（jsonb 原生 number）与字符串形交替写。
		raw := v
		if i == 0 {
			raw = v // to_jsonb text→"20"；裸数字走下面 exec
		}
		_ = raw
		if i == 0 {
			if _, err := w.pool.Exec(ctx,
				`INSERT INTO app_config(key,value) VALUES('guard.test_dual','20'::jsonb)
				 ON CONFLICT(key) DO UPDATE SET value='20'::jsonb`); err != nil {
				t.Fatal(err)
			}
		} else {
			if _, err := w.pool.Exec(ctx,
				`INSERT INTO app_config(key,value) VALUES('guard.test_dual',to_jsonb($1::text))
				 ON CONFLICT(key) DO UPDATE SET value=to_jsonb($1::text)`, v); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.cfg.Load(ctx); err != nil {
			t.Fatal(err)
		}
		want := 20.0
		if v == "20.5" {
			want = 20.5
		}
		if v == "0.5" {
			want = 0.5
		}
		got, err := w.getF(k)
		if err != nil || got != want {
			t.Fatalf("形 %q: getF=%v err=%v want %v（单型废闸病灶）", v, got, err, want)
		}
	}
}

// T-0046 ⑥锚：markClosed 同关 fin_execution（原仓 exec+平仓 exec 行 state=closed）。
func TestMarkClosedClosesExecution(t *testing.T) {
	ctx, w, _ := setup(t)
	seedFacts(t, ctx, w, -0.001)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now())
	// 平仓 exec fixture（fakeExec 定值 999——markClosed 应同关此行）。
	var stratID int64
	if err := w.pool.QueryRow(ctx,
		"SELECT strategy_ref FROM fin_position WHERE id=$1", posID).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO fin_execution(id,strategy_ref,inst_id,notional_usd,state)
		 VALUES($1,$2,'BTC-USDT-SWAP',100,'open')`, fakeCloseExecID, stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM fin_execution e
		JOIN fin_position p ON p.execution_id=e.id
		WHERE p.id=$1::bigint AND e.state='closed'`, posID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("原仓 exec 行未关（sweepIdle 闸堵病灶）: n=%d err=%v", n, err)
	}
	var cn int
	if err := w.pool.QueryRow(ctx,
		"SELECT count(*) FROM fin_execution WHERE id=$1 AND state='closed'", fakeCloseExecID).Scan(&cn); err != nil || cn != 1 {
		t.Fatalf("平仓 exec 行未关: n=%d err=%v", cn, err)
	}
}

// mkPosLegs 造指定腿量仓（T-0064 漂移基线锚用——返回 posID）。
func mkPosLegs(t *testing.T, ctx context.Context, w *Warden, spotSz, perpSz float64) int64 {
	t.Helper()
	var stratID, execID, posID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue) VALUES('ETH-USDT-SWAP','guard-test','live',50,'okx') RETURNING id`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state) VALUES($1,'ETH-USDT-SWAP',50,'open') RETURNING id`, stratID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	for i, lg := range []struct {
		inst, side, unit string
		sz, qty          float64
	}{{"ETH-USDT", "buy", "base", spotSz, spotSz}, {"ETH-USDT-SWAP", "sell", "contract", perpSz, 0}} {
		if _, err := w.pool.Exec(ctx,
			`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,sz_unit,qty_base)
			VALUES($1,$2,$3,'okx',$4,$5,$6,'filled',$7,NULLIF($8,0))`, execID, i+1, fmt.Sprintf("imb-%d-%s", execID, lg.inst), lg.side, lg.inst, lg.sz, lg.unit, lg.qty); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
		VALUES($1,$2,'ETH-USDT-SWAP',50,now()) RETURNING id`, execID, stratID).Scan(&posID); err != nil {
		t.Fatal(err)
	}
	return posID
}

func seedEthFacts(t *testing.T, ctx context.Context, w *Warden, spotPx, perpPx string) {
	t.Helper()
	for inst, px := range map[string]string{"ETH-USDT": spotPx, "ETH-USDT-SWAP": perpPx} {
		if _, err := w.pool.Exec(ctx,
			`INSERT INTO md_ticks(ts,venue,inst_id,last) VALUES(now(),'okx',$1,$2)
			ON CONFLICT (venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,last=EXCLUDED.last`, inst, px); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO md_funding(ts,venue,inst_id,funding_rate) VALUES(now(),'okx','ETH-USDT-SWAP',0.0001)`); err != nil {
		t.Fatal(err)
	}
	instrCtVal["ETH-USDT-SWAP"] = 0.01
	w.AttachCtVal(func(ctx context.Context, venue, instID string) (float64, bool) {
		if v, ok := instrCtVal[instID]; ok {
			return v, true
		}
		return 0, false
	})
}

// T-0064 锚①：出生粒度残差（~300bps）入基线不杀——两拍零触发+基线落列。
func TestDriftBaselineNoKill(t *testing.T) {
	ctx, w, fx := setup(t)
	posID := mkPosLegs(t, ctx, w, 0.2425, 25) // imb≈(24.25−25)/24.625≈−304bps
	seedEthFacts(t, ctx, w, "100", "100")
	for i := 0; i < 2; i++ {
		if err := w.scanOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(fx.calls) != 0 {
		t.Fatalf("基线残差不应杀: %+v", fx.calls)
	}
	var imb *float64
	if err := w.pool.QueryRow(ctx,
		"SELECT open_imbalance_bps FROM fin_position WHERE id=$1", posID).Scan(&imb); err != nil || imb == nil || *imb > -250 || *imb < -350 {
		t.Fatalf("基线未落列/值错: %v err=%v", imb, err)
	}
	_ = posID
}

// T-0064 锚②：基线外偏移 >band 照杀（spot 价走 100→100.5，imb 偏移>20bps）。
func TestDriftOffsetKills(t *testing.T) {
	ctx, w, fx := setup(t)
	mkPosLegs(t, ctx, w, 0.2425, 25)
	seedEthFacts(t, ctx, w, "100", "100")
	if err := w.scanOnce(ctx); err != nil { // 基线播种拍
		t.Fatal(err)
	}
	seedEthFacts(t, ctx, w, "100.5", "100") // spot 腿走强——imb 偏移≈200bps>20
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) == 0 {
		t.Fatal("基线外真漂移应杀")
	}
}

// T-0064 锚③：绝对兜底闸——imb>500bps 无条件杀（基线也拦不住）。
func TestDriftAbsCap(t *testing.T) {
	ctx, w, fx := setup(t)
	posID := mkPosLegs(t, ctx, w, 0.2350, 25) // imb≈(23.5−25)/24.25≈−619bps>500
	// 基线预播域内（升件#14117 播种态豁免修——|open|>cap 仓=粒度底域
	// 走相对闸;abs-cap 只施于基线域内仓,桩预播 0=已立近衡基线正形）。
	if _, err := w.pool.Exec(ctx,
		"UPDATE fin_position SET open_imbalance_bps=0 WHERE id=$1", posID); err != nil {
		t.Fatal(err)
	}
	seedEthFacts(t, ctx, w, "100", "100")
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) == 0 {
		t.Fatal("绝对兜底闸应杀（裸腿级失衡）")
	}
}

// T-0107 主锚：BTC quotecy 腿录（sz=USDT 额+venue 实填币量 qty_base）→
// 漂移判据不得秒杀（病灶：24.13×80460=$1.94M 假失衡 20000bps≫500 开盘 140ms
// 绞杀×9 轮）；开盘基线播种拍实测——首拍实算落列零杀，次拍仍衡不杀。
func TestQuotedLegsNoInstantKill(t *testing.T) {
	ctx, w, fx := setup(t)
	seedFacts(t, ctx, w, 0.0001) // tick=100
	seedInstr(t, ctx, w, 0.01)   // ctVal=0.01 BTC/张
	var stratID, execID, posID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue) VALUES('BTC-USDT-SWAP','guard-test','live',25,'okx') RETURNING id`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state) VALUES($1,'BTC-USDT-SWAP',25,'open') RETURNING id`, stratID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	// 病灶形：spot 腿 quote_ccy 委托（sz=24.13 USDT 额，实填 0.0003 BTC）+
	// perp 腿 0.03 张——两腿实盘各 ~$3 均衡。
	for i, lg := range []struct {
		inst, side, unit string
		sz, qty          float64
	}{
		{"BTC-USDT", "buy", "quote", 24.13, 0.0003},
		{"BTC-USDT-SWAP", "sell", "contract", 0.03, 0},
	} {
		if _, err := w.pool.Exec(ctx,
			`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,sz_unit,qty_base)
			VALUES($1,$2,$3,'okx',$4,$5,$6,'filled',$7,$8)`, execID, i+1,
			fmt.Sprintf("q%d-%s", execID, lg.inst), lg.side, lg.inst, lg.sz, lg.unit, lg.qty); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
		VALUES($1,$2,'BTC-USDT-SWAP',25,now()) RETURNING id`, execID, stratID).Scan(&posID); err != nil {
		t.Fatal(err)
	}
	// 首拍=基线播种：零杀（140ms 绞杀病灶禁再演）。
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 0 {
		t.Fatalf("quotecy 腿不得秒杀: %+v", fx.calls)
	}
	var imb *float64
	if err := w.pool.QueryRow(ctx,
		"SELECT open_imbalance_bps FROM fin_position WHERE id=$1", posID).Scan(&imb); err != nil || imb == nil {
		t.Fatalf("基线应播种落列: %v err=%v", imb, err)
	}
	// 次拍（价稳）仍衡不杀。
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 0 {
		t.Fatalf("次拍衡仓不得杀: %+v", fx.calls)
	}
}

// T-0111 锚②：盈利 carry 仓免超龄杀——100h 仓但 trailing 24h funding 实收>0
// =豁免不杀（收益失效判）；零收入仓同例照杀（TestMaxHoldTrigger 对照已在）。
func TestMaxHoldExemptIncome(t *testing.T) {
	ctx, w, _ := setup(t)
	seedFacts(t, ctx, w, 0.0001)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now().Add(-100*time.Hour))
	if _, err := w.pool.Exec(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,position_ref,source_ref,source_table,occurred_at)
		VALUES('funding_settle','okx','USDT',0.5,$1,0,'fin_order_leg',now()-interval '1 hour')`, posID); err != nil {
		t.Fatal(err)
	}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	_, state, _ := posClosed(t, ctx, w, posID)
	if state == "closed" {
		t.Fatal("盈利仓被超龄错杀——收益失效判豁免失效")
	}
}

// T-0128 锚①：一腿 tick 陈（>阈）一腿新→facts_missing 让位不杀（陈=缺
// fail-closed；#23 误杀复现径）。现货 4h 陈+SWAP 新——漂移判据链跳过。
func TestStaleTickNoKill(t *testing.T) {
	ctx, w, _ := setup(t)
	seedFacts(t, ctx, w, 0.0001)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now().Add(-time.Hour))
	if _, err := w.pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
		VALUES(now()-interval '4 hours','okx','BTC-USDT',80000)
		ON CONFLICT (venue,inst_id) DO UPDATE SET last=EXCLUDED.last,ts=EXCLUDED.ts`); err != nil {
		t.Fatal(err)
	}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	_, state, _ := posClosed(t, ctx, w, posID)
	if state == "closed" {
		t.Fatal("陈 tick 腿被误杀——新鲜度闸失效")
	}
}

// T-0128 锚②：两腿皆新但真失衡>band→照杀（不误伤判据面）。
func TestFreshTickRealDriftKills(t *testing.T) {
	ctx, w, _ := setup(t)
	seedFacts(t, ctx, w, 0.0001)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now().Add(-time.Hour))
	if err := w.scanOnce(ctx); err != nil { // 首拍=漂移基线播种
		t.Fatal(err)
	}
	// 双腿真失衡（现货腿量×100——绝对兜底 |imb|>500bps 直杀，新鲜度闸不误伤）。
	if _, err := w.pool.Exec(ctx, `UPDATE fin_order_leg SET qty_base=qty_base*100
		WHERE inst_id='BTC-USDT'`); err != nil {
		t.Fatal(err)
	}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	_, state, trig := posClosed(t, ctx, w, posID)
	if state != "closed" || trig != "delta_drift" {
		t.Fatalf("真失衡仓应 closed/delta_drift，got %s/%s", state, trig)
	}
}

// mkPositionQuoteLeg 造一仓（CORE quote 腿+perp 合约腿）——T-0419 单位错配
// 红桩料：spot 开腿 sz=25 美元额 sz_unit=quote、qty_base=实得币量（0=NULL
// 腿账不可定形）；触发走 strategy_degraded（免喂 funding/tick 判据链）。
func mkPositionQuoteLeg(t *testing.T, ctx context.Context, w *Warden, stratState string,
	spotQtyBase, perpSz float64) int64 {
	t.Helper()
	var stratID, execID, posID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue) VALUES('CORE-USDT-SWAP','guard-test',$1,50,'okx') RETURNING id`,
		stratState).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state) VALUES($1,'CORE-USDT-SWAP',50,'open') RETURNING id`,
		stratID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	for i, lg := range []struct {
		inst, side, unit string
		sz, qty          float64
	}{
		{"CORE-USDT", "buy", "quote", 25, spotQtyBase},
		{"CORE-USDT-SWAP", "sell", "contract", perpSz, 0}} {
		if _, err := w.pool.Exec(ctx,
			`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,sz_unit,qty_base)
			VALUES($1,$2,$3,'okx',$4,$5,$6,'filled',$7,NULLIF($8::numeric,0))`,
			execID, i+1, fmt.Sprintf("cl-%d-%s", execID, lg.inst), lg.side, lg.inst, lg.sz, lg.unit, lg.qty); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd)
		VALUES($1,$2,'CORE-USDT-SWAP',50) RETURNING id`, execID, stratID).Scan(&posID); err != nil {
		t.Fatal(err)
	}
	return posID
}

// T-0419 锚①红桩：平仓腿单位错配——spot 开腿 sz_unit=quote（sz=美元额）时
// 平仓腿目标量必须=腿实得 qty_base 币量；修前裸拷 sz 美元额当 base 发
// （生产实证仓#33：25→只清 1.3% 留 1890 CORE 裸袋）。
func TestCloseLegUnitMismatch(t *testing.T) {
	ctx, w, fx := setup(t)
	mkPositionQuoteLeg(t, ctx, w, "degraded", 1915.63, 1)
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 1 {
		t.Fatalf("期望一次平仓执行，got %d", len(fx.calls))
	}
	spot, perp := fx.calls[0].Legs[0], fx.calls[0].Legs[1]
	if spot.InstID != "CORE-USDT" || spot.Side != "sell" || perp.Side != "buy" {
		t.Fatalf("反向腿规格不符: %+v", fx.calls[0].Legs)
	}
	if math.Abs(spot.Sz-1915.63) > 1e-6 {
		t.Fatalf("平仓量应=腿实得 qty_base 1915.63 非美元额 25（错平病灶）: %v", spot.Sz)
	}
	if perp.Sz != 1 {
		t.Fatalf("合约平仓量应=张数 1: %v", perp.Sz)
	}
}

// T-0419 锚①备源桩：quote 腿 qty_base 缺（腿账不可定）→平仓量备源=venue
// 余额实查（钦定「读持仓余额」径）——美元额仍绝不当 base 发。
func TestCloseLegQuoteMissingQtyFallbackAvail(t *testing.T) {
	ctx, w, fx := setup(t)
	mkPositionQuoteLeg(t, ctx, w, "degraded", 0, 1) // qty_base NULL=腿账不可定
	w.AttachSizer(fakeSizer{avail: 777})
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 1 {
		t.Fatalf("期望一次平仓执行，got %d", len(fx.calls))
	}
	if fx.calls[0].Legs[0].Sz != 777 {
		t.Fatalf("腿账不可定应备源 venue 实余 777 非美元额 25: %v", fx.calls[0].Legs[0].Sz)
	}
}

// T-0419 锚②③红桩：平仓后残袋显形+挂账——venue 实余×腿账差对拍出残袋→
// fin_position.bare_bag_* 挂账+ops_event「裸袋」行+fin_holding 显形；
// 未回资产记挂账非实现损（「closed 了但货还在」静默背离禁线）。
func TestBareBagSurfaced(t *testing.T) {
	ctx, w, fx := setup(t)
	posID := mkPositionQuoteLeg(t, ctx, w, "degraded", 1915.63, 1)
	w.AttachSizer(fakeSizer{avail: 1800}) //  venue 实余（卖出后仍残 1800 CORE）
	// 平腿真源行（fakeExec 不落腿行——fixture 补 exec 999 平腿账）：
	// spot 卖出 qty_base=1800（实卖），swap 买回 1 张。
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO fin_execution(id,inst_id,notional_usd,state) VALUES(999,'CORE-USDT-SWAP',50,'closed')
		 ON CONFLICT(id) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,sz_unit,qty_base,px)
		VALUES (999,1,'cl-999-s','okx','sell','CORE-USDT',1800,'filled','base',1800,0.013),
		       (999,2,'cl-999-p','okx','buy','CORE-USDT-SWAP',1,'filled','contract',NULL,NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,venue,inst_id,last) VALUES(now(),'okx','CORE-USDT',0.013)`); err != nil {
		t.Fatal(err)
	}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 1 {
		t.Fatalf("期望一次平仓执行，got %d", len(fx.calls))
	}
	// 残袋=min(venue 实余 1800, 腿账差 1915.63−1800=115.63) →115.63 CORE≈$1.50≥阈。
	var ccy *string
	var qty, usd *float64
	if err := w.pool.QueryRow(ctx,
		`SELECT bare_bag_ccy,bare_bag_qty,bare_bag_usd FROM fin_position WHERE id=$1`, posID).
		Scan(&ccy, &qty, &usd); err != nil {
		t.Fatal(err)
	}
	if ccy == nil || *ccy != "CORE" || qty == nil || math.Abs(*qty-115.63) > 0.01 ||
		usd == nil || math.Abs(*usd-1.503) > 0.01 {
		t.Fatalf("裸袋挂账列不符: ccy=%v qty=%v usd=%v", ccy, qty, usd)
	}
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='裸袋' AND note LIKE '仓#'||$1||' CORE-USDT %'`,
		fmt.Sprintf("%d", posID)).Scan(&n); err != nil || n == 0 {
		t.Fatalf("裸袋事件行缺: n=%d err=%v", n, err)
	}
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM fin_holding
		WHERE kind='spot_dust' AND ccy='CORE'`).Scan(&n); err != nil || n == 0 {
		t.Fatalf("holding 标缺: n=%d err=%v", n, err)
	}
	// 反向锚：残袋 USD<阈=碎尘不挂账（lotSz 粒度残量免噪）。
	if _, err := w.pool.Exec(ctx, `UPDATE md_ticks SET last=1e-6 WHERE inst_id='CORE-USDT'`); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `UPDATE fin_strategy SET state='retired'
		WHERE id=(SELECT strategy_ref FROM fin_position WHERE id=$1)`, posID); err != nil {
		t.Fatal(err) // dedupe 闸让位——同 inst 第二仓fixture
	}
	posID2 := mkPositionQuoteLeg(t, ctx, w, "degraded", 1915.63, 1)
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var qty2 *float64
	if err := w.pool.QueryRow(ctx,
		`SELECT bare_bag_qty FROM fin_position WHERE id=$1`, posID2).Scan(&qty2); err != nil {
		t.Fatal(err)
	}
	if qty2 != nil {
		t.Fatalf("碎尘残量不应挂账: %v", *qty2)
	}
}

// T-0428 红桩：守卫连败→last_error 逐次覆盖为最新败因（两次不同败因留最新值）；
// last_attempt_at=attempt 递增同拍落；平成不清（重试仓「为什么败」的记忆锚）。
// 败因类对取 venue 期败与计划期败（close 径 kill_switch 不拦——risk/check.go
// 契约，闸拒非 close 可复现败类）。
func TestCloseFailReasonOverwrites(t *testing.T) {
	ctx, w, fx := setup(t)
	seedFacts(t, ctx, w, -0.001)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now())
	// 第一拍：venue 执行败→venue: 败因（venue 期败——返回码）
	fx.fail = errors.New("venue 返回码 51009")
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var lastErr string
	var lastAt *time.Time
	if err := w.pool.QueryRow(ctx,
		"SELECT last_error,last_attempt_at FROM fin_guard_close WHERE position_id=$1", posID).Scan(&lastErr, &lastAt); err != nil {
		t.Fatal(err)
	}
	if lastErr != "venue:venue 返回码 51009" {
		t.Fatalf("首败败因应 venue: 前缀，got %q", lastErr)
	}
	if lastAt == nil {
		t.Fatal("last_attempt_at 应随 attempt 递增同拍落")
	}
	// 第二拍：sizer 现读败→plan:sizer: 覆盖（计划期败——Earn 收走余额类）
	fx.fail = nil
	w.sizer = fakeSizer{errOn: "BTC-USDT-SWAP"}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		"SELECT last_error FROM fin_guard_close WHERE position_id=$1", posID).Scan(&lastErr); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(lastErr, "plan:sizer:") {
		t.Fatalf("连败应覆盖为最新败因（plan:sizer:），got %q", lastErr)
	}
	// 第三拍：sizer 复位重试成功→last_error 保留（平成不清——attempts>1 的仓靠它记败因）
	w.sizer = fakeSizer{}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	closed, state, _ := posClosed(t, ctx, w, posID)
	if !closed || state != "closed" {
		t.Fatalf("重试应 closed，got closed=%v state=%q", closed, state)
	}
	if err := w.pool.QueryRow(ctx,
		"SELECT last_error FROM fin_guard_close WHERE position_id=$1", posID).Scan(&lastErr); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(lastErr, "plan:sizer:") {
		t.Fatalf("平成不清——重试记忆应保留，got %q", lastErr)
	}
}

// T-0428：sizer 败径（Earn 收走余额类计划期败）——state 不迁按节拍重试，
// 败因落 last_error（plan:sizer 前缀）。
func TestCloseSizerFailReasonLogged(t *testing.T) {
	ctx, w, fx := setup(t)
	seedFacts(t, ctx, w, -0.001)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now())
	w.sizer = fakeSizer{errOn: "BTC-USDT-SWAP"}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 0 {
		t.Fatalf("sizer 败不得发 intent，got %d 次", len(fx.calls))
	}
	var state, lastErr string
	if err := w.pool.QueryRow(ctx,
		"SELECT state::text,COALESCE(last_error,'') FROM fin_guard_close WHERE position_id=$1", posID).Scan(&state, &lastErr); err != nil {
		t.Fatal(err)
	}
	if state != "closing" {
		t.Fatalf("sizer 败 state 不迁（保持 closing 待重试），got %q", state)
	}
	if !strings.HasPrefix(lastErr, "plan:sizer:") {
		t.Fatalf("败因应 plan:sizer: 前缀（余额不可定=计划期败），got %q", lastErr)
	}
}

// fakeAlertSender 告警假件（T-0423——录推送文，loop 升件断言用）。
type fakeAlertSender struct{ sent []string }

func (f *fakeAlertSender) SendText(_ context.Context, _, text string) (string, error) {
	f.sent = append(f.sent, text)
	return "ok", nil
}

func attachFakeAlerter(w *Warden) *fakeAlertSender {
	fs := &fakeAlertSender{}
	w.AttachAlerter(notify.NewAlerter(fs, func() string { return "c1" }, func() bool { return true }))
	return fs
}

// mkLoopFixture 造 closing 滞留 fixture（T-0423 红桩——直建 fin_guard_close
// 行不重演 tend 路径：探针只管「行滞留」事实）。
func mkLoopFixture(t *testing.T, ctx context.Context, w *Warden, attempts int, lastTry *time.Time) (posID, stratID int64) {
	t.Helper()
	posID = mkPosition(t, ctx, w, "live", 1, time.Now())
	if err := w.pool.QueryRow(ctx,
		"SELECT strategy_ref FROM fin_position WHERE id=$1", posID).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `INSERT INTO fin_guard_close(position_id,state,trigger_kind,attempts,last_try_at,last_attempt_at,updated_at)
		VALUES($1,'closing','delta_drift',$2,$3,$3,now())`, posID, attempts, lastTry); err != nil {
		t.Fatal(err)
	}
	return posID, stratID
}

func openIntent(stratID int64, kind string) risk.Intent {
	return risk.Intent{StrategyRef: stratID, Venue: "okx", InstID: "BTC-USDT-SWAP",
		Legs: []string{"perp_short", "spot_long"}, NotionalUSD: 100, Kind: kind}
}

// T-0423 红桩①：closing attempts≥阈（fixture attempts=4>阈3）→探针行落戳+
// 升件行+Alert+熔断挂起四迹；同窗重拍节流不连刷；同策略新开仓拒/平仓放行；
// 解冻（裁定席判词径）后开仓权恢复。
func TestLoopProbeAttemptsEscalate(t *testing.T) {
	ctx, w, _ := setup(t)
	posID, stratID := mkLoopFixture(t, ctx, w, 4, ptrTime(time.Now()))
	fs := attachFakeAlerter(w)
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='升件' AND esc_class='守卫环' AND esc_scope='fin_guard_close'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("守卫环升件行=1 期望，got %d err=%v", n, err)
	}
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event WHERE event='开仓挂起'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("开仓挂起行=1 期望，got %d err=%v", n, err)
	}
	var alerted *time.Time
	if err := w.pool.QueryRow(ctx,
		"SELECT loop_alerted_at FROM fin_guard_close WHERE position_id=$1", posID).Scan(&alerted); err != nil {
		t.Fatal(err)
	}
	if alerted == nil {
		t.Fatal("探针行 loop_alerted_at 应落戳")
	}
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM fin_guard_suspend
		WHERE strategy_ref=$1 AND lifted_at IS NULL`, stratID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("熔断挂起行=1 期望，got %d err=%v", n, err)
	}
	if len(fs.sent) != 1 || !strings.Contains(fs.sent[0], "平仓循环自残") {
		t.Fatalf("Alert 应推 1 条平仓循环自残，got %v", fs.sent)
	}
	// 熔断桩：同策略新开仓拒（guard_suspended），平仓径放行（只出不进）。
	if dec := w.gate.Check(ctx, openIntent(stratID, "open")); dec.Allow || dec.Reason != "guard_suspended" {
		t.Fatalf("在挂策略新开仓应拒 guard_suspended，got allow=%v reason=%q", dec.Allow, dec.Reason)
	}
	if dec := w.gate.Check(ctx, openIntent(stratID, "close")); !dec.Allow {
		t.Fatalf("平仓径应放行（只出不进），got reason=%q", dec.Reason)
	}
	// 节流锚：同窗二拍升件/挂起行不连刷。
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='升件' AND esc_class='守卫环'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("同窗重拍升件应节流=1，got %d", n)
	}
	// 解冻唯一径=裁定席判词/业主令；解冻后开仓权恢复+解冻行落账。
	if err := LiftSuspend(ctx, w.pool, stratID, "仓巡", "席自解"); err == nil {
		t.Fatal("非裁定席/业主解冻应拒（唯一径机械守）")
	}
	if err := LiftSuspend(ctx, w.pool, stratID, "裁定席", "判词：环绞定性非策略病灶——恢复开仓权"); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event WHERE event='开仓解冻'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("开仓解冻行=1 期望，got %d", n)
	}
	if dec := w.gate.Check(ctx, openIntent(stratID, "open")); !dec.Allow {
		t.Fatalf("解冻后开仓权应恢复，got reason=%q", dec.Reason)
	}
}

// T-0423 红桩②：closing 滞留>阈（attempts=1<3 但 last_try_at=3h>2h）——
// 滞留形同样升件+熔断（两形各断言升件迹）。
func TestLoopProbeStaleEscalate(t *testing.T) {
	ctx, w, _ := setup(t)
	stale := time.Now().Add(-3 * time.Hour)
	posID, stratID := mkLoopFixture(t, ctx, w, 1, ptrTime(stale))
	fs := attachFakeAlerter(w)
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='升件' AND esc_class='守卫环'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("滞留形升件行=1 期望，got %d err=%v", n, err)
	}
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM fin_guard_suspend
		WHERE strategy_ref=$1 AND position_id=$2 AND lifted_at IS NULL`, stratID, posID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("滞留形挂起行=1 期望，got %d", n)
	}
	if len(fs.sent) != 1 {
		t.Fatalf("滞留形 Alert 应推 1 条，got %d", len(fs.sent))
	}
}

// T-0423 反向锚：attempts<阈且未滞留=零告警零挂起（不误报不误熔）。
func TestLoopProbeUnderThresholdSilent(t *testing.T) {
	ctx, w, _ := setup(t)
	_, stratID := mkLoopFixture(t, ctx, w, 1, ptrTime(time.Now()))
	fs := attachFakeAlerter(w)
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','开仓挂起') AND (esc_class='守卫环' OR note LIKE '%守卫环%')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("阈下应零升件迹，got %d", n)
	}
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM fin_guard_suspend
		WHERE strategy_ref=$1`, stratID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("阈下应零挂起，got %d", n)
	}
	if len(fs.sent) != 0 {
		t.Fatalf("阈下应零推送，got %d", len(fs.sent))
	}
	if dec := w.gate.Check(ctx, openIntent(stratID, "open")); !dec.Allow {
		t.Fatalf("未挂策略开仓应放行，got reason=%q", dec.Reason)
	}
	// 阈键经 app_config 可调（迁移种子值机读——dmconfig 写域 guard.* 已册）。
	if v, err := w.getF("guard.loop_alert_attempts"); err != nil || v != 3 {
		t.Fatalf("loop_alert_attempts 种子=3 期望，got %v err=%v", v, err)
	}
	if v, err := w.getF("guard.loop_alert_hours"); err != nil || v != 2 {
		t.Fatalf("loop_alert_hours 种子=2 期望，got %v err=%v", v, err)
	}
}

// T-0511 红桩：position 已 closed 的 'closing' 行=带外闭环僵尸（drill 清扫
// 径实证——scanOnce 按 closed_at 滤仓永不再试，探针不收=对死行升假升件）。
// reconcile 先扫落 'closed'，零升件零挂起零推送；last_error 落 reconcile 源记。
func TestLoopProbeReconcileClosedPos(t *testing.T) {
	ctx, w, _ := setup(t)
	posID, stratID := mkLoopFixture(t, ctx, w, 4, ptrTime(time.Now()))
	if _, err := w.pool.Exec(ctx,
		"UPDATE fin_position SET closed_at=now() WHERE id=$1", posID); err != nil {
		t.Fatal(err)
	}
	fs := attachFakeAlerter(w)
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var state, lastErr string
	if err := w.pool.QueryRow(ctx,
		"SELECT state,COALESCE(last_error,'') FROM fin_guard_close WHERE position_id=$1", posID).
		Scan(&state, &lastErr); err != nil {
		t.Fatal(err)
	}
	if state != "closed" {
		t.Fatalf("僵尸行应 reconcile 落 closed，got state=%q", state)
	}
	if !strings.Contains(lastErr, "reconcile:") {
		t.Fatalf("reconcile 源记落 last_error，got %q", lastErr)
	}
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','开仓挂起') AND (esc_class='守卫环' OR note LIKE '%守卫环%')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("僵尸行应零升件迹，got %d", n)
	}
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM fin_guard_suspend
		WHERE strategy_ref=$1`, stratID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("僵尸行应零挂起，got %d", n)
	}
	if len(fs.sent) != 0 {
		t.Fatalf("僵尸行应零推送，got %d", len(fs.sent))
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

// 工单#22845 锚：零腿仓（dcd 单产品仓形态——exec 无 fin_order_leg 行）触发
// 平仓判据时反向平径恒不可达——定性行落 fin_guard_close 一次
// （state=close_failed+last_error=leg_anomaly 定性），不发执行、仓不迁、
// 二拍幂等不重复定性（anomalyMarked 进程内去重）。
// O-41392 夹具升级：触发载具 max_hold→strategy_degraded——零腿产品形
// TTL 判词已豁免（本票病灶），事件判词照火同走 legs.one 定性径。
func TestLegAnomalyClassified(t *testing.T) {
	ctx, w, fx := setup(t)
	seedFacts(t, ctx, w, 0.0001)
	var stratID, execID, posID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue) VALUES('BTC-USDT-261204-66000-P','guard-test','degraded',50,'okx') RETURNING id`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state) VALUES($1,'BTC-USDT-261204-66000-P',50,'open') RETURNING id`,
		stratID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	// 零腿=dcdexec.Open 产线形态（单产品仓无 fin_order_leg——非病灶是契约）。
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
		 VALUES($1,$2,'BTC-USDT-261204-66000-P',50,$3) RETURNING id`,
		execID, stratID, time.Now().Add(-100*time.Hour)).Scan(&posID); err != nil {
		t.Fatal(err)
	}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fx.calls) != 0 {
		t.Fatalf("腿形态异常仓不应发平仓执行，got %+v", fx.calls)
	}
	closed, state, trig := posClosed(t, ctx, w, posID)
	if closed || state != "close_failed" || trig != "strategy_degraded" {
		t.Fatalf("仓应仍在+close_failed/strategy_degraded 定性，got closed=%v state=%q trig=%q", closed, state, trig)
	}
	var lastErr string
	if err := w.pool.QueryRow(ctx,
		"SELECT COALESCE(last_error,'') FROM fin_guard_close WHERE position_id=$1", posID).Scan(&lastErr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lastErr, "leg_anomaly") {
		t.Fatalf("定性行 last_error 应载 leg_anomaly 病灶，got %q", lastErr)
	}
	// 二拍幂等：定性行不重复写（attempts 恒 0 不伪造尝试账）、仓仍在。
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var attempts int
	if err := w.pool.QueryRow(ctx,
		"SELECT attempts FROM fin_guard_close WHERE position_id=$1", posID).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if attempts != 0 {
		t.Fatalf("腿形态异常定性不应动 attempts 账，got %d", attempts)
	}
	if len(fx.calls) != 0 {
		t.Fatalf("二拍仍不应发执行，got %+v", fx.calls)
	}
	// 工单#20672②锚：定性行外补升件径——guard_leg_anomaly 未销升件一笔
	// 在案（探测薄壳律「疼须写成信号行」；dedup=未销抑，销后新事证重火）。
	var escN int
	if err := w.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event='升件'
		 AND esc_scope='guard_leg_anomaly' AND note ~ ('仓 #'||$1::text||'([^0-9]|$)')`,
		strconv.FormatInt(posID, 10)).Scan(&escN); err != nil || escN != 1 {
		t.Fatalf("腿形态异常应落 guard_leg_anomaly 升件一笔，got n=%d err=%v", escN, err)
	}
}

// 工单#24838 锚：markLegAnomaly 升件径票抑同契——同 scope OPEN 工单在案
// 时定性行照落但不再产新升件（销一件火一件三火实证根修）；销票后
// 条件存=抑撤自然复火。anomalyMarked 复位=重启语义（fin_guard_close
// 行在→ON CONFLICT 重标→升件判径重走）。
// O-41392 夹具升级：触发载具 max_hold→strategy_degraded（零腿产品形
// TTL 豁免后事件判词仍走 legs.one 定性径——升件抑契验收面不变）。
func TestLegAnomalyTicketSuppress(t *testing.T) {
	ctx, w, _ := setup(t)
	seedFacts(t, ctx, w, 0.0001)
	var stratID, execID, posID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue) VALUES('BTC-USDT-261204-66000-P','guard-test','degraded',50,'okx') RETURNING id`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state) VALUES($1,'BTC-USDT-261204-66000-P',50,'open') RETURNING id`,
		stratID).Scan(&execID); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
		 VALUES($1,$2,'BTC-USDT-261204-66000-P',50,$3) RETURNING id`,
		execID, stratID, time.Now().Add(-100*time.Hour)).Scan(&posID); err != nil {
		t.Fatal(err)
	}
	escCount := func() int {
		var n int
		if err := w.pool.QueryRow(ctx,
			`SELECT count(*) FROM ops_event WHERE event='升件'
			 AND esc_scope='guard_leg_anomaly' AND note ~ ('仓 #'||$1::text||'([^0-9]|$)')`,
			strconv.FormatInt(posID, 10)).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var escID int64
	if err := w.pool.QueryRow(ctx,
		`SELECT id FROM ops_event WHERE event='升件' AND esc_scope='guard_leg_anomaly'
		 AND note ~ ('仓 #'||$1::text||'([^0-9]|$)')`,
		strconv.FormatInt(posID, 10)).Scan(&escID); err != nil {
		t.Fatalf("首火应在案 err=%v", err)
	}
	// 升件销（升件#id 引件=dedup 抑撤）——同 scope 票未立案时应复火；
	// 先立 OPEN 票再扫=票抑径静默（本票验收断言行）。
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('处置席','处置','',$1)`,
		fmt.Sprintf("升件#%d 销——转票接管", escID)); err != nil {
		t.Fatal(err)
	}
	var tickID int64
	if err := w.pool.QueryRow(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('处置席','工单','',$1) RETURNING id`,
		"工单/leg-anomaly-test: 仓#42 类病灶收殓 scope=guard_leg_anomaly 期限=48h").Scan(&tickID); err != nil {
		t.Fatal(err)
	}
	w.anomalyMarked = map[int64]bool{}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if n := escCount(); n != 1 {
		t.Fatalf("同 scope OPEN 票在案应抑新升件，got n=%d（应 1）", n)
	}
	// 销票→抑撤——条件存（异常仓仍在）自然复火。
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note) VALUES('处置席','处置','',$1)`,
		fmt.Sprintf("工单#%d 销票——病灶已收", tickID)); err != nil {
		t.Fatal(err)
	}
	w.anomalyMarked = map[int64]bool{}
	if err := w.scanOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if n := escCount(); n != 2 {
		t.Fatalf("销票后抑撤应复火，got n=%d（应 2）", n)
	}
}
