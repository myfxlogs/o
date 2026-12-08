package ledger

// diff_same_value_test.go —— O-70820 同值差 24h 一火闸锚：同币种同值
// 差（±1%）窗内只升一次，值变化才再升——静态疤不再每拍复烧唤知
// （OKB $24.90 连发实证案）。夹具同 diff_noise_floor_test 族：
// 史行须销案态（未销史行触发 escpost dedup=压火归因不可辨）。

import (
	"testing"
)

func TestDiffSameValueSuppress(t *testing.T) {
	ctx, r := setup(t)
	// 史已火 $24.90（销案态 2h 前）——当拍 diff=$24.90 同值：压火零新升件。
	seedResolvedEsc(t, ctx, r, 24.90, 2)
	before := escCount(t, ctx, r)
	noiseDiffFixture(t, ctx, r, 75.10) // |100−75.10|=24.90 同值
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := escCount(t, ctx, r); got != before {
		t.Fatalf("同值复火应压火 got %d→%d——重复告警病未愈", before, got)
	}
	if r.rej.Snapshot()["ledger/diff_same_value"] == 0 {
		t.Fatal("压火未计数——diff_same_value 拒因缺")
	}
}

func TestDiffSameValueChangedFires(t *testing.T) {
	ctx, r := setup(t)
	seedResolvedEsc(t, ctx, r, 24.90, 2)
	before := escCount(t, ctx, r)
	noiseDiffFixture(t, ctx, r, 70.00) // |100−70|=30.00 较参照 +20% 值变
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := escCount(t, ctx, r); got != before+1 {
		t.Fatalf("值变应照火 got %d→%d——同值闸误压新信息", before, got)
	}
}

func TestDiffSameValueSlightChangeSuppress(t *testing.T) {
	ctx, r := setup(t)
	seedResolvedEsc(t, ctx, r, 24.90, 2)
	before := escCount(t, ctx, r)
	noiseDiffFixture(t, ctx, r, 75.05) // |100−75.05|=24.95 较参照 +0.2% 带内
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := escCount(t, ctx, r); got != before {
		t.Fatalf("±1%% 带内微漂应压火 got %d→%d", before, got)
	}
}

func TestDiffSameValueStaleHistoryFires(t *testing.T) {
	ctx, r := setup(t)
	// 史行龄 30h 超 24h 窗——窗外同值不参闸，当拍照火。
	seedResolvedEsc(t, ctx, r, 24.90, 30)
	before := escCount(t, ctx, r)
	noiseDiffFixture(t, ctx, r, 75.10)
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if got := escCount(t, ctx, r); got != before+1 {
		t.Fatalf("窗外史行不应成闸——照火 got %d→%d", before, got)
	}
}
