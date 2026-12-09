package guard

import (
	"context"
	"testing"
	"time"
)

// O-71090 锚：kill_switch 续平归因——非 dd 源落闸不得冒名 dd_30d
// （#98325 密钥泄误触发反射弧→旧径全平记 dd_30d 实锤）。归因=updated_by
// 最近写者实账：reflex-arc+烙痕对拍→kill_switch_flatten+reflex_arc_kind；
// 烙痕陈迹/人工源→kill_switch_flatten 如实记源；guard-dd 照旧 dd_30d。

// scorchArc 落「急诊反射」烙痕行（reflexFire 同构——seat=探测席）。
func scorchArc(t *testing.T, ctx context.Context, w *Warden, bleed string) {
	t.Helper()
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('探测席','急诊反射','',$1)`,
		"反射="+bleed+" 判据=测试判据 停=config_bool:risk.kill_switch 前值=false——复活=scripts/reflex_revive.sh"); err != nil {
		t.Fatal(err)
	}
}

// killSwitchSet 落闸+归因戳（updated_by=写者实账——reflexFire/本件/复活径同构）。
func killSwitchSet(t *testing.T, ctx context.Context, w *Warden, by string) {
	t.Helper()
	if _, err := w.pool.Exec(ctx,
		"UPDATE app_config SET value='true'::jsonb, updated_by=$1 WHERE key='risk.kill_switch'", by); err != nil {
		t.Fatal(err)
	}
}

// closeKV 读仓平仓归因载荷（reason_kv.close——O-70530 归因落账面）。
func closeKV(t *testing.T, ctx context.Context, w *Warden, posID int64, key string) string {
	t.Helper()
	var v *string
	if err := w.pool.QueryRow(ctx,
		`SELECT reason_kv->'close'->>$2 FROM fin_position WHERE id=$1`, posID, key).Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v == nil {
		return ""
	}
	return *v
}

// TestKillSwitchReflexArcFlatten 反射弧源落闸续平：trigger=kill_switch_flatten
// （非 dd_30d）+reflex_arc_kind=密钥泄+kill_switch_source=reflex-arc+flatten。
func TestKillSwitchReflexArcFlatten(t *testing.T) {
	ctx, w, fx := setup(t)
	ddSeed(t, ctx, w, 100, nil) // 挂权益件过 ddScan 前置（续平不判撤）
	killSwitchSet(t, ctx, w, "reflex-arc")
	reloadCfg(t, ctx, w)
	scorchArc(t, ctx, w, "密钥泄") // 烙痕 ts 晚于 updated_at=合法对
	posID := mkPosition(t, ctx, w, "live", 1, time.Now().Add(-time.Hour))
	w.ddScan(ctx)
	if len(fx.calls) != 1 {
		t.Fatalf("落闸态未续平: calls=%d", len(fx.calls))
	}
	closed, _, trig := posClosed(t, ctx, w, posID)
	if !closed || trig != killFlatTrigger {
		t.Fatalf("反射弧源平仓归因错: closed=%v trig=%v（应 kill_switch_flatten）", closed, trig)
	}
	if got := closeKV(t, ctx, w, posID, "trigger_kind"); got != killFlatTrigger {
		t.Fatalf("reason_kv.trigger_kind=%q", got)
	}
	for k, want := range map[string]string{
		"kill_switch_source": "reflex-arc",
		"reflex_arc_kind":    "密钥泄",
		"flatten":            "true",
	} {
		if got := closeKV(t, ctx, w, posID, k); got != want {
			t.Fatalf("reason_kv.%s=%q（应 %q）", k, got, want)
		}
	}
}

// TestKillSwitchManualFlatten 人工/未知源落闸续平：如实记 manual 不冒名。
func TestKillSwitchManualFlatten(t *testing.T) {
	ctx, w, fx := setup(t)
	ddSeed(t, ctx, w, 100, nil)
	killSwitchSet(t, ctx, w, "") // 归因列缺席=人工径
	reloadCfg(t, ctx, w)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now().Add(-time.Hour))
	w.ddScan(ctx)
	if len(fx.calls) != 1 {
		t.Fatalf("落闸态未续平: calls=%d", len(fx.calls))
	}
	closed, _, trig := posClosed(t, ctx, w, posID)
	if !closed || trig != killFlatTrigger {
		t.Fatalf("人工源平仓归因错: closed=%v trig=%v", closed, trig)
	}
	if got := closeKV(t, ctx, w, posID, "kill_switch_source"); got != "manual" {
		t.Fatalf("kill_switch_source=%q（应 manual）", got)
	}
}

// TestKillSwitchStaleScorchManual updated_by='reflex-arc' 但烙痕陈于
// updated_at=人工改写遗存冒名防——判 manual 不采信陈迹。
func TestKillSwitchStaleScorchManual(t *testing.T) {
	ctx, w, fx := setup(t)
	ddSeed(t, ctx, w, 100, nil)
	if _, err := w.pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note,ts)
		 VALUES('探测席','急诊反射','','反射=密钥泄 判据=x 停=config_bool:risk.kill_switch 前值=false——复活=x',
		        now()-interval '1 hour')`); err != nil {
		t.Fatal(err)
	}
	killSwitchSet(t, ctx, w, "reflex-arc") // updated_at=now() 晚于陈烙痕
	reloadCfg(t, ctx, w)
	posID := mkPosition(t, ctx, w, "live", 1, time.Now().Add(-time.Hour))
	w.ddScan(ctx)
	closed, _, trig := posClosed(t, ctx, w, posID)
	if !closed || trig != killFlatTrigger {
		t.Fatalf("陈迹面归因错: closed=%v trig=%v", closed, trig)
	}
	if got := closeKV(t, ctx, w, posID, "kill_switch_source"); got != "manual" {
		t.Fatalf("陈迹面 kill_switch_source=%q（应 manual——updated_by 遗存不采信）", got)
	}
	if len(fx.calls) != 1 {
		t.Fatalf("陈迹面未续平: calls=%d", len(fx.calls))
	}
}

// TestDDTripGuardDDAttribution 真 dd 触线：落闸带 guard-dd 戳→续平照旧
// dd_30d（归因修正不伤本职——updated_by 实账回读同词）。
func TestDDTripGuardDDAttribution(t *testing.T) {
	ctx, w, fx := setup(t)
	ddSeed(t, ctx, w, 96, map[string]float64{"'2 days'": 100})
	posID := mkPosition(t, ctx, w, "live", 1, time.Now().Add(-time.Hour))
	r := newDDRig(t, ctx, w)
	r.feed(96, 96, 96)
	r.close(96)
	var by string
	if err := w.pool.QueryRow(ctx,
		"SELECT updated_by FROM app_config WHERE key='risk.kill_switch'").Scan(&by); err != nil {
		t.Fatal(err)
	}
	if by != "guard-dd" {
		t.Fatalf("dd 落闸归因戳=%q（应 guard-dd）", by)
	}
	closed, _, trig := posClosed(t, ctx, w, posID)
	if !closed || trig != ddTrigger {
		t.Fatalf("dd 源平仓归因错: closed=%v trig=%v（应 dd_30d）", closed, trig)
	}
	if len(fx.calls) != 1 {
		t.Fatalf("dd 触发拍平仓 calls=%d", len(fx.calls))
	}
}
