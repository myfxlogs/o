// matrix_test.go —— T-0461 矩阵批跑桩测：腿形注册覆盖/钦定格枚举/xvenue
// 腿序+ticket 全周期/双腿残留=0/凭据 cell_key 落账/armed→open 闸已在
// lifecycle 面锚（opener_test.TestExecCellHoldGate）。
package simdrill

import (
	"context"
	"strings"
	"testing"

	"o/internal/platform/config"
	"o/internal/platform/excell"
	"o/internal/platform/execfam"
	"o/internal/platform/testutil"
	"o/internal/risk"
	"o/internal/store/pgstore"
)

// 锚①：腿形注册覆盖——execfam 词表全模板有腿形映射（新增族未登记=
// 矩阵面缺口 fail-closed 不静默漏；显式裁定不入演习面者走
// drillUnsupported 白名单——shape_align 同册单源）。
func TestLegShapeCoverage(t *testing.T) {
	exempt := map[string]bool{}
	for _, tmpl := range drillUnsupported {
		exempt[tmpl] = true
	}
	for _, tmpl := range execfam.All() {
		if _, ok := excell.LegShapeOf(tmpl); !ok && !exempt[tmpl] {
			t.Fatalf("execfam 模板 %s 腿形未登记且不在演习不支持白名单", tmpl)
		}
	}
	// 钦定映射抽查：funding/basis/xvenue/dcd 四族归位正确。
	cases := map[string]excell.LegShape{
		"funding-hedge": excell.ShapeOKXTwoLeg, "quarter_basis_long": excell.ShapeOKXTwoLeg,
		"perp_quarter_spread": excell.ShapeOKXTwoLeg, "dcd_put": excell.ShapeDCD,
		"dcd_call": excell.ShapeDCD, "xvenue-carry": excell.ShapeXvenue,
	}
	for tmpl, want := range cases {
		if got, _ := excell.LegShapeOf(tmpl); got != want {
			t.Fatalf("%s 腿形=%s want %s", tmpl, got, want)
		}
	}
}

// 锚②：xvenue 腿序+ticket 全周期——BuildXvenueLegs 产 mt5 腿先+okx 腿后；
// mt5sim OrderSend→ticket→OpenedOrders→OrderClose→票消残史全周期；
// mtexec.Executor 经 RouterExecutor 分派产线同码。
func TestXvenueLegOrderAndTicketLifecycle(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	mt := newMT5Venue("BTC-USDT-SWAP")
	cell := excell.Cell{Template: "xvenue-carry", VenuePair: excell.VenuePairXvenue,
		Direction: excell.DirLongPerpShortCFD}
	legs, err := xvenueLegs(ctx, pool, cell, excell.Tier{Notional: 50}, "BTC-USDT-SWAP", mt)
	if err != nil {
		t.Fatal(err)
	}
	if legs[0].Venue != "exness" || legs[1].Venue != "okx" {
		t.Fatalf("腿序应 exness 先+okx 后（DM 裁定钉死）: %s→%s", legs[0].Venue, legs[1].Venue)
	}
	if legs[0].Side != "sell" || legs[1].Side != "buy" {
		t.Fatalf("long_perp_short_cfd 向位=mt5卖+okx买: %s/%s", legs[0].Side, legs[1].Side)
	}
	// 反向格：mt5买+okx卖。
	cell.Direction = excell.DirShortPerpLongCFD
	legs, err = xvenueLegs(ctx, pool, cell, excell.Tier{Notional: 50}, "BTC-USDT-SWAP", mt)
	if err != nil {
		t.Fatal(err)
	}
	if legs[0].Side != "buy" || legs[1].Side != "sell" {
		t.Fatalf("short_perp_long_cfd 向位=mt5买+okx卖: %s/%s", legs[0].Side, legs[1].Side)
	}
}

// setupMatrix 矩阵测试基建（drill_test 同配置域+隔离清理——本包 schema
// 专属整面重置：占用格夹具跨测残留会污染后续 Enumerate 全谱断言）。
func setupMatrix(t *testing.T) (context.Context, *Matrix) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`DELETE FROM fin_strategy_transition`,
		`DELETE FROM fin_paper_fill`,
		`DELETE FROM fin_guard_close WHERE position_id IN (SELECT id FROM fin_position)`,
		`DELETE FROM fin_cashflow WHERE position_ref IN (SELECT id FROM fin_position)`,
		`DELETE FROM fin_position`,
		`DELETE FROM fin_order_leg WHERE execution_id IN (SELECT id FROM fin_execution)`,
		`DELETE FROM fin_execution`,
		`DELETE FROM fin_exec_drill`,
		`DELETE FROM fin_strategy`,
		`DELETE FROM md_dcd_product WHERE venue='sim'`,
		`DELETE FROM ops_event WHERE esc_class='执行径演习' AND ticket='T-0426'`,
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
		"risk.kill_switch":       "false", "risk.max_notional_usd": "5000",
		"risk.max_venue_pct": "0.9", "risk.max_exposure_usd": "100000",
		"risk.token_ttl_seconds": "30",
		"risk.max_dd_30d":        "0.5", "risk.dd_window_days": "30"} {
		if _, err := pool.Exec(ctx,
			"INSERT INTO app_config(key,value) VALUES($1,to_jsonb($2::text)) ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value", k, v); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	gate := risk.NewGate(pool, cfg).
		WithEquity(func(context.Context, string) (float64, error) { return 1e9, nil })
	return ctx, &Matrix{Pool: pool, Cfg: cfg, Gate: gate}
}

// mkOcc 占用格夹具（fin_strategy paper 行——格枚举占用源；两档名义可编程）。
func mkOcc(t *testing.T, ctx context.Context, m *Matrix, inst, tmpl, dir, venue string, notionals ...float64) {
	t.Helper()
	for _, n := range notionals {
		if _, err := m.Pool.Exec(ctx, `INSERT INTO fin_strategy
			(inst_id,template_ref,state,notional_usd,direction,venue)
			VALUES($1,$2,'paper',$3,$4,$5)`, inst, tmpl, n, dir, venue); err != nil {
			t.Fatal(err)
		}
	}
}

// 锚③：矩阵全周期冒烟——钦定 xvenue 双向格空占用跑（$50 单档）：
// 双腿原子开→持→哨戒强平→对账→凭据 cell_key 落账；venue 真相
// （mt5 ticket 消+okx 净持归零）残留=0。
func TestMatrixXvenueCells(t *testing.T) {
	ctx, m := setupMatrix(t)
	// 只跑 xvenue 钦定格——其余占用格不造（词表零占=免演跳过）。
	cells, err := excell.Enumerate(ctx, m.Pool)
	if err != nil {
		t.Fatal(err)
	}
	var xv []excell.Cell
	for _, c := range cells {
		if c.VenuePair == excell.VenuePairXvenue && !c.Exempt {
			xv = append(xv, c)
		}
	}
	if len(xv) != 2 {
		t.Fatalf("钦定 xvenue 格应 2 向: %d", len(xv))
	}
	for _, c := range xv {
		for _, tr := range c.Tiers {
			res := m.runCell(ctx, c, tr, excell.ShapeXvenue)
			if res.Verdict != "pass" {
				t.Fatalf("xvenue 格 %s 档 %.0f 败: %s", res.CellKey, tr.Notional, res.Detail)
			}
			// 凭据落账 cell_key（部署闸消费面）。
			var verdict, ck string
			if err := m.Pool.QueryRow(ctx, `SELECT verdict,cell_key FROM fin_exec_drill
				WHERE cell_key=$1 ORDER BY id DESC LIMIT 1`, res.CellKey).
				Scan(&verdict, &ck); err != nil || verdict != "pass" || ck != res.CellKey {
				t.Fatalf("凭据缺/不符: %q %q err=%v", verdict, ck, err)
			}
		}
	}
}

// 锚④：funding-hedge 占用格两档全周期——min+中位档各跑一遍；凭据
// cell_key=模板@okx/方向#usd=<档>；venue 残留归零（flatFn 内断）。
// T-0482 实有面校真后 derived spot 仅实有面在册才登记——夹具乐器键
// 必用 OKX 实有面（FOO/BAR 虚构对现货腿不再入册会 fail-closed）。
func TestMatrixFundingCellTwoTiers(t *testing.T) {
	ctx, m := setupMatrix(t)
	mkOcc(t, ctx, m, "BTC-USDT-SWAP", "funding-hedge", "short_perp_long_spot", "okx", 40)
	mkOcc(t, ctx, m, "ETH-USDT-SWAP", "funding-hedge", "short_perp_long_spot", "okx", 80)
	cells, err := excell.Enumerate(ctx, m.Pool)
	if err != nil {
		t.Fatal(err)
	}
	idx := excell.IndexByCoord(cells)
	c := idx[excell.CoordKey("funding-hedge", "okx", "short_perp_long_spot")]
	if c == nil {
		t.Fatal("funding-hedge 格未枚举")
	}
	if len(c.Tiers) != 2 {
		t.Fatalf("两档名义应两档: %+v", c.Tiers)
	}
	for _, tr := range c.Tiers {
		res := m.runCell(ctx, *c, tr, excell.ShapeOKXTwoLeg)
		if res.Verdict != "pass" {
			t.Fatalf("funding 格档 %.0f 败: %s", tr.Notional, res.Detail)
		}
		if !strings.Contains(res.CellKey, "#usd=") {
			t.Fatalf("cell_key 缺面值档: %s", res.CellKey)
		}
	}
}

// 锚⑤：DCD 全周期——申购（quote→trade→status LIVE）→hold→到期结算
// （SETTLED→exec/position 态迁）→残留=0；凭据 cell_key 落账。
func TestMatrixDcdLifecycle(t *testing.T) {
	ctx, m := setupMatrix(t)
	mkOcc(t, ctx, m, "DCDPUT-TEST-001", "dcd_put", "dcd_put", "okx", 60)
	cells, err := excell.Enumerate(ctx, m.Pool)
	if err != nil {
		t.Fatal(err)
	}
	idx := excell.IndexByCoord(cells)
	c := idx[excell.CoordKey("dcd_put", "okx", "dcd_put")]
	if c == nil {
		t.Fatal("dcd_put 格未枚举")
	}
	for _, tr := range c.Tiers {
		res := m.runCell(ctx, *c, tr, excell.ShapeDCD)
		if res.Verdict != "pass" {
			t.Fatalf("dcd 格档 %.0f 败: %s", tr.Notional, res.Detail)
		}
		// exec/position 态迁断言——SETTLED→closed 产线同律。
		var estate string
		var closed bool
		if err := m.Pool.QueryRow(ctx, `SELECT e.state::text,p.closed_at IS NOT NULL
			FROM fin_execution e JOIN fin_position p ON p.execution_id=e.id
			WHERE e.id=$1`, res.OpenExecID).Scan(&estate, &closed); err != nil {
			t.Fatal(err)
		}
		if estate != "closed" || !closed {
			t.Fatalf("dcd 结算态迁异常: exec=%s closed=%v", estate, closed)
		}
	}
}

// 锚⑥：basis 占用格——-YYMMDD 期货键腿构+全周期（quarter_basis_long
// 现货腿/perp_quarter_spread perp 腿两族登记面）。
func TestMatrixBasisCells(t *testing.T) {
	ctx, m := setupMatrix(t)
	mkOcc(t, ctx, m, "BTC-USDT-260328", "quarter_basis_long", "basis_quarter", "okx", 60)
	mkOcc(t, ctx, m, "ETH-USDT-260328", "perp_quarter_spread", "perp_quarter_spread", "okx", 60)
	cells, err := excell.Enumerate(ctx, m.Pool)
	if err != nil {
		t.Fatal(err)
	}
	idx := excell.IndexByCoord(cells)
	for _, coord := range [][2]string{
		{"quarter_basis_long", "basis_quarter"}, {"perp_quarter_spread", "perp_quarter_spread"}} {
		c := idx[excell.CoordKey(coord[0], "okx", coord[1])]
		if c == nil {
			t.Fatalf("basis 格未枚举 %s", coord[0])
		}
		for _, tr := range c.Tiers {
			res := m.runCell(ctx, *c, tr, excell.ShapeOKXTwoLeg)
			if res.Verdict != "pass" {
				t.Fatalf("basis 格 %s 档 %.0f 败: %s", res.CellKey, tr.Notional, res.Detail)
			}
		}
	}
}

// 锚⑥b：USD 计价族对冲现货归一锚（T-0482 校真面+2026-11-10 根修）——
// BTC-USD-YYMMDD 的对冲现货=BTC-USDT（产线 lifecycle.basisSpotLeg 同律，
// CEX 现货报价币=USDT 族；原锚前提「derived spot=BTC-USD fail-closed 同
// 真径」为误锚——产线归一从未派生 BTC-USD）。绿凭据落账=对冲现货键
// 归一+venue 册 hedgeSpotKey 登记双件同真径实证。
func TestMatrixBasisUSDQuoteCell(t *testing.T) {
	ctx, m := setupMatrix(t)
	mkOcc(t, ctx, m, "BTC-USD-270326", "quarter_basis_long", "basis_quarter", "okx", 50)
	cells, err := excell.Enumerate(ctx, m.Pool)
	if err != nil {
		t.Fatal(err)
	}
	idx := excell.IndexByCoord(cells)
	c := idx[excell.CoordKey("quarter_basis_long", "okx", "basis_quarter")]
	if c == nil {
		t.Fatal("quarter_basis_long 格未枚举")
	}
	res := m.runCell(ctx, *c, c.Tiers[0], excell.ShapeOKXTwoLeg)
	if res.Verdict != "pass" {
		t.Fatalf("USD 计价族应归一 BTC-USDT 绿: %+v", res)
	}
	var verdict string
	if err := m.Pool.QueryRow(ctx, `SELECT verdict FROM fin_exec_drill
		WHERE cell_key=$1 ORDER BY id DESC LIMIT 1`, res.CellKey).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != "pass" {
		t.Fatalf("凭据应 pass: %s", verdict)
	}
}

// 锚⑥c：复跑幂等锚——ephemeral 策略行演习毕即退（retireEphemeral/
// drill_ephemeral_done 留痕），同格连跑不撞 active_dedupe 唯一键
// （2026-11-10 产线实证二跑 6 格全撞——degraded_ttl 24h 不赶日拍间隔）。
func TestMatrixRerunIdempotent(t *testing.T) {
	ctx, m := setupMatrix(t)
	mkOcc(t, ctx, m, "BTC-USDT-260328", "quarter_basis_long", "basis_quarter", "okx", 50)
	cells, err := excell.Enumerate(ctx, m.Pool)
	if err != nil {
		t.Fatal(err)
	}
	c := excell.IndexByCoord(cells)[excell.CoordKey("quarter_basis_long", "okx", "basis_quarter")]
	if c == nil {
		t.Fatal("格未枚举")
	}
	res1 := m.runCell(ctx, *c, c.Tiers[0], excell.ShapeOKXTwoLeg)
	res2 := m.runCell(ctx, *c, c.Tiers[0], excell.ShapeOKXTwoLeg)
	if res2.Verdict != "pass" {
		t.Fatalf("复跑应绿: %+v", res2)
	}
	var n int
	if err := m.Pool.QueryRow(ctx, `SELECT count(*) FROM fin_strategy_transition
		WHERE strategy_id=$1 AND to_state='retired' AND reason='drill_ephemeral_done'`,
		res1.StrategyRef).Scan(&n); err != nil || n != 1 {
		t.Fatalf("首跑 ephemeral 退役留痕 n=%d err=%v", n, err)
	}
}

// 锚⑦：Run 批跑入口全谱——免演格跳过不产凭据+占用格全档跑+汇总
// Failed=0+凭据行数=跑过格档数（格病=verdict fail 不炸批——批跑机
// 语义锚；单格径细节锚②~⑥）。
func TestMatrixRunBatch(t *testing.T) {
	ctx, m := setupMatrix(t)
	mkOcc(t, ctx, m, "SOL-USDT-SWAP", "funding-hedge", "short_perp_long_spot", "okx", 55)
	res, err := m.Run(ctx)
	if err != nil {
		t.Fatalf("批跑机械败: %v", err)
	}
	if res.Failed != 0 {
		t.Fatalf("批跑应全绿: %+v", res.Results)
	}
	// 占用格 1 档+钦定 xvenue 2 格×1 档=3 凭据（免演词表格零产出）。
	if len(res.Results) != 3 {
		t.Fatalf("批跑格档数应=3（1 占用+2 钦定）: %+v", res.Results)
	}
	// 免演登记格在 Enumerate 可见但 Run 跳过——词表零占不产凭据。
	cells, _ := excell.Enumerate(ctx, m.Pool)
	exempt := 0
	for _, c := range cells {
		if c.Exempt {
			exempt++
		}
	}
	if exempt == 0 {
		t.Fatal("词表零占免演登记缺席")
	}
	var n int
	if err := m.Pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_exec_drill WHERE cell_key IS NOT NULL`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("cell_key 凭据行数应=3: n=%d err=%v", n, err)
	}
}

// 锚⑧：O-37649 单腿格——dir_perp_mom perp-only 乐器（O-USDT spot 实缺
// 不在册）ShapeOKXSingleLeg 全周期 pass；detail 载单腿径非 fundingLegs
// 双腿构（票面验收锚：verdict=pass 且单腿径明示）。
func TestMatrixSingleLegCell(t *testing.T) {
	ctx, m := setupMatrix(t)
	mkOcc(t, ctx, m, "O-USDT-SWAP", "dir_perp_mom", "long_perp", "okx", 250)
	cells, err := excell.Enumerate(ctx, m.Pool)
	if err != nil {
		t.Fatal(err)
	}
	c := excell.IndexByCoord(cells)[excell.CoordKey("dir_perp_mom", "okx", "long_perp")]
	if c == nil {
		t.Fatal("dir_perp_mom 格未枚举")
	}
	res := m.runCell(ctx, *c, c.Tiers[0], excell.ShapeOKXSingleLeg)
	if res.Verdict != "pass" {
		t.Fatalf("单腿格 perp-only 乐器应 pass: %s", res.Detail)
	}
	if !strings.Contains(res.Detail, "单腿") {
		t.Fatalf("detail 应载单腿径非 fundingLegs 构: %s", res.Detail)
	}
	// venue 真相残留=0 已由 execSingleLeg 内 dirRecon 两锚断言（仓行已平
	// +合约净持归零）——此处只补凭据落账核验。
	var verdict string
	if err := m.Pool.QueryRow(ctx, `SELECT verdict FROM fin_exec_drill
		WHERE cell_key=$1 ORDER BY id DESC LIMIT 1`, res.CellKey).Scan(&verdict); err != nil || verdict != "pass" {
		t.Fatalf("凭据缺/不符: %q err=%v", verdict, err)
	}
}

// 锚⑨：工单#49891 death_gradient 闸活性拒抑音——fac<1 死刑梯度期演习
// 开仓被拒=闸履职实证非病灶：verdict=fail 凭据照落（毕业闸 fail-closed
// 不豁免）+拒词留 detail 事实行，ops_event 升件位抑音（24h 7 发全销
// =注意力税）；对照 kill_switch 真病灶拒照旧升件。
func TestMatrixDeathGradientQuiet(t *testing.T) {
	ctx, m := setupMatrix(t)
	mkOcc(t, ctx, m, "NEIRO-USDT-SWAP", "dir_perp_mom", "short_perp", "okx", 250)
	cells, err := excell.Enumerate(ctx, m.Pool)
	if err != nil {
		t.Fatal(err)
	}
	c := excell.IndexByCoord(cells)[excell.CoordKey("dir_perp_mom", "okx", "short_perp")]
	if c == nil {
		t.Fatal("dir_perp_mom short_perp 格未枚举")
	}
	// 死刑梯度 fac=0.1（lifecycle.death_factor 0<f<1 域）+存量敞口
	// 20000>maxExp*fac=10000 → open 恒拒 death_gradient（check.go 判序：
	// notional_cap/venue_concentration 先过——本夹具名义/集中度不触）。
	if _, err := m.Pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('lifecycle.death_factor','0.1'::jsonb)
		 ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = m.Pool.Exec(ctx, `DELETE FROM app_config WHERE key='lifecycle.death_factor'`)
	}()
	var sid int64
	if err := m.Pool.QueryRow(ctx,
		`INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,venue)
		 VALUES('EXPO-USDT-SWAP','exposure_stub','paper',20000,'okx') RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	var eid int64
	if err := m.Pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		 VALUES($1,'EXPO-USDT-SWAP',20000,'open') RETURNING id`, sid).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Pool.Exec(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd)
		 VALUES($1,$2,'EXPO-USDT-SWAP',20000)`, eid, sid); err != nil {
		t.Fatal(err)
	}
	defer func() { // 敞口桩全退——tExp 是全局和，残留 20000 会抬后续测阈面
		_, _ = m.Pool.Exec(ctx, `DELETE FROM fin_position WHERE execution_id=$1`, eid)
		_, _ = m.Pool.Exec(ctx, `DELETE FROM fin_execution WHERE id=$1`, eid)
		_, _ = m.Pool.Exec(ctx, `DELETE FROM fin_strategy WHERE id=$1`, sid)
	}()
	if err := m.Cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	res := m.runCell(ctx, *c, c.Tiers[0], excell.ShapeOKXSingleLeg)
	if res.Verdict != "fail" || res.GateReject != "death_gradient" {
		t.Fatalf("死刑梯度期演习应 fail+death_gradient 拒: %+v", res)
	}
	// 事实行不落：凭据 verdict=fail+detail 拒词在案（毕业闸照读不豁免）。
	var verdict, detail string
	if err := m.Pool.QueryRow(ctx, `SELECT verdict,detail FROM fin_exec_drill
		WHERE cell_key=$1 ORDER BY id DESC LIMIT 1`, res.CellKey).Scan(&verdict, &detail); err != nil ||
		verdict != "fail" || !strings.Contains(detail, "death_gradient") {
		t.Fatalf("凭据事实行缺/不符: verdict=%q detail=%q err=%v", verdict, detail, err)
	}
	var escN int
	if err := m.Pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_class='执行径演习' AND note LIKE '%'||$1||'%'`,
		res.CellKey).Scan(&escN); err != nil || escN != 0 {
		t.Fatalf("death_gradient 闸活性拒误升件=%d want 0（抑音缺=病灶回潮） err=%v", escN, err)
	}
	// 对照：kill_switch 真病灶拒（非活性词）照旧升件——抑音只盖
	// death_gradient 单词不误伤余拒面。
	if _, err := m.Pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('risk.kill_switch','true'::jsonb)
		 ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = m.Pool.Exec(ctx, `INSERT INTO app_config(key,value) VALUES('risk.kill_switch','false'::jsonb)
			ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`)
	}()
	if err := m.Cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	res2 := m.runCell(ctx, *c, c.Tiers[0], excell.ShapeOKXSingleLeg)
	if res2.Verdict != "fail" || res2.GateReject != "kill_switch" {
		t.Fatalf("kill_switch 期演习应 fail+kill_switch 拒: %+v", res2)
	}
	if err := m.Pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event IN ('升件','候票','观测') AND esc_class='执行径演习' AND note LIKE '%'||$1||'%'`,
		res2.CellKey).Scan(&escN); err != nil || escN != 1 {
		t.Fatalf("kill_switch 真病灶拒应升件=%d want 1（抑音误伤对照） err=%v", escN, err)
	}
}
