package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/portfolio/lifecycle"
)

// O-99830 下单前重验锚：probe=提案授权链末检（退役/缺提案拒开）；
// live=晋升后生命周期提案退役正常不参判；信号年龄=eval onset 判据
// 面+新确认棒重算（dir_perp_mom klines 精确计/mt5_dir_mom 日界近似）。

// seedReverify 造 eval→proposal→strategy 三层夹具；propState=""=不建
// 提案（proposal_ref NULL 径）。
func seedReverify(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	state, tmpl, inst, dir, propState, evidence string) (int64, int64) {
	t.Helper()
	var eid int64
	ev := evidence
	if ev == "" {
		ev = "{}"
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,
		net_apr,verdict,legs,evidence) VALUES($1,$2,$3,0.08,'proposed','{}',$4::jsonb)
		RETURNING id`, inst, tmpl, dir, ev).Scan(&eid); err != nil {
		t.Fatal("eval 夹具:", err)
	}
	var pid *int64
	if propState != "" {
		var p int64
		// retire_reason 闭集词表（fin_proposal_reason_vocab）——退役案载
		// 'manual'；armed/proposed 案 NULL（退役因列只服务终态）。
		var rr *string
		if propState == "fin_retired" {
			s := "manual"
			rr = &s
		}
		if err := pool.QueryRow(ctx, `INSERT INTO fin_proposal(eval_id,inst_id,direction,
			state,net_apr,retire_reason) VALUES($1,$2,$3,$4,0.1,$5)
			RETURNING id`, eid, inst, dir, propState, rr).Scan(&p); err != nil {
			t.Fatal("proposal 夹具:", err)
		}
		pid = &p
	}
	var sid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,proposal_ref,
		state,notional_usd,direction,venue) VALUES($1,$2,$3,$4,100,$5,$6) RETURNING id`,
		inst, tmpl, pid, state, dir, map[bool]string{true: "mt5", false: "okx"}[tmpl == "mt5_dir_mom"]).Scan(&sid); err != nil {
		t.Fatal("strategy 夹具:", err)
	}
	return sid, eid
}

func TestPreExecReverify(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	h := hedgeOpener{pool: pool}

	// 案①live+退役提案=放（晋升后生命周期不参判——收租复开径豁免锚）。
	sid, _ := seedReverify(t, ctx, pool, "live", "funding-hedge",
		"TESTA-USDT-SWAP", "short_perp_long_spot", "fin_retired", "")
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "funding-hedge", InstID: "TESTA-USDT-SWAP",
		Direction: "short_perp_long_spot"}); err != nil {
		t.Fatalf("live 径退役提案应放行: %v", err)
	}
	// 案②策略行缺=非 lifecycle 径跳过。
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: 999999999,
		Template: "dir_perp_mom", InstID: "TESTB-USDT-SWAP", Direction: "short_perp"}); err != nil {
		t.Fatalf("策略缺席应跳过: %v", err)
	}
	// 案③probe+proposal_ref NULL=拒（无提案授权禁开仓）。
	sid, _ = seedReverify(t, ctx, pool, "probe", "dir_perp_mom",
		"TESTC-USDT-SWAP", "short_perp", "", "")
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "dir_perp_mom", InstID: "TESTC-USDT-SWAP", Direction: "short_perp"}); err == nil ||
		!strings.Contains(err.Error(), "proposal_ref NULL") {
		t.Fatalf("probe 缺提案应拒: %v", err)
	}
	// 案④probe+退役提案=拒（FOMC 窗案病灶锚——eval proposed 指纹复用
	// 下提案已死，旧径会开仓）。
	sid, _ = seedReverify(t, ctx, pool, "probe", "dir_perp_mom",
		"TESTD-USDT-SWAP", "short_perp", "fin_retired", "")
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "dir_perp_mom", InstID: "TESTD-USDT-SWAP", Direction: "short_perp"}); err == nil ||
		!strings.Contains(err.Error(), "fin_retired") {
		t.Fatalf("probe 退役提案应拒: %v", err)
	}
	// 案⑤probe+armed 提案+eval 无 onset 判据面=放（funding 族不参判龄）。
	sid, _ = seedReverify(t, ctx, pool, "probe", "funding-hedge",
		"TESTE-USDT-SWAP", "short_perp_long_spot", "fin_armed", "")
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "funding-hedge", InstID: "TESTE-USDT-SWAP",
		Direction: "short_perp_long_spot"}); err != nil {
		t.Fatalf("armed+无判据面应放行: %v", err)
	}
	// 案⑥dir_perp_mom armed+onset 判据：age=1,max=1，last_bar 后有新
	// 确认棒→age_now=2>1 拒（信号超界锚）。
	sid, _ = seedReverify(t, ctx, pool, "probe", "dir_perp_mom",
		"TESTF-USDT-SWAP", "short_perp", "fin_armed",
		`{"signal_age_bars":1,"onset_max_age_bars":1,"signal_age_known":true,"last_bar_ts":"2020-01-01T16:00:00Z"}`)
	if _, err := pool.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
		VALUES('okx','TESTF-USDT-SWAP','1D',$1,'1','1','1','1','1','1',true)`,
		time.Now().UTC().Truncate(24*time.Hour)); err != nil {
		t.Fatal("klines 夹具:", err)
	}
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "dir_perp_mom", InstID: "TESTF-USDT-SWAP", Direction: "short_perp"}); err == nil ||
		!strings.Contains(err.Error(), "signal_age_exceeded") {
		t.Fatalf("新确认棒致龄超界应拒: %v", err)
	}
	// 案⑦同判据面无新棒=放（age=1+0=1≤max=1——指纹复用旧行不误伤锚）。
	sid, _ = seedReverify(t, ctx, pool, "probe", "dir_perp_mom",
		"TESTG-USDT-SWAP", "short_perp", "fin_armed",
		`{"signal_age_bars":1,"onset_max_age_bars":1,"signal_age_known":true,"last_bar_ts":"2999-01-01T16:00:00Z"}`)
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "dir_perp_mom", InstID: "TESTG-USDT-SWAP", Direction: "short_perp"}); err != nil {
		t.Fatalf("无新棒龄未超应放行: %v", err)
	}
	// 案⑧mt5_dir_mom 日界近似：last_bar=3 日前→已确认新棒≥2，
	// age=0+2>1 拒；last_bar=当前→elapsed=0 放。
	sid, _ = seedReverify(t, ctx, pool, "probe", "mt5_dir_mom",
		"TESTHUSD#", "short_perp", "fin_armed",
		`{"signal_age_bars":0,"onset_max_age_bars":1,"signal_age_known":true,"last_bar_ts":"`+
			time.Now().UTC().AddDate(0, 0, -3).Format("2006-01-02T15:04:05Z")+`"}`)
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "mt5_dir_mom", InstID: "TESTHUSD#", Direction: "short_perp"}); err == nil ||
		!strings.Contains(err.Error(), "signal_age_exceeded") {
		t.Fatalf("mt5 日界近似龄超界应拒: %v", err)
	}
	sid, _ = seedReverify(t, ctx, pool, "probe", "mt5_dir_mom",
		"TESTIUSD#", "short_perp", "fin_armed",
		`{"signal_age_bars":0,"onset_max_age_bars":1,"signal_age_known":true,"last_bar_ts":"`+
			time.Now().UTC().Format("2006-01-02T15:04:05Z")+`"}`)
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "mt5_dir_mom", InstID: "TESTIUSD#", Direction: "short_perp"}); err != nil {
		t.Fatalf("mt5 日界近似龄未超应放行: %v", err)
	}
}

// O-99830 追加验收：模板级增量开仓冻结闸（exec.open_freeze）——
// 名单命中=全态拒开（live/probe 同拒——冻结非单策略态判据）；
// 键缺席=不冻 fail-open；他模板不受影响；平仓不在 Open 径天然豁免。
func TestOpenFreezeGate(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal("cfg load:", err)
	}
	h := hedgeOpener{pool: pool, cfg: cfg}

	// 案①键缺席=不冻（fail-open——急闸 opt-in，缺席不得全线停摆）。
	sid, _ := seedReverify(t, ctx, pool, "live", "funding-hedge",
		"TESTJ-USDT-SWAP", "short_perp_long_spot", "fin_retired", "")
	spec := lifecycle.OpenSpec{StrategyRef: sid, Template: "funding-hedge",
		InstID: "TESTJ-USDT-SWAP", Direction: "short_perp_long_spot"}
	if err := h.preExecReverify(ctx, spec); err != nil {
		t.Fatalf("冻结键缺席应放行: %v", err)
	}
	// 案②名单命中=live 也拒（冻结覆盖全态锚——非 probe 专属判据）。
	// 名单形=逗号分隔字符串（CTO 03:08 实证：DMSet 标量闸拒 jsonb
	// 数组——字符串形=dmconfig 唯一可写；夹具用多值逗号形同锚）。
	if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value)
		VALUES('exec.open_freeze','"other_tmpl, funding-hedge"'::jsonb)
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal("freeze 键夹具:", err)
	}
	if err := cfg.Load(ctx); err != nil {
		t.Fatal("cfg reload:", err)
	}
	if err := h.preExecReverify(ctx, spec); err == nil ||
		!strings.Contains(err.Error(), "exec_open_freeze") {
		t.Fatalf("冻结名单命中应拒: %v", err)
	}
	// 案③他模板不受影响（名单外模板照走后续判据——策略缺席跳过=放）。
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: 999999999,
		Template: "dir_perp_mom", InstID: "TESTK-USDT-SWAP", Direction: "short_perp"}); err != nil {
		t.Fatalf("名单外模板应放行: %v", err)
	}
	// 案④名单更新即生效（急闸热更语义——snapshot 重载后新名单拒）。
	if _, err := pool.Exec(ctx, `UPDATE app_config SET value='"dir_perp_mom"'::jsonb
		WHERE key='exec.open_freeze'`); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: 999999999,
		Template: "dir_perp_mom", InstID: "TESTK-USDT-SWAP", Direction: "short_perp"}); err == nil ||
		!strings.Contains(err.Error(), "exec_open_freeze") {
		t.Fatalf("换名单后 dir_perp_mom 应拒: %v", err)
	}
	if err := h.preExecReverify(ctx, spec); err != nil {
		t.Fatalf("换名单后 funding-hedge 应放行: %v", err)
	}
}

// O-99830 freshness 语义钉死锚（CTO 口径实证补）：棒数口径——
// confirm=false 在途棒不计龄（AEON 案：12-09 16:00Z 棒未收=0 新
// 确认棒，29.5h 壁钟龄不使信号超界——棒是信息量子，未收棒=零新
// 信息）；confirm=true 新棒才计。壁钟上限由提案生命周期结构性
// 承载（armed_ttl_h=4h/live armed 恒在窗内；fin_proposed 由
// proposal_stale_ttl_h=24h 承），不另设 eval.ts 墙钟闸——
// 指纹闸复用行下 eval.ts 可合法偏老（臂已重估信念未迁），
// eval.ts 闸=误伤面。
func TestSignalAgeBarCaliber(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	h := hedgeOpener{pool: pool}

	// 案⑨在途棒不计龄：last_bar 后仅 confirm=false 新棒→elapsed=0 放。
	sid, _ := seedReverify(t, ctx, pool, "probe", "dir_perp_mom",
		"TESTL-USDT-SWAP", "short_perp", "fin_armed",
		`{"signal_age_bars":1,"onset_max_age_bars":1,"signal_age_known":true,"last_bar_ts":"2020-01-01T16:00:00Z"}`)
	if _, err := pool.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
		VALUES('okx','TESTL-USDT-SWAP','1D',$1,'1','1','1','1','1','1',false)`,
		time.Now().UTC()); err != nil {
		t.Fatal("在途棒夹具:", err)
	}
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "dir_perp_mom", InstID: "TESTL-USDT-SWAP", Direction: "short_perp"}); err != nil {
		t.Fatalf("confirm=false 在途棒不得计龄（棒数口径锚）: %v", err)
	}
	// 案⑩同键补 confirm=true 棒→elapsed=1→age 1+1=2>1 拒（对照锚）。
	if _, err := pool.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
		VALUES('okx','TESTL-USDT-SWAP','1D',$1,'1','1','1','1','1','1',true)
		ON CONFLICT DO NOTHING`, time.Now().UTC().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "dir_perp_mom", InstID: "TESTL-USDT-SWAP", Direction: "short_perp"}); err == nil ||
		!strings.Contains(err.Error(), "signal_age_exceeded") {
		t.Fatalf("confirm=true 新棒应计龄拒开: %v", err)
	}
}

// O-99830 CTO 02:38 裁定①锚：信号年龄闸全 lifecycle 态执行——live
// 策略陈旧方向信号不得借 live 态豁免（提案活性仍仅 probe 参判：
// live+退役提案放行案①在案）；无 onset 判据面自然跳过案①同证。
func TestLiveSignalAgeGate(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	h := hedgeOpener{pool: pool}

	// 案⑪live+退役提案+onset 判据龄超界=拒（live 态不豁免信号龄）。
	sid, _ := seedReverify(t, ctx, pool, "live", "dir_perp_mom",
		"TESTJ-USDT-SWAP", "short_perp", "fin_retired",
		`{"signal_age_bars":1,"onset_max_age_bars":1,"signal_age_known":true,"last_bar_ts":"2020-01-01T16:00:00Z"}`)
	if _, err := pool.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
		VALUES('okx','TESTJ-USDT-SWAP','1D',$1,'1','1','1','1','1','1',true)`,
		time.Now().UTC().Truncate(24*time.Hour)); err != nil {
		t.Fatal("klines 夹具:", err)
	}
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "dir_perp_mom", InstID: "TESTJ-USDT-SWAP", Direction: "short_perp"}); err == nil ||
		!strings.Contains(err.Error(), "signal_age_exceeded") {
		t.Fatalf("live 态陈旧信号应拒（提案退役不参判但信号龄全态闸）: %v", err)
	}
	// 案⑫live+退役提案+龄未超=放（提案面豁免+信号面放行双锚）。
	sid, _ = seedReverify(t, ctx, pool, "live", "dir_perp_mom",
		"TESTK-USDT-SWAP", "short_perp", "fin_retired",
		`{"signal_age_bars":1,"onset_max_age_bars":1,"signal_age_known":true,"last_bar_ts":"2999-01-01T16:00:00Z"}`)
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "dir_perp_mom", InstID: "TESTK-USDT-SWAP", Direction: "short_perp"}); err != nil {
		t.Fatalf("live 态龄未超应放行: %v", err)
	}
	// 案⑬live+funding-hedge 无 onset 判据面=放（非方向信号族零误伤）。
	sid, _ = seedReverify(t, ctx, pool, "live", "funding-hedge",
		"TESTL-USDT-SWAP", "short_perp_long_spot", "fin_retired", "")
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "funding-hedge", InstID: "TESTL-USDT-SWAP",
		Direction: "short_perp_long_spot"}); err != nil {
		t.Fatalf("live funding-hedge 无判据面应放行: %v", err)
	}
}

// O-99830 mt5_signalBarsElapsed 公式边界锚（CTO msg313 预审疑点闭环）：
// floor((now-24h)-last_bar /86400)=last_bar+24h 开棒须过 last_bar+48h
// 才确认——71h 前=1 新确认棒（0+1≤1 放），73h 前=2 棒（0+2>1 拒），
// 24h 确认滞后语义与 md_klines confirm 计数同构。
func TestMt5SignalBarsBoundary(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	h := hedgeOpener{pool: pool}
	mk := func(inst string, ageH int) int64 {
		sid, _ := seedReverify(t, ctx, pool, "probe", "mt5_dir_mom",
			inst, "short_perp", "fin_armed",
			`{"signal_age_bars":0,"onset_max_age_bars":1,"signal_age_known":true,"last_bar_ts":"`+
				time.Now().UTC().Add(-time.Duration(ageH)*time.Hour).Format("2006-01-02T15:04:05Z")+`"}`)
		return sid
	}
	sid := mk("TESTM1USD#", 71)
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "mt5_dir_mom", InstID: "TESTM1USD#", Direction: "short_perp"}); err != nil {
		t.Fatalf("71h 前 last_bar=1 新确认棒龄未超应放行: %v", err)
	}
	sid = mk("TESTM2USD#", 73)
	if err := h.preExecReverify(ctx, lifecycle.OpenSpec{StrategyRef: sid,
		Template: "mt5_dir_mom", InstID: "TESTM2USD#", Direction: "short_perp"}); err == nil ||
		!strings.Contains(err.Error(), "signal_age_exceeded") {
		t.Fatalf("73h 前 last_bar=2 新确认棒龄超界应拒: %v", err)
	}
}
