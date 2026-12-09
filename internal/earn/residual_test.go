// residual_test.go —— 残币处置面桩测（O-71060 验收锚——自动清仓钱径
// 已物理下线，本面只读检测+白名单停泊）：
//   - 白名单币停泊旧径零回归（摆渡+申购；拒=回摆+托管标）；
//   - 白名单外阈上/无价=「杂币敞口」升件（请业主人工核实/手动处理），
//     零 venue 写零 Place/Resolve/市价卖零 decision/cashflow 留痕；
//   - 粉尘阈下=托管如实标；豁免册在册=双径跳过；
//   - 判据源缺席/读败/键缺/在飞窗=fail-closed 不动钱（复扫幂等）。
package earn

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// residualKeys 处置面判据键播种集（粉尘阈必播——缺键 fail-closed 处置让位）。
var residualKeys = map[string]string{"earn.residual_clear_min_usd": "1"}

// seedWhitelist 播扫袋白名单 jsonb 数组键（setupW 标量播种只出 JSON 串——
// 数组键须直插原生 jsonb）+热载。
func seedWhitelist(t *testing.T, ctx context.Context, w *Worker, list string) {
	t.Helper()
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('earn.sweep_whitelist',$1::jsonb)
		ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`, list); err != nil {
		t.Fatal(err)
	}
	if err := w.cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
}

// residualSetup 开仓腿 fixture（venue 域=worker 同域——FundCcy venue 过滤对齐）。
func residualSetup(t *testing.T, ctx context.Context, pool *pgxpool.Pool, venue string) {
	t.Helper()
	var xid, pid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('ETH-USDT',100,'open') RETURNING id`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd)
		VALUES($1,'ETH-USDT',100) RETURNING id`, xid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state)
		VALUES($1,1,'cl-res',$2,'buy','ETH-USDT',1,'filled')`, xid, venue); err != nil {
		t.Fatal(err)
	}
}

func custodyCount(t *testing.T, ctx context.Context, w *Worker, ccy string) int {
	t.Helper()
	var n int
	if err := w.pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_residual_custody WHERE venue=$1 AND ccy=$2`, w.venue, ccy).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func opsCount(t *testing.T, ctx context.Context, w *Worker, event, ccy string) int {
	t.Helper()
	var n int
	if err := w.pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event=$1 AND note LIKE $2`,
		event, w.venue+" "+ccy+" %").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func seedTick(t *testing.T, ctx context.Context, w *Worker, inst string, px float64) {
	t.Helper()
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO md_ticks(ts,inst_id,last) VALUES(now(),$1,$2)`, inst, px); err != nil {
		t.Fatal(err)
	}
}

// 锚①：白名单币停泊旧径零回归——FIL 入白名单后够起投→摆渡+申购+凭据行
// （decision intent ccy=FIL；kind 空位零现金流）。
func TestResidualWhitelistPark(t *testing.T) {
	ctx, w, fake := setupW(t, &fakeAPI{}, residualKeys)
	residualSetup(t, ctx, w.pool, w.venue)
	seedWhitelist(t, ctx, w, `["USDT","FIL"]`)
	seedTick(t, ctx, w, "FIL-USDT", 5)
	w.AttachCoins(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"FIL": 200, "ETH": 0.1}, nil // ETH=在持腿币候选外
	})
	if err := w.sweepResidual(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fake.transfers) != 1 || fake.transfers[0] != "18->6:200.0000" {
		t.Fatalf("白名单币摆渡径: %v", fake.transfers)
	}
	if len(fake.purchases) != 1 || fake.purchases[0] != 200 {
		t.Fatalf("白名单币申购径: %v", fake.purchases)
	}
	var ccy string
	if err := w.pool.QueryRow(ctx, `SELECT intent->>'ccy' FROM fin_risk_decision
		WHERE reason='transfer' ORDER BY id DESC LIMIT 1`).Scan(&ccy); err != nil || ccy != "FIL" {
		t.Fatalf("凭据行 ccy=%q err=%v（应 FIL——停泊留真）", ccy, err)
	}
	if n := len(cashflowOf(t, ctx, w, "earn_in")) + len(cashflowOf(t, ctx, w, "earn_out")); n != 0 {
		t.Fatalf("零换手不得落现金流行: %d", n)
	}
	if custodyCount(t, ctx, w, "FIL") != 0 {
		t.Fatal("申购成不落托管标")
	}
}

// 锚②：白名单币申购业务拒=确认未动回摆补偿+托管标（停泊径语义守恒）。
func TestResidualWhitelistParkRejectCompensates(t *testing.T) {
	ctx, w, fake := setupW(t, &fakeAPI{purchaseErr: errors.New("58110 risk locked")}, residualKeys)
	residualSetup(t, ctx, w.pool, w.venue)
	seedWhitelist(t, ctx, w, `["USDT","FIL"]`)
	seedTick(t, ctx, w, "FIL-USDT", 5)
	w.AttachCoins(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"FIL": 200}, nil
	})
	if err := w.sweepResidual(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fake.transfers) != 2 || fake.transfers[1] != "6->18:200.0000" {
		t.Fatalf("申购拒须回摆补偿: %v", fake.transfers)
	}
	if custodyCount(t, ctx, w, "FIL") != 1 {
		t.Fatal("申购拒须落托管标")
	}
}

// 锚③（O-71060）：白名单外阈上杂币=只读升件——「杂币敞口」行载
// 「请业主人工核实/手动处理」，零 venue 写零 decision/cashflow 零
// 「杂币清仓」事件；复扫同键幂等。
func TestResidualExposureManualOnly(t *testing.T) {
	ctx, w, fake := setupW(t, &fakeAPI{}, residualKeys)
	residualSetup(t, ctx, w.pool, w.venue)
	seedTick(t, ctx, w, "CORE-USDT", 0.02)
	w.AttachCoins(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"CORE": 2000}, nil
	})
	for i := 0; i < 2; i++ {
		if err := w.sweepResidual(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if opsCount(t, ctx, w, "杂币敞口", "CORE") != 1 {
		t.Fatal("敞口升件行应幂等 1 行")
	}
	var note string
	if err := w.pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='杂币敞口' AND note LIKE $1`, w.venue+" CORE %").Scan(&note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "请业主人工核实/手动处理") || strings.Contains(note, "清仓径处置中") {
		t.Fatalf("升件文案须=人工处置非清仓径: %s", note)
	}
	if opsCount(t, ctx, w, "杂币清仓", "CORE") != 0 {
		t.Fatal("自动清仓已下线——不得再产杂币清仓事件")
	}
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM fin_risk_decision
		WHERE intent->>'op'='residual_clear'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("不得再落 residual_clear 凭据: n=%d err=%v", n, err)
	}
	if cf := cashflowOf(t, ctx, w, "spot_sell"); len(cf) != 0 {
		t.Fatalf("不得再落 spot_sell 现金流: %v", cf)
	}
	if len(fake.transfers) != 0 || len(fake.purchases) != 0 {
		t.Fatalf("白名单外 Earn 扫袋须零钱动: %v %v", fake.transfers, fake.purchases)
	}
}

// 锚④：粉尘/无价两岔钉死——有价阈下=托管如实标非升件；无价（usd=0）=
// 敞口不可证小→升件人工处置（保守侧——不可拿估值缺席当粉尘藏；O-71060
// 后无价币同样只报不动钱）。
func TestResidualDustCustody(t *testing.T) {
	ctx, w, fake := setupW(t, &fakeAPI{}, residualKeys)
	residualSetup(t, ctx, w.pool, w.venue)
	seedTick(t, ctx, w, "DUSTY-USDT", 0.0001)
	w.AttachCoins(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"DUSTY": 500, "DOGE": 5}, nil
		// DUSTY=$0.05 有价阈下→托管标；DOGE 无 tick 无价→升件人工处置
	})
	if err := w.sweepResidual(ctx); err != nil {
		t.Fatal(err)
	}
	if custodyCount(t, ctx, w, "DUSTY") != 1 {
		t.Fatal("有价粉尘阈下须托管标")
	}
	if len(fake.transfers) != 0 || len(fake.purchases) != 0 {
		t.Fatalf("杂币 Earn 扫袋须零钱动: %v %v", fake.transfers, fake.purchases)
	}
	if opsCount(t, ctx, w, "杂币敞口", "DUSTY") != 0 {
		t.Fatal("有价粉尘不应升件")
	}
	if opsCount(t, ctx, w, "杂币敞口", "DOGE") != 1 {
		t.Fatal("无价敞口应升件（人工处置）")
	}
	if opsCount(t, ctx, w, "杂币清仓", "DOGE") != 0 {
		t.Fatal("自动清仓已下线——不得再产杂币清仓事件")
	}
}

// 锚⑤：豁免册在册=双径跳过（停泊/检测全静默）。
func TestResidualExemptSkips(t *testing.T) {
	ctx, w, fake := setupW(t, &fakeAPI{}, residualKeys)
	residualSetup(t, ctx, w.pool, w.venue)
	seedTick(t, ctx, w, "XEMX-USDT", 0.5)
	if _, err := w.pool.Exec(ctx, `INSERT INTO fin_known_residual(venue,ccy,amount_usd,reason,ticket_ref,expires_at)
		VALUES($1,'XEMX',100,'venue 不可卖残存','T-0439',now()+interval '30 days')`, w.venue); err != nil {
		t.Fatal(err)
	}
	w.AttachCoins(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"XEMX": 500}, nil
	})
	if err := w.sweepResidual(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fake.transfers) != 0 || len(fake.purchases) != 0 {
		t.Fatal("豁免册在册被误动")
	}
	if opsCount(t, ctx, w, "杂币敞口", "XEMX") != 0 || opsCount(t, ctx, w, "杂币清仓", "XEMX") != 0 {
		t.Fatal("豁免册在册不应升件")
	}
}

// 锚⑥⑦⑧（O-71060 合并）：fail-closed 不动钱四案——判据键缺/venue 读败/
// 正常杂币/复扫，全谱零 venue 写零「杂币清仓」事件零 residual_clear
// 凭据零 spot_sell；FundCcy 读败径同为早退（结构同 missing_param——
// fundCcy err→return 先于一切写面，账本漏认由 coinInFlight 让位案覆盖）。
func TestResidualFailClosedNoVenueWrite(t *testing.T) {
	// 案A：判据键缺=missing_param 早退（处置面让位）。共享测试库键被
	// 前序用例播种——显式删键+热载复现缺席态。
	ctx, w, fake := setupW(t, &fakeAPI{}, map[string]string{})
	residualSetup(t, ctx, w.pool, w.venue)
	if _, err := w.pool.Exec(ctx,
		`DELETE FROM app_config WHERE key='earn.residual_clear_min_usd'`); err != nil {
		t.Fatal(err)
	}
	if err := w.cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	w.AttachCoins(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"CORE": 2000}, nil
	})
	if err := w.sweepResidual(ctx); err == nil {
		t.Fatal("判据键缺须 fail-closed 返错")
	}
	if len(fake.transfers) != 0 || len(fake.purchases) != 0 ||
		opsCount(t, ctx, w, "杂币敞口", "CORE") != 0 {
		t.Fatal("判据键缺而处置面仍有动作")
	}

	// 案B：venue 读败（coins 源 error）=让位 nil 返零动作。
	ctx2, w2, fake2 := setupW(t, &fakeAPI{}, residualKeys)
	residualSetup(t, ctx2, w2.pool, w2.venue)
	w2.AttachCoins(func(context.Context) (map[string]float64, error) {
		return nil, errors.New("venue read down")
	})
	if err := w2.sweepResidual(ctx2); err != nil {
		t.Fatalf("读败应让位非返错: %v", err)
	}
	if len(fake2.transfers) != 0 || len(fake2.purchases) != 0 ||
		opsCount(t, ctx2, w2, "杂币敞口", "CORE") != 0 {
		t.Fatal("venue 读败而处置面仍有动作")
	}

	// 案C：正常杂币=只读升件（锚③同义——此处钉「任何币种态下零钱动」）。
	ctx3, w3, fake3 := setupW(t, &fakeAPI{}, residualKeys)
	residualSetup(t, ctx3, w3.pool, w3.venue)
	seedTick(t, ctx3, w3, "CORE-USDT", 0.02)
	w3.AttachCoins(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"CORE": 2000}, nil
	})
	for i := 0; i < 2; i++ {
		if err := w3.sweepResidual(ctx3); err != nil {
			t.Fatal(err)
		}
	}
	if opsCount(t, ctx3, w3, "杂币敞口", "CORE") != 1 ||
		opsCount(t, ctx3, w3, "杂币清仓", "CORE") != 0 {
		t.Fatal("杂币处置语义破——应只升件一次零清仓事件")
	}
	var n int
	if err := w3.pool.QueryRow(ctx3, `SELECT count(*) FROM fin_risk_decision
		WHERE intent->>'op'='residual_clear'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("不得再落 residual_clear 凭据: n=%d err=%v", n, err)
	}
	if cf := cashflowOf(t, ctx3, w3, "spot_sell"); len(cf) != 0 {
		t.Fatalf("不得再落 spot_sell 现金流: %v", cf)
	}
	if len(fake3.transfers) != 0 || len(fake3.purchases) != 0 {
		t.Fatalf("杂币处置零 venue 写破: %v %v", fake3.transfers, fake3.purchases)
	}
}

// 锚⑨：在持腿基币不误动（fund 集内——停泊/检测全静默）。
func TestResidualOpenLegNotSwept(t *testing.T) {
	ctx, w, fake := setupW(t, &fakeAPI{}, residualKeys)
	residualSetup(t, ctx, w.pool, w.venue)
	seedTick(t, ctx, w, "ETH-USDT", 3000)
	w.AttachCoins(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"ETH": 0.032}, nil
	})
	if err := w.sweepResidual(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fake.transfers) != 0 || len(fake.purchases) != 0 ||
		custodyCount(t, ctx, w, "ETH") != 0 || opsCount(t, ctx, w, "杂币敞口", "ETH") != 0 {
		t.Fatal("在持腿基币被误动（fund 集守恒破）")
	}
}

// 锚⑩：首检升件幂等——同币两拍敞口行恰 1 行（周期复扫不连鸣）。
func TestResidualExposureEscalateOnce(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{}, residualKeys)
	residualSetup(t, ctx, w.pool, w.venue)
	seedTick(t, ctx, w, "CORE-USDT", 0.02)
	w.AttachCoins(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"CORE": 2000}, nil
	})
	for i := 0; i < 2; i++ {
		if err := w.sweepResidual(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if opsCount(t, ctx, w, "杂币敞口", "CORE") != 1 {
		t.Fatal("敞口升件行应幂等 1 行")
	}
}

// 锚⑫：开仓提交窗内腿币禁扫（工单#21723 TOCTOU 根修，仓#86 VVV 实证形）——
// exec open+腿 filled 而 fin_position 未落：venue 币已可动但 FundCcy 未含，
// sweep 须零敞口升件零托管零摆渡；仓行落=FundCcy 收编仍零动；
// 仓闭 exec closed=转杂币→敞口升件（O-71060 后只报人工处置）。
func TestResidualInFlightLegNotSwept(t *testing.T) {
	ctx, w, fake := setupW(t, &fakeAPI{}, residualKeys)
	seedTick(t, ctx, w, "VVV-USDT", 20.26)
	var xid int64
	if err := w.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('VVV-USDT-SWAP',50,'open') RETURNING id`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,qty_base)
		VALUES($1,2,'cl-inflight',$2,'buy','VVV-USDT',24.3,'filled',1.1989)`, xid, w.venue); err != nil {
		t.Fatal(err)
	}
	w.AttachCoins(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"VVV": 1.1989}, nil
	})
	if err := w.sweepResidual(ctx); err != nil {
		t.Fatal(err)
	}
	if opsCount(t, ctx, w, "杂币敞口", "VVV") != 0 ||
		custodyCount(t, ctx, w, "VVV") != 0 || len(fake.transfers) != 0 || len(fake.purchases) != 0 {
		t.Fatal("开仓提交窗内腿币被误扫（#21723 病灶复现）")
	}
	// 仓行落=commit 完成→FundCcy 收编 VVV→仍零动（在持守恒）。
	if _, err := w.pool.Exec(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd)
		VALUES($1,'VVV-USDT-SWAP',50)`, xid); err != nil {
		t.Fatal(err)
	}
	if err := w.sweepResidual(ctx); err != nil {
		t.Fatal(err)
	}
	if opsCount(t, ctx, w, "杂币敞口", "VVV") != 0 {
		t.Fatal("仓行落后 FundCcy 未收编在持腿币")
	}
	// 仓闭 exec closed→VVV 出在持集转杂币→敞口升件（人工处置）。
	if _, err := w.pool.Exec(ctx, `UPDATE fin_position SET closed_at=now() WHERE execution_id=$1`, xid); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `UPDATE fin_execution SET state='closed' WHERE id=$1`, xid); err != nil {
		t.Fatal(err)
	}
	if err := w.sweepResidual(ctx); err != nil {
		t.Fatal(err)
	}
	if opsCount(t, ctx, w, "杂币敞口", "VVV") != 1 {
		t.Fatal("仓闭后杂币敞口升件未落")
	}
	if len(fake.transfers) != 0 || len(fake.purchases) != 0 {
		t.Fatal("杂币处置零 venue 写破")
	}
}

// 锚⑫：停摆键置位=处置面全段零动钱（工单#22248①验收锚——
// 决策零发：Place/停泊/升件/托管标全静默+residual_clear_halted
// 计数门）；置位超阈=显形升件一行且同键节流幂等。
func TestResidualHaltStopsAll(t *testing.T) {
	ctx, w, fake := setupW(t, &fakeAPI{}, map[string]string{
		"earn.residual_clear_min_usd": "1",
		"earn.residual_clear_halted":  "true",
	})
	defer w.pool.Exec(ctx, "DELETE FROM ops_event WHERE event='杂币清仓停摆'")
	haltEsc := func() int {
		var n int
		if err := w.pool.QueryRow(ctx,
			`SELECT count(*) FROM ops_event WHERE event='杂币清仓停摆'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	residualSetup(t, ctx, w.pool, w.venue)
	seedTick(t, ctx, w, "CORE-USDT", 0.02)
	w.AttachCoins(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"CORE": 2000}, nil
	})
	if err := w.sweepResidual(ctx); err != nil {
		t.Fatal(err)
	}
	if len(fake.transfers) != 0 || len(fake.purchases) != 0 ||
		opsCount(t, ctx, w, "杂币敞口", "CORE") != 0 || custodyCount(t, ctx, w, "CORE") != 0 {
		t.Fatal("停摆键置位而处置面仍有动作——决策零发破")
	}
	if w.rej.Snapshot()["earn/residual_clear_halted"] == 0 {
		t.Fatal("residual_clear_halted 计数门未计")
	}
	if haltEsc() != 0 {
		t.Fatal("置位未超阈不应升件")
	}
}

// 锚⑬：置位超阈=显形升件一行+同键节流幂等（防忘键永久暗停）。
// 阈走注入缝——updated_at 受 bump_config_generation 触发器保护
// （NEW.updated_at:=now() 强制回写）测试不可回拨，负阈=立陈。
func TestResidualHaltStaleEscalates(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{}, map[string]string{
		"earn.residual_clear_min_usd": "1",
		"earn.residual_clear_halted":  "true",
	})
	defer w.pool.Exec(ctx, "DELETE FROM ops_event WHERE event='杂币清仓停摆'")
	haltEsc := func() int {
		var n int
		if err := w.pool.QueryRow(ctx,
			`SELECT count(*) FROM ops_event WHERE event='杂币清仓停摆'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	w.haltStaleAfter = -time.Second
	w.AttachCoins(func(context.Context) (map[string]float64, error) {
		return map[string]float64{"CORE": 2000}, nil
	})
	if err := w.sweepResidual(ctx); err != nil {
		t.Fatal(err)
	}
	if haltEsc() != 1 {
		t.Fatal("置位超阈显形升件未落")
	}
	if err := w.sweepResidual(ctx); err != nil {
		t.Fatal(err)
	}
	if haltEsc() != 1 {
		t.Fatal("显形升件应同键节流幂等")
	}
}
