// ferrygate_test.go —— O-70620 摆渡竞速根修锚桩：
// 摆渡终态确认后→DcdTrade 前 venue 余额确认闸——
// ①迟滞窗内 avail 达标=放行发单（证据驱动停查非盲等）；
// ②窗满未达=exec failed 如实败+DcdTrade 零调用（订单未发无歧态，
//
//	资金已在 funding 户下拍自愈）；
//
// ③确认径读败=fail-closed 即退（读面病态证据链断）；
// ④无摆渡径零额外 venue 读（闸只在 deficit>eps 分支内——快路径零成本）。
package dcdexec

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// TestFerryBalanceConfirmLagThenPass 迟滞窗内到账=放行：
// call 序——①初读 avail=30（deficit=70 摆渡）→②确认 poll1=55 未达
// →③poll2=100 达标放行 DcdTrade；availCalls=3=初读+两确认拍。
func TestFerryBalanceConfirmLagThenPass(t *testing.T) {
	seq := []float64{30, 55, 100}
	v := &stubVenue{availFn: func(call int) (float64, error) {
		if call <= len(seq) {
			return seq[call-1], nil
		}
		return seq[len(seq)-1], nil
	}}
	ctx, pool := redeemFixture(t)
	d := redeemDeps(t, pool, nil)
	d.ConfirmEvery = 5 * time.Millisecond
	d.ConfirmWait = 2 * time.Second
	execID, err := Open(ctx, d, v, redeemSpec())
	if err != nil {
		t.Fatalf("迟滞窗内到账应放行: %v", err)
	}
	if v.tradeCalls != 1 {
		t.Fatalf("DcdTrade 应被调一次: %d", v.tradeCalls)
	}
	if v.availCalls != 3 {
		t.Fatalf("FundingAvail 应=初读+2确认拍: %d", v.availCalls)
	}
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_execution WHERE id=$1`, execID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "open" {
		t.Fatalf("exec 终态应 open: %s", state)
	}
}

// TestFerryBalanceConfirmTimeoutFailClosed 窗满未达=如实败：
// avail 恒 30（摆渡后迟滞假设不证伪）→确认窗耗尽→exec failed、
// DcdTrade 零调用、venue_err_msg 载确认窗满判词；摆渡行在案=资金
// 已在 funding 户（下拍 Open avail 达标 deficit≤eps 直通自愈）。
func TestFerryBalanceConfirmTimeoutFailClosed(t *testing.T) {
	v := &stubVenue{availFn: func(int) (float64, error) { return 30, nil }}
	ctx, pool := redeemFixture(t)
	d := redeemDeps(t, pool, nil)
	d.ConfirmEvery = 10 * time.Millisecond
	d.ConfirmWait = 120 * time.Millisecond
	execID, err := Open(ctx, d, v, redeemSpec())
	if err == nil {
		t.Fatal("窗满未达应上抛")
	}
	if !strings.Contains(err.Error(), "余额确认") {
		t.Fatalf("上抛应携确认闸判词: %v", err)
	}
	if v.tradeCalls != 0 {
		t.Fatalf("窗满未达 DcdTrade 应零调用（订单未发）: %d", v.tradeCalls)
	}
	if len(v.transfers) != 1 {
		t.Fatalf("摆渡应已发（资金在 funding 户待下拍自愈）: %+v", v.transfers)
	}
	var state, vmsg string
	if err := pool.QueryRow(ctx, `SELECT state, COALESCE(venue_err_msg,'') FROM fin_execution WHERE id=$1`, execID).
		Scan(&state, &vmsg); err != nil {
		t.Fatal(err)
	}
	if state != "failed" {
		t.Fatalf("exec 态应 failed（订单未发非歧态）: %s", state)
	}
	if !strings.Contains(vmsg, "余额确认窗满未达") {
		t.Fatalf("venue_err_msg 应载窗满判词: %q", vmsg)
	}
}

// TestFerryBalanceConfirmReadFail 确认径读败=fail-closed 即退：
// 初读 30→摆渡→确认 poll 读败→exec failed+DcdTrade 零调用
// （读面病态证据链断不盲等）。
func TestFerryBalanceConfirmReadFail(t *testing.T) {
	v := &stubVenue{availFn: func(call int) (float64, error) {
		if call == 1 {
			return 30, nil
		}
		return 0, errors.New("balances 读面断")
	}}
	ctx, pool := redeemFixture(t)
	d := redeemDeps(t, pool, nil)
	d.ConfirmEvery = 5 * time.Millisecond
	d.ConfirmWait = 2 * time.Second
	execID, err := Open(ctx, d, v, redeemSpec())
	if err == nil {
		t.Fatal("确认读败应上抛")
	}
	if !strings.Contains(err.Error(), "复读败") {
		t.Fatalf("上抛应载读败判词: %v", err)
	}
	if v.tradeCalls != 0 {
		t.Fatalf("读败 DcdTrade 应零调用: %d", v.tradeCalls)
	}
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_execution WHERE id=$1`, execID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "failed" {
		t.Fatalf("exec 态应 failed: %s", state)
	}
}

// TestFerryNoDeficitZeroCostGate 无摆渡径=零额外 venue 读：
// avail=200≥need=100→deficit≤0 直通——availCalls=1（仅初读）、
// transfers=0、DcdTrade=1（闸不在快路径白付读面）。
func TestFerryNoDeficitZeroCostGate(t *testing.T) {
	v := &stubVenue{avail: 200}
	ctx, pool := redeemFixture(t)
	d := redeemDeps(t, pool, nil)
	execID, err := Open(ctx, d, v, redeemSpec())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(v.transfers) != 0 {
		t.Fatalf("无缺口不应摆渡: %+v", v.transfers)
	}
	if v.availCalls != 1 {
		t.Fatalf("无摆渡径 FundingAvail 应仅初读一次: %d", v.availCalls)
	}
	if v.tradeCalls != 1 {
		t.Fatalf("DcdTrade 应被调: %d", v.tradeCalls)
	}
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_execution WHERE id=$1`, execID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "open" {
		t.Fatalf("exec 终态应 open: %s", state)
	}
}
