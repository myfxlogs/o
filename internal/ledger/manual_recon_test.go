package ledger

// manual_recon_test.go —— O-70340 外部手动操作自动归因环锚：
// ①$758 实案回放——bill 投影+升件 note→attributed+销案行；
// ②歧义/额不配/多户→escalated 禁强归因（fail-safe 方向钉死）；
// ③O 排除双闸（position_ref/clOrdId 命中）→证据不入和；
// ④未投影账单/非本位键/仓位证据/MT5 互证各归各 verdict。

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// mrBill 造 venue bill+cashflow 投影对（OKX 账单→fin_cashflow 投影
// 同 ingest 形——source_ref=bill 行 id，raw.clOrdId 可空=手动）。
func mrBill(t *testing.T, ctx context.Context, r *Runner,
	billID, kind, acct, ccy string, amt float64, clOrdID *string, at time.Time) int64 {
	t.Helper()
	raw := `{"clOrdId":""}`
	if clOrdID != nil {
		raw = fmt.Sprintf(`{"clOrdId":"%s"}`, *clOrdID)
	}
	var bid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,pnl,raw)
		VALUES($1,$2,'BTC-USDT-SWAP','SWAP',$3,'2','3',$4,0,$5,$6) RETURNING id`,
		billID, at, ccy, amt, amt, raw).Scan(&bid); err != nil {
		t.Fatalf("bill 写败 %s: %v", billID, err)
	}
	var cfid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,account_id,position_ref,source_ref,source_table,occurred_at)
		VALUES($1,'okx',$2,$3,$4,NULL,$5,'fin_venue_bill',$6) RETURNING id`,
		kind, ccy, amt, acct, bid, at).Scan(&cfid); err != nil {
		t.Fatalf("cashflow 写败 %s: %v", billID, err)
	}
	return bid
}

// mrEsc 栽未销对账升件行（note=alertLedgerDiff 尾段机读形）。
func mrEsc(t *testing.T, ctx context.Context, r *Runner,
	scope, note string, age time.Duration) int64 {
	t.Helper()
	var id int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO ops_event(seat,event,ticket,note,esc_class,esc_scope,ts)
		VALUES('探测席','升件','',$1,'对账',$2,now()-$3::interval) RETURNING id`,
		note, scope, fmt.Sprintf("%d seconds", int64(age/time.Second))).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func mrReconRow(t *testing.T, ctx context.Context, r *Runner, escID int64) (verdict, kind, acct, note string) {
	t.Helper()
	err := r.pool.QueryRow(ctx, `SELECT verdict,kind,COALESCE(account_id,''),COALESCE(note,'')
		FROM fin_manual_recon WHERE esc_id=$1 ORDER BY id DESC LIMIT 1`, escID).
		Scan(&verdict, &kind, &acct, &note)
	if err != nil {
		return "", "", "", ""
	}
	return
}

func mrResolveRows(t *testing.T, ctx context.Context, r *Runner, escID int64) int {
	t.Helper()
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event x
		WHERE x.note ~ ('升件#'||$1||'([^0-9]|$)')`, fmt.Sprintf("%d", escID)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func strPtr(s string) *string { return &s }

// $758 实案回放——ops_event #75723 同构：OKX USDT venue 现读 2411.7319
// vs 账本净 1653.6003=差 $758.13；三笔 trade_pnl+三笔 fee 投影和
// ≈signed 差、单账户 okx:trading、raw.clOrdId 空=手动域。
func TestManualRecon758Replay(t *testing.T) {
	ctx, r := setup(t)
	at := time.Now().Add(-50 * time.Minute)
	for i, amt := range []float64{752.3427690635451, 3.8061185618729096, 2.53741237458194} {
		mrBill(t, ctx, r, fmt.Sprintf("758-PNL-%d", i), "trade_pnl", "okx:trading", "USDT", amt, nil, at)
	}
	for i, amt := range []float64{-0.550095264, -0.002782944, -0.001855296} {
		mrBill(t, ctx, r, fmt.Sprintf("758-FEE-%d", i), "fee", "okx:trading", "USDT", amt, nil, at)
	}
	note := `对账/ledger_diff_okx_USDT: OKX USDT 账实差 $758.13——App实存 交易户 ` +
		`2411.73=合计2411.73 vs 账本记 1653.60；差额构成：无豁免条目——豁后残差 ` +
		`$758.13>允许差 $0.50，待定性，取证底稿见下段——账实差 $758.13` +
		`（容差 $0.50+已定性豁免 $0.00；venue 现读 2411.7319 vs 账本净 1653.6003）`
	escID := mrEsc(t, ctx, r, "ledger_diff_okx_USDT", note, time.Hour)

	e := manualEsc{ID: escID, Scope: "ledger_diff_okx_USDT", Note: note,
		Ts: time.Now().Add(-time.Hour)}
	if err := r.manualReconEval(ctx, e); err != nil {
		t.Fatalf("归因评估败: %v", err)
	}
	verdict, kind, acct, _ := mrReconRow(t, ctx, r, escID)
	if verdict != "attributed" || kind != "manual_close" || acct != "okx:trading" {
		t.Fatalf("$758 回放判定错 verdict=%q kind=%q acct=%q——应 attributed/manual_close/okx:trading",
			verdict, kind, acct)
	}
	if n := mrResolveRows(t, ctx, r, escID); n == 0 {
		t.Fatal("attributed 未引「升件#id」销案行——升件仍挂未决")
	}
	// 幂等——同 sig 重评不重复落判定行不重复销。
	if err := r.manualReconEval(ctx, e); err != nil {
		t.Fatalf("重评败: %v", err)
	}
	var cnt int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_manual_recon WHERE esc_id=$1`,
		escID).Scan(&cnt); err != nil || cnt != 1 {
		t.Fatalf("同 sig 重评落 %d 行判定（应=1）", cnt)
	}
	if n := mrResolveRows(t, ctx, r, escID); n != 1 {
		t.Fatalf("销案行 %d 条（应=1——引证闸防重复销）", n)
	}
}

// 歧义案——流和≠符号差：真差嫌疑禁强归因=escalated 留审零销案。
func TestManualReconAmbiguousSum(t *testing.T) {
	ctx, r := setup(t)
	at := time.Now().Add(-50 * time.Minute)
	mrBill(t, ctx, r, "AMB-1", "trade_pnl", "okx:trading", "USDT", 100.0, nil, at)
	note := `对账/ledger_diff_okx_USDT: OKX USDT 账实差 $758.13——venue 现读 2411.7319 vs 账本净 1653.6003`
	escID := mrEsc(t, ctx, r, "ledger_diff_okx_USDT", note, time.Hour)
	e := manualEsc{ID: escID, Scope: "ledger_diff_okx_USDT", Note: note,
		Ts: time.Now().Add(-time.Hour)}
	if err := r.manualReconEval(ctx, e); err != nil {
		t.Fatalf("评估败: %v", err)
	}
	verdict, _, _, _ := mrReconRow(t, ctx, r, escID)
	if verdict != "escalated" {
		t.Fatalf("和≠差 verdict=%q——应 escalated（禁强归因）", verdict)
	}
	if n := mrResolveRows(t, ctx, r, escID); n != 0 {
		t.Fatal("歧义案产生销案行——fail-safe 方向破")
	}
}

// 多账户歧义——两户流和均≈差额=禁强归因。
func TestManualReconMultiAccount(t *testing.T) {
	ctx, r := setup(t)
	at := time.Now().Add(-50 * time.Minute)
	mrBill(t, ctx, r, "MA-1", "trade_pnl", "okx:trading", "USDT", 758.0, nil, at)
	mrBill(t, ctx, r, "MA-2", "trade_pnl", "okx:dcd", "USDT", 758.0, nil, at)
	note := `对账/ledger_diff_okx_USDT: OKX USDT 账实差 $758.13——venue 现读 2411.7319 vs 账本净 1653.6003`
	escID := mrEsc(t, ctx, r, "ledger_diff_okx_USDT", note, time.Hour)
	e := manualEsc{ID: escID, Scope: "ledger_diff_okx_USDT", Note: note,
		Ts: time.Now().Add(-time.Hour)}
	if err := r.manualReconEval(ctx, e); err != nil {
		t.Fatalf("评估败: %v", err)
	}
	verdict, kind, _, note := mrReconRow(t, ctx, r, escID)
	if verdict != "escalated" || kind != "mixed" {
		t.Fatalf("多户歧义 verdict=%q kind=%q note=%q——应 escalated/mixed", verdict, kind, note)
	}
}

// O 排除双闸——position_ref 非空（已归仓 O 仓）∧ clOrdId 命中
// fin_order_leg 的 bill 流不入外部证据集。
func TestManualReconOExclusion(t *testing.T) {
	ctx, r := setup(t)
	at := time.Now().Add(-50 * time.Minute)
	// O 腿链：execution→position→cashflow position_ref 非空。
	var xid, pid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('BTC-USDT-SWAP',100,'open') RETURNING id`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd,closed_at)
		VALUES($1,'BTC-USDT-SWAP',100,now()) RETURNING id`, xid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := Post(ctx, r.pool, Entry{Kind: "trade_pnl", Venue: "okx", Ccy: "USDT",
		Amount: 758.0, AccountID: "okx:trading", PositionRef: &pid,
		SourceRef: 9001, SourceTable: "fin_order_leg"}); err != nil {
		t.Fatal(err)
	}
	// clOrdId 命中 fin_order_leg 的 bill 流。
	var xid2 int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state)
		VALUES('ETH-USDT-SWAP',50,'open') RETURNING id`).Scan(&xid2); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state)
		VALUES($1,1,'cl-o-excl','okx','sell','ETH-USDT-SWAP',1,'filled')`, xid2); err != nil {
		t.Fatal(err)
	}
	mrBill(t, ctx, r, "OEX-1", "trade_pnl", "okx:trading", "USDT", 758.0, strPtr("cl-o-excl"), at)
	note := `对账/ledger_diff_okx_USDT: OKX USDT 账实差 $758.13——venue 现读 2411.7319 vs 账本净 1653.6003`
	escID := mrEsc(t, ctx, r, "ledger_diff_okx_USDT", note, time.Hour)
	e := manualEsc{ID: escID, Scope: "ledger_diff_okx_USDT", Note: note,
		Ts: time.Now().Add(-time.Hour)}
	if err := r.manualReconEval(ctx, e); err != nil {
		t.Fatalf("评估败: %v", err)
	}
	verdict, _, _, _ := mrReconRow(t, ctx, r, escID)
	if verdict == "attributed" {
		t.Fatal("O 自执行流入和判 attributed——O 排除双闸破=假账面")
	}
	var ev string
	if err := r.pool.QueryRow(ctx, `SELECT evidence::text FROM fin_manual_recon
		WHERE esc_id=$1 ORDER BY id DESC LIMIT 1`, escID).Scan(&ev); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ev, `"flows":[{`) {
		t.Fatalf("O 流混入证据集——双闸失效 evidence=%s", ev[:min(200, len(ev))])
	}
}

// 未投影账单——trade 族 bill 无 cashflow 投影=ingest 缺口嫌疑→escalated。
func TestManualReconUnbookedBill(t *testing.T) {
	ctx, r := setup(t)
	at := time.Now().Add(-50 * time.Minute)
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,sub_type,bal_chg,fee,pnl,raw)
		VALUES('UNB-1',$1,'BTC-USDT-SWAP','SWAP','USDT','2','3',0,0,758.13,'{}')`, at); err != nil {
		t.Fatal(err)
	}
	note := `对账/ledger_diff_okx_USDT: OKX USDT 账实差 $758.13——venue 现读 2411.7319 vs 账本净 1653.6003`
	escID := mrEsc(t, ctx, r, "ledger_diff_okx_USDT", note, time.Hour)
	e := manualEsc{ID: escID, Scope: "ledger_diff_okx_USDT", Note: note,
		Ts: time.Now().Add(-time.Hour)}
	if err := r.manualReconEval(ctx, e); err != nil {
		t.Fatalf("评估败: %v", err)
	}
	verdict, _, _, _ := mrReconRow(t, ctx, r, escID)
	if verdict != "escalated" {
		t.Fatalf("未投影账单 verdict=%q——应 escalated（ingest 缺口显形不代写）", verdict)
	}
}

// 非本位键——BTC scope 自动归因不启用=escalated 留审。
func TestManualReconNonBase(t *testing.T) {
	ctx, r := setup(t)
	note := `对账/ledger_diff_okx_BTC: OKX BTC 账实差 0.0123 BTC——venue 现读 1.5 vs 账本净 1.4877`
	escID := mrEsc(t, ctx, r, "ledger_diff_okx_BTC", note, time.Hour)
	e := manualEsc{ID: escID, Scope: "ledger_diff_okx_BTC", Note: note,
		Ts: time.Now().Add(-time.Hour)}
	if err := r.manualReconEval(ctx, e); err != nil {
		t.Fatalf("评估败: %v", err)
	}
	verdict, _, _, _ := mrReconRow(t, ctx, r, escID)
	if verdict != "escalated" {
		t.Fatalf("非本位键 verdict=%q——应 escalated", verdict)
	}
}

// 仓位证据案——册外仓在账无现金流=upl 浮盈域→escalated manual_open。
func TestManualReconPositionOnly(t *testing.T) {
	ctx, r := setup(t)
	at := time.Now().Add(-50 * time.Minute)
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_external_position
		(venue,account_id,inst_id,dedup_key,pos_side,dir,pos,state,opened_at)
		VALUES('okx','okx:trading','BTC-USDT-SWAP','BTC-USDT-SWAP|long','long','long',0.5,'open',$1)`, at); err != nil {
		t.Fatal(err)
	}
	note := `对账/ledger_diff_okx_USDT: OKX USDT 账实差 $758.13——venue 现读 2411.7319 vs 账本净 1653.6003`
	escID := mrEsc(t, ctx, r, "ledger_diff_okx_USDT", note, time.Hour)
	e := manualEsc{ID: escID, Scope: "ledger_diff_okx_USDT", Note: note,
		Ts: time.Now().Add(-time.Hour)}
	if err := r.manualReconEval(ctx, e); err != nil {
		t.Fatalf("评估败: %v", err)
	}
	verdict, kind, _, _ := mrReconRow(t, ctx, r, escID)
	if verdict != "escalated" || kind != "manual_open" {
		t.Fatalf("仓位证据案 verdict=%q kind=%q——应 escalated/manual_open", verdict, kind)
	}
}

// MT5 deal 腿互证——mt5_deal trade_pnl 须 fin_venue_position 手动仓
// 同账户±15min 实证才计 manual；无互证=other 桶不入和。
func TestManualReconMT5Corroboration(t *testing.T) {
	ctx, r := setup(t)
	at := time.Now().Add(-50 * time.Minute)
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_account(account_id,venue,account_no,alias,ccy,sub_type,state)
		VALUES('exr:main','exr','3001157','EXR','USD','main','active')`); err != nil {
		t.Fatal(err)
	}
	note := `对账/ledger_diff_exr_USD: EXR USD 账实差 $758.13——venue 现读 2411.7319 vs 账本净 1653.6003`
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,account_id,source_ref,source_table,occurred_at)
		VALUES('trade_pnl','exr','USD',758.13,'exr:main',99001,'mt5_deal',$1)`, at); err != nil {
		t.Fatal(err)
	}
	escID := mrEsc(t, ctx, r, "ledger_diff_exr_USD", note, time.Hour)
	e := manualEsc{ID: escID, Scope: "ledger_diff_exr_USD", Note: note,
		Ts: time.Now().Add(-time.Hour)}
	if err := r.manualReconEval(ctx, e); err != nil {
		t.Fatalf("评估败: %v", err)
	}
	verdict, _, _, _ := mrReconRow(t, ctx, r, escID)
	if verdict == "attributed" {
		t.Fatal("无互证 MT5 deal 判 attributed——互证闸破=O deal 误归外部")
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_venue_position
		(account_id,venue,ticket,symbol,side,lots,state,open_ts,close_ts,realized)
		VALUES('exr:main','exr','T-758','BTCUSD','sell',0.1,'closed',$1,$2,758.13)`,
		at.Add(-time.Hour), at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := r.manualReconEval(ctx, e); err != nil {
		t.Fatalf("互证重评败: %v", err)
	}
	verdict, kind, acct, _ := mrReconRow(t, ctx, r, escID)
	if verdict != "attributed" || kind != "manual_close" || acct != "exr:main" {
		t.Fatalf("MT5 互证案 verdict=%q kind=%q acct=%q——应 attributed/manual_close/exr:main",
			verdict, kind, acct)
	}
}
