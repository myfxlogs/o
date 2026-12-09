package main

// O-71170 DCD PnL 归因+shadow 族桩测：
// ①ordId 确证链现金腿写 position_ref；②productId 歧义 fail-closed 不猜
// +审计行；③productId 唯一 open 仓兜底；④settle 拆本金/息腿 position_ref
// 一致（含已平仓仓——ordId 精确键不受 state 过滤）；⑤dcd:okx:tier2
// shadow 族枚举/证据/实配读面（历史 NULL 腿经凭据链可溯）。

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
	"o/internal/portfolio/allocin"
	"o/internal/store/pgstore"
	"o/internal/trading/okxexec"
)

// dcdAttrExecPos 种 exec/position 对（venue_ord_id 可空——productId
// 兜底径原料；state 直落——closed 仓归因边案原料）。
func dcdAttrExecPos(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	ordID, instID, state string) (eid, pid int64) {
	t.Helper()
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state,venue_ord_id)
		VALUES($1,50,$2,NULLIF($3,'')) RETURNING id`, instID, state, ordID).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd,state)
		VALUES($1,$2,50,$3) RETURNING id`, eid, instID, state).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return
}

// 案 a：ordId→exec→position 确证链——baseline 申购腿 position_ref=pid。
func TestDcdBaselinePosRefOrdid(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	_, pid := dcdAttrExecPos(t, ctx, pool, "ORD-A1", "AAA-USDT-261231-1-P", "open")
	od := okxexec.DcdOrder{OrdID: "ORD-A1", ProductID: "AAA-USDT-261231-1-P",
		NotionalCcy: "USDT", NotionalSz: "50", CTime: "1767225600000"}
	if err := dcdBaselineWrite(ctx, pool, od); err != nil {
		t.Fatal(err)
	}
	var pref *int64
	if err := pool.QueryRow(ctx, `SELECT position_ref FROM fin_cashflow
		WHERE kind='dcd_out' AND source_ref IN
		(SELECT id FROM fin_risk_decision WHERE intent->>'ordId'='ORD-A1')`).Scan(&pref); err != nil {
		t.Fatal(err)
	}
	if pref == nil || *pref != pid {
		t.Fatalf("position_ref=%v want %d（ordId 确证链）", pref, pid)
	}
}

// 案 b：productId 歧义——两 open 仓同 inst_id 且 ordId 无配→不猜仓
// position_ref=NULL+同事务 dcd_cash_attr_ambig 审计行。
func TestDcdBaselinePosRefAmbig(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	dcdAttrExecPos(t, ctx, pool, "", "BBB-USDT-261231-1-P", "open")
	dcdAttrExecPos(t, ctx, pool, "", "BBB-USDT-261231-1-P", "open")
	od := okxexec.DcdOrder{OrdID: "ORD-B1", ProductID: "BBB-USDT-261231-1-P",
		NotionalCcy: "USDT", NotionalSz: "50", CTime: "1767225600000"}
	if err := dcdBaselineWrite(ctx, pool, od); err != nil {
		t.Fatal(err)
	}
	var pref *int64
	if err := pool.QueryRow(ctx, `SELECT position_ref FROM fin_cashflow
		WHERE kind='dcd_out' AND source_ref IN
		(SELECT id FROM fin_risk_decision WHERE intent->>'ordId'='ORD-B1')`).Scan(&pref); err != nil {
		t.Fatal(err)
	}
	if pref != nil {
		t.Fatalf("歧义仓位被猜挂 position_ref=%d（违例 fail-closed）", *pref)
	}
	var esc bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM ops_event
		WHERE esc_class='dcd_cash_attr_ambig' AND esc_scope='ORD-B1')`).Scan(&esc); err != nil || !esc {
		t.Fatalf("歧义审计行缺席: %v", err)
	}
}

// 案 c：productId 唯一 open 仓兜底——ordId 无配但单 open 仓同 inst_id
// →position_ref=pid（venue_ord_id 缺位的过渡径）。
func TestDcdBaselinePosRefProductFallback(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	_, pid := dcdAttrExecPos(t, ctx, pool, "", "CCC-USDT-261231-1-P", "open")
	od := okxexec.DcdOrder{OrdID: "ORD-C1", ProductID: "CCC-USDT-261231-1-P",
		NotionalCcy: "USDT", NotionalSz: "50", CTime: "1767225600000"}
	if err := dcdBaselineWrite(ctx, pool, od); err != nil {
		t.Fatal(err)
	}
	var pref *int64
	if err := pool.QueryRow(ctx, `SELECT position_ref FROM fin_cashflow
		WHERE kind='dcd_out' AND source_ref IN
		(SELECT id FROM fin_risk_decision WHERE intent->>'ordId'='ORD-C1')`).Scan(&pref); err != nil {
		t.Fatal(err)
	}
	if pref == nil || *pref != pid {
		t.Fatalf("position_ref=%v want %d（productId 兜底）", pref, pid)
	}
}

// 案 d：settle 拆本金/息——两腿同 position_ref；仓已 closed 仍经
// ordId 精确键归因（结算腿写于仓收敛后，state 过滤会错失）。
func TestDcdSettlePosRefSplit(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	_, pid := dcdAttrExecPos(t, ctx, pool, "ORD-D1", "DDD-USDT-261231-1-P", "open")
	// FSM 闸：closed 必带 closed_at——先落时标再迁终态（结算腿写于
	// 仓收敛后形态）。
	if _, err := pool.Exec(ctx, `UPDATE fin_position SET closed_at=now(),state='closed' WHERE id=$1`, pid); err != nil {
		t.Fatal(err)
	}
	od := okxexec.DcdOrder{OrdID: "ORD-D1", ProductID: "DDD-USDT-261231-1-P",
		State: "settled", NotionalCcy: "USDT", NotionalSz: "50",
		SettleCcy: "USDT", SettleSz: "50.5", YieldCcy: "USDT", YieldSz: "0.5",
		SettleTime: "1767312000000", SettledTime: "1767312000000"}
	if err := dcdSettleWrite(ctx, pool, od); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT kind,amount::float8,position_ref
		FROM fin_cashflow WHERE source_ref IN
		(SELECT id FROM fin_risk_decision WHERE intent->>'ordId'='ORD-D1')
		ORDER BY kind`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]float64{}
	var refs []*int64
	for rows.Next() {
		var k string
		var a float64
		var r *int64
		if err := rows.Scan(&k, &a, &r); err != nil {
			t.Fatal(err)
		}
		got[k] = a
		refs = append(refs, r)
	}
	if len(got) != 2 || got["dcd_in"] != 50 || got["interest"] != 0.5 {
		t.Fatalf("拆腿失真: %v", got)
	}
	if len(refs) != 2 {
		t.Fatalf("腿行数=%d want 2", len(refs))
	}
	for _, r := range refs {
		if r == nil || *r != pid {
			t.Fatalf("腿 position_ref 不一致/缺席: %v want %d", r, pid)
		}
	}
}

// 案 e：dcd:okx:tier2 shadow 族——枚举在证+证据附注+历史 NULL 腿经
// 凭据链可溯+allocin risk 维+ashActual 实配=本金占用。
func TestDcdShadowFamily(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "md"); err != nil {
		t.Fatal(err)
	}
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	var sref int64
	if err := pool.QueryRow(ctx, `SELECT id FROM fin_strategy
		WHERE template_ref='earn_tier2' ORDER BY id LIMIT 1`).Scan(&sref); err != nil {
		t.Fatalf("伞策略行缺席: %v", err)
	}
	// 伞下仓+exec（ordId 确证）
	eid, pid := dcdAttrExecPos(t, ctx, pool, "ORD-E1", "EEE-USDT-261231-1-P", "open")
	if _, err := pool.Exec(ctx, `UPDATE fin_position SET strategy_ref=$1 WHERE id=$2`, sref, pid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE fin_execution SET strategy_ref=$1 WHERE id=$2`, sref, eid); err != nil {
		t.Fatal(err)
	}
	// 历史形态腿：position_ref=NULL+source_ref=凭据(ordId)——链溯径
	var credID int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen,kind)
		VALUES('{"op":"dcd_baseline","ordId":"ORD-E1","productId":"EEE-USDT-261231-1-P"}'::jsonb,
		'allow','transfer',1,'open') RETURNING id`).Scan(&credID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cashflow(kind,venue,ccy,amount,
		source_ref,source_table,occurred_at,account_id)
		VALUES('dcd_out','okx','USDT',-450,$1,'fin_risk_decision',$2,'okx:funding')`,
		credID, time.Now().UTC().Add(-24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	svc := coreService{pool: pool}
	// 枚举：dcd:okx:tier2 在列且 act=3（非终态仓在持）
	subs, err := svc.evlSubjects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var found *evlSubj
	for i := range subs {
		if subs[i].key == "dcd:okx:tier2" {
			found = &subs[i]
		}
	}
	if found == nil {
		t.Fatal("dcd:okx:tier2 未入族枚举")
	}
	if found.act != 3 {
		t.Fatalf("act=%d want 3（非终态仓在持）", found.act)
	}
	// 证据：腿日序列+附注段 dep/npos/dw 机读
	in, extra, err := svc.evlDcdTier2Evidence(ctx, "dcd:okx:tier2",
		evladderCfg{windowDay: 90}, map[string]int{}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if in.Stat.ClosedN != 1 {
		t.Fatalf("ClosedN=%d want 1（链溯腿活跃日）", in.Stat.ClosedN)
	}
	for _, want := range []string{"dep=50", "npos=1", "dw=50", "dout=-450"} {
		if !strings.Contains(extra, want) {
			t.Fatalf("附注段缺 %q: %s", want, extra)
		}
	}
	// allocin 六维：risk=worst_loss 50/dep=50、net=usd_day 样本在
	ain := allocin.In{}
	svc.ainDcdTier2In(ctx, evlSubj{key: "dcd:okx:tier2"}, &ain, ainCfg{},
		evladderCfg{windowDay: 90})
	if ain.RUnitUSD != 50 || ain.UnitNotionalUSD != 50 {
		t.Fatalf("risk 维失真: runit=%v unot=%v", ain.RUnitUSD, ain.UnitNotionalUSD)
	}
	if ain.NetState != "" {
		t.Fatalf("net state=%q want ok", ain.NetState)
	}
	// allocshadow 实配=本金占用
	act, err := svc.ashActual(ctx, "dcd:okx:tier2", map[string]bool{"USDT": true})
	if err != nil || act != 50 {
		t.Fatalf("ashActual=%v err=%v want 50", act, err)
	}
}
