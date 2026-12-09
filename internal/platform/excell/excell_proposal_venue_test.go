// excell_proposal_venue_test.go —— O-71010/audit-1207 RED 毕业常规测试：
// 提案占用格 venue 必须与 admitProposals 开户 venue 同源
// （fin_opp_template.venue），不得把 mt5/CFD 族提案错落成 okx 格
// （回归锚——修复已落 excell.go 提案占用 COALESCE(t.venue) 同源）。
package excell

import (
	"context"
	"testing"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// 正确语义：fin_proposal 无 venue 列，模板 venue 真相在 fin_opp_template；
// admission 已按 COALESCE(t.venue,'okx') 开户。演习格坐标必须预判同一
// venue——否则矩阵钻的是未来策略不会使用的 okx 坐标，真 mt5 格仍缺凭据。
func TestAuditProposalOccupancyUsesTemplateVenue(t *testing.T) {
	pool := testutil.PoolIsolated(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_opp_template(template,venue,surface,params)
		VALUES('mt5_dir_mom','mt5','cfd_directional','{}')`); err != nil {
		t.Fatal(err)
	}
	var evalID int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES('ICPUSD#','mt5_dir_mom','short_perp',0.1,'proposed','[]','{}') RETURNING id`).Scan(&evalID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr)
		VALUES($1,'ICPUSD#','short_perp',0.1)`, evalID); err != nil {
		t.Fatal(err)
	}
	cells, err := Enumerate(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	idx := IndexByCoord(cells)
	if c := idx[CoordKey("mt5_dir_mom", "mt5", "short_perp")]; c == nil {
		t.Fatalf("mt5_dir_mom 提案占用格应落 venuepair=mt5；实际 cells=%v", cellCoords(cells))
	}
	if c := idx[CoordKey("mt5_dir_mom", "okx", "short_perp")]; c != nil {
		t.Fatalf("mt5_dir_mom 提案不应错落 okx 格: %+v", c)
	}
}

func cellCoords(cells []Cell) []string {
	out := make([]string, 0, len(cells))
	for _, c := range cells {
		if c.Template == "mt5_dir_mom" {
			out = append(out, CoordKey(c.Template, c.VenuePair, c.Direction))
		}
	}
	return out
}
