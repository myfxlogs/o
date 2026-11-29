// valuation_ccy_arm_test.go —— O-48691 回归锚（audit/1130-collect
// TestValuationCcyMirrorArm 转正件）：估值需求币独键 tick 应过桥
// 投影——collector 订阅集=ActiveSetUnion∪ValuationCcyArm，refreshSets
// 补臂前 ccy-USDT 独键（无策略/position/提案/subreq 罩）tick 在
// md_ticks 实存而按 activeList 滤在桥外：SG ccyPxUSD 读面
// md_ticks.last∪md_mark_index.px 双源俱陈，REST 兜底断=陈价静默入
// NAV（O-41395 半修病灶——订阅通了桥没通；bridge-predicate 判例族
// 第三发）。
package projector

import (
	"context"
	"testing"
)

// TestValuationCcyMirrorArm SG fin_valuation_ccy 在册 ccy 派生键
// （ccy-USDT，无任何策略/position/提案/subreq 行罩）tick 应过谓词
// 投影——refreshSets 缺 ValuationCcyArm 时本断言 RED。
func TestValuationCcyMirrorArm(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	// SG 正本估值需求币 AUDVC——fin_valuation_ccy 在册但无任何策略/
	// position/提案/subreq 行罩其派生键 AUDVC-USDT（独键面=唯估值臂能罩）。
	if _, err := sg.Exec(ctx, `INSERT INTO fin_valuation_ccy(ccy,src) VALUES('AUDVC','fundccy')`); err != nil {
		t.Fatal(err)
	}
	// MD 正本侧：collector 依估值币臂已在订 AUDVC-USDT（activeSet 持
	// ValuationCcyArm）——tick 行实存 md_ticks，只欠桥。
	if _, err := md.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last,recv_ts)
		VALUES (now(),'okx','AUDVC-USDT',1.234,now())`); err != nil {
		t.Fatal(err)
	}
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_ticks WHERE inst_id='AUDVC-USDT'"); n != 1 {
		t.Fatalf("估值需求币独键 tick 应过桥投影（订阅端 ValuationCcyArm 在订）: %d——桥端 refreshSets 缺估值币臂=SG ccyPxUSD md_ticks/mark_index 双源饿死，陈价静默入 NAV", n)
	}
}
