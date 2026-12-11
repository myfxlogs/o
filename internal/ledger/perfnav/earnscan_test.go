package perfnav

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// earnscan_test.go —— B2 bill 扫描证据产线回归：窗过滤/type
// 闭集/130-131 排除/符号矛盾/分页游标/零流证据锚。

func billRow(id, ccy, typ, balChg string, ts time.Time) AssetBillRow {
	return AssetBillRow{BillID: id, Ccy: ccy, Type: typ,
		BalChg: balChg, TsMs: ts.UnixMilli()}
}

func TestScanEarnPrincipalBills(t *testing.T) {
	epoch := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	cutoff := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	in1 := epoch.Add(2 * time.Hour)
	out1 := epoch.Add(5 * time.Hour)
	pre := epoch.Add(-time.Hour)  // 窗下沿外
	post := cutoff.Add(time.Hour) // cutoff 后

	pages := map[string][]AssetBillRow{
		"": { // 首页（新→旧）
			billRow("b6", "USDT", "131", "-10", post),                    // cutoff 后——扫到不入窗
			billRow("b5", "BTC", "76", "0.5", out1.Add(time.Minute)),     // 异币不入
			billRow("b4", "USDT", "76", "50.25", out1),                   // 赎回 out
			billRow("b3", "USDT", "130", "-30", in1.Add(30*time.Minute)), // 划转排除
			billRow("b2", "USDT", "75", "-44.6", in1),                    // 申购 in
			billRow("b1", "USDT", "2", "1", pre),                         // 窗下沿外——页界
		},
	}
	fetch := func(ctx context.Context, after string) ([]AssetBillRow, error) {
		if r, ok := pages[after]; ok {
			return r, nil
		}
		return nil, fmt.Errorf("unexpected cursor %q", after)
	}
	s, err := ScanEarnPrincipalBills(context.Background(), fetch, "usdt", epoch, cutoff)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(s.Flows) != 2 {
		t.Fatalf("flows=%d want 2: %+v", len(s.Flows), s.Flows)
	}
	// 扫描序=venue 新→旧（out 先于 in）——canonical 排序归
	// resolveEarnFlows，本件只保序不重排。
	byKey := map[string]EarnPrincipalFlow{}
	for _, f := range s.Flows {
		byKey[f.FlowKey] = f
	}
	if byKey["b2"].Direction != EarnFlowIn || byKey["b4"].Direction != EarnFlowOut {
		t.Fatalf("directions 错: %+v", s.Flows)
	}
	if s.TransferRows != 1 || s.RowsInWindow != 3 {
		t.Fatalf("transfers=%d in_window=%d", s.TransferRows, s.RowsInWindow)
	}
	ck := s.FlowCheck()
	if ck.ZeroFlowVerified || len(ck.Flows) != 2 || ck.NetPrincipalFlow == nil {
		t.Fatalf("flowcheck=%+v", ck)
	}
	// 净额=Σin−Σout=44.6−50.25=−5.65（earn 本金窗内净减）。
	if ck.NetPrincipalFlow.Cmp(RatMust("-5.65")) != 0 {
		t.Fatalf("net=%v want -5.65", ck.NetPrincipalFlow)
	}
	if ck.FlowEvidenceRef == "" || s.Pages != 1 {
		t.Fatalf("evidence=%q pages=%d", ck.FlowEvidenceRef, s.Pages)
	}
}

func TestScanEarnPrincipalBillsZeroFlow(t *testing.T) {
	epoch := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	cutoff := epoch.Add(24 * time.Hour)
	fetch := func(ctx context.Context, after string) ([]AssetBillRow, error) {
		if after != "" {
			return nil, nil
		}
		return []AssetBillRow{
			billRow("x1", "ETH", "75", "-1", epoch.Add(time.Hour)),    // 异币
			billRow("x2", "USDT", "131", "5", epoch.Add(2*time.Hour)), // 划转
			billRow("x3", "USDT", "1", "9", epoch.Add(3*time.Hour)),   // 他型
		}, nil
	}
	s, err := ScanEarnPrincipalBills(context.Background(), fetch, "USDT", epoch, cutoff)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	ck := s.FlowCheck()
	if !ck.ZeroFlowVerified || ck.FlowEvidenceRef == "" {
		t.Fatalf("零流证据锚缺: %+v", ck)
	}
	if s.RowsInWindow != 2 || s.TransferRows != 1 {
		t.Fatalf("in_window=%d transfers=%d", s.RowsInWindow, s.TransferRows)
	}
}

func TestScanEarnPrincipalBillsAnomalyAndPagination(t *testing.T) {
	epoch := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	cutoff := epoch.Add(24 * time.Hour)
	// 页1 全 cutoff 后行→翻页；页2 窗内+符号矛盾+窗下沿。
	fetch := func(ctx context.Context, after string) ([]AssetBillRow, error) {
		switch after {
		case "":
			return []AssetBillRow{
				billRow("n2", "USDT", "76", "1", cutoff.Add(time.Hour)),
				billRow("n1", "USDT", "75", "-1", cutoff.Add(2*time.Hour)),
			}, nil
		case "n1":
			return []AssetBillRow{
				billRow("m2", "USDT", "75", "9", epoch.Add(time.Hour)),    // 符号矛盾（75 应负）
				billRow("m1", "USDT", "76", "-2", epoch.Add(2*time.Hour)), // 符号矛盾（76 应正）
				billRow("m0", "USDT", "76", "3", epoch.Add(-time.Hour)),   // 窗下沿
			}, nil
		}
		return nil, fmt.Errorf("cursor %q", after)
	}
	s, err := ScanEarnPrincipalBills(context.Background(), fetch, "USDT", epoch, cutoff)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if s.Pages != 2 {
		t.Fatalf("pages=%d want 2", s.Pages)
	}
	if len(s.Flows) != 0 {
		t.Fatalf("矛盾行不应产流: %+v", s.Flows)
	}
	if len(s.Anomalies) != 2 {
		t.Fatalf("anomalies=%v want 2", s.Anomalies)
	}
	ck := s.FlowCheck()
	if !ck.ZeroFlowVerified { // 矛盾行被剔→零流声明成立但证据含 anomalies
		t.Fatal("剔后零流应可声明")
	}
}

func TestScanEarnPrincipalBillsGuards(t *testing.T) {
	epoch := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	cutoff := epoch.Add(24 * time.Hour)
	fetch := func(ctx context.Context, after string) ([]AssetBillRow, error) {
		return nil, nil
	}
	if _, err := ScanEarnPrincipalBills(context.Background(), nil, "USDT", epoch, cutoff); err == nil {
		t.Fatal("nil fetch 应拒")
	}
	if _, err := ScanEarnPrincipalBills(context.Background(), fetch, "", epoch, cutoff); err == nil {
		t.Fatal("空 asset 应拒")
	}
	if _, err := ScanEarnPrincipalBills(context.Background(), fetch, "USDT", cutoff, epoch); err == nil {
		t.Fatal("倒窗应拒")
	}
}
