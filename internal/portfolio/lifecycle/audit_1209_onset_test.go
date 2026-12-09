package lifecycle

// audit_1209_onset_test.go —— 审计RED锚转常驻回归（O-70860 已修）：
// O-52777 单次入场律「一个信号期只开一仓,仓平即止——信号熄灭后重新
// 初现才可再入」曾按 strategy_ref 计数实现=仓史不随信号键继承——前驱
// 策略平仓退役后,同键新铸策略零仓史,一仓律穿透,同信号期重复入场。
// 修复=onsetRetireIfClosed episode 键级化（eval signal_age_bars 起算锚,
// 同 venue+inst+template+direction 键 closed 仓 opened_at 落 episode 窗
// 内=入场权已消费）。本对=穿透拒开+重初现放行双锚常驻。
//
// 产线实证（2026-12-07/08 BREV-USDT-SWAP+CSCO-USDT-SWAP 同剧本）：
//   S1 #288870 开 12-07 16:07 → dd_30d 杀 12-08 07:25 退役
//   S2 #288921 铸 12-08 09:32 → 开 09:33 → dd_30d 再杀 10:58 退役
//   S3 #288955 铸 12-08 13:53 → 开 13:54 在仓
//   同键同向 22h 三连入场——dir_perp_mom 日棒信号期内零熄灭（eval
//   连续 proposed,z=-1.98 同号）,「仓平即止」破；每连烧 fee+实现亏。
//
// 正确语义：同键（inst+template+direction）前驱在当前信号连续期内
// 已消费入场权（仓开于信号存续窗口内并平仓）=后继策略不得再开。
// 本锚构造无歧义同 episode：eval 龄 5 棒连续（覆盖前驱 12h 前开仓
// 时点）,断言 S2 零开仓调用。修复=入场权消费判据上键级（episode
// 感知——龄×棒宽覆盖开仓时点或等价机制）,本测试修后自然 GREEN。

import "testing"

func TestAuditOnsetEpisodeReentryAcrossStrategies(t *testing.T) {
	ctx, r, fo := openerSetup(t)
	// 信号连续存续面（age=5 棒——dir_perp_mom 日棒口径覆盖前驱 12h 前
	// 开仓时点=同一信号期无歧义；龄载供 episode 感知判据消费）。
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES('OEP-USDT-SWAP','dir_perp_mom','long_perp',10,'proposed','{}',
		'{"signal_age_bars":5,"signal_age_known":true}'::jsonb)`); err != nil {
		t.Fatal(err)
	}
	// 前驱 S1：同键 retired,仓开 12h 前/平 2h 前（dd_30d 杀——产线同剧本）。
	var s1, eid, pid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('OEP-USDT-SWAP','dir_perp_mom','retired',50,'long_perp','okx',now()-interval '13 hours')
		RETURNING id`).Scan(&s1); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		VALUES($1,'OEP-USDT-SWAP',50,'closed') RETURNING id`, s1).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,state,opened_at,closed_at)
		VALUES($1,$2,'OEP-USDT-SWAP',50,'closed',now()-interval '12 hours',now()-interval '2 hours') RETURNING id`,
		eid, s1).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_guard_close(position_id,state,trigger_kind,closed_at)
		VALUES($1,'closed','dd_30d',now()-interval '2 hours')`, pid); err != nil {
		t.Fatal(err)
	}
	// 后继 S2：同键新铸 live 零仓（产线 fasttrack 直通链同形——新鲜闸
	// 龄窗内重提案,S1 退役后 active_dedupe 键位释放铸行成功）。
	var s2 int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('OEP-USDT-SWAP','dir_perp_mom','live',50,'long_perp','okx',now()-interval '30 minutes')
		RETURNING id`).Scan(&s2); err != nil {
		t.Fatal(err)
	}
	seedAllCellsGreen(t, ctx, r) // 序钉死：策略先落再种格（Enumerate 占用格产非免演凭据位）
	r.openLive(ctx)
	if len(fo.calls) != 0 {
		t.Fatalf("同信号期入场权已被前驱 #%d 消费（仓开12h前平2h前,信号龄5棒连续）——S2 #%d 不应开仓,实开 %d 次=单次入场律穿透（产线 BREV/CSCO 22h 三连 dd_30d 杀仓重入实证）",
			s1, s2, len(fo.calls))
	}
}

// 对照锚：信号已熄灭重初现=新 episode——前驱仓史在旧期,后继应照开。
// （防修复过宽成「键级永禁」——spec「信号熄灭后重新初现才可再入」对侧。
// 龄 1 棒=本棒初现,eval.ts 前 12h/11h 前驱仓属已熄旧期。）
func TestAuditOnsetEpisodeReemergedAllowsReentry(t *testing.T) {
	ctx, r, fo := openerSetup(t)
	// 信号龄 1 棒=本 episode 初现晚于前驱仓平（前驱仓 12h 前开 11h 前平
	// 属已熄旧期（10d 前仓 vs 龄 1 棒新期无歧义）——新 episode 入场权未消费）。
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES('OER-USDT-SWAP','dir_perp_mom','long_perp',10,'proposed','{}',
		'{"signal_age_bars":1,"signal_age_known":true}'::jsonb)`); err != nil {
		t.Fatal(err)
	}
	var s1, eid, pid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('OER-USDT-SWAP','dir_perp_mom','retired',50,'long_perp','okx',now()-interval '13 hours')
		RETURNING id`).Scan(&s1); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		VALUES($1,'OER-USDT-SWAP',50,'closed') RETURNING id`, s1).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,state,opened_at,closed_at)
		VALUES($1,$2,'OER-USDT-SWAP',50,'closed',now()-interval '12 hours',now()-interval '11 hours') RETURNING id`,
		eid, s1).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_guard_close(position_id,state,trigger_kind,closed_at)
		VALUES($1,'closed','dir_stop_loss',now()-interval '11 hours')`, pid); err != nil {
		t.Fatal(err)
	}
	var s2 int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('OER-USDT-SWAP','dir_perp_mom','live',50,'long_perp','okx',now()-interval '30 minutes')
		RETURNING id`).Scan(&s2); err != nil {
		t.Fatal(err)
	}
	seedAllCellsGreen(t, ctx, r) // 同上序钉死
	r.openLive(ctx)
	if len(fo.calls) != 1 {
		t.Fatalf("信号熄灭重初现=新 episode 应照开（仓 10d 前开 9d 前平属旧期铁证,现龄 1 棒=新 episode）: calls=%d", len(fo.calls))
	}
}
