package main

// nav_gate_test.go —— 工单#24802 锚：NAV 日拍完备性闸。腿读败缺腿→
// nav() 返 err 本拍让位不写（md_equity_curve 零新增由 report 读败
// 让位径兜——err 即 skip,本件断言闸面本身）；腿复常→正常 map 出账。

import (
	"context"
	"errors"
	"strings"
	"testing"

	"o/internal/gen/dashboardv1"
	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
	"o/internal/trading/okxexec"
)

func TestNavPartialLegsGate(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	// FundCcy 无条件种 USDT×3 户+mt5 USD。交易户腿=md_account_events
	// 最新帧——空表=ErrNoRows→读件缺行（真缺腿,闸该拦）,种一帧供
	// 复常态。
	if _, err := pool.Exec(ctx, `INSERT INTO md_account_events(ts,channel,data)
		VALUES(now(),'account','{"details":[{"ccy":"USDT","eqUsd":"10","eq":"10"}]}')`); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	okMap := func(v float64) func(context.Context) (map[string]float64, error) {
		return func(context.Context) (map[string]float64, error) {
			return map[string]float64{"USDT": v}, nil
		}
	}
	errMap := func(context.Context) (map[string]float64, error) {
		return nil, errors.New("venue read down")
	}
	// O-99980：scope SSOT——MT5 腿须命中活跃册项才计 NAV；
	// 桩件换 xmglobal:110660304（fin_capital_scope 种子 active）。
	mt5OK := func(context.Context) ([]mt5Acct, error) {
		return []mt5Acct{{Login: "110660304", Venue: "xmglobal", Equity: 10}}, nil
	}
	dcdOK := func(context.Context) ([]okxexec.DcdOrder, error) {
		return nil, nil
	}
	mkNav := func(fund, earn func(context.Context) (map[string]float64, error)) func(context.Context) (map[string]float64, error) {
		_, navFn := assemble(ctx, pool, cfg, fund, earn, mt5OK, dcdOK, nil, nil, nil, nil, nil, nil)
		return navFn
	}
	// ① funding 腿读败 → nav() err（缺腿闸）——下拍复常自写。
	if _, err := mkNav(errMap, okMap(5))(ctx); err == nil ||
		!strings.Contains(err.Error(), "资金户") {
		t.Fatalf("funding 读败应拦本拍, got %v", err)
	}
	// ② earn 腿读败 → 同拦。
	if _, err := mkNav(okMap(5), errMap)(ctx); err == nil ||
		!strings.Contains(err.Error(), "Earn") {
		t.Fatalf("earn 读败应拦本拍, got %v", err)
	}
	// ③ 全腿复常 → map 出账（交易10+资金5+Earn7=USDT 22；NAV 另+mt5
	// 10=32）。
	by, err := mkNav(okMap(5), okMap(7))(ctx)
	if err != nil {
		t.Fatalf("复常应出账: %v", err)
	}
	if by["USDT"] != 22 || by["NAV"] != 32 {
		t.Fatalf("账不对: %+v", by)
	}
	// ④ dcd 腿读败 → 同拦（结构性持仓缺腿同险）。
	_, navFn := assemble(ctx, pool, cfg, okMap(5), okMap(7), mt5OK,
		func(context.Context) ([]okxexec.DcdOrder, error) {
			return nil, errors.New("dcd read down")
		}, nil, nil, nil, nil, nil, nil)
	if _, err := navFn(ctx); err == nil {
		t.Fatal("dcd 读败应拦本拍")
	}
}

// O-100001①锚：note_kind typed 分类——excluded_scope/dead_venue
// 信息行不阻断缺腿闸不进按币向量；真读败 note 行照拦；excluded-only
// =零可计腿→空 map 照出（诚实缺席非假零）。
func TestNavByNoteKindGate(t *testing.T) {
	row := func(ccy string, amt float64, note, kind string) *dashboardv1.MoneyRow {
		return &dashboardv1.MoneyRow{Venue: "v", Section: "s", Label: "l",
			Ccy: ccy, Amount: amt, Note: note, NoteKind: kind}
	}
	// ①混合腿：活腿+excluded 信息行+dead_venue 信息行——闸放行，
	// excluded 金额不进向量，NAV 读面行照供。
	o := &dashboardv1.OverviewResponse{
		NavTotal: 100,
		Money: []*dashboardv1.MoneyRow{
			row("USDT", 50, "", ""),
			row("BTC", -0.0687, "excluded·excluded scope裁定不计NAV", moneyNoteExcludedScope),
			row("", 0, "读件缺·venue死", moneyNoteDeadVenue),
		},
	}
	by, err := navBy(o)
	if err != nil {
		t.Fatalf("信息行不得挡闸: %v", err)
	}
	if by["USDT"] != 50 || by["BTC"] != 0 || by["NAV"] != 100 {
		t.Fatalf("向量错——excluded 腿泄漏或活腿丢: %+v", by)
	}
	// ②excluded-only：全信息行+NavTotal=0——空 map 照出不报错
	// （零可计腿=诚实缺席，navSnapshot 零行写非假零 NAV 行）。
	o2 := &dashboardv1.OverviewResponse{Money: []*dashboardv1.MoneyRow{
		row("BTC", -0.0687, "excluded·excluded scope裁定不计NAV", moneyNoteExcludedScope),
	}}
	by2, err := navBy(o2)
	if err != nil || len(by2) != 0 {
		t.Fatalf("excluded-only 应空 map 照出: by=%v err=%v", by2, err)
	}
	// ③真读败行（note 非空 kind 空）照拦——fail-closed 不破。
	o3 := &dashboardv1.OverviewResponse{Money: []*dashboardv1.MoneyRow{
		row("", 0, "读件缺", ""),
	}}
	if _, err := navBy(o3); err == nil || !strings.Contains(err.Error(), "s/l") {
		t.Fatalf("真读败应拦本拍: %v", err)
	}
	// ④旧形兼容：venueDeadMark 子串行（未迁 kind）仍剔除不挡。
	o4 := &dashboardv1.OverviewResponse{Money: []*dashboardv1.MoneyRow{
		row("USDT", 10, "", ""),
		row("", 0, "读件缺·"+venueDeadMark, ""),
	}}
	if by4, err := navBy(o4); err != nil || by4["USDT"] != 10 {
		t.Fatalf("旧形死腿行应照剔除: by=%v err=%v", by4, err)
	}
}
