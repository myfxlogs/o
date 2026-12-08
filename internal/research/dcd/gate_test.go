package dcd

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestRetirementRequiresMoreThanNFailuresAndSurvivesRestart(t *testing.T) {
	ctx, r := setup(t)
	// fin_0113 seeds N=3. Exactly N failures do not retire the arm.
	r.failStreak = 3
	if err := r.maybeAutoRetire(ctx, errors.New("read failure")); err != nil {
		t.Fatal(err)
	}
	if r.retired || count(t, ctx, r, `SELECT count(*) FROM fin_condition_gap
		WHERE surface='dcd-fail-streak'`) != 0 {
		t.Fatal("N failures must not trigger strict >N retirement")
	}

	// N+1 atomically writes a persistent stop request and an escalation event.
	r.failStreak = 4
	if err := r.maybeAutoRetire(ctx, errors.New("read failure")); err != nil {
		t.Fatal(err)
	}
	if !r.retired {
		t.Fatal("N+1 failures did not retire DCD")
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM fin_condition_gap
		WHERE kind='permission' AND venue='okx' AND surface='dcd-fail-streak'
		AND state='pending'`); n != 1 {
		t.Fatalf("persistent retirement request count=%d want 1", n)
	}
	if n := count(t, ctx, r, `SELECT count(*) FROM ops_event
		WHERE ticket='T-0353' AND event IN ('升件','候票','观测') AND seat='research/dcd'`); n != 1 {
		t.Fatalf("escalation event count=%d want 1", n)
	}

	// A fresh Runner observes the SG request and does not enumerate products.
	next := NewRunner(r.pool, r.cfg).AttachFin(r.pool)
	calls := 0
	next.AttachFeed(func(context.Context, Surface) ([]Product, error) {
		calls++
		return nil, nil
	})
	if err := next.scanTracked(ctx); err != nil {
		t.Fatal(err)
	}
	if calls != 0 || !next.retired {
		t.Fatalf("restart ignored pending retirement: calls=%d retired=%v", calls, next.retired)
	}

	// Reject/dismiss keep the stop; explicit owner fulfillment releases it.
	if _, err := r.pool.Exec(ctx, `UPDATE fin_condition_gap SET state='rejected'
		WHERE surface='dcd-fail-streak' AND state='pending'`); err != nil {
		t.Fatal(err)
	}
	if err := next.scanTracked(ctx); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatal("rejected retirement request must keep DCD stopped")
	}
	if _, err := r.pool.Exec(ctx, `UPDATE fin_condition_gap SET state='fulfilled'
		WHERE surface='dcd-fail-streak' AND state='rejected'`); err != nil {
		t.Fatal(err)
	}
	if err := next.scanTracked(ctx); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || next.retired || next.failStreak != 0 {
		t.Fatalf("fulfilled request did not rearm cleanly: calls=%d retired=%v streak=%d",
			calls, next.retired, next.failStreak)
	}
}

func TestThrottledNoopDoesNotClearFailureStreak(t *testing.T) {
	ctx, r := setup(t)
	r.failStreak = 2
	r.lastAt = time.Now()
	if err := r.scanTracked(ctx); err != nil {
		t.Fatal(err)
	}
	if r.failStreak != 2 {
		t.Fatalf("throttled no-op falsely cleared failure streak: %d", r.failStreak)
	}
}

// 工单#45761 钉：期界超时=端点慢非枚举败——scanTimeoutError 分型不入
// failStreak 判死账（timeoutStreak 走指数退避档）；真 venue 败照旧连败计。
func TestScanTimeoutClassifiedOutsideFailureStreak(t *testing.T) {
	ctx, r := setup(t)
	if _, err := r.pool.Exec(ctx, `INSERT INTO app_config(key,value)
		VALUES('research.dcd.scan_timeout_s','1') ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	if err := r.cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	r.AttachFeed(func(fctx context.Context, s Surface) ([]Product, error) {
		<-fctx.Done()
		return nil, fctx.Err()
	})
	if err := r.scanTracked(ctx); err == nil {
		t.Fatal("期界超时应上抛 err")
	}
	if r.failStreak != 0 || r.timeoutStreak != 1 {
		t.Fatalf("超时分型错账: failStreak=%d timeoutStreak=%d", r.failStreak, r.timeoutStreak)
	}
	if r.retired {
		t.Fatal("超时不应触发判死")
	}
	// 真败照旧连败计（timeoutStreak 清零——拍距回 base 档）。
	r.lastAt = time.Now().Add(-time.Hour) // sched-exempt-ok（节流窗让位——桩拟跨拍）
	r.AttachFeed(func(context.Context, Surface) ([]Product, error) {
		return nil, errors.New("venue 5xx")
	})
	if err := r.scanTracked(ctx); err == nil {
		t.Fatal("真败应上抛 err")
	}
	if r.failStreak != 1 || r.timeoutStreak != 0 {
		t.Fatalf("真败分账错: failStreak=%d timeoutStreak=%d", r.failStreak, r.timeoutStreak)
	}
}

// 工单#46283 钉：内层 feed/http 死线先爆（err 链载 DeadlineExceeded 但外层
// 包络未触）——同归 timeoutStreak 不入 failStreak 判死账（#45761 只盖外层
// 判词，升件#46278 实证内层口同病灶再进）；非死线读败照旧连败计。
func TestInnerDeadlineClassifiedAsTimeout(t *testing.T) {
	ctx, r := setup(t)
	r.AttachFeed(func(context.Context, Surface) ([]Product, error) {
		return nil, fmt.Errorf("面内 http 死线先爆: %w", context.DeadlineExceeded)
	})
	if err := r.scanTracked(ctx); err == nil {
		t.Fatal("内层死线应上抛 err")
	}
	if r.failStreak != 0 || r.timeoutStreak != 1 {
		t.Fatalf("内层死线分账错: failStreak=%d timeoutStreak=%d", r.failStreak, r.timeoutStreak)
	}
	if r.retired {
		t.Fatal("内层死线不应触发判死")
	}
	// 反例：非死线读败照旧连败计（timeoutStreak 清零——拍距回 base 档）。
	r.lastAt = time.Now().Add(-2 * time.Hour) // sched-exempt-ok（节流窗让位——桩拟跨拍）
	r.AttachFeed(func(context.Context, Surface) ([]Product, error) {
		return nil, errors.New("venue 5xx")
	})
	if err := r.scanTracked(ctx); err == nil {
		t.Fatal("真败应上抛 err")
	}
	if r.failStreak != 1 || r.timeoutStreak != 0 {
		t.Fatalf("真败分账错: failStreak=%d timeoutStreak=%d", r.failStreak, r.timeoutStreak)
	}
}
