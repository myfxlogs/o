// riskaudit_test.go —— O-54618 仓位风险审计全链夹具：五源原子装配
// →GetRiskAudit RPC 面断言→量表帧幂等（同纹二拍抑报）。判据口径归
// riskaudit 包纯测，本夹具证五源行真上件+字段机读+读败让位语义。
package main

import (
	"context"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"o/internal/gen/dashboardv1"
	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

func TestRiskAuditFaceAndBeat(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, q := range []string{
		`DELETE FROM ops_event WHERE ticket='position_risk_audit'`,
		`DELETE FROM app_config WHERE key LIKE 'riskunit.%' OR key LIKE 'riskaudit.%'`,
		`DELETE FROM md_equity_curve`, `DELETE FROM md_klines`,
		`DELETE FROM fin_position`, `DELETE FROM fin_execution`,
		`DELETE FROM fin_strategy`, `DELETE FROM fin_strategy_transition`,
		`DELETE FROM fin_bot_equity_snap`, `DELETE FROM fin_bot_order`,
		`DELETE FROM fin_holding`,
		`DELETE FROM fin_cmc_positions`, `DELETE FROM fin_cmc_account_summary`,
		`DELETE FROM fin_trx_account`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	day0 := now.Truncate(24 * time.Hour)

	// NAV=120000 鲜帧。
	if _, err := pool.Exec(ctx, `INSERT INTO md_equity_curve(ts,venue,ccy,equity,src)
		VALUES($1,'ledger','USDT',120000,'report_daily')`, now); err != nil {
		t.Fatal(err)
	}
	// riskunit/riskaudit 键种子（dir u_not 10000→r_unit=1520 同纯测
	// 算术；grid 种子 500/500;f_active 两面）。
	for _, kv := range [][2]string{
		{"riskunit.fam.dir_perp_mom.unit_notional_usd", "10000"},
		{"riskunit.fam.dir_perp_mom.f_active", "0.1"},
		{"riskunit.fam.grid_spot.r_unit_usd", "500"},
		{"riskunit.fam.grid_spot.unit_notional_usd", "500"},
		{"riskunit.fam.grid_spot.f_active", "0.4"},
		{"riskaudit.beat_minutes", "30"},
		{"riskaudit.near_cap_util", "0.8"},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value)
			VALUES($1,$2) ON CONFLICT (key) DO UPDATE SET value=$2`,
			kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}

	// position 源：dir_perp_mom short BTC $50（算术锚：un=0.005
	// r=1520 ml=7.6）+无族策略一仓（fam=''面）。
	var sid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,
		state,notional_usd,direction,venue,created_at) VALUES('BTC-USDT-SWAP',
		'dir_perp_mom','live',50,'short_perp','okx',$1) RETURNING id`,
		day0).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	var eid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,
		inst_id,notional_usd,state) VALUES($1,'BTC-USDT-SWAP',50,'legged')
		RETURNING id`, sid).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_position(execution_id,
		strategy_ref,inst_id,notional_usd,opened_at) VALUES($1,$2,
		'BTC-USDT-SWAP',50,$3)`, eid, sid, day0); err != nil {
		t.Fatal(err)
	}
	// 无策略孤仓（strategy_ref NULL→fam='' 面——孤儿如实不显族）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_position(execution_id,
		strategy_ref,inst_id,notional_usd,opened_at) VALUES($1,NULL,
		'ORPHAN',10,$2)`, eid, day0); err != nil {
		t.Fatal(err)
	}

	// bot 源：launched BTC-USDT 网格 inv=10000 + last_details.
	// singleAmt=0.0002 → 层名义=0.0002*ref_px（md_klines 1D=100000
	// →200——UNot 盖种子+缩放实证）+gridNum 兜底 params。
	var gsid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,
		state,notional_usd,direction,venue,created_at) VALUES('BTC-USDT',
		'grid_spot','live',10000,'','okx',$1) RETURNING id`,
		day0).Scan(&gsid); err != nil {
		t.Fatal(err)
	}
	var bid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_bot_order(strategy_id,venue,
		inst_id,algo_id,algo_ord_type,params,state,launched_at,last_details)
		VALUES($1,'okx','BTC-USDT','RAALGO','grid','{"gridNum":"50"}',
		'launched',$2,'{"singleAmt":"0.002"}') RETURNING id`,
		gsid, day0).Scan(&bid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_bot_equity_snap(bot_id,algo_id,
		inst_id,ts,investment,total_pnl,details) VALUES($1,'RAALGO',
		'BTC-USDT',$2,10000,5,'{}')`, bid, now); err != nil {
		t.Fatal(err)
	}
	// NULL scan 回归锚：last_details=NULL+params 无 gridNum 键——老码扫
	// string 会整源读败，COALESCE 后原子在场走估算兜底+unit_estimated。
	var bid2 int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_bot_order(strategy_id,venue,
		inst_id,algo_id,algo_ord_type,params,state,launched_at,last_details)
		VALUES($1,'okx','TRX-USDT','RAALGO2','grid','{}','launched',$2,NULL)
		RETURNING id`, gsid, day0).Scan(&bid2); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_bot_equity_snap(bot_id,algo_id,
		inst_id,ts,investment,total_pnl,details) VALUES($1,'RAALGO2',
		'TRX-USDT',$2,500,0,'{}')`, bid2, now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,ts,
		o,h,l,c,vol,vol_ccy,confirm) VALUES('okx','BTC-USDT','1D',$1,
		100000,100000,100000,100000,1,1,true)`, day0); err != nil {
		t.Fatal(err)
	}

	// cmc 源：一账户两持仓组（XAUUSD Sell——margin 实额显位）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cmc_positions(account_id,
		instrument_id,direction,quantity,entry_price,margin_amount,
		evaluation_bid_price,evaluation_ask_price,opened_at,fetched_at)
		VALUES(7,'XAUUSD','Sell',-18100,595,2151,594,596,$1,$2)`,
		day0, now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cmc_account_summary(
		account_id,total_account_value,total_equity_used_in_margin,fetched_at)
		VALUES(7,80000,2151,$1)`, now); err != nil {
		t.Fatal(err)
	}
	// NULL direction 回归锚：direction 可空列——老码直扫 string 整源读败；
	// 现应聚合为 dir='' 原子+Net=NaN+direction_unmeasured 标。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_cmc_positions(account_id,
		instrument_id,direction,quantity,entry_price,margin_amount,
		opened_at,fetched_at) VALUES(7,'ETHUSD',NULL,10,3000,300,$1,$2)`,
		day0, now); err != nil {
		t.Fatal(err)
	}

	// trx 源：balance 500 TRX + power 145843 TRX（价=0.29 1D 棒）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_trx_account(address,
		votes_total,balance_sun,allowance_sun,energy_delegated,
		bandwidth_staked,net_limit,tron_power,fetched_at)
		VALUES('TTest',1000,500000000,0,0,0,0,145843000000,$1)`,
		now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,ts,
		o,h,l,c,vol,vol_ccy,confirm) VALUES('okx','TRX-USDT','1D',$1,
		0.29,0.29,0.29,0.29,1,1,true)`, day0); err != nil {
		t.Fatal(err)
	}

	// holding 源：earn_flexible USDT 5000（stable→notional=amount）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_holding(venue,kind,ccy,
		product,amount,asof_ts) VALUES('okx','earn_flexible','USDT',
		'savings',5000,$1)`, day0); err != nil {
		t.Fatal(err)
	}

	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatalf("cfg load: %v", err)
	}
	svc := coreService{pool: pool, cfg: cfg}

	// ── face 断言：五源原子+算术锚+质量标机读面。
	resp, err := svc.GetRiskAudit(ctx, nil)
	if err != nil {
		t.Fatalf("GetRiskAudit: %v", err)
	}
	s := resp.Summary
	if !s.NavOk || s.NavUsd == nil || *s.NavUsd != 120000 {
		t.Fatalf("NAV 面错: %+v", s)
	}
	if s.Atoms != 9 { // 2 position+2 bot+2 cmc+2 trx+1 holding
		t.Fatalf("原子数=%d 期9", s.Atoms)
	}
	if s.MarginU == nil || math.Abs(*s.MarginU-2151.0/80000) > 0.001 {
		t.Fatalf("margin_u 错: %v", s.MarginU)
	}
	// trx 原子在场→NAV 分母口径警告必在。
	foundWarn := false
	for _, w := range s.NavWarnings {
		if strings.Contains(w, "tron_offchain") {
			foundWarn = true
		}
	}
	if !foundWarn {
		t.Fatalf("tron NAV 口径警缺席: %v", s.NavWarnings)
	}
	var dirRow, botRow, botNullRow, cmcRow, cmcNullRow, holdRow, orphanRow *dashboardv1.RiskAuditAtom
	for _, a := range resp.Rows {
		switch {
		case a.Kind == "position" && a.Fam == "dir_perp_mom":
			dirRow = a
		case a.Kind == "position" && a.Fam == "":
			orphanRow = a
		case a.Kind == "bot" && a.Inst == "BTC-USDT":
			botRow = a
		case a.Kind == "bot" && a.Inst == "TRX-USDT":
			botNullRow = a
		case a.Kind == "cmc_pos" && a.Inst == "XAUUSD":
			cmcRow = a
		case a.Kind == "cmc_pos" && a.Inst == "ETHUSD":
			cmcNullRow = a
		case a.Kind == "holding_earn_flexible":
			holdRow = a
		}
	}
	if dirRow == nil || math.Abs(dirRow.GetUnitN()-0.005) > 1e-9 ||
		math.Abs(dirRow.GetRUnitUsd()-1520) > 0.5 ||
		math.Abs(dirRow.GetMaxLossUsd()-7.6) > 0.05 {
		t.Fatalf("dir 算术锚错: %+v", dirRow)
	}
	if dirRow.UnitNotionalUsd == nil || math.Abs(*dirRow.UnitNotionalUsd-10000) > 0.01 {
		t.Fatalf("dir unit_notional 写回错（解析值 10000 禁假 0）: %+v", dirRow)
	}
	if dirRow.NetUsd == nil || math.Abs(*dirRow.NetUsd-(-50)) > 0.01 {
		t.Fatalf("dir 净方向锚错: %+v", dirRow)
	}
	if orphanRow == nil || orphanRow.NetUsd != nil ||
		!slices.Contains(orphanRow.QualityFlags, "direction_unmeasured") {
		t.Fatalf("空方向仓 Net=NaN+direction_unmeasured 锚错（禁假 0）: %+v", orphanRow)
	}
	if orphanRow.RUnitUsd != nil {
		t.Fatalf("no_runit 原子 r_unit_usd 应 optional 缺席非真 0: %+v", orphanRow)
	}
	if botRow == nil || math.Abs(botRow.GetUnitN()-50) > 1e-6 ||
		math.Abs(botRow.GetRUnitUsd()-200) > 0.5 {
		t.Fatalf("grid UNot=200 缩放锚错（10000/200=50 单位）: %+v", botRow)
	}
	if botRow.UnitNotionalUsd == nil || math.Abs(*botRow.UnitNotionalUsd-200) > 0.01 {
		t.Fatalf("bot unit_notional 写回错（层名义 200）: %+v", botRow)
	}
	if botNullRow == nil || !slices.Contains(botNullRow.QualityFlags, "unit_estimated") ||
		math.Abs(botNullRow.GetUnitN()-1) > 1e-6 {
		t.Fatalf("NULL last_details/gridNum 回归锚错（源不该整败）: %+v", botNullRow)
	}
	if cmcRow == nil || !slices.Contains(cmcRow.QualityFlags, "no_runit") ||
		!slices.Contains(cmcRow.QualityFlags, "margin_exact") {
		t.Fatalf("cmc 无族面标错: %+v", cmcRow)
	}
	if cmcRow.RUnitUsd != nil {
		t.Fatalf("no_runit 原子 r_unit_usd 应 optional 缺席非真 0: %+v", cmcRow)
	}
	if cmcRow.UnitNotionalUsd != nil {
		t.Fatalf("无族原子 unit_notional 不可测应 optional 缺席: %+v", cmcRow)
	}
	if cmcNullRow == nil || cmcNullRow.NetUsd != nil ||
		!slices.Contains(cmcNullRow.QualityFlags, "direction_unmeasured") {
		t.Fatalf("cmc NULL direction 回归锚错: %+v", cmcNullRow)
	}
	if holdRow == nil || !slices.Contains(holdRow.QualityFlags, "not_applicable") {
		t.Fatalf("holding 豁免标错: %+v", holdRow)
	}
	if holdRow.UnitNotionalUsd != nil {
		t.Fatalf("豁免原子 unit_notional 不适用应 optional 缺席: %+v", holdRow)
	}
	// 族聚合：dir/grid 两族（cmc 无族不入）；dir n_cap=7。
	if len(resp.Families) != 2 {
		t.Fatalf("族数=%d 期2", len(resp.Families))
	}
	for _, f := range resp.Families {
		if f.Fam == "dir_perp_mom" {
			if f.NCap == nil || *f.NCap != 7 {
				t.Fatalf("dir n_cap 错: %+v", f)
			}
			if f.CapState != "under_cap" {
				t.Fatalf("dir 族零缺输入帽态应 under_cap: %+v", f)
			}
		}
		if f.Fam == "grid_spot" {
			// 两 bot 均 direction_unmeasured/unit_estimated 缺输入在案——
			// under 降级 partial_cap 不给安全错觉（缺输入计数=2 机读）。
			if f.CapState != "partial_cap" || f.MissingCount != 2 {
				t.Fatalf("grid 族缺输入欠判应 partial_cap: %+v", f)
			}
		}
	}

	// ── beat 帧：量表落账+同纹二拍抑报。
	svc.riskAuditBeat(ctx)
	var n int
	var note string
	if err := pool.QueryRow(ctx, `SELECT count(*),max(note) FROM ops_event
		WHERE event='量表' AND ticket='position_risk_audit'`).Scan(&n, &note); err != nil || n != 1 {
		t.Fatalf("量表行数=%d err=%v 期1", n, err)
	}
	t.Logf("riskaudit 量表样例: %s", note)
	for _, seg := range []string{"v=", "atoms=9", "nav=120000.00",
		"pos#", "bot#", "cmc#", "trx#liquid", "hold#",
		"fam[dir_perp_mom]", "fam[grid_spot]", "cap=7.00"} {
		if !strings.Contains(note, seg) {
			t.Fatalf("量表缺段 %q:\n%s", seg, note)
		}
	}
	svc.riskAuditBeat(ctx)
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='量表' AND ticket='position_risk_audit'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("二拍重报 n=%d", n)
	}
}
