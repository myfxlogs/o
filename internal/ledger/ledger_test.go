package ledger

import (
	"context"
	"fmt"
	"testing"

	"o/internal/platform/config"
	"o/internal/platform/rejects"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func setup(t *testing.T) (context.Context, *Runner) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		"INSERT INTO app_config(key,value) VALUES('ledger.recon_tol_usd','\"0.5\"') ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value"); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	// 迁移种子基线（0043 dcd_baseline）属生产事实——测试 schema 隔离，
	// 清场防全局真差污染各对拍用例。
	if _, err := pool.Exec(ctx, `DELETE FROM fin_risk_decision
		WHERE intent->>'op'='dcd_baseline'`); err != nil {
		t.Fatal(err)
	}
	return ctx, NewRunner(pool, cfg)
}

func TestPostGuards(t *testing.T) {
	ctx, r := setup(t)
	// 缺 source_ref 拒写锚
	if _, err := Post(ctx, r.pool, Entry{Kind: "fee", Venue: "okx", Ccy: "USDT", Amount: 1}); err == nil {
		t.Fatal("缺 source_ref 应拒写")
	}
	// O-34287：原生币开闸——OKX 杂币按本域入账（各币各域零换算）；
	// 形闸外垃圾串仍拒（ccyRE ^[A-Z0-9]{2,20}$）。
	if _, err := Post(ctx, r.pool, Entry{Kind: "fee", Venue: "okx", Ccy: "PENGU", Amount: 1, SourceRef: 1, SourceTable: "x"}); err != nil {
		t.Fatalf("原生币 PENGU 应入账: %v", err)
	}
	if _, err := Post(ctx, r.pool, Entry{Kind: "fee", Venue: "okx", Ccy: "bad ccy!", Amount: 1, SourceRef: 1, SourceTable: "x"}); err == nil {
		t.Fatal("形闸外币种应拒写")
	}
	// MT5 域照旧 USD 单币
	if _, err := Post(ctx, r.pool, Entry{Kind: "fee", Venue: "exness", Ccy: "BTC", Amount: 1, SourceRef: 1, SourceTable: "x"}); err == nil {
		t.Fatal("exness 非 USD 应拒写")
	}
	// kind 闭集外拒
	if _, err := Post(ctx, r.pool, Entry{Kind: "guess", Venue: "okx", Ccy: "USDT", Amount: 1, SourceRef: 1, SourceTable: "x"}); err == nil {
		t.Fatal("kind 闭集外应拒")
	}
}

func TestSettleAndBreakdown(t *testing.T) {
	ctx, r := setup(t)
	var xid, pid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('X',100,'open') RETURNING id`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd,closed_at)
		VALUES($1,'X',100,now()) RETURNING id`, xid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	for _, e := range []Entry{
		{Kind: "fee", Venue: "okx", Ccy: "USDT", Amount: -0.5, PositionRef: &pid, SourceRef: 1, SourceTable: "fin_order_leg"},
		{Kind: "funding_settle", Venue: "okx", Ccy: "USDT", Amount: 1.2, PositionRef: &pid, SourceRef: 2, SourceTable: "fin_order_leg"},
		{Kind: "trade_pnl", Venue: "okx", Ccy: "USDT", Amount: 0.3, PositionRef: &pid, SourceRef: 3, SourceTable: "fin_order_leg"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	ageSettle(t, ctx, r)
	if err := r.settle(ctx); err != nil {
		t.Fatal(err)
	}
	var amt float64
	var ccy string
	if err := r.pool.QueryRow(ctx,
		"SELECT settled_amount,settled_ccy FROM fin_position WHERE id=$1", pid).Scan(&amt, &ccy); err != nil || amt != 1.0 || ccy != "USDT" {
		t.Fatalf("结算落位 amt=%v ccy=%s err=%v", amt, ccy, err)
	}
	br, err := Breakdown(ctx, r.pool, pid)
	if err != nil || br["funding_settle"] != 1.2 {
		t.Fatalf("判决书构成: %v err=%v", br, err)
	}
	// 日切快照锚
	if err := r.daySnapshot(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := r.pool.QueryRow(ctx,
		"SELECT count(*) FROM fin_ledger_snapshot WHERE venue='okx' AND ccy='USDT'").Scan(&n); err != nil || n == 0 {
		t.Fatalf("日切行=%d", n)
	}
}

func TestReconcileDiffAlert(t *testing.T) {
	ctx, r := setup(t)
	// 账本净额 100；venue 现读 200→差 100>0.5 容差=告警计门
	// （O-49025：okx 三桶 USDT 差由搬移腿簿记不走告警径——造差落
	// exness 主户保告警机制锚）。
	var ven map[[2]string]float64
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) { return ven, nil, nil })
	if _, err := Post(ctx, r.pool, Entry{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 100, SourceRef: 1, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	ven = map[[2]string]float64{{"exness:3001157", "USD"}: 200}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if r.rej.Snapshot()["ledger/diff_alert"] == 0 {
		t.Fatal("造差未告警计门")
	}
	// venue 现读件缺席=对账让位不炸锚
	r2 := NewRunner(r.pool, r.cfg)
	before := r2.rej.Snapshot()["ledger/diff_alert"]
	if err := r2.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if r2.rej.Snapshot()["ledger/diff_alert"] != before {
		t.Fatal("读件缺席被单边判")
	}
}

// T-0045 锚→O-39440 账户粒度版：同 venue 多子账户各自独立对拍——
// funding 户平账零告警、trading 户差额照报（账户间不互抵不互掩）。
func TestReconcileMultiSubAccountAggregated(t *testing.T) {
	ctx, r := setup(t)
	var ven map[[2]string]float64
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) { return ven, nil, nil })
	if _, err := Post(ctx, r.pool, Entry{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 100, SourceRef: 1, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Post(ctx, r.pool, Entry{Kind: "trade_pnl", Venue: "okx", Ccy: "USDT", Amount: 50, SourceRef: 2, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	ven = map[[2]string]float64{{"okx:funding", "USDT"}: 100, {"okx:trading", "USDT"}: 50}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := r.rej.Snapshot()["ledger/diff_alert"]; n != 0 {
		t.Fatalf("账户平账误报: diff_alert=%d（应 0——两户各自账实平）", n)
	}
	// 反向证：dcd 户缺 50→该户差超容差必须告警（trading 户平不互掩；
	// O-49025：三桶 USDT 差走搬移腿簿记径，告警锚移 dcd 非镜像户）。
	ven = map[[2]string]float64{{"okx:funding", "USDT"}: 100, {"okx:trading", "USDT"}: 50, {"okx:dcd", "USDT"}: 50}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if r.rej.Snapshot()["ledger/diff_alert"] == 0 {
		t.Fatal("真差不告警=漏报")
	}
}

// T-0055 锚①：Earn 利息事件化入账——bootstrap 播种零入账；累计涨→interest 行
// 落账（source=事件行）；涨不足半分不落。
func TestPostInterest(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "TRUNCATE fin_cashflow"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM md_account_events WHERE channel='earn_interest'"); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(pool, config.New(pool))
	ens := map[string]float64{"USDT": 72.22}
	r.earnings = func(ctx context.Context) (map[string]float64, error) { return ens, nil }
	r.postInterest(ctx) // bootstrap：播种事件行零入账
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM fin_cashflow WHERE kind='interest'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("bootstrap 应零入账: n=%d err=%v", n, err)
	}
	ens["USDT"] = 72.2245
	r.postInterest(ctx) // delta 0.0045 < 0.005 不落
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM fin_cashflow WHERE kind='interest'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("应计不足半分不落: n=%d", n)
	}
	ens["USDT"] = 72.2312
	r.postInterest(ctx) // delta ≥0.005 落账
	var amt float64
	var src int64
	var tbl string
	if err := pool.QueryRow(ctx, `SELECT amount,source_ref,source_table FROM fin_cashflow WHERE kind='interest'`).
		Scan(&amt, &src, &tbl); err != nil || amt < 0.005 || tbl != "md_account_events" || src == 0 {
		t.Fatalf("interest 行: amt=%v src=%v tbl=%s err=%v", amt, src, tbl, err)
	}
}

// O-46776 锚：earnings 复位（venue 归零重累——大赎兑付应计）→高水位重锚
// cur 本拍零入账，次拍 delta 自新水位正常簿记。旧径 cur-last<0.005 恒
// continue 吞负 delta→水位钉死高位息簿记静默死（11-22 大赎 ~$10k 后
// earnings 85.94→4.03 断流 8 天实证）根修。
func TestPostInterestReset(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "TRUNCATE fin_cashflow"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM md_account_events WHERE channel='earn_interest'"); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(pool, config.New(pool))
	ens := map[string]float64{"USDT": 85.94} // 大赎前累计高水位
	r.earnings = func(ctx context.Context) (map[string]float64, error) { return ens, nil }
	r.postInterest(ctx) // bootstrap 播种
	ens["USDT"] = 4.03  // venue 归零重累（复位）
	r.postInterest(ctx)
	var wm float64
	if err := pool.QueryRow(ctx, `SELECT (data->>'earnings')::numeric FROM md_account_events
		WHERE venue='okx' AND channel='earn_interest' AND ccy='USDT'`).Scan(&wm); err != nil {
		t.Fatal(err)
	}
	if wm != 4.03 {
		t.Fatalf("复位后水位应重锚 4.03 got=%v", wm)
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM fin_cashflow WHERE kind='interest'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("复位拍应零入账: n=%d err=%v", n, err)
	}
	ens["USDT"] = 4.036 // 次拍正常累计 delta=0.006>0.005
	r.postInterest(ctx)
	var amt float64
	if err := pool.QueryRow(ctx, `SELECT amount FROM fin_cashflow WHERE kind='interest'`).Scan(&amt); err != nil {
		t.Fatalf("复位次拍应恢复簿记: %v", err)
	}
	if amt < 0.005 || amt > 0.007 {
		t.Fatalf("复位次拍 delta 应≈0.006 got=%v", amt)
	}
}

// T-0055 锚②：kind 闭集含 interest/recon_adjust（迁移 0030 后语义）。
func TestInterestKindsInClosedSet(t *testing.T) {
	if !kinds["interest"] || !kinds["recon_adjust"] {
		t.Fatal("interest/recon_adjust 应在 kind 闭集")
	}
}

// T-0087 锚②：划转/执行在途窗 debounce——30s 内 earn_in/earn_out 行（票面
// 触发面）、transfer decision 行（T-0060 停写后实况触发面）、leg/execution
// 行（列名勘误锚）任一在=跳过不判；全拨窗外=恢复判定。
func TestReconcileDebounceWindows(t *testing.T) {
	ctx, r := setup(t)
	var ven map[[2]string]float64
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) { return ven, nil, nil })
	if _, err := Post(ctx, r.pool, Entry{Kind: "deposit", Venue: "okx", Ccy: "USDT",
		Amount: 100, SourceRef: 1, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	// 恒差判定态落 okx:dcd（O-49025：三桶 USDT 差被搬移腿簿记吃掉不告警，
	// debounce 判定锚须在镜像域外——dcd 恒差 200 每窗外拍必告警）。
	ven = map[[2]string]float64{{"okx:dcd", "USDT"}: 200}
	snap := func() int64 { return r.rej.Snapshot()["ledger/diff_alert"] }
	expectSkip := func(stage string) {
		before := snap()
		if err := r.reconcile(ctx); err != nil {
			t.Fatal(err)
		}
		if snap() != before {
			t.Fatalf("%s: 窗内应跳过不判", stage)
		}
	}
	expectJudge := func(stage string) {
		before := snap()
		if err := r.reconcile(ctx); err != nil {
			t.Fatal(err)
		}
		if snap() == before {
			t.Fatalf("%s: 窗外应恢复判定（差 100 超容差必告警）", stage)
		}
	}
	// ① 票面触发面：earn_in 行窗内→跳过；拨旧→判定。
	if _, err := Post(ctx, r.pool, Entry{Kind: "earn_in", Venue: "okx", Ccy: "USDT",
		Amount: 50, SourceRef: 9, SourceTable: "fin_risk_decision"}); err != nil {
		t.Fatal(err)
	}
	expectSkip("earn 行窗内")
	if _, err := r.pool.Exec(ctx, `UPDATE fin_cashflow SET ts=now()-interval '1 hour' WHERE kind='earn_in'`); err != nil {
		t.Fatal(err)
	}
	expectJudge("earn 行窗外")
	// ② 实况触发面：transfer decision 行窗内→跳过；拨旧→判定。
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen)
		VALUES('{"kind":"transfer"}','allow','transfer',1)`); err != nil {
		t.Fatal(err)
	}
	expectSkip("transfer 行窗内")
	if _, err := r.pool.Exec(ctx, `UPDATE fin_risk_decision SET ts=now()-interval '1 hour' WHERE reason='transfer'`); err != nil {
		t.Fatal(err)
	}
	// ③ 执行面：leg/execution 窗内→跳过（旧列名 created_at/opened_at 恒错被
	// 吞=debounce 假在——此段对列名勘误为直接锚）；全拨旧→判定。
	var xid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('X',100,'open') RETURNING id`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state)
		VALUES($1,1,'cl-t87','okx','buy','X-USDT',1,'filled')`, xid); err != nil {
		t.Fatal(err)
	}
	expectSkip("leg/execution 窗内")
	if _, err := r.pool.Exec(ctx, `UPDATE fin_order_leg SET ts=now()-interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `UPDATE fin_execution SET created_at=now()-interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	expectJudge("全窗外")
}

// T-0087 锚①（账本面）：对拍净值=Σcashflow+mtm 偏移——现货资产市值项经 mtm
// 读件入净（读件构成锚在 cmd/core）；偏移读败=0 不加不减，照判不让位。
func TestReconcileMTMOffset(t *testing.T) {
	ctx, r := setup(t)
	var ven map[[2]string]float64
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) { return ven, nil, nil })
	// O-49025：okx:trading USDT 差走搬移腿簿记不告警——mtm 锚验
	// 非 cfd 主户（tradingOf 回退径同样吃 mtmMap，镜像域外照判）。
	// 工单#54944：mtm 锚机验迁非 cfd 户（cfd 现金基化后 exness 不再吃
	// mtm——剔径归 TestReconcileCfdCashBasisNoMTM 专钉；xtest=名册外
	// 通用 proto 户保 mtm 入净机制锚）。
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO fin_account(account_id,venue,account_no,ccy,sub_type,state)
		 VALUES('xtest:9001','xtest','9001','USD','main','active')`); err != nil {
		t.Fatal(err)
	}
	if _, err := Post(ctx, r.pool, Entry{Kind: "trade_pnl", Venue: "xtest", Ccy: "USD",
		Amount: 100, AccountID: "xtest:9001", SourceRef: 1, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	ven = map[[2]string]float64{{"xtest:9001", "USD"}: 104.5}
	r.WithMTM(func(ctx context.Context) (map[[2]string]float64, error) {
		return map[[2]string]float64{{"xtest", "USD"}: 4.5}, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := r.rej.Snapshot()["ledger/diff_alert"]; n != 0 {
		t.Fatalf("mtm 偏移应入净（100+4.5=104.5 平）: diff_alert=%d", n)
	}
	r.WithMTM(func(ctx context.Context) (map[[2]string]float64, error) {
		return nil, fmt.Errorf("mtm 读败")
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if r.rej.Snapshot()["ledger/diff_alert"] == 0 {
		t.Fatal("mtm 读败应按 0 净额判定（差 4.5 必告警）")
	}
}

// T-0086 ③锚：对拍白名单=USDT+在册（fin_cashflow 有账币种）——账外币种按身份
// 豁免：钉多大金额都不报警（涨跌不警）。
func TestReconcileOffLedgerExempt(t *testing.T) {
	ctx, r := setup(t)
	// 隔离：清他测留下的已知残差豁免（T-0081 容差补进会吃掉本测造差）。
	if _, err := r.pool.Exec(ctx, "DELETE FROM fin_known_residual"); err != nil {
		t.Fatal(err)
	}
	var ven map[[2]string]float64
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) { return ven, nil, nil })
	if _, err := Post(ctx, r.pool, Entry{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 100, SourceRef: 1, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	// 在册差锚移 okx:dcd USDT（O-49025：三桶 USDT 差由搬移腿簿记不告警——
	// 白名单豁免锚须在镜像域外）；账外 DOGE/Earn-BTC 钉巨额→零告警。
	ven = map[[2]string]float64{
		{"okx:dcd", "USDT"}:     101,
		{"okx:funding", "USDT"}: 100, // O-53018：deposit 落 funding——读面补对齐
		// （守恒闸后无差别吸收死，夹具自造差不再被镜像遮——账外豁免锚须自净）
		{"okx:funding", "DOGE"}: 999999,
		{"okx:funding", "BTC"}:  8888,
	}
	r.rej = rejects.New("ledger", "diff_alert", "missing_param", "bal_missing", "write_err")
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := r.rej.Snapshot()["ledger/diff_alert"]; got != 1 {
		t.Fatalf("diff_alert=%d（应恰 1——USDT 告警、账外币豁免零警）", got)
	}
}

// T-0095 v2 锚：基金的钱集=USDT∪**open** 腿基币（ETH-USDT→ETH，-SWAP 后缀
// 同剥；未成交/已平腿基币与「有 cashflow 无腿」的币都不入集）——钱在哪过滤
// 与对拍白名单同源消费唯一真源；mt5/USD 恒在册。
func TestFundCcyOpenLegBase(t *testing.T) {
	ctx, r := setup(t)
	var xid, pid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('ETH-USDT-SWAP',100,'open') RETURNING id`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd)
		VALUES($1,'ETH-USDT-SWAP',100) RETURNING id`, xid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	var cxid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('DOGE-USDT',50,'closed') RETURNING id`).Scan(&cxid); err != nil {
		t.Fatal(err)
	}
	var cpid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd,closed_at)
		VALUES($1,'DOGE-USDT',50,now()) RETURNING id`, cxid).Scan(&cpid); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state)
		VALUES ($1,1,'cl-a','okx','buy','ETH-USDT',1,'filled'),
		       ($1,2,'cl-b','okx','sell','ETH-USDT-SWAP',1,'filled'),
		       ($1,3,'cl-c','okx','buy','DOGE-USDT',1,'placed'),
		       ($2,1,'cl-d','okx','sell','DOGE-USDT',1,'filled')`, pid, cpid); err != nil {
		t.Fatal(err)
	}
	// （cashflow 表 ccy 闭集 USDT/USD——「有账无腿」形 schema 层不可存在，
	// v2 集合判据=腿基币自证完备。）
	set, err := FundCcy(ctx, r.pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range [][2]string{{"okx:trading", "USDT"}, {"okx:funding", "USDT"},
		{"okx:earn", "USDT"}, {"okx:trading", "ETH"},
		{"exness:3001157", "USD"}, {"xmglobal:110660304", "USD"}} {
		if !set[k] {
			t.Fatalf("基金钱集缺 %v", k)
		}
	}
	for _, k := range [][2]string{{"okx:earn", "ETH"}, {"okx:funding", "ETH"},
		{"okx", "USDT"}, {"okx:trading", "DOGE"}} {
		if set[k] {
			t.Fatalf("%v 不应入集（腿平/域外/裸 venue 键=托管尘）", k)
		}
	}
}

// T-0100 ③锚：非本位键按币量建键——停泊残币 venue=币数 ledger=ParkedAmt
// 台账币数同径比对；台账内漂移静默、超漂真差照报（错配爆雷根除）。
func TestReconcileParkedUnits(t *testing.T) {
	ctx, r := setup(t)
	if _, err := r.pool.Exec(ctx, "DELETE FROM fin_known_residual"); err != nil {
		t.Fatal(err)
	}
	var ven map[[2]string]float64
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) { return ven, nil, nil })
	if _, err := Post(ctx, r.pool, Entry{Kind: "deposit", Venue: "okx", Ccy: "USDT",
		Amount: 100, SourceRef: 1, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	// ts 回拨避在途窗（reason='transfer' 近 30s 全跳过——不对拍不判）；
	// ParkedAmt 不限 ts 故台账照常入账。
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,ts)
		VALUES('{"kind":"transfer","op":"residual_park","venue":"okx","ccy":"DOGE","amt":100}','allow','transfer',1,
		now()-interval '60 seconds')`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
		VALUES(now(),'okx','DOGE-USDT',0.15)`); err != nil {
		t.Fatal(err)
	}
	// 停泊 100 DOGE 台账→okx:earn 户 venue 100.2（利息微漂 $0.03<容差）→静默；funding 户 USDT 平。
	ven = map[[2]string]float64{{"okx:funding", "USDT"}: 100, {"okx:earn", "DOGE"}: 100.2}
	r.rej = rejects.New("ledger", "diff_alert", "missing_param", "bal_missing", "write_err")
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if r.rej.Snapshot()["ledger/diff_alert"] != 0 {
		t.Fatal("停泊台账币量同径——微漂误报")
	}
	// venue 少 5 币单位→真差照报（按币量差非 USD——台账 100 vs 95）。
	ven = map[[2]string]float64{{"okx:funding", "USDT"}: 100, {"okx:earn", "DOGE"}: 95}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if r.rej.Snapshot()["ledger/diff_alert"] == 0 {
		t.Fatal("停泊币量真差漏报")
	}
}

// T-0101 ③锚：dcd 基线台账币数——venue 名义币量同径比对；基线入册 venue
// 无持仓=补零行真差照报（未部署被吞漏报根修）。
func TestReconcileDcdBaseline(t *testing.T) {
	ctx, r := setup(t)
	if _, err := r.pool.Exec(ctx, "DELETE FROM fin_known_residual"); err != nil {
		t.Fatal(err)
	}
	// 迁移 0043 种子基线（ordId=11448262）全局在册——测前清场免双计。
	if _, err := r.pool.Exec(ctx, `DELETE FROM fin_risk_decision
		WHERE intent->>'op'='dcd_baseline'`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last)
		VALUES(now(),'okx','BTC-USDT',115000)`); err != nil {
		t.Fatal(err)
	}
	var ven map[[2]string]float64
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) { return ven, nil, nil })
	if _, err := Post(ctx, r.pool, Entry{Kind: "deposit", Venue: "okx", Ccy: "USDT",
		Amount: 100, SourceRef: 1, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,ts,config_gen)
		VALUES('{"kind":"transfer","op":"dcd_baseline","venue":"okx","ccy":"BTC","amt":0.0207,"ordId":"x"}','allow','transfer',now()-interval '60 seconds',1)`); err != nil {
		t.Fatal(err)
	}
	// venue 持仓=基线币量→静默（补零路径不触发）。dcd 基线归 okx:dcd 户。
	ven = map[[2]string]float64{{"okx:funding", "USDT"}: 100, {"okx:dcd", "BTC"}: 0.0207}
	r.rej = rejects.New("ledger", "diff_alert", "missing_param", "bal_missing", "write_err")
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if r.rej.Snapshot()["ledger/diff_alert"] != 0 {
		t.Fatal("基线币量同径——误报")
	}
	// venue 无持仓行→补零强制比对→基线 0.0207>容差 0.5=真差照报。
	ven = map[[2]string]float64{{"okx:funding", "USDT"}: 100}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if r.rej.Snapshot()["ledger/diff_alert"] == 0 {
		t.Fatal("基线 venue 缺席漏报")
	}
}

// T-0419 锚③：settled 语义——裸袋挂账（平仓未回资产）计入实现额非实现损。
// 仓#33 病灶复刻：现金净 −24.67（买 24.999 卖回 0.33）+1890 CORE 挂账
// $24.5→settled=−0.17 真实现损；修前 −24.67 全损=假亏。
func TestSettleBareBagSuspense(t *testing.T) {
	ctx, r := setup(t)
	var xid, pid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('CORE-USDT-SWAP',50,'closed') RETURNING id`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd,
		closed_at,bare_bag_ccy,bare_bag_qty,bare_bag_usd)
		VALUES($1,'CORE-USDT-SWAP',50,now(),'CORE',1890.64,24.5) RETURNING id`, xid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	for _, e := range []Entry{
		{Kind: "spot_buy", Venue: "okx", Ccy: "USDT", Amount: -24.999, PositionRef: &pid, SourceRef: 1, SourceTable: "fin_order_leg"},
		{Kind: "spot_sell", Venue: "okx", Ccy: "USDT", Amount: 0.33, PositionRef: &pid, SourceRef: 2, SourceTable: "fin_order_leg"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	ageSettle(t, ctx, r)
	if err := r.settle(ctx); err != nil {
		t.Fatal(err)
	}
	var amt float64
	if err := r.pool.QueryRow(ctx,
		"SELECT settled_amount FROM fin_position WHERE id=$1", pid).Scan(&amt); err != nil {
		t.Fatal(err)
	}
	// 实现额=现金净 −24.669+挂账 24.5=−0.169（真实现损）；−24.669 全损=假亏病灶。
	if amt < -0.5 || amt > 0.5 {
		t.Fatalf("settled 应≈−0.169（挂账非实现损）got %.4f", amt)
	}
}
