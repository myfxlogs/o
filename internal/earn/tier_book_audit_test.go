package earn

// O-71170 案 d：tier2Book 写败 durable 升件（tier2BookEsc——原径仅
// log=重启即蒸发静默零行）+tier2BookGapAudit 静默零行兜底（伞下 exec
// 非失败态无 dcd_open 留痕=缺口集→升件，24h 同集去重；历史缺口如实
// 标 absent 不补伪 decision）。

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// tier2BookEsc 写败留痕——同 exec+面 24h 去重，异面各记一行。
func TestTier2BookEscDedup(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{}, map[string]string{})
	boom := fmt.Errorf("pg down")
	w.tier2BookEsc(ctx, 424242, "decision", boom)
	w.tier2BookEsc(ctx, 424242, "decision", boom) // 同 scope 去重
	w.tier2BookEsc(ctx, 424242, "量表", boom)       // 异面=异 scope 各记
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='升件' AND esc_class='tier2_book_fail'
		  AND esc_scope LIKE 'exec:424242:%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("tier2_book_fail 行 n=%d want 2（decision+量表两面）", n)
	}
}

// tier2BookGapAudit——伞下非失败 exec 无 book=缺口集升件；已留痕/
// 失败态 exec 不算缺口；重跑同集 24h 去重。
func TestTier2BookGapAudit(t *testing.T) {
	ctx, w, _ := setupW(t, &fakeAPI{}, map[string]string{})
	sref := tier2StrategyID(t, ctx, w)
	// 缺口 exec：legged 非失败态无 dcd_open 留痕
	seedBtcUmbrellaExec(t, ctx, w, sref, "P-GAP-71170", 100)
	var gapID int64
	if err := w.pool.QueryRow(ctx, `SELECT id FROM fin_execution
		WHERE inst_id='P-GAP-71170'`).Scan(&gapID); err != nil {
		t.Fatal(err)
	}
	// 已留痕 exec：book decision 在册不算缺口
	var okID int64
	if err := w.pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		VALUES($1,'P-OK-71170',100,'legged') RETURNING id`, sref).Scan(&okID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `INSERT INTO fin_risk_decision(intent,decision,reason,config_gen)
		VALUES($1::jsonb,'allow','transfer',1)`,
		fmt.Sprintf(`{"kind":"earn_tier2","op":"dcd_open","exec_id":"%d"}`, okID)); err != nil {
		t.Fatal(err)
	}
	// 失败态 exec：终态失败不算缺口
	if _, err := w.pool.Exec(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		VALUES($1,'P-FAIL-71170',100,'failed')`, sref); err != nil {
		t.Fatal(err)
	}
	var failID int64
	if err := w.pool.QueryRow(ctx, `SELECT id FROM fin_execution
		WHERE inst_id='P-FAIL-71170'`).Scan(&failID); err != nil {
		t.Fatal(err)
	}
	w.tier2BookGapAudit(ctx)
	var scope, note string
	if err := w.pool.QueryRow(ctx, `SELECT esc_scope,note FROM ops_event
		WHERE event='升件' AND esc_class='tier2_book_gap'
		ORDER BY id DESC LIMIT 1`).Scan(&scope, &note); err != nil {
		t.Fatalf("gap 升件缺席: %v", err)
	}
	if !strings.Contains(scope, strconv.FormatInt(gapID, 10)) {
		t.Fatalf("scope=%q 缺口 exec %d 未载", scope, gapID)
	}
	if strings.Contains(scope, strconv.FormatInt(okID, 10)) ||
		strings.Contains(scope, strconv.FormatInt(failID, 10)) {
		t.Fatalf("scope=%q 误含已留痕/失败 exec", scope)
	}
	if !strings.Contains(note, "absent") {
		t.Fatalf("note 缺 absent 标记: %s", note)
	}
	// 重跑同集 24h 去重——升件行数不增（前后对比防共享 schema 残行干扰）
	var before int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='升件' AND esc_class='tier2_book_gap'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	w.tier2BookGapAudit(ctx)
	var n int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='升件' AND esc_class='tier2_book_gap'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != before {
		t.Fatalf("gap 升件 n=%d→%d（同集去重失效）", before, n)
	}
}
