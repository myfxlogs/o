package ledger

// inflight_test.go —— O-100017 在修册+owner 三闸验收锚：
// ①触发器双写（ops_event 处置行载「告警册|」标记→同事务落册）
// ②inflightHit 双案（在册命中/未登记放行+金额带+过期失效）
// ③ownerAlertGate 三闸纯函表
// ④alertLedgerDiff 端到端：在册抑制整链 / 三闸过渡海 / 三缺不渡海升件照走
// ⑤DOGE 295.4/$13.89 回放锚（spec 验收⑥）

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"o/internal/platform/notify"
)

type fakeSender struct {
	n    atomic.Int64
	last atomic.Value
}

func (f *fakeSender) SendText(_ context.Context, _, text string) (string, error) {
	f.n.Add(1)
	f.last.Store(text)
	return "om_test", nil
}

func (f *fakeSender) text() string {
	if v := f.last.Load(); v != nil {
		return v.(string)
	}
	return ""
}

func alerterOn(fs *fakeSender) *notify.Alerter {
	return notify.NewAlerter(fs, func() string { return "c_test" }, func() bool { return true })
}

// 案①：处置行载告警册标记→触发器同事务落册（机读判词行+册行原子双写）。
func TestInflightDualWriteTrigger(t *testing.T) {
	ctx, r := setup(t)
	if _, err := r.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('CTO','裁决','O-99999','DOGE 差裁定：尘核销——告警册|scope=ledger_diff_okx_doge|venue=okx|ccy=DOGE|amt=13.89|ticket=O-99999|ttl=72 hours|reason=尘核销裁定')`); err != nil {
		t.Fatalf("判词行写败: %v", err)
	}
	var scope, venue, ccy, ticket, reason string
	var amt float64
	var ttlOK bool
	if err := r.pool.QueryRow(ctx, `SELECT scope,venue,ccy,amount_usd,ticket_ref,reason,
		expires_at>now()+interval '70 hours' AND expires_at<now()+interval '74 hours'
		FROM fin_inflight_fix WHERE ticket_ref='O-99999'`).
		Scan(&scope, &venue, &ccy, &amt, &ticket, &reason, &ttlOK); err != nil {
		t.Fatalf("册行未落: %v", err)
	}
	if scope != "ledger_diff_okx_doge" || venue != "okx" || ccy != "DOGE" ||
		amt != 13.89 || ticket != "O-99999" || !ttlOK {
		t.Fatalf("册行字段错: %s|%s|%s|%v|%s|ttl=%v", scope, venue, ccy, amt, ticket, ttlOK)
	}
	// 反例：无标记处置行不落册。
	if _, err := r.pool.Exec(ctx, `INSERT INTO ops_event(seat,event,ticket,note)
		VALUES('CTO','裁决','O-99998','普通判词无标记')`); err != nil {
		t.Fatalf("对照行写败: %v", err)
	}
	var n int
	_ = r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_inflight_fix WHERE ticket_ref='O-99998'`).Scan(&n)
	if n != 0 {
		t.Fatal("无标记判词误落册")
	}
}

// 案②：inflightHit 双案+金额带+过期失效+DOGE 回放锚。
func TestInflightHitDualCase(t *testing.T) {
	ctx, r := setup(t)
	// 共享测试库——清同键残行防跨案污染（触发器案先落 okx/DOGE 册行）。
	if _, err := r.pool.Exec(ctx, `DELETE FROM fin_inflight_fix WHERE venue='okx' AND ccy='DOGE'`); err != nil {
		t.Fatal(err)
	}
	// 未登记=false（fail-open 方向=多报）。
	if _, hit := r.inflightHit(ctx, "okx", "DOGE", 13.89); hit {
		t.Fatal("未登记误命中")
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_inflight_fix
		(scope,venue,ccy,amount_usd,ticket_ref,reason,expires_at)
		VALUES('ledger_diff_okx_doge','okx','DOGE',13.89,'O-DOGE','尘核销',now()+interval '72 hours')`); err != nil {
		t.Fatal(err)
	}
	tk, hit := r.inflightHit(ctx, "okx", "DOGE", 13.89)
	if !hit || tk != "O-DOGE" {
		t.Fatalf("在册未命中 ticket=%q hit=%v", tk, hit)
	}
	// DOGE 回放锚：登记 13.89——同值命中；带=max(13.89×25%,$1)=3.47——
	// 12.0 带内命中、19.4(+40%)/10.0(−28%) 越带=新信息照火不吞。
	if _, hit := r.inflightHit(ctx, "okx", "DOGE", 19.4); hit {
		t.Fatal("价漂越带误抑——新信息被吞")
	}
	if _, hit := r.inflightHit(ctx, "okx", "DOGE", 10.0); hit {
		t.Fatal("下漂越带误抑——新信息被吞")
	}
	if _, hit := r.inflightHit(ctx, "okx", "DOGE", 12.0); !hit {
		t.Fatal("带内漂移应命中")
	}
	// 过期行不命中。
	if _, err := r.pool.Exec(ctx, `UPDATE fin_inflight_fix SET expires_at=now()-interval '1 hour'
		WHERE ticket_ref='O-DOGE'`); err != nil {
		t.Fatal(err)
	}
	if _, hit := r.inflightHit(ctx, "okx", "DOGE", 13.89); hit {
		t.Fatal("过期册行仍命中——失效语义破")
	}
}

// 案③：ownerAlertGate 三闸纯函表（阈值=D-0050 同套 $1/$50 单点）。
func TestOwnerAlertGate(t *testing.T) {
	cases := []struct {
		name     string
		diffUSD  float64
		inflight bool
		external bool
		want     bool
	}{
		{"在册抑制", 13.89, true, true, false},
		{"尘级非实质", 0.5, false, true, false},
		{"外部移动可行动", 13.89, false, true, true},
		{"请示档可行动", 100, false, false, true},
		{"机器定性域不渡海", 13.89, false, false, false},
		{"边界=$1 实质", 1.0, false, false, false}, // =1 实质但无行动佐证仍不渡
		{"边界=$50 请示档外", 50.0, false, false, false},
	}
	for _, c := range cases {
		got, _ := ownerAlertGate(c.diffUSD, "", c.inflight, c.external)
		if got != c.want {
			t.Fatalf("%s: gate(%v,inflight=%v,ext=%v)=%v want %v",
				c.name, c.diffUSD, c.inflight, c.external, got, c.want)
		}
	}
}

// 案④：alertLedgerDiff 端到端——在册抑制整链/三闸过渡海/三缺不渡海升件照走。
func TestAlertLedgerDiffOwnerGates(t *testing.T) {
	ctx, r := setup(t)
	fs := &fakeSender{}
	r.WithAlerter(alerterOn(fs))
	// fin_account 注册面——fin_cashflow/fin_recon_component account_id FK 源。
	for _, a := range []string{"acctA", "acctB", "acctC", "acctD"} {
		if _, err := r.pool.Exec(ctx, `INSERT INTO fin_account(account_id,venue,account_no,alias,ccy,sub_type)
			VALUES($1,'via','n','','USDT','trading') ON CONFLICT DO NOTHING`, a); err != nil {
			t.Fatal(err)
		}
	}

	call := func(acct, venue string, diffUSD float64) {
		t.Helper()
		r.alertLedgerDiff(ctx, acct, venue, "USDT", 100, 100+diffUSD, 0.5, 0,
			diffUSD, true, 0, 0, nil, nil)
	}
	escN := func(venue string) int {
		var n int
		_ = r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
			WHERE esc_class='对账' AND esc_scope=$1`,
			"ledger_diff_"+venue+"_USDT").Scan(&n)
		return n
	}

	// 案A 在册抑制：册行在→告警+升件双静默（册行即记录）。
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_inflight_fix
		(scope,venue,ccy,amount_usd,ticket_ref,reason,expires_at)
		VALUES('ledger_diff_via_USDT','via','USDT',100,'O-INFLIGHT','在修',now()+interval '72 hours')`); err != nil {
		t.Fatal(err)
	}
	call("acctA", "via", 100)
	if fs.n.Load() != 0 {
		t.Fatal("在册差误渡海")
	}
	if escN("via") != 0 {
		t.Fatal("在册差升件未抑——册行即记录不重复升")
	}

	// 案B 三闸过（外部移动）：deposit 现金流在账→渡海+升件照走。
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_cashflow
		(kind,venue,ccy,amount,source_ref,source_table,occurred_at,account_id)
		VALUES('deposit','vib','USDT',10,1,'t',now(),'acctB')`); err != nil {
		t.Fatal(err)
	}
	call("acctB", "vib", 13.89)
	if fs.n.Load() != 1 {
		t.Fatalf("外部移动差未渡海 sends=%d", fs.n.Load())
	}
	if !strings.Contains(fs.text(), "出入金") {
		t.Fatalf("可行动文案缺出入金指引: %q", fs.text()[:min(120, len(fs.text()))])
	}
	if escN("vib") != 1 {
		t.Fatal("渡海案升件缺席——机读链应照走")
	}

	// 案C 三缺不渡海（无外部移动∧≤$50∧未登记）：业主面静默，升件照走。
	call("acctC", "vic", 13.89)
	if fs.n.Load() != 1 {
		t.Fatal("机器定性域差误渡海")
	}
	if escN("vic") != 1 {
		t.Fatal("不渡海案升件缺席")
	}

	// 案D 请示档（>$50 无外部佐证）：章法即业主面→渡海。
	// （同 kind+title 指纹退避 5min——换新 Alerter 实例重置阶梯，语义不变）
	r.WithAlerter(alerterOn(fs))
	call("acctD", "vid", 100)
	if fs.n.Load() != 2 {
		t.Fatalf("请示档差未渡海 sends=%d", fs.n.Load())
	}
}
