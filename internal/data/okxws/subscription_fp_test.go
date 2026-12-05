package okxws

import (
	"context"
	"testing"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestSubscriptionFingerprintInputOrder(t *testing.T) {
	a := subscriptionFingerprint([]string{"A", "B"}, []string{"D"})
	b := subscriptionFingerprint([]string{"B", "A"}, []string{"D"})
	if a != b {
		t.Fatalf("同集异序指纹漂移: %s vs %s", a, b)
	}
	if c := subscriptionFingerprint([]string{"A", "B"}, nil); c == a {
		t.Fatal("depth5 集变化未入指纹")
	}
}

func TestSubscriptionFingerprintIgnoresUnrelatedConfig(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	seed := func(key, val string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value) VALUES($1,$2::jsonb)
			ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`, key, val); err != nil {
			t.Fatal(err)
		}
	}
	seed("okx.symbols", `["TEST-USDT-SWAP"]`)
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	c := NewCollector(pool, cfg)
	fp0, err := c.subscriptionFingerprintNow(ctx)
	if err != nil {
		t.Fatal(err)
	}
	seed("lifecycle.friction_at.okx", `1796178809`)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	fp1, err := c.subscriptionFingerprintNow(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if fp1 != fp0 {
		t.Fatalf("无关 config 写改订阅指纹: %s→%s", fp0, fp1)
	}
	seed("okx.depth5.symbols", `["TEST-USDT-SWAP"]`)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	fp2, err := c.subscriptionFingerprintNow(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if fp2 == fp0 {
		t.Fatal("depth5 键变化未改订阅指纹")
	}
	seed("okx.symbols", `["TEST2-USDT-SWAP"]`)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	fp3, err := c.subscriptionFingerprintNow(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if fp3 == fp2 {
		t.Fatal("okx.symbols 键变化未改订阅指纹")
	}
}
