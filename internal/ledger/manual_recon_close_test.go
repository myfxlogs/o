package ledger

// manual_recon_close_test.go —— O-80847 销案语义/签名稳定性回归锚：
// attributed 的自闭行必须落入 ops_esc_pending 销判闭集（恢复），
// 旧版「记事」引用不算闭案；同证据集 sig 与输入枚举顺序无关。

import (
	"fmt"
	"testing"
	"time"
)

func TestManualReconLegacyNoteCloseRepaired(t *testing.T) {
	ctx, r := setup(t)
	at := time.Now().Add(-50 * time.Minute)
	mrBill(t, ctx, r, "LEGACY-1", "trade_pnl", "okx:trading", "USDT", 758.13, nil, at)
	note := `对账/ledger_diff_okx_USDT: OKX USDT 账实差 $758.13——venue 现读 2411.7319 vs 账本净 1653.6003`
	escID := mrEsc(t, ctx, r, "ledger_diff_okx_USDT", note, time.Hour)

	// 旧版病灶现场：attributed 自销走「记事」——ops_esc_pending 销判
	// 闭集不认。sweep 不得把这种叙事引用当作已闭而跳过复评。
	if _, err := r.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('探测席','记事','',$1)`,
		fmt.Sprintf("升件#%d 销——外部手动操作自动归因 kind=manual_close acct=okx:trading recon#1——旧版记事形", escID)); err != nil {
		t.Fatal(err)
	}
	if err := r.manualReconSweep(ctx); err != nil {
		t.Fatalf("sweep 败: %v", err)
	}
	verdict, kind, acct, _ := mrReconRow(t, ctx, r, escID)
	if verdict != "attributed" || kind != "manual_close" || acct != "okx:trading" {
		t.Fatalf("旧记事修复案 verdict=%q kind=%q acct=%q", verdict, kind, acct)
	}
	var recN, reconN, pendN int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='恢复' AND note ~ ('升件#'||$1||'([^0-9]|$)')`,
		fmt.Sprintf("%d", escID)).Scan(&recN); err != nil {
		t.Fatal(err)
	}
	if recN != 1 {
		t.Fatalf("有效恢复闭案行=%d（应=1——旧记事不算闭案）", recN)
	}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_manual_recon WHERE esc_id=$1`, escID).Scan(&reconN); err != nil {
		t.Fatal(err)
	}
	if reconN != 1 {
		t.Fatalf("判定行=%d（应=1）", reconN)
	}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_esc_pending WHERE id=$1`, escID).Scan(&pendN); err != nil {
		t.Fatal(err)
	}
	if pendN != 0 {
		t.Fatalf("恢复行未被 ops_esc_pending 认可——仍 pending %d", pendN)
	}

	// 幂等：同 sig 重访不重复判定/不重复恢复。
	if err := r.manualReconSweep(ctx); err != nil {
		t.Fatalf("重扫败: %v", err)
	}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_manual_recon WHERE esc_id=$1`, escID).Scan(&reconN); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='恢复' AND note ~ ('升件#'||$1||'([^0-9]|$)')`,
		fmt.Sprintf("%d", escID)).Scan(&recN); err != nil {
		t.Fatal(err)
	}
	if reconN != 1 || recN != 1 {
		t.Fatalf("重扫重复落账 recon=%d recovery=%d（应各=1）", reconN, recN)
	}
}

func TestManualReconSigStable(t *testing.T) {
	f1 := []mrFlow{{ID: 9}, {ID: 2}, {ID: 7}}
	p1 := []mrPos{{Src: "fin_external_position", ID: 5}, {Src: "fin_venue_position", ID: 3}}
	u1 := []mrFlow{{ID: 11}, {ID: 4}}
	f2 := []mrFlow{{ID: 7}, {ID: 9}, {ID: 2}}
	p2 := []mrPos{{Src: "fin_venue_position", ID: 3}, {Src: "fin_external_position", ID: 5}}
	u2 := []mrFlow{{ID: 4}, {ID: 11}}
	a := manualReconSig(f1, p1, u1)
	b := manualReconSig(f2, p2, u2)
	if a != b {
		t.Fatalf("同证据集 sig 随输入顺序漂移: %q vs %q", a, b)
	}
}
