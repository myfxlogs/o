package execution

import (
	"strings"
	"testing"
)

// O-70600R order 层归因写径锚：fin_execution.reason_code/reason_kv
// 开平双侧非空落账——open=unattributed 显式占位（无策略行 fail-visible
// 不空白）；close=CloseCode 判据码归一+trigger_kind 原词入 kv 审计轨。
func TestExecReasonWritepath(t *testing.T) {
	ctx, r := setup(t, &fakeVenue{})

	did := mkToken(t, ctx, r, false, false, "allow")
	eid, err := r.Execute(ctx, mkIntent(did))
	if err != nil {
		t.Fatal(err)
	}
	var ocode string
	var okv []byte
	if err := r.pool.QueryRow(ctx,
		`SELECT reason_code,reason_kv FROM fin_execution WHERE id=$1`, eid).Scan(&ocode, &okv); err != nil {
		t.Fatal(err)
	}
	if ocode == "" {
		t.Fatal("open exec reason_code 空——不可空硬界破")
	}

	did2 := mkToken(t, ctx, r, false, false, "allow")
	in := mkIntent(did2)
	in.Kind = "close"
	in.Reason = "dir_stop_loss"
	eid2, err := r.Execute(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	var ccode string
	var ckv []byte
	if err := r.pool.QueryRow(ctx,
		`SELECT reason_code,reason_kv FROM fin_execution WHERE id=$1`, eid2).Scan(&ccode, &ckv); err != nil {
		t.Fatal(err)
	}
	if ccode != "stop_loss" {
		t.Fatalf("close reason_code=%q 应 stop_loss(CloseCode 归一)", ccode)
	}
	if !strings.Contains(string(ckv), "dir_stop_loss") {
		t.Fatalf("reason_kv 未载 trigger_kind 原词: %s", ckv)
	}
}
