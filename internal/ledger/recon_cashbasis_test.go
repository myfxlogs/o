package ledger

import (
	"context"
	"testing"
)

// 工单#54944 现金基不变量钉（xm$0.57/o54600 案）：
// cfd proto 户（exness/xmglobal 名册在册）对拍=现金基——venue 侧 balance
// 不含浮盈，台账侧 mtm 浮盈镜像同剔（两侧同基）。钉两面：
// ①cfd 户 mtm 非零**不入**净额——balance=cashflow 净即平账零告警
//
//	（修前形：venue equity 含浮盈 vs 台账 mtm 零→全幅假差）；
//
// ②非 cfd 户（xtest 名册外）mtm 照吃——机制不聋（TestReconcileMTMOffset 同锚）。
func TestReconcileCfdCashBasisNoMTM(t *testing.T) {
	ctx, r := setup(t)
	var ven map[[2]string]float64
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) { return ven, nil, nil })
	// exness 主户：现金净 1000（owner_in 入金已簿）——venue balance=1000
	// 恰平；仓浮盈 +8.37 在 venue equity 不在 balance（实案 o54600-swapaudit
	// GOLD# 0.01 手），mtm 件纵报 +8.37 偏移亦不入 cfd 净额。
	if _, err := Post(ctx, r.pool, Entry{Kind: "owner_in", Venue: "exness", Ccy: "USD",
		Amount: 1000, AccountID: "exness:3001157", SourceRef: 1, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	ven = map[[2]string]float64{{"exness:3001157", "USD"}: 1000}
	r.WithMTM(func(ctx context.Context) (map[[2]string]float64, error) {
		return map[[2]string]float64{{"exness", "USD"}: 8.37}, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := r.rej.Snapshot()["ledger/diff_alert"]; n != 0 {
		t.Fatalf("cfd 现金基对拍 mtm 应剔（1000 平 1000）: diff_alert=%d", n)
	}
	// 反证判别力：venue balance 真差照报不误（现金基判据本体零动）——
	// balance=1008.37（若 realized 落账前真现金差）差 8.37>容差必警。
	ven = map[[2]string]float64{{"exness:3001157", "USD"}: 1008.37}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if r.rej.Snapshot()["ledger/diff_alert"] == 0 {
		t.Fatal("cfd 真现金差被误吞——现金基判据本体失效")
	}
}
