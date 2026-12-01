// audit_1201_sentinel_test.go —— 审计/账本对账(八巡) RED 锚②：桶镜像
// 未释差吸收——真钱差哨兵死（O-49025 spec 钦定「告警只对真钱差发」之逆:
// 真钱差必须告警）。默认 skip；显跑：
// AUDIT_RED=1 go test ./internal/ledger -run TestAuditBucketMirrorSentinel
package ledger

import (
	"context"
	"os"
	"testing"
)

func auditRedGate1201sentinel(t *testing.T) {
	t.Helper()
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
}

// 不变量（O-49025 spec 钦定+簿记正确律）:「venue 可见的差必须当日对齐—
// —要么腿、要么 eq 读修正」「告警只对真钱差发」。其逆=真钱差必须显形。
// 现行 mirrorBucketTransfers 对三桶 USDT 凡 |eq−net|>tol 即落 acct_transfer
// 腿把 net 对齐 eq——无差别吸收:搬移滞后(正当域)与未释真钱差(费用/盗
// 失/口径外损)同被镜像,告警判据同拍见 net=eq 恒零差→ledger_diff 哨兵对
// 三桶结构性死亡。acct_transfer=桶间搬移语义(守恒中性),真钱损当拍记成
// 搬移=归因错账,审计链毁且损失永不显形。产线实证:部署(11-29)后
// ledger_diff okx USDT 告警归零(前 11-23=40/11-24=73 发),而镜像腿风暴
// 6933腿/24h 毛额$10.7k+±$43k 38秒对消幻对(基金体量数千——物理不可能
// 真搬移)= upl/读面噪声放大实证。正确语义=镜像个案限搬移形差(方向/
// 持续/守恒分解),未释差仍走 ledger_diff 告警显形。
func TestAuditBucketMirrorSentinelDeath(t *testing.T) {
	auditRedGate1201sentinel(t)
	ctx, r := setup(t)
	// 账本底仓:trading 净 1000(历史正当簿记)。
	if _, err := Post(ctx, r.pool, Entry{Kind: "deposit", Venue: "okx", Ccy: "USDT",
		Amount: 1000, AccountID: "okx:trading", SourceRef: 1, SourceTable: "t"}); err != nil {
		t.Fatal(err)
	}
	// venue 读 trading eq=900——$100 未释消失(无搬移活动/无腿簿记对应;
	// 真钱差形:盗失/费/口径外损)。earn/funding 平账零差隔离噪声。
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{
			{"okx:trading", "USDT"}: 900,
		}, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	// 正确语义:真钱差必显形——ledger_diff 升件行在案(定性归唤知/人工)。
	var escRows int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE esc_scope='ledger_diff_okx_USDT'`).Scan(&escRows); err != nil {
		t.Fatal(err)
	}
	if escRows == 0 {
		// 镜像吸收实证补刀:acct_transfer 腿把 −100 记成「搬移」。
		var mirrorLeg float64
		_ = r.pool.QueryRow(ctx, `SELECT COALESCE(sum(amount),0) FROM fin_cashflow
			WHERE kind='acct_transfer' AND account_id='okx:trading'`).Scan(&mirrorLeg)
		t.Fatalf("真钱差 $100 被镜像腿(amount=%.2f)吸收记成 acct_transfer 搬移——ledger_diff 哨兵零升件:损失永不显形=账本归因错+哨兵死(spec 钦定『告警只对真钱差发』之逆不变量破)", mirrorLeg)
	}
}
