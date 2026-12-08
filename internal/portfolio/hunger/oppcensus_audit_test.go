package hunger

import (
	"context"
	"testing"
)

// 工单#54471 audit-hunger-census-dedup-evalinst 验收钉（audit/1202-hunger RED 亲证）：
// 同一 funding 机会现货行 ZZZ-USDT 与 perp 行 ZZZ-USDT-SWAP evalInst 同指
// 永续（收租执行腿）——升件 dedup scope 用行 inst 而非 evalInst=双升件噪声
// 占 escMax 槽。修后同 evalInst 窗内只升一次（dedup scope 归 evalInst）。
func TestAuditCensusDedupSharedOpportunity(t *testing.T) {
	s, pool := censusFixture(t)
	ctx := context.Background()
	seedCensusInst(t, pool, "ZZZ-USDT-SWAP", "ZZZ-USDT", 0.002, 100, 1, []float64{1, 1, 1})
	if err := s.ProbeOppCensus(ctx); err != nil {
		t.Fatal(err)
	}
	// 双行 executable 判定在案（机会本身成立——非判负抑制）。
	if v, _ := oppMapVerdict(t, pool, "ZZZ-USDT-SWAP", "funding"); v != "executable" {
		t.Fatalf("ZZZ-SWAP funding verdict=%s 期 executable", v)
	}
	if v, _ := oppMapVerdict(t, pool, "ZZZ-USDT", "funding"); v != "executable" {
		t.Fatalf("ZZZ 现货 funding verdict=%s 期 executable", v)
	}
	// 升件面：evalInst 同指 ZZZ-USDT-SWAP——全 funding 升件行恰=1。
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event IN ('升件','候票','观测') AND esc_class=$1
		 AND esc_scope LIKE 'ZZZ%:funding'`, censusEscClass).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("同 evalInst funding 机会应单升件——实 n=%d（dedup scope 未归 evalInst）", n)
	}
	// 升件行 scope 归 evalInst（ZZZ-USDT-SWAP:funding）非行 inst。
	var hit int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event IN ('升件','候票','观测') AND esc_class=$1
		 AND esc_scope='ZZZ-USDT-SWAP:funding'`, censusEscClass).Scan(&hit); err != nil {
		t.Fatal(err)
	}
	if hit != 1 {
		t.Fatalf("升件 scope 应=evalInst 面 ZZZ-USDT-SWAP:funding——实 hit=%d", hit)
	}
}
