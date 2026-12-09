package ledger

import (
	"context"
	"errors"
	"testing"
)

// O-97743：okx 交易户账户域键缺席+台账有量=部分推送帧（event_update
// 只载变动币种）缺席币种嫌疑——REST /account/balance 兜底取证三态：
// REST 有值按实读不判差（phantom 根修）/REST 证实缺席照报真差/
// 取证败让位不判（不得写 0 假差）。
func TestReconcileOKXAbsentCcyRESTVerify(t *testing.T) {
	ctx, r := setup(t)
	// wl 键 {okx:trading,TSTX}——持仓腿基币入册（SATS phantom 同构：
	// 台账有量币种不在 venue 帧 details）。时间戳老化避开在途窗。
	var xid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,notional_usd,state,created_at)
		VALUES('TSTX-E',100,'open',now()-interval '1 hour') RETURNING id`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_position(execution_id,inst_id,notional_usd,opened_at)
		VALUES($1,'TSTX-USD-SWAP',100,now()-interval '1 hour')`, xid); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_order_leg(execution_id,leg_no,cl_ord_id,venue,side,inst_id,sz,state,ts)
		VALUES($1,1,'cl-tstx','okx','buy','TSTX-USD-SWAP',1,'filled',now()-interval '1 hour')`, xid); err != nil {
		t.Fatal(err)
	}
	if _, err := Post(ctx, r.pool, Entry{Kind: "trade_pnl", Venue: "okx", Ccy: "TSTX",
		Amount: 100, SourceRef: 97743, SourceTable: "o97743"}); err != nil {
		t.Fatal(err)
	}
	// venue 读面=帧缺席（TSTX 不在 details——部分推送只载变动币种）。
	newRunner := func(verify func(context.Context) (map[string]float64, error)) *Runner {
		r2 := NewRunner(r.pool, r.cfg)
		r2.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
			return map[[2]string]float64{}, nil, nil
		})
		if verify != nil {
			r2.WithOKXBalanceVerify(verify)
		}
		return r2
	}

	// ① REST 兜底有值=按实读判——phantom 差不告警（net=100=REST eq）。
	rA := newRunner(func(ctx context.Context) (map[string]float64, error) {
		return map[string]float64{"TSTX": 100}, nil
	})
	if err := rA.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := rA.rej.Snapshot()["ledger/diff_alert"]; n != 0 {
		t.Fatalf("REST 兜底有值仍报差: diff_alert=%d（phantom 未根修）", n)
	}
	if n := rA.rej.Snapshot()["ledger/recon_probe_failed"]; n != 0 {
		t.Fatalf("兜底成功被计探测败: recon_probe_failed=%d", n)
	}

	// ② REST 取证败=证据不足让位不判——不得写 0 假差。
	rB := newRunner(func(ctx context.Context) (map[string]float64, error) {
		return nil, errors.New("rest down")
	})
	if err := rB.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := rB.rej.Snapshot()["ledger/diff_alert"]; n != 0 {
		t.Fatalf("取证败仍报差: diff_alert=%d（0 假差泄漏）", n)
	}
	if n := rB.rej.Snapshot()["ledger/recon_probe_failed"]; n == 0 {
		t.Fatal("取证败未计 recon_probe_failed——让位不可见")
	}

	// ③ REST 证实缺席=真零照报真差（防线不误吞真差）。
	rC := newRunner(func(ctx context.Context) (map[string]float64, error) {
		return map[string]float64{}, nil
	})
	if err := rC.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := rC.rej.Snapshot()["ledger/diff_alert"]; n == 0 {
		t.Fatal("REST 证实缺席仍未报差——真差被兜底吞")
	}
}
