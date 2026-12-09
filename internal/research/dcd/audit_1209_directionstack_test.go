package dcd

import (
	"context"
	"testing"
)

// 审计锚（audit/1209-evalenum）：单 uly 方向不叠闸必须把 DCD 指数名
// uly（BTC-USD/ETH-USD）与产品 inst_id 方言（BTC-USDT-*）归一到同一
// 标的键。取价径 SpotPx 已做该归一；directionStacked 若不做，同标的
// 第二个 dcd_call/dcd_put 会穿透 duplicate_direction 闸。
func TestAuditDirectionStackedNormalizesUlyDialect(t *testing.T) {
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

// O-71150 spec④ 全谱锚：directionStacked 匹配键=ulyInstCands 同源方言链
// 剥 -SWAP 前缀集——提案/策略两源、fin_proposed/fin_armed 在途态、
// 不同方向不互斥、不同标的不误伤、USDG 变体、退役行不挡路。
func TestDirectionStackedUlyDialectMatrix(t *testing.T) {
	ctx, r := setup(t)
	// 提案面四行（fin_opp_eval 壳+fin_proposal——dedupe 触发器同键在途
	// 跳写，各行 inst_id 互异避键撞）：
	//   P1 BTC-USDT dcd_call fin_proposed（主锚——USDT 方言产品）
	//   P2 ETH-USDT dcd_put fin_armed（armed 态同计）
	//   P3 SOL-USDT dcd_call fin_retired（退役不挡）
	//   P5 BTC-USD  dcd_put fin_proposed（USD 方言产品键——同族异 dialect）
	proposals := []struct{ evalInst, propInst, dir, state, retireReason string }{
		{"BTC-USDT-261101-92000-C", "BTC-USDT-261101-92000-C", "dcd_call", "fin_proposed", ""},
		{"ETH-USDT-261102-3000-C", "ETH-USDT-261102-3000-C", "dcd_put", "fin_armed", ""},
		{"SOL-USDT-261103-100-C", "SOL-USDT-261103-100-C", "dcd_call", "fin_retired", "eval_rejected"},
		{"BTC-USD-261105-90000-C", "BTC-USD-261105-90000-C", "dcd_put", "fin_proposed", ""},
	}
	for _, p := range proposals {
		var evalID int64
		if err := r.pool.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence)
			VALUES($1,$2,$3,0.1,'proposed','[]'::jsonb,'{}'::jsonb) RETURNING id`,
			p.evalInst, p.dir, p.dir).Scan(&evalID); err != nil {
			t.Fatal(err)
		}
		if _, err := r.pool.Exec(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr,state,retire_reason)
			VALUES($1,$2,$3,0.1,$4,NULLIF($5,''))`, evalID, p.propInst, p.dir, p.state, p.retireReason); err != nil {
			t.Fatal(err)
		}
	}
	// 策略面两行：S1 ETH-USDT dcd_put probe（策略源在途）；S2 BTC-USDT
	// dcd_call retired（退役不挡）；S3 BTC-USDT dcd_call paper（策略源在途）。
	strategies := []struct{ inst, dir, state string }{
		{"ETH-USDT-261110-3200-P", "dcd_put", "probe"},
		{"BTC-USDT-261111-95000-C", "dcd_call", "retired"},
		{"BTC-USDT-261112-93000-C", "dcd_call", "paper"},
	}
	for _, s := range strategies {
		tmpl := "dcd_call"
		if s.dir == "dcd_put" {
			tmpl = "dcd_put"
		}
		if _, err := r.pool.Exec(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue)
			VALUES($1,$2,$3,100,$4,'okx')`, s.inst, tmpl, s.state, s.dir); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name string
		uly  string
		dir  string
		want bool
	}{
		{"BTC-USD→BTC-USDT提案+策略", "BTC-USD", "dcd_call", true},
		{"BTC-USD→BTC-USD方言产品(dcd_put)", "BTC-USD", "dcd_put", true},
		{"ETH-USD→ETH-USDT armed提案+probe策略", "ETH-USD", "dcd_put", true},
		{"BTC-USDG USDG变体→BTC-USDT", "BTC-USDG", "dcd_call", true},
		{"ETH-USD dcd_call 无同向在途", "ETH-USD", "dcd_call", false},
		{"SOL-USD 仅retired提案不挡", "SOL-USD", "dcd_call", false},
		{"BTT-USD 不误伤BTC族", "BTT-USD", "dcd_call", false},
	}
	for _, c := range cases {
		dup, err := r.directionStacked(ctx, c.uly, c.dir)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if dup != c.want {
			t.Fatalf("%s: directionStacked(%q,%q)=%v want %v", c.name, c.uly, c.dir, dup, c.want)
		}
	}
}
