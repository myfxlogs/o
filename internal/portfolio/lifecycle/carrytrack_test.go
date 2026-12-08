package lifecycle

import (
	"context"
	"strings"
	"testing"

	"o/internal/platform/execfam"
)

// O-70590 收租族证据分轨锚桩：
// ①族属单源册——execfam.EvidenceClass carry/predictive 两轨全覆盖；
// ②paper→probe 收租轨=结算样本数（墙钟/置信下界不适用）——LB 必败
//   序列照样晋（考题错配根修实证）+非收租族同序列仍拦（分轨选择性）；
// ③carryLiveGate 真仓实证——实收样本不足/净捕获不稳/费用越界三拦
//   +齐样本放行（禁线「执行成本实证必须真仓真单」）；
// ④probe→live 收租轨——墙钟 minH=999h/net=999 全豁免，真仓实证+演习
//   +进入条件+形态闸全过→live（方向轨闸原样不动由存量测试锚守）；
// ⑤openProbe 收租轨真仓消费面——旧行无 evidence_class 快照经模板册
//   回落判 carry 照样开真仓；并发帽占满让位。

// seedCarryPos 落真仓链：fin_execution→fin_position(strategy_ref)；
// 返回 position id（fin_cashflow.position_ref 归仓锚）。
func seedCarryPos(t *testing.T, ctx context.Context, r *Runner, sid int64, inst string) int64 {
	t.Helper()
	var eid int64
	if err := r.pool.QueryRow(ctx,
		`INSERT INTO fin_execution(strategy_ref,inst_id,notional_usd,state)
		 VALUES($1,$2,50,'open') RETURNING id`, sid, inst).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	var pid int64
	if err := r.pool.QueryRow(ctx,
		`INSERT INTO fin_position(execution_id,strategy_ref,inst_id,notional_usd,state)
		 VALUES($1,$2,$3,50,'open') RETURNING id`, eid, sid, inst).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return pid
}

// seedCarryCash 补 fin_cashflow 实账行（source_ref=位置 id 同构——
// 禁虚构归因面，归仓链 position_ref→strategy_ref 与 carryLiveGate 同径）。
func seedCarryCash(t *testing.T, ctx context.Context, r *Runner, pid int64, kind string, amts ...float64) {
	t.Helper()
	for _, a := range amts {
		if _, err := r.pool.Exec(ctx,
			`INSERT INTO fin_cashflow(kind,venue,ccy,amount,position_ref,source_ref,source_table,occurred_at)
			 VALUES($1,'okx','USDT',$2,$3,$3,'fin_position',now())`,
			kind, a, pid); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEvidenceClassRegistry(t *testing.T) {
	// 族属判据单源：spec 收租族=carry（funding-hedge/价差/DCD类+同构
	// 收租语义件）；方向族=predictive；grid_spot 自有证据面=""。
	want := map[string]string{
		"funding-hedge": "carry", "xvenue-carry": "carry",
		"quarter_basis_long": "carry", "perp_quarter_spread": "carry",
		"quarter-calendar-spread": "carry", "sprd-atomic-basis": "carry",
		"dcd_call": "carry", "dcd_put": "carry",
		"vol_sell_strangle": "carry", "vol_sell_single_call": "carry",
		"stake-carry": "carry", "stable-park-usdg": "carry",
		"staking-defi-parking": "carry",
		"dir_perp_mom":         "predictive", "perp-trend-daily": "predictive",
		"mt5_dir_mom": "predictive", "gold_donchian": "predictive",
		"xsec-perp-mom-basket": "predictive",
		"funding-extreme-fade": "predictive", "mark-last-disloc-fade": "predictive",
		"signal-bot-relay": "predictive",
		"grid_spot":        "",
	}
	for tmpl, cls := range want {
		if got := execfam.EvidenceClass(tmpl); got != cls {
			t.Fatalf("族属册漂移 %s: got=%q want=%q", tmpl, got, cls)
		}
		if !execfam.Has(tmpl) {
			t.Fatalf("族属册含非执行族模板 %s（双源漂移嫌疑）", tmpl)
		}
	}
	for _, tmpl := range execfam.All() {
		if _, ok := want[tmpl]; !ok {
			t.Fatalf("执行族 %s 未入族属册（新族须钦定轨别）", tmpl)
		}
	}
}

// 案②：paper→probe 收租轨——LB 必败序列（±0.5/-0.4 摆动 sd 巨→
// confGate LB≤0 必拦）+入场时长=0 仍晋 probe：样本数轨替墙钟+
// 置信闸，同策略 grid_spot（未定轨）同序列仍被 confGate 拦=分轨
// 选择性实证。
func TestCarryPaperPromoteBySamples(t *testing.T) {
	ctx, pool, cfg := setup(t)
	r := NewRunner(pool, cfg)
	amts := []float64{0.5, -0.4, 0.5, -0.4, 0.5, -0.4, 0.5, -0.4}
	var csid, gsid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('CT-USDT-SWAP','funding-hedge','paper',50,'short_perp_long_spot','okx',now()) RETURNING id`).Scan(&csid); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('GP-USDT','grid_spot','paper',50,'spot_grid','okx',now()) RETURNING id`).Scan(&gsid); err != nil {
		t.Fatal(err)
	}
	for _, a := range amts {
		for _, sid := range []int64{csid, gsid} {
			inst := "GP-USDT"
			if sid == csid {
				inst = "CT-USDT-SWAP"
			}
			if _, err := pool.Exec(ctx, `INSERT INTO fin_paper_fill(strategy_id,kind,inst_id,amount_usd,ts)
				VALUES($1,'funding',$2,$3,now())`, sid, inst, a); err != nil {
				t.Fatal(err)
			}
		}
	}
	// funding-hedge 入场判词=perp 腿 rate>0（md_funding 实况行）。
	if _, err := pool.Exec(ctx, `INSERT INTO md_funding(ts,inst_id,funding_rate,next_funding_rate)
		VALUES(now(),'CT-USDT-SWAP',0.0005,0.0004)`); err != nil {
		t.Fatal(err)
	}
	if err := r.promote(ctx, 0, 0.01, 5, false); err != nil {
		t.Fatal(err)
	}
	var st string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_strategy WHERE id=$1`, csid).Scan(&st); err != nil || st != "probe" {
		t.Fatalf("收租轨样本满应晋 probe（墙钟0h+LB败序列照晋）: state=%s err=%v", st, err)
	}
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_strategy WHERE id=$1`, gsid).Scan(&st); err != nil || st != "paper" {
		t.Fatalf("未定轨族同序列应仍拦（分轨不株连）: state=%s err=%v", st, err)
	}
}

// 案③：carryLiveGate 真仓实证三拦一放——样本不足/净捕获不稳/费用
// 越界全拦，实收齐样本放行；判词细节载因。
func TestCarryLiveGateEvidence(t *testing.T) {
	ctx, pool, cfg := setup(t)
	r := NewRunner(pool, cfg)
	var sid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('CT2-USDT-SWAP','funding-hedge','probe',50,'short_perp_long_spot','okx',now()) RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	pid := seedCarryPos(t, ctx, r, sid, "CT2-USDT-SWAP")
	// ①3 笔实收<4=样本不足拦。
	seedCarryCash(t, ctx, r, pid, "funding_settle", 0.01, 0.01, 0.01)
	if ok, why := r.carryLiveGate(ctx, sid, 50); ok || !strings.Contains(why, "样本不足") {
		t.Fatalf("3笔实收应拦样本不足: ok=%v why=%s", ok, why)
	}
	// ②补第4笔全正=放行（Σ>0+正占比1.0+费率0≤界）。
	seedCarryCash(t, ctx, r, pid, "funding_settle", 0.01)
	if ok, why := r.carryLiveGate(ctx, sid, 50); !ok {
		t.Fatalf("4笔正实收应放行: %s", why)
	}
	// ③净捕获不稳：另策略 4 笔 3 负 1 正=正占比0.25<0.5 拦。
	var sid2 int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('CT3-USDT-SWAP','funding-hedge','probe',50,'short_perp_long_spot','okx',now()) RETURNING id`).Scan(&sid2); err != nil {
		t.Fatal(err)
	}
	pid2 := seedCarryPos(t, ctx, r, sid2, "CT3-USDT-SWAP")
	seedCarryCash(t, ctx, r, pid2, "funding_settle", -0.02, -0.02, -0.02, 0.01)
	if ok, why := r.carryLiveGate(ctx, sid2, 50); ok || !strings.Contains(why, "净捕获不稳") {
		t.Fatalf("负占比实收应拦净捕获不稳: ok=%v why=%s", ok, why)
	}
	// ④费用越界：sid 实收仍正但 fee=|−1.5|/50=0.03>0.02 拦。
	seedCarryCash(t, ctx, r, pid, "fee", -1.5)
	if ok, why := r.carryLiveGate(ctx, sid, 50); ok || !strings.Contains(why, "执行成本越界") {
		t.Fatalf("费用越界应拦: ok=%v why=%s", ok, why)
	}
}

// 案④：probe→live 收租轨全链——minH=999h/minNet=999 判据全豁免，
// 真仓实证(4实收)+演习凭据+funding 入场判词+形态闸过→live；
// 零 paper fill（confGate 样本不足旧径必拦）照样晋=考题错配根修终证。
func TestCarryProbeToLive(t *testing.T) {
	ctx, pool, cfg := setup(t)
	r := NewRunner(pool, cfg)
	var sid int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('CT4-USDT-SWAP','funding-hedge','probe',50,'short_perp_long_spot','okx',now()) RETURNING id`).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	pid := seedCarryPos(t, ctx, r, sid, "CT4-USDT-SWAP")
	seedCarryCash(t, ctx, r, pid, "funding_settle", 0.02, 0.02, 0.02, 0.02)
	if _, err := pool.Exec(ctx, `INSERT INTO md_funding(ts,inst_id,funding_rate,next_funding_rate)
		VALUES(now(),'CT4-USDT-SWAP',0.0005,0.0004)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_exec_drill(strategy_ref,inst_id,verdict,rules_version,detail)
		VALUES($1,'CT4-USDT-SWAP','pass','simvenue/1','O-70590 测试凭据')`, sid); err != nil {
		t.Fatal(err)
	}
	if err := r.promote(ctx, 999, 999, 999, true); err != nil {
		t.Fatal(err)
	}
	var st string
	if err := pool.QueryRow(ctx, `SELECT state FROM fin_strategy WHERE id=$1`, sid).Scan(&st); err != nil || st != "live" {
		t.Fatalf("收租轨真仓实证应晋 live（999h/999net 豁免+零paper fill照晋）: state=%s err=%v", st, err)
	}
	var reason string
	if err := pool.QueryRow(ctx, `SELECT reason FROM fin_strategy_transition
		WHERE strategy_id=$1 AND to_state='live' ORDER BY id DESC LIMIT 1`, sid).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reason, "收租轨") {
		t.Fatalf("迁移留痕应携分轨判词: %q", reason)
	}
}

// 案⑤：openProbe 收租轨真仓消费面——probe funding-hedge（旧行无
// evidence_class 快照=模板册回落）无未平仓→过执行侧闸开真仓；
// 并发帽占满让位。
func TestOpenProbeCarryRealOpen(t *testing.T) {
	ctx, pool, cfg := setup(t)
	fo := &fakeOpener{}
	r := NewRunner(pool, cfg).AttachOpener(fo)
	seedFlip(t, ctx, r)
	// funding 健康段（lifetimeOK 判据——seedFunding 同构率）。
	if _, err := pool.Exec(ctx, `INSERT INTO md_funding(ts,inst_id,funding_rate,next_funding_rate)
		SELECT now()-interval '8 hours'*g,'CP-USDT-SWAP',0.0006,0.0004
		FROM generate_series(0,9) g`); err != nil {
		t.Fatal(err)
	}
	// 旧行形：criteria 无 evidence_class（mint 先于本票）——模板册回落判 carry。
	// 序钉死：策略先落再 seedAllCellsGreen——Enumerate 占用格才产非免演
	// cell_key 集（空册时 funding-hedge=词表零占 Exempt 格被跳种=hold）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('CP-USDT-SWAP','funding-hedge','probe',50,'short_perp_long_spot','okx',now())`); err != nil {
		t.Fatal(err)
	}
	seedAllCellsGreen(t, ctx, r)
	r.openProbe(ctx)
	if len(fo.calls) != 1 || fo.calls[0].Template != "funding-hedge" || fo.calls[0].InstID != "CP-USDT-SWAP" {
		t.Fatalf("收租轨 probe 应过缝开真仓: %+v", fo.calls)
	}
	// 并发帽：3 个已持仓 carry probe（本仓后共 4=帽满）+1 无持仓候选
	// →候选让位。
	for _, inst := range []string{"CP2-USDT-SWAP", "CP3-USDT-SWAP", "CP4-USDT-SWAP"} {
		var sid int64
		if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
			VALUES($1,'funding-hedge','probe',50,'short_perp_long_spot','okx',now()) RETURNING id`, inst).Scan(&sid); err != nil {
			t.Fatal(err)
		}
		seedCarryPos(t, ctx, r, sid, inst)
	}
	// CP5 补 funding 实况——entryCondition/lifetimeOK 前置闸须过才到
	// 并发帽判位（缺 funding=延评不入帽测面，须喂实才验到帽）。
	if _, err := pool.Exec(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('CP5-USDT-SWAP','funding-hedge','probe',50,'short_perp_long_spot','okx',now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO md_funding(ts,inst_id,funding_rate,next_funding_rate)
		SELECT now()-interval '8 hours'*g,'CP5-USDT-SWAP',0.0006,0.0004
		FROM generate_series(0,9) g`); err != nil {
		t.Fatal(err)
	}
	var sid6 int64
	if err := pool.QueryRow(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction,venue,entered_at)
		VALUES('CP6-USDT-SWAP','funding-hedge','probe',50,'short_perp_long_spot','okx',now()) RETURNING id`).Scan(&sid6); err != nil {
		t.Fatal(err)
	}
	seedCarryPos(t, ctx, r, sid6, "CP6-USDT-SWAP")
	fo.calls = nil
	r.openProbe(ctx)
	// 帽满后在册候选=CP-USDT-SWAP（fakeOpener 不落仓仍候选）+CP5——
	// 两者前置闸全过唯余帽拦，fo.calls 应全空（帽外候选不存在）。
	if len(fo.calls) != 0 {
		t.Fatalf("并发帽满收租候选不应再开仓: %+v", fo.calls)
	}
}
