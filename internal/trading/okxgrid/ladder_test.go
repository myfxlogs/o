// ladder_test.go —— O-70510 网格判决环阶梯输入面桩测：
// ①lxTiers 帧龄/缺席 fail-closed ②lxBotGates kill/cap 批读
// ③lxKillOverride 安全件直通 ④lxScaleOK 档闸+帽余量。
package okxgrid

import (
	"context"
	"testing"
	"time"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func lxRunner(t *testing.T) (context.Context, *Runner) {
	pool := testutil.PoolIsolated(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	return ctx, &Runner{pool: pool}
}

func TestLxFamTierName(t *testing.T) {
	if got := lxFamOf("okx", "BTC-USDT-SWAP"); got != "bot:okx:BTC-USDT-SWAP" {
		t.Fatalf("famOf=%q", got)
	}
	if lxTierName(-1) != "none" || lxTierName(4) != "live_scaled" ||
		lxTierName(0) != "dormant" {
		t.Fatalf("tierName 异形")
	}
}

func TestLxTiers(t *testing.T) {
	ctx, r := lxRunner(t)
	// 无帧→fail-closed 空图。
	if m, ok := r.lxTiers(ctx); ok || m != nil {
		t.Fatalf("无帧应 fail-closed: ok=%v m=%v", ok, m)
	}
	// 鲜帧→fam→sug 序数图。
	if _, err := r.pool.Exec(ctx, `INSERT INTO ops_event
		(seat,event,ticket,note,ts) VALUES('探测席','量表','evidence_ladder',
		'v=f1 | fam=bot:okx:AAA lvl=4 act=live_small rsug=live_small sug=live_small n=1 | fam=bot:okx:BBB lvl=2 act=probe rsug=probe sug=probe n=1', now())`); err != nil {
		t.Fatal(err)
	}
	m, ok := r.lxTiers(ctx)
	if !ok || m["bot:okx:AAA"] != 3 || m["bot:okx:BBB"] != 2 {
		t.Fatalf("tiers=%v ok=%v", m, ok)
	}
	// 超龄 fail-closed 由 TestLxTiersStaleBoundary 覆盖（ops_event
	// append-only 禁 UPDATE——陈帧须以旧 ts INSERT 造）。
}

func TestLxBotGates(t *testing.T) {
	ctx, r := lxRunner(t)
	for _, q := range []struct{ k, v string }{
		{"gate.kill.bot:okx:AAA", "true"},
		{"ladder.cap.bot:okx:BBB.usd", "500"},
		{"ladder.cap.bot:okx:CCC.usd", "0"},
	} {
		if _, err := r.pool.Exec(ctx,
			`INSERT INTO app_config(key,value) VALUES($1,$2::jsonb)
			 ON CONFLICT(key) DO UPDATE SET value=$2::jsonb`, q.k, q.v); err != nil {
			t.Fatal(err)
		}
	}
	g, err := r.lxBotGates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !g["bot:okx:AAA"].kill {
		t.Fatalf("AAA kill 未读: %+v", g["bot:okx:AAA"])
	}
	if !g["bot:okx:BBB"].hasCap || g["bot:okx:BBB"].capUSD != 500 {
		t.Fatalf("BBB cap 未读: %+v", g["bot:okx:BBB"])
	}
	if !g["bot:okx:CCC"].hasCap || g["bot:okx:CCC"].capUSD != 0 {
		t.Fatalf("CCC cap0 未读: %+v", g["bot:okx:CCC"])
	}
	if _, ok := g["bot:okx:DDD"]; ok {
		t.Fatalf("DDD 无键不应入图")
	}
}

func TestLxKillOverride(t *testing.T) {
	// kill 真+常判→改判 vStop。
	if k, ov := lxKillOverride(vHold, true); k != vStop || !ov {
		t.Fatalf("hold→kill 应改判: %v %v", k, ov)
	}
	if k, ov := lxKillOverride(vScale, true); k != vStop || !ov {
		t.Fatalf("scale→kill 应改判: %v %v", k, ov)
	}
	// 安全件直通——vStop/vBandStop 不重复覆盖。
	if k, ov := lxKillOverride(vStop, true); k != vStop || ov {
		t.Fatalf("vStop 应直通: %v %v", k, ov)
	}
	if k, ov := lxKillOverride(vBandStop, true); k != vBandStop || ov {
		t.Fatalf("vBandStop 应直通（破带急停不等滞回）: %v %v", k, ov)
	}
	// kill 假→原判不动。
	if k, ov := lxKillOverride(vHold, false); k != vHold || ov {
		t.Fatalf("kill 假应让位: %v %v", k, ov)
	}
}

func TestLxScaleOK(t *testing.T) {
	// 档闸——tier<min 拒（-1 无证据 fail-closed）。
	if lxScaleOK(-1, 3, 0, 100, 500, true) {
		t.Fatalf("无证据 tier=-1 不应放大")
	}
	if lxScaleOK(2, 3, 0, 100, 500, true) {
		t.Fatalf("tier=2<min3 不应放大")
	}
	if !lxScaleOK(3, 3, 0, 100, 500, true) {
		t.Fatalf("tier=3≥min3 应放行")
	}
	// 帽余量——instInv+新增≤cap 放行；超帽拒；cap 缺席=无约束。
	if lxScaleOK(4, 3, 450, 100, 500, true) {
		t.Fatalf("450+100=550>500 应拒")
	}
	if lxScaleOK(4, 3, 401, 100, 500, true) {
		t.Fatalf("401+100=501>500 应拒（+0.005 容差内仍拒）")
	}
	if !lxScaleOK(4, 3, 400, 100, 500, true) {
		t.Fatalf("400+100=500=cap 应放行")
	}
	if !lxScaleOK(4, 3, 9999, 100, 0, false) {
		t.Fatalf("cap 缺席应无约束放行")
	}
}

func TestLxTiersStaleBoundary(t *testing.T) {
	ctx, r := lxRunner(t)
	// 帧龄恰界内（47h）→在；界外（49h）→fail-closed。
	for _, h := range []float64{47, 49} {
		ts := time.Now().Add(-time.Duration(h * float64(time.Hour)))
		if _, err := r.pool.Exec(ctx, `INSERT INTO ops_event
			(seat,event,ticket,note,ts) VALUES('探测席','量表','evidence_ladder',
			'v=f fam=bot:okx:AAA lvl=4 act=x rsug=live_small sug=live_small n=1',$1)`,
			ts); err != nil {
			t.Fatal(err)
		}
		_, ok := r.lxTiers(ctx)
		if want := h < 48; ok != want {
			t.Fatalf("age=%.0fh ok=%v want %v", h, ok, want)
		}
	}
}
