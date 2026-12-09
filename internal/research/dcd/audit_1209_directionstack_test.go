package dcd

import (
	"context"
	"os"
	"testing"
)

// 审计锚（audit/1209-evalenum）：单 uly 方向不叠闸必须把 DCD 指数名
// uly（BTC-USD/ETH-USD）与产品 inst_id 方言（BTC-USDT-*）归一到同一
// 标的键。取价径 SpotPx 已做该归一；directionStacked 若不做，同标的
// 第二个 dcd_call/dcd_put 会穿透 duplicate_direction 闸。
func auditRedGate1209DirectionStack(t *testing.T) {
	t.Helper()
	if os.Getenv("AUDIT_RED") != "1" {
		t.Skip("audit RED 锚——修复期显跑: AUDIT_RED=1")
	}
}

func TestAuditDirectionStackedNormalizesUlyDialect(t *testing.T) {
	auditRedGate1209DirectionStack(t)
	ctx, r := setup(t)
	var evalID int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES('BTC-USDT-261101-92000-C','dcd_call','dcd_call',0.1,'proposed','[]'::jsonb,'{}'::jsonb) RETURNING id`).Scan(&evalID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr)
		VALUES($1,'BTC-USDT-261101-92000-C','dcd_call',0.1)`, evalID); err != nil {
		t.Fatal(err)
	}
	dup, err := r.directionStacked(context.Background(), "BTC-USD", "dcd_call")
	if err != nil {
		t.Fatal(err)
	}
	if !dup {
		t.Fatal("BTC-USD uly 应识别既有 BTC-USDT-* 同向提案为 duplicate_direction")
	}
}
