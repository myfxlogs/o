package simdrill

import (
	"context"
	"math"
	"strings"
	"testing"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/risk"
	"o/internal/store/pgstore"
	"o/internal/trading/execution"
	"o/internal/trading/simvenue"
)

// fixture CORE 案（T-0419 仓#33 形——数值=fixture 非产线常量）：
// quote 买 25 USDT@0.0125 费 0.001→实得 1998 CORE；perp 20 张×ctVal 100×
// px 0.0125=$25 均衡；策略名义 50。
func coreVenue() *simvenue.SimVenue {
	return simvenue.New().
		WithInstrument(simvenue.Instrument{InstID: "CORE-USDT", InstType: "SPOT",
			LotSz: 0.01, MinSz: 0.01, TickSz: 0.0001, TakerFee: 0.001, Px: 0.0125}).
		WithInstrument(simvenue.Instrument{InstID: "CORE-USDT-SWAP", InstType: "SWAP",
			LotSz: 0.01, MinSz: 0.01, TickSz: 0.0001, CtVal: 100, CtValCcy: "CORE",
			TakerFee: 0.0005, Px: 0.0125}).
		WithBalance("USDT", 1000)
}

func setup(t *testing.T) (context.Context, *Drill) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	// 测试面隔离：只清本包自有面（template_ref 打标级联——同 guard-test 律）。
	for _, stmt := range []string{
		`DELETE FROM fin_guard_close WHERE position_id IN
		   (SELECT id FROM fin_position WHERE strategy_ref IN
		     (SELECT id FROM fin_strategy WHERE template_ref IN ('simdrill','simdrill-gate')))`,
		`DELETE FROM fin_cashflow WHERE position_ref IN
		   (SELECT id FROM fin_position WHERE strategy_ref IN
		     (SELECT id FROM fin_strategy WHERE template_ref IN ('simdrill','simdrill-gate')))`,
		`DELETE FROM fin_position WHERE strategy_ref IN
		   (SELECT id FROM fin_strategy WHERE template_ref IN ('simdrill','simdrill-gate'))`,
		`DELETE FROM fin_order_leg WHERE execution_id IN
		   (SELECT id FROM fin_execution WHERE strategy_ref IN
		     (SELECT id FROM fin_strategy WHERE template_ref IN ('simdrill','simdrill-gate')))`,
		`DELETE FROM fin_execution WHERE strategy_ref IN
		   (SELECT id FROM fin_strategy WHERE template_ref IN ('simdrill','simdrill-gate'))`,
		`DELETE FROM fin_exec_drill WHERE strategy_ref IN
		   (SELECT id FROM fin_strategy WHERE template_ref IN ('simdrill','simdrill-gate'))`,
		"DELETE FROM fin_strategy WHERE template_ref IN ('simdrill','simdrill-gate')",
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range map[string]string{
		"invest.lifecycle.live_switch": "true",
		"exec.hedge_band_bps":          "20",
		"guard.flip_bps":               "5", "guard.max_hold_hours": "72",
		"guard.retry_max_attempts": "3", "guard.retry_backoff_seconds": "0",
		"guard.bare_bag_min_usd": "1",
		"risk.kill_switch":       "false", "risk.max_notional_usd": "500",
		"risk.max_venue_pct": "0.35", "risk.max_exposure_usd": "1000",
		"risk.token_ttl_seconds": "30",
		"risk.max_dd_30d":        "0.03", "risk.dd_window_days": "30"} {
		if _, err := pool.Exec(ctx,
			"INSERT INTO app_config(key,value) VALUES($1,to_jsonb($2::text)) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value", k, v); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	// 行情真相锚（venue 成交价与 md_ticks 同价——防时差型假 drift；产线读面）。
	for _, inst := range []string{"CORE-USDT", "CORE-USDT-SWAP"} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO md_ticks(ts,venue,inst_id,last) VALUES(now(),'sim',$1,0.0125)
			ON CONFLICT (venue,inst_id) DO UPDATE SET ts=EXCLUDED.ts,last=EXCLUDED.last`, inst); err != nil {
			t.Fatal(err)
		}
	}
	// 被闸策略 fixture（probe 态——毕业闸域；同型同名义演习对型跑）。
	var stratID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue)
		VALUES('CORE-USDT-SWAP','simdrill-gate','probe',50,'okx') RETURNING id`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	gate := risk.NewGate(pool, cfg).
		WithEquity(func(context.Context, string) (float64, error) { return 1000, nil })
	return ctx, &Drill{Pool: pool, Cfg: cfg, Gate: gate, Venue: coreVenue()}
}

// 红桩主锚（T-0426×T-0419 首案重放）：CORE quote-unit 腿全径演习——开仓
// qty_base=venue 实得（1998 非美元额 25）、平仓腿量=腿实得币量（修前裸拷
// 美元额当 base 发=错平病灶——修后码上绿）、venue 残余清零、凭据落账。
func TestDrillQuoteUnitFullPath(t *testing.T) {
	ctx, d := setup(t)
	var stratID int64
	if err := d.Pool.QueryRow(ctx,
		`SELECT id FROM fin_strategy WHERE template_ref='simdrill-gate' LIMIT 1`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	res, err := d.Run(ctx, stratID)
	if err != nil {
		t.Fatalf("演习机械败: %v", err)
	}
	if res.Verdict != "pass" {
		t.Fatalf("CORE 案全径应绿: verdict=%s detail=%s", res.Verdict, res.Detail)
	}
	if res.Trigger != "strategy_degraded" {
		t.Fatalf("触发应降级联动（drift 假报禁线）: %q", res.Trigger)
	}
	// 开腿账=venue 实得（flow.legPx×sim fill 对拍——qty_base 唯一真源）。
	var szUnit string
	var qtyBase float64
	if err := d.Pool.QueryRow(ctx,
		`SELECT sz_unit,qty_base FROM fin_order_leg WHERE execution_id=$1 AND inst_id='CORE-USDT'`,
		res.OpenExecID).Scan(&szUnit, &qtyBase); err != nil {
		t.Fatal(err)
	}
	if szUnit != "quote" || math.Abs(qtyBase-1998) > 1e-6 {
		t.Fatalf("开腿量纲: sz_unit=%s qty_base=%.6f（want quote/1998）", szUnit, qtyBase)
	}
	// 红桩主断言：平仓腿量=腿实得币量 1998（修前=美元额 25——错平病灶）。
	var closeSz float64
	if err := d.Pool.QueryRow(ctx,
		`SELECT sz FROM fin_order_leg WHERE execution_id=$1 AND inst_id='CORE-USDT'`,
		res.CloseExecID).Scan(&closeSz); err != nil {
		t.Fatal(err)
	}
	if math.Abs(closeSz-1998) > 1e-6 {
		t.Fatalf("平仓腿应=腿实得 1998 非美元额 25（T-0419 病灶重放）: %.6f", closeSz)
	}
	// venue 真相：现货残余清零+合约净持归零（账实同步）。
	if r := d.Venue.Balance("CORE"); r > 0.01 {
		t.Fatalf("venue CORE 残余应清零: %.8f", r)
	}
	if p := d.Venue.Position("CORE-USDT-SWAP"); math.Abs(p) > 1e-9 {
		t.Fatalf("venue 净持应归零: %v", p)
	}
	// 仓行闭环+净袋（干净平仓无挂账）。
	var closed bool
	var bag *float64
	var settled *float64
	if err := d.Pool.QueryRow(ctx,
		`SELECT closed_at IS NOT NULL,bare_bag_qty,settled_amount FROM fin_position
		WHERE execution_id=$1 ORDER BY id DESC LIMIT 1`, res.OpenExecID).
		Scan(&closed, &bag, &settled); err != nil {
		t.Fatal(err)
	}
	if !closed || bag != nil {
		t.Fatalf("仓应 closed 且无挂账: closed=%v bag=%v", closed, bag)
	}
	if settled == nil || math.Abs(*settled-(-0.049975)) > 0.001 {
		t.Fatalf("结算落位（现金净+无挂账）: %v", settled)
	}
	// 凭据落账（毕业闸消费面——verdict+指纹）。
	var verdict, rv string
	if err := d.Pool.QueryRow(ctx,
		`SELECT verdict,rules_version FROM fin_exec_drill WHERE strategy_ref=$1 ORDER BY id DESC LIMIT 1`,
		stratID).Scan(&verdict, &rv); err != nil {
		t.Fatal(err)
	}
	if verdict != "pass" || rv != simvenue.RulesVersion {
		t.Fatalf("凭据: verdict=%s rules=%s", verdict, rv)
	}
}

// DCD 域全径（毕业闸凭据同待遇——probe dcd_put 器械撞 SWAP-only 闸史重放：
// 演习面扩 dcd_put/dcd_call 后全径绿+凭据落账；SETTLED=平仓语义
// ——到期结算即平，无哨戒段）。
func TestDrillDCDPutFullPath(t *testing.T) {
	ctx, d := setup(t)
	inst := "BTC-USDT-261204-66000-P"
	var stratID int64
	if err := d.Pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue)
		VALUES($1,'dcd_put','probe',50,'okx') RETURNING id`, inst).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // 手术级清场（本测试自有行——不扩 template 清面防撞 herd 邻包夹具）。
		for _, stmt := range []string{
			`DELETE FROM fin_exec_drill WHERE strategy_ref=$1`,
			`DELETE FROM fin_strategy WHERE id=$1`,
			`DELETE FROM md_dcd_product WHERE venue='sim' AND product_id=$2`,
		} {
			_, _ = d.Pool.Exec(context.Background(), stmt, stratID, inst) // tolerate: 清场末力
		}
	})
	res, err := d.Run(ctx, stratID)
	if err != nil {
		t.Fatalf("演习机械败: %v", err)
	}
	if res.Verdict != "pass" {
		t.Fatalf("dcd_put 全径应绿: verdict=%s detail=%s", res.Verdict, res.Detail)
	}
	// 结算态迁（SETTLED→closed）+仓行闭环。
	var estate string
	var closed bool
	if err := d.Pool.QueryRow(ctx,
		`SELECT e.state,p.closed_at IS NOT NULL FROM fin_execution e
		 JOIN fin_position p ON p.execution_id=e.id WHERE e.id=$1`, res.OpenExecID).
		Scan(&estate, &closed); err != nil {
		t.Fatal(err)
	}
	if estate != "closed" || !closed {
		t.Fatalf("结算态迁: exec=%s closed=%v（want closed/true）", estate, closed)
	}
	// 凭据落账（毕业闸消费面——probe→live 通行证）。
	var verdict, rv string
	if err := d.Pool.QueryRow(ctx,
		`SELECT verdict,rules_version FROM fin_exec_drill WHERE strategy_ref=$1 ORDER BY id DESC LIMIT 1`,
		stratID).Scan(&verdict, &rv); err != nil {
		t.Fatal(err)
	}
	if verdict != "pass" || rv != simvenue.RulesVersion {
		t.Fatalf("凭据: verdict=%s rules=%s", verdict, rv)
	}
}

// 异常升件径（禁静默红）：venue 残余>挂账=「closed 了但货还在」盲区重放
// ——锚②破→ops_event 升件行+verdict fail（毕业闸 fail-closed 消费）。
func TestDrillResidueEscalation(t *testing.T) {
	ctx, d := setup(t)
	d.Venue.WithBalance("CORE", 500) // 账外预置残袋（台账不知情——Earn 收息形）
	var stratID int64
	if err := d.Pool.QueryRow(ctx,
		`SELECT id FROM fin_strategy WHERE template_ref='simdrill-gate' LIMIT 1`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	res, err := d.Run(ctx, stratID)
	if err != nil {
		t.Fatalf("演习机械败: %v", err)
	}
	if res.Verdict != "fail" || !strings.Contains(res.Detail, "残袋非零") {
		t.Fatalf("残袋盲应 fail+升件: verdict=%s detail=%s", res.Verdict, res.Detail)
	}
	var n int
	if err := d.Pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_class='执行径演习' AND ticket='T-0426'
		AND note LIKE '演习 %残袋非零%'`).Scan(&n); err != nil || n == 0 {
		t.Fatalf("升件行缺（禁静默红）: n=%d err=%v", n, err)
	}
	if err := d.Pool.QueryRow(ctx, `SELECT count(*) FROM fin_exec_drill
		WHERE strategy_ref=$1 AND verdict='fail'`, stratID).Scan(&n); err != nil || n == 0 {
		t.Fatalf("fail 凭据缺: n=%d err=%v", n, err)
	}
}

// 平仓径拒单=演习未平（fail 禁假绿）+拒单一等事件入 leg 行（venue_err_code
// 禁吞——T-0040 径）+partials 态机经产线缝消费（ack 行）。
func TestDrillCloseRejectedEscalation(t *testing.T) {
	ctx, d := setup(t)
	// SWAP 平仓腿注入部分成交计划（无补成拍=冻结部分态——placeAndResolve
	// 消费 partially_filled→ack+未即时成交错→guard close_failed）。
	d.Venue.WithPlan("CORE-USDT-SWAP", simvenue.Plan{FillRatio: 0.5, OnlyClose: true})
	var stratID int64
	if err := d.Pool.QueryRow(ctx,
		`SELECT id FROM fin_strategy WHERE template_ref='simdrill-gate' LIMIT 1`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	res, err := d.Run(ctx, stratID)
	if err != nil {
		t.Fatalf("演习机械败: %v", err)
	}
	if res.Verdict != "fail" || !strings.Contains(res.Detail, "演习未平") {
		t.Fatalf("未平仓应 fail 禁假绿: verdict=%s detail=%s", res.Verdict, res.Detail)
	}
	// 拒单/部分态一等事件：close 腿行 ack 态留痕（venue 态机×产线消费缝）。
	var legState string
	if err := d.Pool.QueryRow(ctx, `SELECT state FROM fin_order_leg
		WHERE execution_id=$1 AND inst_id='CORE-USDT-SWAP'`, res.CloseExecID).
		Scan(&legState); err != nil || legState != "ack" {
		t.Fatalf("close 腿应 ack 态留痕: %q err=%v", legState, err)
	}
	if res.Trigger != "strategy_degraded" {
		t.Fatalf("触发应降级联动: %q", res.Trigger)
	}
}

// 开仓部分成交（venue 态机 partial→production 消费）：flow.go 消费
// partially_filled=未即时成交不造仓——leg ack 行+exec failed+O-71130
// 演习 verdict=fail 凭据落账（可定态失败非机械败——error 空转=毕业闸盲区）。
func TestDrillPartialFillOpenAck(t *testing.T) {
	ctx, d := setup(t)
	d.Venue.WithPlan("CORE-USDT", simvenue.Plan{FillRatio: 0.5})
	var stratID int64
	if err := d.Pool.QueryRow(ctx,
		`SELECT id FROM fin_strategy WHERE template_ref='simdrill-gate' LIMIT 1`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	res, err := d.Run(ctx, stratID)
	if err != nil {
		t.Fatalf("partial 开仓=定态失败应落 fail 凭据非机械败: %v", err)
	}
	if res.Verdict != "fail" {
		t.Fatalf("部分成交开仓应 verdict=fail: %s detail=%s", res.Verdict, res.Detail)
	}
	var dv string
	if err := d.Pool.QueryRow(ctx, `SELECT verdict FROM fin_exec_drill
		WHERE strategy_ref=$1 ORDER BY id DESC LIMIT 1`, stratID).Scan(&dv); err != nil || dv != "fail" {
		t.Fatalf("partial 开仓须落 fin_exec_drill fail 凭据: %q err=%v", dv, err)
	}
	// 腿 ack 行留痕（T-0107 live 确认轨语义——venue 态机经产线缝可重放）。
	var legState, execState string
	if err := d.Pool.QueryRow(ctx, `SELECT l.state,e.state::text FROM fin_order_leg l
		JOIN fin_execution e ON e.id=l.execution_id
		WHERE e.strategy_ref=(SELECT id FROM fin_strategy WHERE template_ref='simdrill' LIMIT 1)
		AND l.inst_id='CORE-USDT' ORDER BY l.id DESC LIMIT 1`).
		Scan(&legState, &execState); err != nil || legState != "ack" || execState != "failed" {
		t.Fatalf("partial 开仓应 leg=ack/exec=failed: %s/%s err=%v", legState, execState, err)
	}
}

// 拒单槽序×演习径：开仓腿违网格=venue 拒（51005）→leg failed 行携拒码
// +O-71130：execution/venue 定态拒落 fin_exec_drill verdict=fail 凭据
// （detail 载 exec/腿 venue_err_*）——「订单会不会出错」在纸面就能找到
// （业主令）；修前=error 空转无凭据=毕业闸盲区（#288659/#288755 实证）。
// O-71130 注：Run 腿构已走 spotQuoteSz 网格对齐——小数 lotSz 下裸 half
// 人造 51005 已根修（对齐桩=TestDrillFundingQuoteGridAlign）。本桩直造
// leggedDrill 注入修前同款裸 half TgtQuote 腿（lotSz=3 破网格）——验收
// 契约=「venue 51005 定态拒→fail 凭据非 error 空转」，与腿构径解耦。
func TestDrillOpenRejectedLegReceipt(t *testing.T) {
	ctx, d := setup(t)
	// 破坏网格：现货腿 lotSz 改 3——裸 half=25 额≈2000 base 等当量/3=不落网格
	//（合约量自 lotSz 派生恒在网格——破网格只能破现货腿）。
	spotInst, _ := d.Venue.Instrument("CORE-USDT")
	spotInst.LotSz = 3
	d.Venue.WithInstrument(spotInst)
	swapInst, _ := d.Venue.Instrument("CORE-USDT-SWAP")
	var stratID int64
	if err := d.Pool.QueryRow(ctx,
		`SELECT id FROM fin_strategy WHERE template_ref='simdrill-gate' LIMIT 1`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	half := 25.0
	contracts := math.Floor(half/(swapInst.CtVal*swapInst.Px)/swapInst.LotSz+1e-9) * swapInst.LotSz
	// 修前同款腿构：现货 TgtQuote Sz=裸 half（无 spotQuoteSz 对齐）——
	// 复现 #288659/#288755 生产拒径，验 fail 凭据落账契约。
	legs := [2]execution.Leg{
		{Venue: "okx", InstID: spotInst.InstID, Side: "buy", TgtQuote: true,
			Sz: trimFloat(half), Notional: half},
		{Venue: "okx", InstID: swapInst.InstID, Side: "sell",
			Sz: trimFloat(contracts), Notional: half},
	}
	res := Result{StrategyRef: stratID, Verdict: "pass", InstID: "CORE-USDT-SWAP"}
	res, err := d.leggedDrill(ctx, res, "CORE-USDT-SWAP", 50, legs,
		[]string{"spot_long", "perp_short"}, swapInst, spotInst)
	if err != nil {
		t.Fatalf("venue 拒=定态失败非机械败——应 verdict=fail 非 error: %v", err)
	}
	if res.Verdict != "fail" {
		t.Fatalf("违网格开腿应 verdict=fail: %s detail=%s", res.Verdict, res.Detail)
	}
	// 凭据落账：fin_exec_drill verdict=fail 且 detail 载 51005+exec/腿锚。
	var dv, dd string
	if err := d.Pool.QueryRow(ctx, `SELECT verdict,detail FROM fin_exec_drill
		WHERE strategy_ref=$1 ORDER BY id DESC LIMIT 1`, stratID).Scan(&dv, &dd); err != nil {
		t.Fatalf("执行拒绝须落 fin_exec_drill 凭据: %v", err)
	}
	if dv != "fail" || !strings.Contains(dd, simvenue.RejOffGrid) ||
		!strings.Contains(dd, "exec=#") || !strings.Contains(dd, "venue_err=") {
		t.Fatalf("凭据形误: verdict=%s detail=%s", dv, dd)
	}
	// 拒码入 leg 行（venue_err_code 禁吞——回执一等事件）。
	var code string
	if err := d.Pool.QueryRow(ctx, `SELECT l.venue_err_code FROM fin_order_leg l
		JOIN fin_execution e ON e.id=l.execution_id
		WHERE e.strategy_ref=(SELECT id FROM fin_strategy WHERE template_ref='simdrill' LIMIT 1)
		AND l.inst_id='CORE-USDT' ORDER BY l.id DESC LIMIT 1`).
		Scan(&code); err != nil || code != simvenue.RejOffGrid {
		t.Fatalf("拒码应入 leg 行 51005: %q err=%v", code, err)
	}
}

// O-97417：单钻闸拒=策略/环境事实非机械败——落 fin_exec_drill
// verdict=fail+detail 载拒词（matrix_exec death_gradient 同事件语义对齐），
// 修前=error 无凭据→drillfeed 30min 空转永不重试终态黑洞。
func TestDrillGateRejectFailCredential(t *testing.T) {
	ctx, d := setup(t)
	var stratID int64
	if err := d.Pool.QueryRow(ctx,
		`SELECT id FROM fin_strategy WHERE template_ref='simdrill-gate' LIMIT 1`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	// death_gradient 恒拒夹具（matrix_test.go:389 同构）：fac=0.1+敞口
	// 20000≫maxExp*fac——open 恒拒，凭据照落不豁免。
	if _, err := d.Pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('lifecycle.death_factor','0.1'::jsonb)
		 ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = d.Pool.Exec(ctx, `DELETE FROM app_config WHERE key='lifecycle.death_factor'`)
	}()
	var sid, eid int64
	if err := d.Pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue)
		 VALUES('EXPO-USDT-SWAP','exposure_stub','paper',20000,'okx') RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	if err := d.Pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		 VALUES($1,'EXPO-USDT-SWAP',20000,'open') RETURNING id`, sid).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool.Exec(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd)
		 VALUES($1,$2,'EXPO-USDT-SWAP',20000)`, eid, sid); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = d.Pool.Exec(ctx, `DELETE FROM fin_position WHERE execution_id=$1`, eid)
		_, _ = d.Pool.Exec(ctx, `DELETE FROM fin_execution WHERE id=$1`, eid)
		_, _ = d.Pool.Exec(ctx, `DELETE FROM fin_strategy WHERE id=$1`, sid)
	}()
	if err := d.Cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	res, err := d.Run(ctx, stratID)
	if err != nil {
		t.Fatalf("闸拒=环境事实非机械败——不应 error: %v", err)
	}
	if res.Verdict != "fail" || !strings.Contains(res.Detail, "演习开仓被闸拒") {
		t.Fatalf("闸拒应 verdict=fail+拒词在案: %+v", res)
	}
	var verdict, detail string
	if err := d.Pool.QueryRow(ctx,
		`SELECT verdict,detail FROM fin_exec_drill WHERE strategy_ref=$1 ORDER BY id DESC LIMIT 1`,
		stratID).Scan(&verdict, &detail); err != nil {
		t.Fatalf("闸拒凭据未落 fin_exec_drill: %v", err)
	}
	if verdict != "fail" || !strings.Contains(detail, "演习开仓被闸拒") {
		t.Fatalf("凭据: verdict=%s detail=%s", verdict, detail)
	}
}

// O-71130：单钻 funding 现货 TgtQuote 腿 quote-grid 对齐——OKB 类小数
// lotSz 品种下裸 half 会造 q=sz/px 不落网格人造 51005（#288659/#288755
// 实证）；对齐后全径绿且腿量=网格内最大额（实成略低如实，Notional 声明
// 不变）。断言=verdict=pass+腿 sz/px 恰落 lotSz 整数倍且<half。
func TestDrillFundingQuoteGridAlign(t *testing.T) {
	ctx, d := setup(t)
	// OKB 仿真件：px=3.7 lotSz=0.001——half=25→q=6.756756…不落 0.001 网格；
	// spotQuoteSz 对齐=floor(25/0.0037)=6756 格→24.9972（q=6.756 恰落格）。
	// SWAP 腿 CtVal=1/Px=3.7/LotSz=0.1→contracts=6.7（自 lotSz 派生恒在格）。
	d.Venue = simvenue.New().
		WithInstrument(simvenue.Instrument{InstID: "OKB-USDT", InstType: "SPOT",
			LotSz: 0.001, MinSz: 0.001, TickSz: 0.0001, TakerFee: 0.001, Px: 3.7}).
		WithInstrument(simvenue.Instrument{InstID: "OKB-USDT-SWAP", InstType: "SWAP",
			LotSz: 0.1, MinSz: 0.1, TickSz: 0.0001, CtVal: 1, CtValCcy: "OKB",
			TakerFee: 0.0005, Px: 3.7}).
		WithBalance("USDT", 1000)
	var stratID int64
	if err := d.Pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue)
		 VALUES('OKB-USDT-SWAP','simdrill-gate','probe',50,'okx') RETURNING id`).Scan(&stratID); err != nil {
		t.Fatal(err)
	}
	res, err := d.Run(ctx, stratID)
	if err != nil {
		t.Fatalf("网格对齐后不应机械败: %v", err)
	}
	if res.Verdict != "pass" {
		t.Fatalf("小数 lotSz 品种全径应绿（修前裸 half=人造 51005）: verdict=%s detail=%s",
			res.Verdict, res.Detail)
	}
	// 腿量断言：现货腿 sz（quote 计价）/px 恰为 lotSz 整数倍且<half=25。
	var sz float64
	if err := d.Pool.QueryRow(ctx, `SELECT sz FROM fin_order_leg
		WHERE execution_id=$1 AND leg_no=1`, res.OpenExecID).Scan(&sz); err != nil {
		t.Fatal(err)
	}
	q := sz / 3.7
	if math.Abs(q/0.001-math.Round(q/0.001)) > 1e-6 || sz >= 25 {
		t.Fatalf("现货腿量未落 0.001 网格或未对齐下取整: sz=%.8f q=%.8f", sz, q)
	}
}
