package sigdist

// xvenue_test.go —— 跨所信号桩测（T-0141 验收锚）：xvenue_spread/carry_diff
// 数值形+单边陈/缺不产如实+行数有界+T-0164 血统闸（派生 ts=最旧上游观测）。
import (
	"testing"
	"time"
)

// 锚：双鲜边→两族行；okx/mt5 单边陈→该对缺席；mt5_swap val NULL→carry_diff
// 缺席（换算缺件如实）；同拍重扫行数有界。
func TestXvenue(t *testing.T) {
	ctx, r := setup(t)
	if err := r.AttachConfigForTest(ctx, map[string]any{
		"bridge.xvenue.map": map[string]string{"ETH-USDT-SWAP": "ETHUSDm"},
	}); err != nil {
		t.Fatal(err)
	}
	seed := func(t *testing.T) {
		t.Helper()
		for _, q := range []string{
			`INSERT INTO md_mark_index(ts,inst_id,channel,px) VALUES(now(),'ETH-USDT-SWAP','mark-price',3000)`,
			`INSERT INTO md_ticks(ts,venue,inst_id,bid,ask) VALUES(now(),'mt5','ETHUSDm',2990,2992)`,
			`INSERT INTO md_signal(kind,key,val,meta,ts) VALUES('funding_view','ETH-USDT-SWAP',-0.0001,'{"next_funding_ts":"2099-01-01T00:00:00Z"}',now())`,
			`INSERT INTO md_signal(kind,key,val,meta,ts) VALUES('mt5_swap','ETHUSDm',-1000,'{"swap_type":5,"swap_long_ann_bps":-816,"swap_short_ann_bps":-50}',now())`,
		} {
			if _, err := r.pool.Exec(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
	}
	seed(t)
	if err := r.Xvenue(ctx); err != nil {
		t.Fatal(err)
	}
	var spread, diff float64
	if err := r.pool.QueryRow(ctx, `SELECT val FROM md_signal WHERE kind='xvenue_spread' AND key='ETH-USDT-SWAP'`).Scan(&spread); err != nil {
		t.Fatal("xvenue_spread 应落:", err)
	}
	// (3000−2991)/2991×10⁴≈30.09 bps
	if spread < 29 || spread > 31 {
		t.Fatalf("spread_bps=%v", spread)
	}
	if err := r.pool.QueryRow(ctx, `SELECT val FROM md_signal WHERE kind='carry_diff' AND key='ETH-USDT-SWAP'`).Scan(&diff); err != nil {
		t.Fatal("carry_diff 应落:", err)
	}
	// T-0203 方向腿自洽：funding<0→long_perp_short_cfd（付 funding|1095|
	// +付 swap_short_ann=−50）→净=1095−50=1045 bps（错腿当成本伪影根治）。
	if diff < 1044.9 || diff > 1045.1 {
		t.Fatalf("carry_diff=%v（应=|funding_ann|+swap_short_ann）", diff)
	}
	// 单边陈：mt5 tick 翻 5min→两族该对均缺席更新（行 ts 陈化不再刷新）
	if _, err := r.pool.Exec(ctx, `UPDATE md_ticks SET ts=now()-interval '5 minutes' WHERE venue='mt5'`); err != nil {
		t.Fatal(err)
	}
	if err := r.Xvenue(ctx); err != nil {
		t.Fatal(err)
	}
	var ts1, ts2 time.Time
	r.pool.QueryRow(ctx, `SELECT ts FROM md_signal WHERE kind='xvenue_spread' AND key='ETH-USDT-SWAP'`).Scan(&ts1)
	if err := r.Xvenue(ctx); err != nil {
		t.Fatal(err)
	}
	r.pool.QueryRow(ctx, `SELECT ts FROM md_signal WHERE kind='xvenue_spread' AND key='ETH-USDT-SWAP'`).Scan(&ts2)
	if !ts1.Equal(ts2) {
		t.Fatal("mt5 单边陈应不再刷新（ts 不变）")
	}
}

// T-0171 单键域桩锚：'mark-price' WS 行唯一键域（REST 轮询方言已退役）——
// mark 陈行（150s>120s 闸）单边陈→该对缺席如实（mt5 虽鲜不救）。
func TestXvenueMarkStale(t *testing.T) {
	ctx, r := setup(t)
	if err := r.AttachConfigForTest(ctx, map[string]any{
		"bridge.xvenue.map": map[string]string{"SOL-USDT-SWAP": "SOLUSDm"},
	}); err != nil {
		t.Fatal(err)
	}
	seed := []string{
		`INSERT INTO md_mark_index(ts,inst_id,channel,px) VALUES(now()-interval '150 seconds','SOL-USDT-SWAP','mark-price',100)`,
		`INSERT INTO md_ticks(ts,venue,inst_id,bid,ask) VALUES(now(),'mt5','SOLUSDm',200,202)`,
	}
	for _, q := range seed {
		if _, err := r.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Xvenue(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM md_signal
		WHERE kind='xvenue_spread' AND key='SOL-USDT-SWAP'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("mark 单边陈应缺席如实（不产行）")
	}
	// mark 转鲜→行落（闸窗语义复核）
	if _, err := r.pool.Exec(ctx, `UPDATE md_mark_index SET ts=now() WHERE inst_id='SOL-USDT-SWAP'`); err != nil {
		t.Fatal(err)
	}
	if err := r.Xvenue(ctx); err != nil {
		t.Fatal(err)
	}
	var val float64
	if err := r.pool.QueryRow(ctx, `SELECT val FROM md_signal
		WHERE kind='xvenue_spread' AND key='SOL-USDT-SWAP'`).Scan(&val); err != nil {
		t.Fatal("mark 鲜行应撑起 xvenue_spread:", err)
	}
	// 双陈→缺席如实（新拍零刷新）
	if _, err := r.pool.Exec(ctx, `UPDATE md_ticks SET ts=now()-interval '5 minutes' WHERE venue='mt5'`); err != nil {
		t.Fatal(err)
	}
	var ts1, ts2 time.Time
	r.pool.QueryRow(ctx, `SELECT ts FROM md_signal WHERE kind='xvenue_spread' AND key='SOL-USDT-SWAP'`).Scan(&ts1)
	if err := r.Xvenue(ctx); err != nil {
		t.Fatal(err)
	}
	r.pool.QueryRow(ctx, `SELECT ts FROM md_signal WHERE kind='xvenue_spread' AND key='SOL-USDT-SWAP'`).Scan(&ts2)
	if !ts1.Equal(ts2) {
		t.Fatal("双陈应不刷新（缺席如实不变）")
	}
}

// T-0164 血统闸桩锚（派单钦定：上游陈→派生行即陈）：
// swap 观测 2h 陈（8h 推导窗内）+funding 鲜→carry_diff 行落但 ts=swap 观测
// ts（2h 前，非写拍 now）——禁合成面自盖章冒充鲜；T-0383 翻转：消费闸
// 改源节拍界 8h（最慢源拍×2），2h 陈行=源拍内当值→消费面可见，超界
// （9h>8h）仍视缺席——闸收窄非拆。spread 同律（ts=最旧边 tick 观测 30s 前）。
func TestXvenueLineage(t *testing.T) {
	ctx, r := setup(t)
	if err := r.AttachConfigForTest(ctx, map[string]any{
		"bridge.xvenue.map": map[string]string{"ETH-USDT-SWAP": "ETHUSDm"},
	}); err != nil {
		t.Fatal(err)
	}
	md(t, ctx, r, `INSERT INTO md_mark_index(ts,inst_id,channel,px)
		VALUES(now()-interval '10 seconds','ETH-USDT-SWAP','mark-price',3000)`)
	md(t, ctx, r, `INSERT INTO md_ticks(ts,venue,inst_id,bid,ask)
		VALUES(now()-interval '30 seconds','mt5','ETHUSDm',2990,2992)`)
	md(t, ctx, r, `INSERT INTO md_signal(kind,key,val,meta,ts) VALUES
		('funding_view','ETH-USDT-SWAP',-0.0001,'{"next_funding_ts":"2099-01-01T00:00:00Z"}',now()-interval '5 seconds'),
		('mt5_swap','ETHUSDm',-1000,'{"swap_type":5}',now()-interval '2 hours')`)
	if err := r.Xvenue(ctx); err != nil {
		t.Fatal(err)
	}
	var spreadTs, carryTs time.Time
	if err := r.pool.QueryRow(ctx, `SELECT ts FROM md_signal
		WHERE kind='xvenue_spread' AND key='ETH-USDT-SWAP'`).Scan(&spreadTs); err != nil {
		t.Fatal("xvenue_spread 应落:", err)
	}
	// spread ts=最旧边 mt5 tick 观测（30s 前——非写拍 now()）。
	if age := time.Since(spreadTs); age < 25*time.Second || age > 60*time.Second {
		t.Fatalf("spread ts 应=最旧上游观测（tick 30s 前）got age=%v", age)
	}
	if err := r.pool.QueryRow(ctx, `SELECT ts FROM md_signal
		WHERE kind='carry_diff' AND key='ETH-USDT-SWAP'`).Scan(&carryTs); err != nil {
		t.Fatal("carry_diff 应落:", err)
	}
	// carry ts=最旧上游 mt5_swap 观测（2h 前——funding 虽鲜不救）。
	if age := time.Since(carryTs); age < 110*time.Minute {
		t.Fatalf("carry ts 应=swap 观测（2h 前）got age=%v", age)
	}
	// T-0383 翻转桩锚：2h 陈行=源节拍界（8h）内当值→消费面可见（修前统一
	// 120s 闸恒视缺席）；超界 9h 仍视缺席——闸未拆。
	if _, ok, _ := Fresh(ctx, r.pool, "carry_diff", "ETH-USDT-SWAP"); !ok {
		t.Fatal("swap 上游陈 2h（8h 界内）→carry_diff 消费面应可见（T-0383 源节拍界）")
	}
	if _, err := r.pool.Exec(ctx, `UPDATE md_signal SET ts=now()-interval '9 hours'
		WHERE kind='carry_diff' AND key='ETH-USDT-SWAP'`); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := Fresh(ctx, r.pool, "carry_diff", "ETH-USDT-SWAP"); ok {
		t.Fatal("carry_diff 9h 超源节拍界（8h）应视缺席——闸未拆")
	}
}

// 锚（O-49278）：mt5_swap 实键=户命名空间 venue:sym（fin_0257/O-37448——
// xmglobal:BTCUSD# 在案）而 bridge.xvenue.map 值=裸 sym——writeCarry/
// mt5Mid 裸键直查必 miss→carry_diff 静默缺席。解析=双形匹配：裸键精确
// 优先（exness 存量兼容），右段全键次之；meta mt5_symbol 仍载裸 sym。
func TestXvenueCarryVenuePrefixedKey(t *testing.T) {
	ctx, r := setup(t)
	if err := r.AttachConfigForTest(ctx, map[string]any{
		"bridge.xvenue.map": map[string]string{"BTC-USDT-SWAP": "BTCUSD#"},
	}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO md_mark_index(ts,inst_id,channel,px) VALUES(now(),'BTC-USDT-SWAP','mark-price',60000)`,
		`INSERT INTO md_ticks(ts,venue,inst_id,bid,ask) VALUES(now(),'mt5','BTCUSD#',59900,59910)`,
		`INSERT INTO md_signal(kind,key,val,meta,ts) VALUES('funding_view','BTC-USDT-SWAP',0.0001,'{"next_funding_ts":"2099-01-01T00:00:00Z"}',now())`,
		`INSERT INTO md_signal(kind,key,val,meta,ts) VALUES('mt5_swap','xmglobal:BTCUSD#',-500,'{"swap_type":1,"swap_long_ann_bps":-800,"swap_short_ann_bps":-50}',now())`,
	} {
		if _, err := r.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Xvenue(ctx); err != nil {
		t.Fatal(err)
	}
	var diff float64
	if err := r.pool.QueryRow(ctx, `SELECT val FROM md_signal
		WHERE kind='carry_diff' AND key='BTC-USDT-SWAP'`).Scan(&diff); err != nil {
		t.Fatal("carry_diff 应落（裸 map 值解析到 xmglobal:BTCUSD#）:", err)
	}
	// 验收钉：meta mt5_symbol=裸 sym（消费面键域不变）。
	var mt5sym string
	if err := r.pool.QueryRow(ctx, `SELECT meta->>'mt5_symbol' FROM md_signal
		WHERE kind='carry_diff' AND key='BTC-USDT-SWAP'`).Scan(&mt5sym); err != nil {
		t.Fatal(err)
	}
	if mt5sym != "BTCUSD#" {
		t.Fatalf("meta mt5_symbol=%q 应=BTCUSD#（裸 sym 不变）", mt5sym)
	}
	// 影子臂同径：catalog 含 venue 前缀键时 mt5Mid 快照回落须解析全键。
	if _, err := r.pool.Exec(ctx, `UPDATE md_ticks SET ts=now()-interval '5 minutes'
		WHERE inst_id='BTCUSD#'`); err != nil {
		t.Fatal(err)
	}
	// 影子候选=map 外对——okx.symbols 加第二对验证 mt5Mid 回落。
	if err := r.AttachConfigForTest(ctx, map[string]any{
		"okx.symbols": []string{"BTC-USDT-SWAP", "XAU-USDT-SWAP"},
	}); err != nil {
		t.Fatal(err)
	}
	// XAU 无对应 broker 符→不产；BTC 在 map 内不双产——影子候选域不
	// 覆盖本锚（mt5Mid 回落由 TestXvenueShadowMidPriority 裸键径覆盖，
	// 前缀回落同 SwapKeyOK 单实现）。
}
