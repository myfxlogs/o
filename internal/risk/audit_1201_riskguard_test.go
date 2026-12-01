// audit_1201_riskguard_test.go —— 审计/风控哨戒八巡锚件：方向书预算闸
// 钻件损益跨域污染锚（RED 实证件,修后自然转绿）。
package risk

import (
	"os"
	"testing"
)

// auditRedGate1201risk 审计 RED 门（判例 e8775b87c 形）——默认 skip 过
// 全谱戳；修复期显跑: AUDIT_RED=1 go test ./internal/risk -run TestAuditDir
func auditRedGate1201risk(t *testing.T) {
	t.Helper()
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
}

// 方向书断粮预算(dirBookDeny①)账径：fin_cashflow×fin_position×fin_strategy
// 三表 join 只滤 direction∈{long_perp,short_perp}——无 simdrill 模板滤、
// 无 venue='sim' 滤。simdrill 演习胞日跑(drill 策略 direction 真值分布产线
// 实证:short_perp=135/long_perp=26),其仓 cashflow 全额混入方向书预算账——
// 产线实数:drill 28 仓 −$10.71 vs prod 10 仓 −$14.96,钻件占比 42% 且随
// 日跑演习单向累积永不退役。后果双向:钻亏累积破线→方向书断粮假阳性锁死
// 产线 dir 开仓;钻盈对冲真亏→断粮假阴性方向书超亏运行。同族判例在案:
// simdrill-pos-warden-scope(演习仓污生产 warden——warden 侧已修 posScope,
// risk 闸面漏修=同坑异位第二发)。正确语义=方向书预算账只计产线仓
// (template_ref 非 simdrill% 且 venue<>'sim'——与 guard posScope 同滤)。
func TestAuditDirBudgetDrillContamination(t *testing.T) {
	auditRedGate1201risk(t)
	ctx, g := setup(t)
	for k, v := range map[string]string{
		"risk.dir.loss_budget_pct": "0.1", "risk.dir.trade_loss_pct": "0.005",
		"risk.dir.max_notional_pct": "0.2", "lifecycle.dir.stop_frac": "0.15"} {
		if _, err := g.pool.Exec(ctx,
			"INSERT INTO app_config(key,value) VALUES($1,to_jsonb($2::text)) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value", k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	// equity 桩=1000→断粮线=0.1×1000=$100。钻件仓巨亏 −1e9(演习币虚值——
	// drill 亏额不真但账全额入),若混入预算账→dirPnl=−1e9<−100 必断粮。
	var drillStrat int64
	if err := g.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue,direction)
		 VALUES('RK-USDT-SWAP','simdrill:cell:mt5_dir_mom@okx/long_perp#usd=50','live',50,'okx','long_perp')
		 RETURNING id`).Scan(&drillStrat); err != nil {
		t.Fatal(err)
	}
	var drillExec int64
	if err := g.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		 VALUES($1,'RK-USDT-SWAP',50,'open') RETURNING id`, drillStrat).Scan(&drillExec); err != nil {
		t.Fatal(err)
	}
	var drillPos int64
	if err := g.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,opened_at)
		 VALUES($1,$2,'RK-USDT-SWAP',50,now()) RETURNING id`, drillExec, drillStrat).Scan(&drillPos); err != nil {
		t.Fatal(err)
	}
	if _, err := g.pool.Exec(ctx,
		`INSERT INTO fin_cashflow(kind,venue,ccy,amount,position_ref,source_ref,source_table,occurred_at)
		 VALUES('trade_pnl','sim','USDT',-1000000000,$1,$2,'fin_position_leg',now())`, drillPos, drillPos); err != nil {
		t.Fatal(err)
	}
	// 产线方向书成员开仓意图——预算账正确语义下钻件损益不入→非断粮。
	var prodStrat int64
	if err := g.pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue,direction)
		 VALUES('RK-USDT-SWAP','mt5_dir_mom','live',100,'okx','long_perp')
		 RETURNING id`).Scan(&prodStrat); err != nil {
		t.Fatal(err)
	}
	in := Intent{StrategyRef: prodStrat, Venue: "okx", InstID: "RK-USDT-SWAP",
		Legs: []string{"perp_long"}, NotionalUSD: 100, Leverage: 1}
	if d := g.dirBookDeny(ctx, in); d != nil && d.Reason == "dir_budget_exhausted" {
		t.Fatalf("方向书断粮预算被钻件损益污染——simdrill 演习仓 cashflow(−1e9 演习币)混入方向书预算账触发 dir_budget_exhausted 假阳性:产线方向书开仓被演习亏损锁死(同族=simdrill-pos-warden-scope 异位二发,正确语义=template_ref 非 simdrill%% 且 venue<>'sim' 滤)")
	}
}
