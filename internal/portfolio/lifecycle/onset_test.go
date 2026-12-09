package lifecycle

// onset_test.go —— O-52777 单次入场律生命周期侧锚（spec 测试节）：
// 准入（age NULL/超阈不开户、age=1 开、低分鲜发直通、高分陈龄全拒、
// 他族不变）；槽位哈希序无偏分配；死签放行；晋升收口
// （paper_control_only/onset_path_superseded）；一策略一仓。

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// mkPropEv 带 evidence 载的 eval+proposal 对插（mkFTProp 泛化形——
// evidence 供 signal_age_bars/signal_age_known 新鲜判）。
func mkPropEv(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	inst, tmpl, dir string, propAPR float64, evidence string) int64 {
	t.Helper()
	var eid, pid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_opp_eval(inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES($1,$2,$3,$4,'proposed','{}',$5::jsonb) RETURNING id`, inst, tmpl, dir, propAPR, evidence).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		"INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr) VALUES($1,$2,$3,$4) RETURNING id",
		eid, inst, dir, propAPR).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return pid
}

const (
	evFresh = `{"signal_age_bars":1,"signal_age_known":true}`
	evAge3  = `{"signal_age_bars":3,"signal_age_known":true}`
)

func onsetStratN(t *testing.T, ctx context.Context, pool *pgxpool.Pool, inst string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_strategy WHERE inst_id=$1`, inst).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// 准入：ageBars=NULL（部署前存量提案形）与 age=3>阈均不开户留
// fin_proposed；age=1 开户（ft 关=paper 径）。
func TestOnsetAdmitFreshGate(t *testing.T) {
	ctx, pool, cfg := setup(t)
	for _, inst := range []string{"OAN-USDT-SWAP", "OA3-USDT-SWAP", "OA1-USDT-SWAP"} {
		ftClean(t, ctx, pool, inst)
	}
	pidNull := mkPropEv(t, ctx, pool, "OAN-USDT-SWAP", "dir_perp_mom", "long_perp", 10, `{}`)
	pidOld := mkPropEv(t, ctx, pool, "OA3-USDT-SWAP", "dir_perp_mom", "long_perp", 10, evAge3)
	mkPropEv(t, ctx, pool, "OA1-USDT-SWAP", "dir_perp_mom", "long_perp", 10, evFresh)
	r := NewRunner(pool, cfg)
	if err := r.scan(ctx); err != nil {
		t.Fatal(err)
	}
	if n := onsetStratN(t, ctx, pool, "OAN-USDT-SWAP"); n != 0 {
		t.Fatalf("龄未知应零开户: n=%d", n)
	}
	if n := onsetStratN(t, ctx, pool, "OA3-USDT-SWAP"); n != 0 {
		t.Fatalf("龄=3 应零开户: n=%d", n)
	}
	if n := onsetStratN(t, ctx, pool, "OA1-USDT-SWAP"); n != 1 {
		t.Fatalf("龄=1 应开户: n=%d", n)
	}
	var st string
	if err := pool.QueryRow(ctx, "SELECT state FROM fin_proposal WHERE id=$1", pidNull).Scan(&st); err != nil || st != "fin_proposed" {
		t.Fatalf("龄未知提案应留 fin_proposed: %s %v", st, err)
	}
	if err := pool.QueryRow(ctx, "SELECT state FROM fin_proposal WHERE id=$1", pidOld).Scan(&st); err != nil || st != "fin_proposed" {
		t.Fatalf("超龄提案应留 fin_proposed: %s %v", st, err)
	}
}

// spec-7：score<8 但 age=1 且有槽→probe 直通（旧码红——score 判拦 paper）；
// score≥8 但 age=3→不直通不开户（旧码红——score 判放行 probe）。
func TestOnsetFreshFasttrackLowScore(t *testing.T) {
	ctx, pool, cfg := setup(t)
	ftClean(t, ctx, pool, "OLF-USDT-SWAP")
	ftClean(t, ctx, pool, "OHS-USDT-SWAP")
	ftCfg(t, ctx, pool, cfg, true)
	mkPropEv(t, ctx, pool, "OLF-USDT-SWAP", "dir_perp_mom", "long_perp", 5, evFresh)
	mkPropEv(t, ctx, pool, "OHS-USDT-SWAP", "dir_perp_mom", "long_perp", 10, evAge3)
	r := NewRunner(pool, cfg)
	if err := r.scan(ctx); err != nil {
		t.Fatal(err)
	}
	var state string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_strategy WHERE inst_id='OLF-USDT-SWAP'`).Scan(&state); err != nil || state != "probe" {
		t.Fatalf("鲜发低分应直通 probe: state=%s err=%v", state, err)
	}
	if n := onsetStratN(t, ctx, pool, "OHS-USDT-SWAP"); n != 0 {
		t.Fatalf("高分陈龄应全拒: n=%d", n)
	}
}

// 他族零变：perp-trend-daily 沿用 score 判（evidence 无龄键不拦）。
func TestPerpTrendDailyScoreUnchanged(t *testing.T) {
	ctx, pool, cfg := setup(t)
	ftClean(t, ctx, pool, "OPD1-USDT-SWAP")
	ftClean(t, ctx, pool, "OPD2-USDT-SWAP")
	ftCfg(t, ctx, pool, cfg, true)
	mkPropEv(t, ctx, pool, "OPD1-USDT-SWAP", "perp-trend-daily", "long_perp", 10, `{}`)
	mkPropEv(t, ctx, pool, "OPD2-USDT-SWAP", "perp-trend-daily", "long_perp", 5, `{}`)
	r := NewRunner(pool, cfg)
	if err := r.scan(ctx); err != nil {
		t.Fatal(err)
	}
	var s1, s2 string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_strategy WHERE inst_id='OPD1-USDT-SWAP'`).Scan(&s1); err != nil || s1 != "probe" {
		t.Fatalf("perp-trend-daily 高分应直通 probe: %s %v", s1, err)
	}
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_strategy WHERE inst_id='OPD2-USDT-SWAP'`).Scan(&s2); err != nil || s2 != "paper" {
		t.Fatalf("perp-trend-daily 亚阈应走 paper: %s %v", s2, err)
	}
}

// spec-8：5 合格候选 2 空槽→中签集=FNV-1a(id) 序前二（ids 1..5 →
// 哈希序 [5,4,1,3,2] 与 id 序前二 {1,2} 不同——预验构造例）；重跑同集。
func TestOnsetSlotHashAllot(t *testing.T) {
	one, tru := int64(1), true
	var ps []admitProp
	for _, id := range []int64{1, 2, 3, 4, 5} {
		ps = append(ps, admitProp{id: id, tmpl: "dir_perp_mom", dir: "long_perp",
			ageBars: &one, ageKnown: &tru})
	}
	p := fasttrackParams{enabled: true, score: 8, notional: 50, maxOpen: 2}
	win := p.allotFasttrack(ps, 1)
	if len(win) != 2 || !win[5] || !win[4] {
		t.Fatalf("哈希序前二应={5,4}: %v", win)
	}
	win2 := p.allotFasttrack(ps, 1)
	if len(win2) != 2 || !win2[5] || !win2[4] {
		t.Fatalf("重跑应同集: %v", win2)
	}
	if win[1] || win[2] {
		t.Fatalf("中签集应与 id 序前二不同: %v", win)
	}
	// 满槽=零中签。
	p2 := fasttrackParams{enabled: true, score: 8, notional: 50, maxOpen: 2, open: 2}
	if w := p2.allotFasttrack(ps, 1); len(w) != 0 {
		t.Fatalf("满槽应零中签: %v", w)
	}
}

// spec-9：dir_perp_mom 有净负尸签仍放行开户（旧码红——dead_signature
// 退役）；funding-hedge 同形仍抑（行为不变锚——旧案已覆，此处复证）。
func TestOnsetDeadSigPass(t *testing.T) {
	ctx, pool, cfg := setup(t)
	ftClean(t, ctx, pool, "ODS-USDT-SWAP")
	// 净负尸签（同 tmpl/inst/dir）——旧律=单具即永禁。
	nums, _ := json.Marshal(map[string]any{
		"template_ref": "dir_perp_mom", "inst_id": "ODS-USDT-SWAP",
		"direction": "long_perp", "reason": "dir_stop_loss",
		"realized_usd": -9.5, "paper_net_usd": 0.0, "age_days": 3})
	if _, err := pool.Exec(ctx, `INSERT INTO fin_econ_lesson(kind,entity_ref,numbers,status)
		VALUES('retire_postmortem','strategy#ODS-dead',$1::jsonb,'verdicted')`, string(nums)); err != nil {
		t.Fatal(err)
	}
	pid := mkPropEv(t, ctx, pool, "ODS-USDT-SWAP", "dir_perp_mom", "long_perp", 10, evFresh)
	r := NewRunner(pool, cfg)
	if err := r.scan(ctx); err != nil {
		t.Fatal(err)
	}
	if n := onsetStratN(t, ctx, pool, "ODS-USDT-SWAP"); n != 1 {
		t.Fatalf("尸签不应再抑 onset 族: n=%d", n)
	}
	var st string
	if err := pool.QueryRow(ctx, "SELECT state FROM fin_proposal WHERE id=$1", pid).Scan(&st); err != nil || st != "fin_armed" {
		t.Fatalf("放行提案应 armed: %s %v", st, err)
	}
}

// spec-10：dir_perp_mom paper 满全部旧判据也不晋 probe
// （paper_control_only 计数）——对照簿不再是迟到入场通道。
func TestOnsetPaperControlOnly(t *testing.T) {
	ctx, pool, cfg := setup(t)
	var sid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,criteria,direction,venue,entered_at)
		VALUES('OPC-USDT-SWAP','dir_perp_mom','paper',100,'{"min_hours":0,"min_net":0,"max_dd":99}'::jsonb,'long_perp','okx',now()-interval '48 hours')
		RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	for _, a := range []float64{0.4, 0.5, 0.6, 0.45, 0.55, 0.5, 0.48, 0.52} {
		if _, err := pool.Exec(ctx,
			"INSERT INTO fin_paper_fill(strategy_id,kind,inst_id,amount_usd,ts) VALUES($1,'pnl','OPC-USDT-SWAP',$2,now())", sid, a); err != nil {
			t.Fatal(err)
		}
	}
	r := NewRunner(pool, cfg)
	before := int(r.rej.Snapshot()["lifecycle/paper_control_only"])
	if err := r.promote(ctx, 0, 0, 99, true); err != nil {
		t.Fatal(err)
	}
	var st string
	if err := pool.QueryRow(ctx, "SELECT state FROM fin_strategy WHERE id=$1", sid).Scan(&st); err != nil || st != "paper" {
		t.Fatalf("onset 纸面策略应留 paper（对照簿）: %s %v", st, err)
	}
	if got := int(r.rej.Snapshot()["lifecycle/paper_control_only"]) - before; got < 1 {
		t.Fatalf("paper_control_only 应计数: delta=%d", got)
	}
}

// spec-11：dir_perp_mom 非 fasttrack probe 且无未平仓→retired
// (onset_path_superseded)；有未平仓→不动。
func TestOnsetPathSuperseded(t *testing.T) {
	ctx, pool, cfg := setup(t)
	var sidFree, sidPos int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,criteria,direction,venue,entered_at)
		VALUES('OPS-USDT-SWAP','dir_perp_mom','probe',50,'{"min_hours":0,"min_net":0,"max_dd":5}'::jsonb,'long_perp','okx',now()-interval '48 hours')
		RETURNING id`).Scan(&sidFree); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,criteria,direction,venue,entered_at)
		VALUES('OPP-USDT-SWAP','dir_perp_mom','probe',50,'{"min_hours":0,"min_net":0,"max_dd":5}'::jsonb,'long_perp','okx',now()-interval '48 hours')
		RETURNING id`).Scan(&sidPos); err != nil {
		t.Fatal(err)
	}
	var eid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		VALUES($1,'OPP-USDT-SWAP',50,'open') RETURNING id`, sidPos).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx,
		"INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd) VALUES($1,$2,'OPP-USDT-SWAP',50)", eid, sidPos); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(pool, cfg)
	if err := r.promote(ctx, 0, 0, 99, true); err != nil {
		t.Fatal(err)
	}
	var st, rr string
	if err := pool.QueryRow(ctx, `SELECT s.state,COALESCE(
		(SELECT st.reason FROM fin_strategy_transition st WHERE st.strategy_id=s.id
			ORDER BY st.id DESC LIMIT 1),'') FROM fin_strategy s WHERE s.id=$1`, sidFree).Scan(&st, &rr); err != nil {
		t.Fatal(err)
	}
	if st != "retired" || rr != "onset_path_superseded" {
		t.Fatalf("无仓非 FT probe 应 retired(onset_path_superseded): %s %q", st, rr)
	}
	if err := pool.QueryRow(ctx, "SELECT state FROM fin_strategy WHERE id=$1", sidPos).Scan(&st); err != nil || st != "probe" {
		t.Fatalf("有仓 probe 应不动: %s %v", st, err)
	}
}

// spec-12 一策略一仓（live 面）：onset 族 closed 仓在→不开仓+retired
// reason=trigger_kind 原词；无仓→照开。
func TestOnsetLiveOnePosition(t *testing.T) {
	ctx, r, fo := openerSetup(t)
	seedAllCellsGreen(t, ctx, r)
	var sid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('OLV-USDT-SWAP','dir_perp_mom','live',50,'long_perp','okx',now()-interval '2 hours')
		RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	var eid, pid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		VALUES($1,'OLV-USDT-SWAP',50,'closed') RETURNING id`, sid).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,state,closed_at)
		VALUES($1,$2,'OLV-USDT-SWAP',50,'closed',now()-interval '30 minutes') RETURNING id`, eid, sid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_guard_close(position_id,state,trigger_kind,closed_at)
		VALUES($1,'closed','dir_stop_loss',now()-interval '30 minutes')`, pid); err != nil {
		t.Fatal(err)
	}
	r.openLive(ctx)
	if len(fo.calls) != 0 {
		t.Fatalf("已平信号期不应重开: calls=%d", len(fo.calls))
	}
	var st, rr string
	if err := r.pool.QueryRow(ctx, `SELECT s.state,COALESCE(
		(SELECT st.reason FROM fin_strategy_transition st WHERE st.strategy_id=s.id
			ORDER BY st.id DESC LIMIT 1),'') FROM fin_strategy s WHERE s.id=$1`, sid).Scan(&st, &rr); err != nil {
		t.Fatal(err)
	}
	if st != "retired" || rr != "dir_stop_loss" {
		t.Fatalf("一仓律退役 reason 应=trigger_kind 原词: %s %q", st, rr)
	}
}

// spec-12 一策略一仓（fasttrack probe 面）+无仓照开对照。
func TestOnsetProbeOnePosition(t *testing.T) {
	ctx, r, fo := openerSetup(t)
	seedAllCellsGreen(t, ctx, r)
	var sid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,criteria,direction,venue,entered_at)
		VALUES('OPB-USDT-SWAP','dir_perp_mom','probe',50,'{"fasttrack":true}'::jsonb,'long_perp','okx',now())
		RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	var eid, pid int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		VALUES($1,'OPB-USDT-SWAP',50,'closed') RETURNING id`, sid).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := r.pool.QueryRow(ctx, `INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,state,closed_at)
		VALUES($1,$2,'OPB-USDT-SWAP',50,'closed',now()-interval '10 minutes') RETURNING id`, eid, sid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO fin_guard_close(position_id,state,trigger_kind,closed_at)
		VALUES($1,'closed','dir_take_profit',now()-interval '10 minutes')`, pid); err != nil {
		t.Fatal(err)
	}
	r.openProbe(ctx)
	if len(fo.calls) != 0 {
		t.Fatalf("已平信号期 probe 不应重开: calls=%d", len(fo.calls))
	}
	var st, rr string
	if err := r.pool.QueryRow(ctx, `SELECT s.state,COALESCE(
		(SELECT st.reason FROM fin_strategy_transition st WHERE st.strategy_id=s.id
			ORDER BY st.id DESC LIMIT 1),'') FROM fin_strategy s WHERE s.id=$1`, sid).Scan(&st, &rr); err != nil {
		t.Fatal(err)
	}
	if st != "retired" || rr != "dir_take_profit" {
		t.Fatalf("probe 一仓律 reason 应=trigger_kind: %s %q", st, rr)
	}
}

// gold_donchian paper 不跳 probe（onset 族∩非 fasttrack——spec-10 只收
// fasttrackTmplOK 集；O-71050 后 mt5_dir_mom 已入集改锚 gold_donchian：
// onsetEntryTmpl 成员但 family_manifest terminal=paper_only 真单径未建）
// ……其晋升判据照原径（confGate/entryCondition 同吃）。
// 本锚=onset∩fasttrack 集合差分防误扩。
func TestGoldDonchianPaperNotControlOnly(t *testing.T) {
	ctx, pool, cfg := setup(t)
	var sid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,criteria,direction,venue,entered_at)
		VALUES('OM5g','gold_donchian','paper',100,'{"min_hours":99,"min_net":99,"max_dd":0.001}'::jsonb,'long_perp','xmglobal',now()-interval '1 hours')
		RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(pool, cfg)
	before := int(r.rej.Snapshot()["lifecycle/paper_control_only"])
	if err := r.promote(ctx, 24, 0, 99, false); err != nil {
		t.Fatal(err)
	}
	// 判据未满留 paper 是旧径（不因 control_only 跳判）——计数不增。
	if got := int(r.rej.Snapshot()["lifecycle/paper_control_only"]) - before; got != 0 {
		t.Fatalf("gold_donchian 不吃 paper_control_only: delta=%d", got)
	}
	var st string
	if err := pool.QueryRow(ctx, "SELECT state FROM fin_strategy WHERE id=$1", sid).Scan(&st); err != nil || st != "paper" {
		t.Fatalf("判据未满应留 paper: %s %v", st, err)
	}
}
