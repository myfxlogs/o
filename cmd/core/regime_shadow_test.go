// regime_shadow_test.go —— 网格×regime 影子账回放闸（O-60880 验收锚）：
// ①崩盘窗回放=breaking 态+网格分歧帧（阳性锚）；②横盘窗=零 breaking
// 零分歧（阴性锚）；③同向 rapid_move×3=trending；④网格 klines 漂移
// ≥12%=trending 兜底（无事件品种）。
package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func regimeSetup(t *testing.T) (context.Context, coreService) {
	t.Helper()
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM ops_event WHERE esc_class LIKE 'market_structure%'
			OR ticket='regime_shadow'`,
		`DELETE FROM fin_bot_equity_snap`, `DELETE FROM fin_bot_order`,
		`DELETE FROM md_klines`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return ctx, coreService{pool: pool}
}

// mktsEv 落一帧市场结构事件（形与 mktstruct fire() 落行同构）。
func mktsEv(t *testing.T, ctx context.Context, svc coreService, inst, kind, dir string, sev int) {
	t.Helper()
	note := "mkts " + kind + " tier=A " + kind + " inst=" + inst + " dir=" + dir +
		" anchor=20261202T16h sev=s" + string(rune('0'+sev)) + " fp=mkt:okx:" + inst + ":" + kind + ":x:s" + string(rune('0'+sev))
	if _, err := svc.pool.Exec(ctx, `INSERT INTO ops_event
		(seat,event,ticket,note,esc_class,esc_scope)
		VALUES('探测席','升件','',$1,$2,$3)`, note, "market_structure", inst); err != nil {
		t.Fatal(err)
	}
}

func gridBot(t *testing.T, ctx context.Context, svc coreService, inst string) {
	t.Helper()
	if _, err := svc.pool.Exec(ctx, `INSERT INTO fin_bot_order
		(inst_id,algo_id,params,state) VALUES($1,$2,'{"gridNum":10}','launched')`,
		inst, "algo-"+inst); err != nil {
		t.Fatal(err)
	}
}

func flatKlines(t *testing.T, ctx context.Context, svc coreService, inst string, n int, px float64) {
	t.Helper()
	for i := n; i >= 1; i-- {
		if _, err := svc.pool.Exec(ctx, `INSERT INTO md_klines
			(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
			VALUES('okx',$1,'1D',$2,$3,$3,$3,$3,1,1,true)`,
			inst, time.Now().Add(-time.Duration(i)*24*time.Hour), px); err != nil {
			t.Fatal(err)
		}
	}
}

func regimeNote(t *testing.T, ctx context.Context, svc coreService) string {
	t.Helper()
	var n string
	if err := svc.pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE ticket='regime_shadow' ORDER BY id DESC LIMIT 1`).Scan(&n); err != nil {
		t.Fatalf("regime_shadow 帧缺席: %v", err)
	}
	return n
}

// TestRegimeShadowBreaking 崩盘窗回放阳性锚——range_break 事件在案+
// 活网格同 inst → breaking/hi+分歧帧（影子纪律应姿势=停开·收紧）。
func TestRegimeShadowBreaking(t *testing.T) {
	ctx, svc := regimeSetup(t)
	inst := "BTC-USDT-SWAP"
	mktsEv(t, ctx, svc, inst, "range_break", "down", 1)
	gridBot(t, ctx, svc, inst)
	svc.regimeShadowCheck(ctx, nil)
	note := regimeNote(t, ctx, svc)
	if !strings.Contains(note, inst+":breaking/hi") {
		t.Fatalf("崩盘窗未判 breaking: %s", note)
	}
	if !strings.Contains(note, "差异=1") || !strings.Contains(note, "⚠分歧") {
		t.Fatalf("网格分歧未记账: %s", note)
	}
}

// TestRegimeShadowRanging 横盘阴性锚——无事件+平盘 klines → ranging，
// 零 breaking 零分歧（禁过敏）。
func TestRegimeShadowRanging(t *testing.T) {
	ctx, svc := regimeSetup(t)
	inst := "ETH-USDT-SWAP"
	gridBot(t, ctx, svc, inst)
	flatKlines(t, ctx, svc, inst, 10, 3000)
	svc.regimeShadowCheck(ctx, nil)
	note := regimeNote(t, ctx, svc)
	if strings.Contains(note, "breaking") || strings.Contains(note, "⚠分歧") {
		t.Fatalf("横盘窗误报: %s", note)
	}
	if !strings.Contains(note, inst+":ranging") {
		t.Fatalf("横盘未判 ranging: %s", note)
	}
}

// TestRegimeShadowTrendingEvents 同向 rapid_move×3 → trending（事件流
// 趋势证据——sev<3 不入 breaking）。
func TestRegimeShadowTrendingEvents(t *testing.T) {
	ctx, svc := regimeSetup(t)
	inst := "SOL-USDT-SWAP"
	for i := 0; i < 3; i++ {
		mktsEv(t, ctx, svc, inst, "rapid_move", "down", 1)
	}
	svc.regimeShadowCheck(ctx, nil)
	note := regimeNote(t, ctx, svc)
	if !strings.Contains(note, inst+":trending/mid/down") {
		t.Fatalf("同向 rapid×3 未判 trending: %s", note)
	}
}

// TestRegimeShadowGridDrift 网格 inst 无事件但 klines 首末漂移 -15%
// → trending/down+分歧（趋势兜底证据面）。
func TestRegimeShadowGridDrift(t *testing.T) {
	ctx, svc := regimeSetup(t)
	inst := "DOGE-USDT-SWAP"
	gridBot(t, ctx, svc, inst)
	for i := 10; i >= 1; i-- {
		px := 0.10
		if i <= 2 {
			px = 0.085 // 末两棒 -15% 漂移
		}
		if _, err := svc.pool.Exec(ctx, `INSERT INTO md_klines
			(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
			VALUES('okx',$1,'1D',$2,$3,$3,$3,$3,1,1,true)`,
			inst, time.Now().Add(-time.Duration(i)*24*time.Hour), px); err != nil {
			t.Fatal(err)
		}
	}
	svc.regimeShadowCheck(ctx, nil)
	note := regimeNote(t, ctx, svc)
	if !strings.Contains(note, inst+":trending/mid/down") {
		t.Fatalf("网格漂移未判 trending: %s", note)
	}
	if !strings.Contains(note, "⚠分歧") {
		t.Fatalf("trending 网格分歧未记账: %s", note)
	}
}
