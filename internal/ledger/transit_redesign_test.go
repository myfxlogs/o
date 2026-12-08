package ledger

// transit_redesign_test.go —— 工单#53707 R4 验收钉（审计打回
// sha=4dbf4869b 三反证+spec 八案对齐——正侧预算覆盖已删，逐笔
// intent 闭环+源侧抑制+守恒配对新语义）：
// ①摆渡户中间态：earn−40/funding+40 成组后 trading +3 噪声=零腿；
// ②纯源侧在飞：earn−40 孤差=零 cashflow 腿只抑制投影，目的侧到位
//   守恒配对双腿落账、intent 闭环；
// ③completion：闭环后重扫零重复；并发同向两 intent 不互借额度；
// ④业务龄：occurred_at 25h+/ts=now 的 transit 腿按业务龄判滞留；
// ⑤反向滞留不互抵：+30/−30 异户独立过期各升件不净额掩盖；
// ⑥trading MTM 10 拍零腿（纵有 earn 证据在案——额不配=结构性不入）；
// ⑦孤差哨兵：无 intent 覆盖的孤立差仍升 ledger_diff；
// ⑧日志节流：同形态守恒闸拒状态变更制不每拍刷屏。

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"strings"
	"testing"
)

// seedTransferEvidence 栽 transfer 留痕（src/dst=子户名进 intent JSON
// ——R4 登记面必备字段，fin_risk_decision 生产同构 afterMove 产出；
// ts 老化 60s 出 inflightActive 30s 守卫窗）。
func seedTransferEvidence(t *testing.T, ctx context.Context, r *Runner,
	op string, amt float64, src, dst string) int64 {
	t.Helper()
	return seedTransferEvidenceAge(t, ctx, r, op, amt, src, dst, "60 seconds")
}

// seedTransferEvidenceAge 同上但 ts 老化可控（滞留/到期用例）。
func seedTransferEvidenceAge(t *testing.T, ctx context.Context, r *Runner,
	op string, amt float64, src, dst, age string) int64 {
	t.Helper()
	var id int64
	err := r.pool.QueryRow(ctx, `INSERT INTO fin_risk_decision(ts,reason,decision,kind,config_gen,intent)
		VALUES(now()-$3::interval,'transfer','allow','open',1,
		jsonb_build_object('op',$1::text,'amt',$2::float8,'ccy','USDT','kind','transfer','venue','okx','src',$4::text,'dst',$5::text))
		RETURNING id`, op, amt, age, src, dst).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// acctLegs 全量 acct_transfer 腿按账户汇总（R4 新腿恒 transit=false
// ——断言面=全 kind 不筛 transit，旧 transit=true 存量腿另查）。
func acctLegs(t *testing.T, ctx context.Context, r *Runner) map[string]float64 {
	t.Helper()
	rows, err := r.pool.Query(ctx, `SELECT account_id, sum(amount) FROM fin_cashflow
		WHERE kind='acct_transfer' GROUP BY account_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var a string
		var v float64
		if err := rows.Scan(&a, &v); err != nil {
			t.Fatal(err)
		}
		out[a] = v
	}
	return out
}

func seedThreeBuckets(t *testing.T, ctx context.Context, r *Runner) {
	t.Helper()
	for _, e := range []Entry{
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 100, AccountID: "okx:earn", SourceRef: 1, SourceTable: "t"},
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 10, AccountID: "okx:funding", SourceRef: 1, SourceTable: "t"},
		{Kind: "deposit", Venue: "okx", Ccy: "USDT", Amount: 500, AccountID: "okx:trading", SourceRef: 1, SourceTable: "t"},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
}

// intentRow fin_transit_intent 单行投影（state/src_settled/dst_settled
// 断言面——decision_id 关联）。
func intentRow(t *testing.T, ctx context.Context, r *Runner, decisionID int64) (state string, srcSet, dstSet float64) {
	t.Helper()
	err := r.pool.QueryRow(ctx, `SELECT state, src_settled, dst_settled
		FROM fin_transit_intent WHERE decision_id=$1`, decisionID).Scan(&state, &srcSet, &dstSet)
	if err != nil {
		t.Fatalf("intent decision=%d 应已登记: %v", decisionID, err)
	}
	return
}

func escCountScope(t *testing.T, ctx context.Context, r *Runner, scope string) int {
	t.Helper()
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM ops_event WHERE esc_scope=$1`, scope).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ①摆渡户中间态（spec RED①）：earn_redeem=40 证据在案，拍1 venue 读
// earn−40/funding+40（钱滞摆渡户 funding）守恒双腿落账；拍2 trading
// 仅 +3 噪声——trading 是 intent 目的户但 |3|≠余量 40 精确配对不
// 成=守恒闸拒零腿（53334/r3 预算覆盖病根的数学死亡——余额差不再
// 能开正侧预算）。
func TestTransitFerryIntermediateNoiseZeroLeg(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	seedTransferEvidence(t, ctx, r, "earn_redeem", 40, "earn", "trading")
	ven := map[[2]string]float64{
		{"okx:earn", "USDT"}:    60,  // 账100→读60=-40
		{"okx:funding", "USDT"}: 50,  // 账10→读50=+40（钱在摆渡户）
		{"okx:trading", "USDT"}: 500, // 不变
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return ven, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	got := acctLegs(t, ctx, r)
	for acct, w := range map[string]float64{"okx:earn": -40, "okx:funding": 40} {
		if d := got[acct] - w; d > 1e-6 || d < -1e-6 {
			t.Fatalf("拍1 守恒双腿 %s 应=%.4f got=%v", acct, w, got)
		}
	}
	// 拍2：trading +3 噪声——目的户正差但额不配 intent 余量=零腿。
	ven = map[[2]string]float64{
		{"okx:earn", "USDT"}:    60,
		{"okx:funding", "USDT"}: 50,
		{"okx:trading", "USDT"}: 503,
	}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	got = acctLegs(t, ctx, r)
	if v := got["okx:trading"]; v != 0 {
		t.Fatalf("trading 噪声 +3 不得落任何 acct_transfer 腿 got=%.4f（全量 %v）——正侧预算病复", v, got)
	}
	if len(got) != 2 {
		t.Fatalf("拍2 后腿数应仍=2（守恒双腿）got=%v", got)
	}
}

// ②纯源侧在飞（spec RED②）：earn−40 孤差单腿在飞——零 cashflow 腿
// （源侧临时抑制投影非假腿）；目的侧到位后跨户零和守恒配对双腿落账，
// intent src/dst 双侧结清翻 closed，续拍零重复。
func TestTransitSourceOnlyInflightThenPair(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	dID := seedTransferEvidence(t, ctx, r, "earn_redeem", 40, "earn", "trading")
	ven := map[[2]string]float64{
		{"okx:earn", "USDT"}:    60, // 账100→读60=-40 孤差在飞
		{"okx:funding", "USDT"}: 10,
		{"okx:trading", "USDT"}: 500,
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return ven, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	// 孤差拍：零 acct_transfer 腿（抑制不写 fin_cashflow——spec②钉死）。
	if got := acctLegs(t, ctx, r); len(got) != 0 {
		t.Fatalf("源侧在飞拍应零 acct_transfer 腿 got=%v——写腿=53334 病形", got)
	}
	// 抑制=不告警显形：ledger_diff 升件零行（差被 intent 覆盖非裸奔）。
	if n := escCountScope(t, ctx, r, "ledger_diff_okx_USDT"); n != 0 {
		t.Fatalf("源侧抑制拍不应升 ledger_diff got=%d", n)
	}
	// 拍2 目的侧到位（funding 穿行首站 +40）：守恒配对双腿一次落账。
	ven = map[[2]string]float64{
		{"okx:earn", "USDT"}:    60,
		{"okx:funding", "USDT"}: 50,
		{"okx:trading", "USDT"}: 500,
	}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	got := acctLegs(t, ctx, r)
	for acct, w := range map[string]float64{"okx:earn": -40, "okx:funding": 40} {
		if d := got[acct] - w; d > 1e-6 || d < -1e-6 {
			t.Fatalf("拍2 守恒配对腿 %s 应=%.4f got=%v", acct, w, got)
		}
	}
	// 拍3 终户到位（funding−40/trading+40 穿行完成）：dst 结清闭环。
	ven = map[[2]string]float64{
		{"okx:earn", "USDT"}:    60,
		{"okx:funding", "USDT"}: 10,
		{"okx:trading", "USDT"}: 540,
	}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	state, srcSet, dstSet := intentRow(t, ctx, r, dID)
	if state != "closed" || srcSet < 39.5 || dstSet < 39.5 {
		t.Fatalf("intent 应闭环 closed+双侧结清≈40 got state=%s src=%.2f dst=%.2f", state, srcSet, dstSet)
	}
	// 续拍同读零重复（completion evidence——不重复抑制/入账）。
	for i := 0; i < 2; i++ {
		if err := r.reconcile(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow WHERE kind='acct_transfer'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("全链腿应=4（两对守恒配对）续拍零新增 got=%d", n)
	}
}

// ②b 目的侧孤差完成腿（spec①分支②）：src 腿已守恒落账后 dst 正差
// 单独到步（穿行对家读滞一拍）——open intent 目的户+srcSettled 链序
// 齐+额精确配对=写真完成腿（transit=false）定点核销指定 intent；
// 并发同向多 intent 时完成证据定点不分配防互借。
func TestTransitDstCompletionLeg(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	dID := seedTransferEvidence(t, ctx, r, "earn_redeem", 40, "earn", "trading")
	// 拍1：earn→funding 穿行首段守恒双腿（src 侧结清 40 在账）。
	ven := map[[2]string]float64{
		{"okx:earn", "USDT"}:    60,
		{"okx:funding", "USDT"}: 50,
		{"okx:trading", "USDT"}: 500,
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return ven, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	// 拍2：trading +40 孤差到步（funding 穿行段读滞）——非守恒组，
	// intent dst 精确配对=完成腿落账定点核销。
	ven = map[[2]string]float64{
		{"okx:earn", "USDT"}:    60,
		{"okx:funding", "USDT"}: 50,
		{"okx:trading", "USDT"}: 540,
	}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	got := acctLegs(t, ctx, r)
	if d := got["okx:trading"] - 40; d > 1e-6 || d < -1e-6 {
		t.Fatalf("dst 完成腿应=+40 got=%v", got)
	}
	state, srcSet, dstSet := intentRow(t, ctx, r, dID)
	if state != "closed" || srcSet < 39.5 || dstSet < 39.5 {
		t.Fatalf("完成腿后 intent 应闭环 got state=%s src=%.2f dst=%.2f", state, srcSet, dstSet)
	}
	// 全部腿恒 transit=false——R4 不产 transit 标记腿（状态机在
	// fin_transit_intent 不在 acct_transfer）。
	var transitN int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow
		WHERE kind='acct_transfer' AND transit`).Scan(&transitN); err != nil {
		t.Fatal(err)
	}
	if transitN != 0 {
		t.Fatalf("R4 新腿不应产 transit=true 标 got=%d", transitN)
	}
}

// ③completion 互借禁（spec RED③）：两笔并发同向 intent（earn_redeem
// 各 40）——单组 −40/+40 守恒腿只核销先到 intent 一笔额度，后到者
// src/dst 双零不闭（互借=bounded corruption 变体）；后到者到期未结
// 清走逐笔 stuck 升件（非静默消亡）。
func TestTransitConcurrentIntentsNoBorrow(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	d1 := seedTransferEvidence(t, ctx, r, "earn_redeem", 40, "earn", "trading")
	d2 := seedTransferEvidence(t, ctx, r, "earn_redeem", 40, "earn", "trading")
	ven := map[[2]string]float64{
		{"okx:earn", "USDT"}:    60, // -40 单组（并发两笔但 venue 只动一笔额）
		{"okx:funding", "USDT"}: 10,
		{"okx:trading", "USDT"}: 540, // +40
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return ven, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	// {earn−40, trading+40} 守恒组双腿——结清归因先到先得：
	// d1（先登记）双侧 40 闭环；d2 双侧零结不闭=未互借。
	s1, s1s, s1d := intentRow(t, ctx, r, d1)
	s2, s2s, s2d := intentRow(t, ctx, r, d2)
	if s1 != "closed" || s1s < 39.5 || s1d < 39.5 {
		t.Fatalf("先到 intent 应闭环 got state=%s src=%.2f dst=%.2f", s1, s1s, s1d)
	}
	if s2 != "open" || s2s != 0 || s2d != 0 {
		t.Fatalf("后到 intent 不得互借额度 got state=%s src=%.2f dst=%.2f", s2, s2s, s2d)
	}
	// d2 到期未结清→逐笔 stuck 升件（scope 携 intent id 可追）。
	var i2 int64
	if err := r.pool.QueryRow(ctx, `SELECT id FROM fin_transit_intent WHERE decision_id=$1`, d2).Scan(&i2); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `UPDATE fin_transit_intent SET deadline=now()-interval '1 minute' WHERE id=$1`, i2); err != nil {
		t.Fatal(err)
	}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := escCountScope(t, ctx, r, fmt.Sprintf("transit_stuck_intent_%d", i2)); n != 1 {
		t.Fatalf("到期未结清 intent 应升恰 1 件 scope=transit_stuck_intent_%d got=%d", i2, n)
	}
	state, _, _ := intentRow(t, ctx, r, d2)
	if state != "stuck" {
		t.Fatalf("到期未结清应翻 stuck got=%s", state)
	}
}

// ④业务龄（spec RED④）：transit=true 腿 occurred_at 陈 25h 但
// ts=入库 now（回填/迟入库形）——滞留判必须按 occurred_at 业务龄，
// 入库 ts 不作龄（r3 反证二钉死）。
func TestTransitStuckBusinessAgeOccurredAt(t *testing.T) {
	ctx, r := setup(t)
	old := "2026-11-30 00:00:00+00" // >24h 前业务龄
	for _, e := range []Entry{
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: 30, AccountID: "okx:earn",
			SourceRef: 1, SourceTable: "md_account_events", Transit: true, OccurredAt: old},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	// ts 保持 now()（迟入库形——业务龄与入库龄解耦正是被测点）。
	r.transitStuckCheck(ctx, nil, 0.5)
	if n := escCountScope(t, ctx, r, "transit_stuck_legacy_okx:earn_USDT"); n != 1 {
		t.Fatalf("occurred_at 25h+ transit 腿应按业务龄升件 got=%d", n)
	}
}

// ⑤反向滞留不互抵（spec RED⑤）：同 venue+ccy 两笔独立过期 transit
// 腿 +30/-30 分属异户——旧 venue+ccy 净额和=0 全掩盖；R4 按
// account_id 分组各自滞留各升各的件（禁净额互抵）。
func TestTransitStuckNoCrossAccountNetting(t *testing.T) {
	ctx, r := setup(t)
	old := "2026-11-30 00:00:00+00"
	for _, e := range []Entry{
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: 30, AccountID: "okx:earn",
			SourceRef: 1, SourceTable: "md_account_events", Transit: true, OccurredAt: old},
		{Kind: "acct_transfer", Venue: "okx", Ccy: "USDT", Amount: -30, AccountID: "okx:funding",
			SourceRef: 2, SourceTable: "md_account_events", Transit: true, OccurredAt: old},
	} {
		if _, err := Post(ctx, r.pool, e); err != nil {
			t.Fatal(err)
		}
	}
	r.transitStuckCheck(ctx, nil, 0.5)
	if n := escCountScope(t, ctx, r, "transit_stuck_legacy_okx:earn_USDT"); n != 1 {
		t.Fatalf("earn +30 滞留应独立升件 got=%d", n)
	}
	if n := escCountScope(t, ctx, r, "transit_stuck_legacy_okx:funding_USDT"); n != 1 {
		t.Fatalf("funding -30 滞留应独立升件（禁净额互抵）got=%d", n)
	}
}

// ⑥trading MTM 10 拍（spec RED⑥）：纵有 earn_redeem 证据在案，
// trading eq 正负振荡 ±3 十拍——无逐笔完成证据（额不配 intent
// 余量）=结构性零 acct_transfer（审计反证一 +3 被误盖病形死刑）。
func TestTransitMtmNoiseTenBeatsZeroLegs(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	seedTransferEvidence(t, ctx, r, "earn_redeem", 50, "earn", "trading")
	eq := 500.0
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{
			{"okx:earn", "USDT"}:    100,
			{"okx:funding", "USDT"}: 10,
			{"okx:trading", "USDT"}: eq,
		}, nil, nil
	})
	for beat := 0; beat < 10; beat++ {
		if beat%2 == 0 {
			eq = 503
		} else {
			eq = 497
		}
		if err := r.reconcile(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM fin_cashflow WHERE kind='acct_transfer'`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 0 {
		t.Fatalf("MTM 噪声 10 拍应零 acct_transfer got=%d——噪声入盖=53334 事故复刻", total)
	}
}

// ⑦孤差哨兵（spec RED⑦）：无 intent 覆盖的孤立差仍升 ledger_diff
// ——抑制只认逐笔证据，哨兵不弱化（无据孤差=真钱差嫌疑显形）。
func TestTransitUncoveredDiffStillEscalates(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{
			{"okx:earn", "USDT"}:    60, // -40 无证据孤差
			{"okx:funding", "USDT"}: 10,
			{"okx:trading", "USDT"}: 500,
		}, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := escCountScope(t, ctx, r, "ledger_diff_okx_USDT"); n == 0 {
		t.Fatal("无 intent 孤立差应升 ledger_diff——哨兵弱化=验收死")
	}
}

// ⑧日志节流（spec RED⑧）：同形态守恒闸拒状态变更制——连续三拍
// 同 delta 只落一行；delta 变号/变带=新事件再落行（不每拍刷屏
// 也不吞真变化——5604 次/5h 噪声病灶的闸）。
func TestTransitRejectLogThrottled(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	ven := map[[2]string]float64{
		{"okx:earn", "USDT"}:    60, // -40 孤差无证据
		{"okx:funding", "USDT"}: 10,
		{"okx:trading", "USDT"}: 500,
	}
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return ven, nil, nil
	})
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	for i := 0; i < 3; i++ {
		if err := r.reconcile(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := strings.Count(buf.String(), "守恒闸拒"); n != 1 {
		t.Fatalf("同形态三拍应节流落 1 行 got=%d——日志洪泛病复", n)
	}
	// 状态变更（delta -40→-45 金额带变）=新事件再落行。
	ven = map[[2]string]float64{
		{"okx:earn", "USDT"}:    55,
		{"okx:funding", "USDT"}: 10,
		{"okx:trading", "USDT"}: 500,
	}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(buf.String(), "守恒闸拒"); n != 2 {
		t.Fatalf("delta 变带应再落 1 行（状态变更非静默）got=%d", n)
	}
}

// seedVenueAssetBill 栽 O-81783 venue 原生凭据（type75/76/130/131 走
// fin_venue_bill；测试不经过 ingester，直接落源表隔离 cashflow 副作用）。
func seedVenueAssetBill(t *testing.T, ctx context.Context, r *Runner,
	billID string, typ string, balChg float64) {
	t.Helper()
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_venue_bill
		(bill_id,ts,inst_id,inst_type,ccy,type,bal_chg,raw)
		VALUES($1,now(),'','ASSET','USDT',$2,$3,'{}'::jsonb)`, billID, typ, balChg); err != nil {
		t.Fatal(err)
	}
}

// O-81783 验收桩②：452.25 中 2.25 先到账、450 延迟到账——venue bill 凭据
// 先落 partial 位；到期 15min 不开 stuck 假账；余量凭据到齐后闭环。
func TestTransitVenueEvidencePartialThenClose(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	dID := seedTransferEvidence(t, ctx, r, "earn_redeem", 452.25, "earn", "trading")
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{
			{"okx:earn", "USDT"}:    100,
			{"okx:funding", "USDT"}: 10,
			{"okx:trading", "USDT"}: 500,
		}, nil, nil
	})
	prefix := fmt.Sprintf("o81783-%d-", dID)
	seedVenueAssetBill(t, ctx, r, prefix+"r1", "76", 2.25)
	seedVenueAssetBill(t, ctx, r, prefix+"t1", "131", -2.25)
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	state, src, dst := intentRow(t, ctx, r, dID)
	if state != "partial" || src != 2.25 || dst != 2.25 {
		t.Fatalf("首批凭据应落 partial 双侧 2.25: state=%s src=%.4f dst=%.4f", state, src, dst)
	}
	// 硬截止已过但 venue 凭据显示 partial 在推进——不得 stuck 假升件。
	if _, err := r.pool.Exec(ctx, `UPDATE fin_transit_intent SET deadline=now()-interval '1 minute'
		WHERE decision_id=$1`, dID); err != nil {
		t.Fatal(err)
	}
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	scope := fmt.Sprintf("transit_stuck_intent_%d", func() int64 {
		var id int64
		if err := r.pool.QueryRow(ctx, `SELECT id FROM fin_transit_intent WHERE decision_id=$1`, dID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}())
	if n := escCountScope(t, ctx, r, scope); n != 0 {
		t.Fatalf("partial 追余量期不得开 stuck 假账 got=%d", n)
	}
	seedVenueAssetBill(t, ctx, r, prefix+"r2", "76", 450)
	seedVenueAssetBill(t, ctx, r, prefix+"t2", "131", -450)
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	state, src, dst = intentRow(t, ctx, r, dID)
	if state != "closed" || src != 452.25 || dst != 452.25 {
		t.Fatalf("余量凭据到齐应闭环: state=%s src=%.4f dst=%.4f", state, src, dst)
	}
}

// O-81783 反向钉：零 venue 凭据的到期 intent 仍是真失败升件——partial
// 宽延不吞真终态失败。
func TestTransitVenueEvidenceZeroStillStuck(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	dID := seedTransferEvidenceAge(t, ctx, r, "earn_redeem", 40, "earn", "trading", "20 minutes")
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{
			{"okx:earn", "USDT"}:    100,
			{"okx:funding", "USDT"}: 10,
			{"okx:trading", "USDT"}: 500,
		}, nil, nil
	})
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	state, _, _ := intentRow(t, ctx, r, dID)
	if state != "stuck" {
		t.Fatalf("零凭据到期应 stuck got=%s", state)
	}
}

// O-81783 验收桩③：funding 户直购 earn（sweepFundingIdle 径）——type75
// 申购账单 bal_chg 恒负（funding 视角扣款），一账同证源/目的两侧。
// 病灶钉：src 侧凭据符号判据若仍按「源付出=正额」会永远匹配不到
// 75 负额行→src_settled 恒零→intent 永不闭环（存量 5 stuck 实证形）。
func TestTransitVenueEvidenceFundingDirectDeposit(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	dID := seedTransferEvidence(t, ctx, r, "earn_deposit", 100, "funding", "earn")
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{
			{"okx:earn", "USDT"}:    100,
			{"okx:funding", "USDT"}: 10,
			{"okx:trading", "USDT"}: 500,
		}, nil, nil
	})
	prefix := fmt.Sprintf("o81783fd-%d-", dID)
	seedVenueAssetBill(t, ctx, r, prefix+"sub", "75", -100)
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	state, src, dst := intentRow(t, ctx, r, dID)
	if state != "closed" || src != 100 || dst != 100 {
		t.Fatalf("funding 直购应一账双证闭环: state=%s src=%.4f dst=%.4f", state, src, dst)
	}
}

// O-81783 验收桩④：trading→funding→earn 两跳链——type130 正额证源侧
// （trading 付出=funding 视角到账），type75 负额证目的侧（funding 付出
// =earn 到账）。两跳 bill 各归一侧，闭环须双证齐。
func TestTransitVenueEvidenceTradingDepositTwoHop(t *testing.T) {
	ctx, r := setup(t)
	seedThreeBuckets(t, ctx, r)
	dID := seedTransferEvidence(t, ctx, r, "earn_deposit", 100, "trading", "earn")
	r.WithBalances(func(ctx context.Context) (map[[2]string]float64, VenueParts, error) {
		return map[[2]string]float64{
			{"okx:earn", "USDT"}:    100,
			{"okx:funding", "USDT"}: 10,
			{"okx:trading", "USDT"}: 500,
		}, nil, nil
	})
	prefix := fmt.Sprintf("o81783td-%d-", dID)
	seedVenueAssetBill(t, ctx, r, prefix+"in", "130", 100)
	seedVenueAssetBill(t, ctx, r, prefix+"sub", "75", -100)
	if err := r.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	state, src, dst := intentRow(t, ctx, r, dID)
	if state != "closed" || src != 100 || dst != 100 {
		t.Fatalf("两跳链应双证闭环: state=%s src=%.4f dst=%.4f", state, src, dst)
	}
}
