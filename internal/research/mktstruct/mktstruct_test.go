// mktstruct_test.go —— 市场结构探针夹具测（O-60730 验收锚硬面）：
// ①2026-12-02 BTC 崩盘窗回放=range_break+vol_spike 双类事件行 fp/数值
//
//	断言；②幂等同窗重扫零重复帧；③阴性横盘窗零事件；④长尾毛刺不扫；
//
// ⑤持仓豁免（长尾在册品种必出事件+market_structure_pos 类升档）；
// ⑥rapid_move tick 窗双腿；⑦冷启窗未满静默；⑧陈棒(>36h)不出新事件。
package mktstruct

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// setup 净面——fin 链迁移建 schema（md_klines/md_tick_scan 桥表同域）
// +夹具删序（FK 先子后父；ops_event 只清探针类行防污染同测其他探针面）。
// tickSrc 默认空集（klines 腿测试零行情干扰）。
func setup(t *testing.T) (context.Context, *Detector) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM ops_event WHERE esc_class LIKE 'market_structure%'`,
		`DELETE FROM md_klines`, `DELETE FROM md_tick_scan`,
		`DELETE FROM fin_position`, `DELETE FROM fin_execution`,
		`DELETE FROM fin_bot_order`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("净面 %s: %v", q, err)
		}
	}
	d := New(pool)
	d.tickSrc = func(context.Context) (map[string]float64, error) {
		return map[string]float64{}, nil
	}
	return ctx, d
}

// flatBars 写 n 根确认日棒（横盘：c≈px 微漂、vol_ccy=v）——末棒开点
// 距 now 最近为 endAgo。
func flatBars(t *testing.T, ctx context.Context, d *Detector, inst string, n int, px, v float64, endAgo time.Duration) {
	t.Helper()
	for i := n - 1; i >= 0; i-- {
		ts := time.Now().Add(-endAgo - time.Duration(i)*24*time.Hour)
		p := px * (1 + float64(i%5-2)*0.003) // ±0.6% 横盘微漂
		if _, err := d.pool.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,
			ts,o,h,l,c,vol,vol_ccy,confirm) VALUES('okx',$1,'1D',$2,$3,$4,$5,$6,
			$7,$7,true)`, inst, ts, p, p*1.005, p*0.995, p, v); err != nil {
			t.Fatalf("bar %s: %v", inst, err)
		}
	}
}

// crashBar 崩盘确认棒（o→c 大跌、h 顶/l 深、vol 爆量）ts=endAgo 前。
func crashBar(t *testing.T, ctx context.Context, d *Detector, inst string, o, c, v float64, ago time.Duration) {
	t.Helper()
	ts := time.Now().Add(-ago)
	if _, err := d.pool.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,
		ts,o,h,l,c,vol,vol_ccy,confirm) VALUES('okx',$1,'1D',$2,$3,$4,$5,$6,
		$7,$7,true)`, inst, ts, o, o*1.01, c*0.93, c, v); err != nil {
		t.Fatalf("crash %s: %v", inst, err)
	}
}

func escRows(t *testing.T, ctx context.Context, d *Detector, class, inst string) []string {
	t.Helper()
	rows, err := d.pool.Query(ctx, `SELECT note FROM ops_event
		WHERE esc_class=$1 AND esc_scope=$2 ORDER BY id`, class, inst)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

func countNotes(t *testing.T, ctx context.Context, d *Detector, like string) int {
	t.Helper()
	var n int
	if err := d.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE esc_class LIKE 'market_structure%' AND note LIKE $1`, like).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestCrashReplay 2026-12-02 BTC 崩盘窗回放（硬验收锚）——破位+量异双发。
// O-69200 digest 化：非持仓面事件合一类级升件（scope='*'），member fps
// 在 note 对账串——断言面从逐条升件改聚合行。
func TestCrashReplay(t *testing.T) {
	ctx, d := setup(t)
	inst := "BTC-USDT-SWAP"
	flatBars(t, ctx, d, inst, 20, 60000, 5000, 44*time.Hour)
	crashBar(t, ctx, d, inst, 59671.8, 54644.3, 30000, 20*time.Hour)
	if err := d.Check(ctx); err != nil {
		t.Fatal(err)
	}
	// 聚合行——scope='*' class=market_structure 单行载双事件
	rows := escRows(t, ctx, d, "market_structure", "*")
	if len(rows) != 1 {
		t.Fatalf("digest 应合一类级升件 got %d: %v", len(rows), rows)
	}
	dg := rows[0]
	if !strings.Contains(dg, "mktsdigest") || !strings.Contains(dg, "n=2") {
		t.Fatalf("digest 帧形坏: %s", dg)
	}
	if !strings.Contains(dg, "range_break") || !strings.Contains(dg, "vol_spike") {
		t.Fatalf("digest 缺双类 member: %s", dg)
	}
	if !strings.Contains(dg, ":down:") {
		t.Fatalf("digest member 方向缺: %s", dg)
	}
	// per-inst 升件行应零——聚合后不再逐条落
	if n := len(escRows(t, ctx, d, "market_structure", inst)); n != 0 {
		t.Fatalf("非持仓面不应逐条升件 n=%d", n)
	}
	// 幂等回归——同窗重扫零重复帧（digest member fps 对账兜底）
	if err := d.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if n := countNotes(t, ctx, d, "%mkt:okx:BTC-USDT-SWAP:range_break:2026%"); n != 1 {
		t.Fatalf("重扫重复帧 n=%d", n)
	}
	if n := countNotes(t, ctx, d, "%mkt:okx:BTC-USDT-SWAP:vol_spike:2026%"); n != 1 {
		t.Fatalf("量异重扫重复帧 n=%d", n)
	}
	if n := len(escRows(t, ctx, d, "market_structure", "*")); n != 1 {
		t.Fatalf("重扫重复 digest n=%d", n)
	}
}

// TestTailSkipped 长尾毛刺层——等幅异动零事件（毛刺纪律闸）。
func TestTailSkipped(t *testing.T) {
	ctx, d := setup(t)
	inst := "DUST-USDT-SWAP" // vol_ccy=10×$0.5=$5/日≪$1M→tierTail
	flatBars(t, ctx, d, inst, 20, 0.5, 10, 44*time.Hour)
	crashBar(t, ctx, d, inst, 0.5, 0.3, 100, 20*time.Hour)
	if err := d.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if n := countNotes(t, ctx, d, "%"+inst+"%"); n != 0 {
		t.Fatalf("长尾竟产事件 n=%d", n)
	}
}

// TestHoldingExempt 持仓豁免——长尾在册品种必出事件+pos 类升档。
func TestHoldingExempt(t *testing.T) {
	ctx, d := setup(t)
	inst := "DUST-USDT-SWAP"
	// 持仓面钉种（execution→position 链式——fin_position.inst_id 真源）
	var eid int64
	if err := d.pool.QueryRow(ctx, `INSERT INTO fin_execution(inst_id,
		notional_usd,state) VALUES($1,50,'legged') RETURNING id`, inst).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if _, err := d.pool.Exec(ctx, `INSERT INTO fin_position(execution_id,
		inst_id,notional_usd) VALUES($1,$2,50)`, eid, inst); err != nil {
		t.Fatal(err)
	}
	flatBars(t, ctx, d, inst, 20, 0.5, 10, 44*time.Hour)
	crashBar(t, ctx, d, inst, 0.5, 0.3, 100, 20*time.Hour)
	if err := d.Check(ctx); err != nil {
		t.Fatal(err)
	}
	rows := escRows(t, ctx, d, "market_structure_pos", inst)
	if len(rows) == 0 {
		t.Fatal("持仓长尾豁免未产事件")
	}
	if !strings.Contains(rows[0], "fp=mkt:") {
		t.Fatalf("pos 帧缺 fp: %s", rows[0])
	}
}

// TestRapidMove tick 窗双腿——1h -4.5%∧4h -13% 同发（不同 anchor 各一帧）。
func TestRapidMove(t *testing.T) {
	ctx, d := setup(t)
	inst := "BTC-USDT-SWAP"
	now := time.Now()
	d.holds[inst] = true // 持仓豁免覆盖免棒史
	d.wins[inst] = &instWin{ring: []tickSample{
		{ts: now.Add(-240 * time.Minute), px: 110},
		{ts: now.Add(-60 * time.Minute), px: 100},
		{ts: now.Add(-30 * time.Minute), px: 99},
		{ts: now, px: 95.5},
	}}
	d.rapidLeg(ctx, inst, d.wins[inst])
	rows := escRows(t, ctx, d, "market_structure_pos", inst)
	if len(rows) != 2 {
		t.Fatalf("双腿应各一帧 got %d: %v", len(rows), rows)
	}
	if !strings.Contains(rows[0]+rows[1], "rapid_move") || !strings.Contains(rows[0]+rows[1], "win=4h") {
		t.Fatalf("rapid 帧形坏: %v", rows)
	}
	// 同桶重入幂等
	d.rapidLeg(ctx, inst, d.wins[inst])
	if n := countNotes(t, ctx, d, "%rapid_move%"); n != 2 {
		t.Fatalf("同桶重复帧 n=%d", n)
	}
}

// TestRapidColdStart 冷启窗未满——样本不足静默非假阳性。
func TestRapidColdStart(t *testing.T) {
	ctx, d := setup(t)
	inst := "BTC-USDT-SWAP"
	now := time.Now()
	d.holds[inst] = true
	d.wins[inst] = &instWin{ring: []tickSample{
		{ts: now.Add(-10 * time.Minute), px: 100},
		{ts: now, px: 90}, // -10% 但窗内无 55min+ 参考样本
	}}
	d.rapidLeg(ctx, inst, d.wins[inst])
	if n := countNotes(t, ctx, d, "%rapid_move%"); n != 0 {
		t.Fatalf("冷启假阳性 n=%d", n)
	}
}

// TestNegativeFlat 阴性回归——横盘窗全谱零事件。
func TestNegativeFlat(t *testing.T) {
	ctx, d := setup(t)
	flatBars(t, ctx, d, "BTC-USDT-SWAP", 21, 60000, 5000, 30*time.Hour)
	if err := d.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if n := countNotes(t, ctx, d, "%"); n != 0 {
		t.Fatalf("横盘过敏产事件 n=%d", n)
	}
}

// TestStaleBarNoEvent 陈棒闸——>36h 旧棒不出新事件（禁陈旧 bar 冒充新鲜）。
func TestStaleBarNoEvent(t *testing.T) {
	ctx, d := setup(t)
	inst := "BTC-USDT-SWAP"
	flatBars(t, ctx, d, inst, 20, 60000, 5000, 74*time.Hour)
	crashBar(t, ctx, d, inst, 59671.8, 54644.3, 30000, 50*time.Hour)
	if err := d.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if n := countNotes(t, ctx, d, "%"); n != 0 {
		t.Fatalf("陈棒产假事件 n=%d", n)
	}
}

// TestFireDiscipline O-60830 火力纪律——信息档 event='观测' 不入待决、
// 崩盘级 rapid_move（非持仓 sev≥2）升件轨、同 inst 同 kind 4h 冷却窗
// 内续帧降观测档。O-69200：非持仓升件轨=digest 缓冲→Check/flush 尾
// 类级单升（scope='*'），观测档仍逐条 scope=inst。
func TestFireDiscipline(t *testing.T) {
	ctx, d := setup(t)
	inst := "SOL-USDT-SWAP" // 非持仓全宇宙档
	now := time.Now()
	count := func(event string) int {
		t.Helper()
		var n int
		if err := d.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
			WHERE esc_scope=$1 AND event=$2`, inst, event).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	digestN := func() int {
		t.Helper()
		var n int
		if err := d.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
			WHERE esc_class='market_structure' AND esc_scope='*' AND event IN ('升件','候票','观测')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// ①sev=1 信息档——1h -5%（阈 4%，sev=int(5/4)=1）→观测不升件
	d.wins[inst] = &instWin{ring: []tickSample{
		{ts: now.Add(-60 * time.Minute), px: 100},
		{ts: now, px: 95},
	}}
	d.rapidLeg(ctx, inst, d.wins[inst])
	if n := count("观测"); n != 1 {
		t.Fatalf("sev=1 应落观测档 n=%d", n)
	}
	if n := count("升件"); n != 0 {
		t.Fatalf("sev=1 信息档误入待决 n=%d", n)
	}
	// ②sev=2 崩盘级——4h -15%（阈 7%，sev=int(15/7)=2）→digest 缓冲
	d.wins[inst] = &instWin{ring: []tickSample{
		{ts: now.Add(-240 * time.Minute), px: 100},
		{ts: now, px: 85},
	}}
	d.rapidLeg(ctx, inst, d.wins[inst])
	d.flushDigest(ctx)
	if n := count("升件"); n != 0 {
		t.Fatalf("非持仓面不应逐条升件 n=%d", n)
	}
	if n := digestN(); n != 1 {
		t.Fatalf("崩盘级应聚 digest 升件 n=%d", n)
	}
	// ③冷却——lastEsc 预置同 inst|kind，sev=3 续帧（fp 异）窗内降观测
	d.lastEsc[inst+"|rapid_move"] = now
	d.wins[inst] = &instWin{ring: []tickSample{
		{ts: now.Add(-240 * time.Minute), px: 100},
		{ts: now, px: 78}, // -22% → sev=3，fp 与 s2 异帧
	}}
	d.rapidLeg(ctx, inst, d.wins[inst])
	if n := count("升件"); n != 0 {
		t.Fatalf("冷却窗内续帧不应新升 n=%d", n)
	}
	if n := count("观测"); n != 2 {
		t.Fatalf("冷却窗内续帧应降观测档 n=%d", n)
	}
}
