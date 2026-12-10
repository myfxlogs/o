package hunger

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/config"
	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
)

// T-0376 锚③：饥饿态触发桩测——构造 zero-proposal 窗→响应序列跑通→
// 每步事件行落账；锚④运行半面：venue 推进止步于条件请求盒（凭据边界=
// 业主面，无任何凭据写径）。

func hungerFixture(t *testing.T) (*Sensor, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.Pool(t)
	ctx := context.Background()
	if err := pgstore.Migrate(ctx, pool, "fin"); err != nil {
		t.Fatal(err)
	}
	cfg := config.New(pool)
	if err := cfg.Load(ctx); err != nil {
		t.Fatal(err)
	}
	return New(pool, cfg), pool
}

func seedEval(t *testing.T, pool *pgxpool.Pool, template string) int64 {
	t.Helper()
	var evalID int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO fin_opp_eval(inst_id,template,direction,verdict,net_apr,legs,evidence)
		VALUES('okx:perp:BTC-USDT-SWAP',$1,'long_perp_short_spot','proposed',0.1,'[]','{}') RETURNING id`,
		template).Scan(&evalID); err != nil {
		t.Fatal(err)
	}
	return evalID
}

// seedProposal 鲜提案（age=行龄——构造窗口用）。
func seedProposal(t *testing.T, pool *pgxpool.Pool, evalID int64, age time.Duration) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO fin_proposal(eval_id,inst_id,direction,net_apr,created_at)
		VALUES($1,'okx:perp:BTC-USDT-SWAP','long_perp_short_spot',0.1,now()-make_interval(secs=>$2))`,
		evalID, age.Seconds()); err != nil {
		t.Fatal(err)
	}
}

func TestDetectTriggersOnZeroProposalAndPaperEmpty(t *testing.T) {
	s, _ := hungerFixture(t)
	rep, err := s.Detect(context.Background())
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if !rep.Triggered {
		t.Fatal("净库（零提案+零 paper）应触发饥饿")
	}
	if len(rep.Reasons) != 2 || rep.WindowDays != 3 {
		t.Fatalf("机读定义不符: %+v", rep)
	}
	joined := strings.Join(rep.Reasons, "|")
	if !strings.Contains(joined, "zero_proposal") || !strings.Contains(joined, "paper_empty") {
		t.Fatalf("触发形词缺: %v", rep.Reasons)
	}
}

func TestDetectQuietWithFreshProposalAndPaperPool(t *testing.T) {
	s, pool := hungerFixture(t)
	ctx := context.Background()
	seedProposal(t, pool, seedEval(t, pool, "funding"), time.Hour)
	if _, err := pool.Exec(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd)
		VALUES('okx:perp:BTC-USDT-SWAP','funding','paper',100)`); err != nil {
		t.Fatal(err)
	}
	rep, err := s.Detect(ctx)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if rep.Triggered {
		t.Fatalf("鲜提案+paper 池在不应触发: %+v", rep)
	}
}

// quietOldTwo 铺静面：鲜提案+paper 池让旧两判安静——只证 mono_family 单形。
func quietOldTwo(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	seedProposal(t, pool, seedEval(t, pool, "seed_prop"), time.Hour)
	if _, err := pool.Exec(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd)
		VALUES('okx:perp:BTC-USDT-SWAP','funding','paper',100)`); err != nil {
		t.Fatal(err)
	}
}

func TestDetectMonoFamilyTriggers(t *testing.T) {
	s, pool := hungerFixture(t)
	quietOldTwo(t, pool)
	for i := 0; i < monoMinEvals; i++ {
		seedEval(t, pool, "dir_perp_mom")
	}
	rep, err := s.Detect(context.Background())
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if !rep.Triggered || !strings.Contains(strings.Join(rep.Reasons, "|"), "mono_family:dir_perp_mom") {
		t.Fatalf("单模板满窗应触发 mono_family: %+v", rep)
	}
}

func TestDetectMonoFamilyFloorAndSplit(t *testing.T) {
	s, pool := hungerFixture(t)
	quietOldTwo(t, pool)                  // 内种 seed_prop 判词×1——地板下余量=monoMinEvals-2
	for i := 0; i < monoMinEvals-2; i++ { // 加自身种件合 monoMinEvals-1<地板
		seedEval(t, pool, "dir_perp_mom")
	}
	rep, err := s.Detect(context.Background())
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if rep.Triggered {
		t.Fatalf("样本地板下不应触发: %+v", rep)
	}
	// 补足过地板但劈开——dir 占比 <85% 不判
	for i := 0; i < 7; i++ {
		seedEval(t, pool, "carry")
	}
	rep, err = s.Detect(context.Background())
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if rep.Triggered {
		t.Fatalf("多模板分摊不应触发: %+v", rep)
	}
}

func TestRespondSequenceRunsAllStepsWithRows(t *testing.T) {
	s, pool := hungerFixture(t)
	ctx := context.Background()
	// 桩景：休眠族有 proposed 评估证据（复活径）；recommended venue（请求盒补位径）。
	seedEval(t, pool, "sleep_family")
	if _, err := pool.Exec(ctx, `INSERT INTO fin_opp_template(template,venue,enabled,state)
		VALUES('sleep_family','okx',false,'retired')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_venue_candidate(venue,kind,state,kyc_ok)
		VALUES('bybit','cex-perp','recommended',true)
		ON CONFLICT (venue) DO UPDATE SET state='recommended',kyc_ok=true`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value) VALUES('venue.expansion.paused','false')
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	rep := &Report{Triggered: true, WindowDays: 3, Reasons: []string{"zero_proposal:桩景"}}
	steps, err := s.Respond(ctx, rep)
	if err != nil {
		t.Fatalf("respond: %v", err)
	}
	if len(steps) != 4 {
		t.Fatalf("四步序列: %d", len(steps))
	}
	for i, want := range []string{"放行线检校", "休眠模板族再评估", "低产live重组候选", "venue候选推进"} {
		if steps[i].Step != want {
			t.Fatalf("步序 %d=%s 非 %s", i, steps[i].Step, want)
		}
	}
	// 复活径实迹：族翻位+参数调整行三列齐。
	var en bool
	var st string
	if err := pool.QueryRow(ctx,
		`SELECT enabled,state FROM fin_opp_template WHERE template='sleep_family'`,
	).Scan(&en, &st); err != nil || !en || st != "enabled" {
		t.Fatalf("休眠族未带证据直启: en=%v st=%s err=%v", en, st, err)
	}
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='参数调整' AND ticket='' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	for _, frag := range []string{"target=fin_opp_template", "旧=enabled=false/state=retired",
		"新=enabled=true/state=enabled", "证据=proposed_eval×1"} {
		if !strings.Contains(note, frag) {
			t.Fatalf("参数调整行缺列 %q: %s", frag, note)
		}
	}
	// venue 推进止步请求盒：credential 条件请求落位。
	var gapn int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM fin_condition_gap WHERE kind='credential' AND venue='bybit' AND state='pending'`,
	).Scan(&gapn); err != nil || gapn != 1 {
		t.Fatalf("凭据边界条件请求缺: n=%d err=%v", gapn, err)
	}
	// 每步事件行落账（四步齐）。
	var evn int
	if err := pool.QueryRow(ctx,
		`SELECT count(DISTINCT note) FROM ops_event WHERE event='饥饿响应' AND ticket=''`,
	).Scan(&evn); err != nil || evn < 4 {
		t.Fatalf("步事件行不齐: %d", evn)
	}
}

// O-100005 锚桩：治理豁免——owner_order/前提禁类/人审闸带窗内 proposed
// 证据也不复活（funding-hedge CN-004 实证形）；'none' 未收养候选照原
// 休眠语义复活；跳过行计数列名落本步 Note→ops_event 证据不静默。
func TestTemplateRevivalGovernanceGate(t *testing.T) {
	s, pool := hungerFixture(t)
	ctx := context.Background()
	rep := &Report{WindowDays: 3}
	seed := func(template, venue, state, kind, premise, reason string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO fin_opp_template
			(template,venue,enabled,state,ban_premise_kind,ban_premise,disabled_reason)
			VALUES($1,$2,false,$3,nullif($4,''),nullif($5,''),nullif($6,''))`,
			template, venue, state, kind, premise, reason); err != nil {
			t.Fatal(err)
		}
		seedEval(t, pool, template) // 窗内 proposed 证据——治理闸下也不得复活
	}
	seed("fh_owner", "okx", "retired", "owner_order", "",
		"CN-004 COS裁定2026-12-10：结构性负期望退役")
	seed("vc_ban", "okx", "disabled", "venue_capability",
		"okx DCD 产品面 venue 能力缺类", "能力债回禁用")
	seed("apr_ban", "okx", "disabled", "apr_regime", "", "apr 制度窗禁")
	seed("dir_tripped", "okx", "disabled", "none", "",
		"方向族亏损熔断——dirTrip latch（族级降级待业主复审）")
	seed("cand_none", "okx", "candidate", "none", "", "未收养候选——非钦定禁用")

	steps, err := s.Respond(ctx, rep) // 走全序列——豁免 Note 经 logStep 落 ops_event
	if err != nil {
		t.Fatalf("respond: %v", err)
	}
	if len(steps) != 4 {
		t.Fatalf("四步序列: %d", len(steps))
	}
	res := steps[1] // 休眠模板族再评估
	// 豁免四族逐名在案+计数=4。
	for _, name := range []string{"fh_owner@okx", "vc_ban@okx", "apr_ban@okx", "dir_tripped@okx"} {
		if !strings.Contains(res.Note, name) {
			t.Fatalf("豁免名单缺 %s: %s", name, res.Note)
		}
	}
	if !strings.Contains(res.Note, "治理豁免4不复活") {
		t.Fatalf("豁免计数不符: %s", res.Note)
	}
	// 豁免族原状保留（enabled=false/state 未动）。
	for _, c := range []struct{ tpl, st string }{
		{"fh_owner", "retired"}, {"vc_ban", "disabled"}, {"apr_ban", "disabled"}, {"dir_tripped", "disabled"},
	} {
		var en bool
		var st string
		if err := pool.QueryRow(ctx,
			`SELECT enabled,state FROM fin_opp_template WHERE template=$1`, c.tpl).Scan(&en, &st); err != nil {
			t.Fatal(err)
		}
		if en || st != c.st {
			t.Fatalf("治理豁免族被复活 %s: en=%v st=%s", c.tpl, en, st)
		}
	}
	// 'none' 未收养候选照原休眠语义带证据复活。
	var en bool
	var st string
	if err := pool.QueryRow(ctx,
		`SELECT enabled,state FROM fin_opp_template WHERE template='cand_none'`).Scan(&en, &st); err != nil {
		t.Fatal(err)
	}
	if !en || st != "enabled" {
		t.Fatalf("none 候选应照原语义复活: en=%v st=%s", en, st)
	}
	// 证据面：本步 Note（含豁免名单）落 ops_event 饥饿响应行。
	var note string
	if err := pool.QueryRow(ctx, `SELECT note FROM ops_event
		WHERE event='饥饿响应' AND note LIKE '%休眠模板族再评估%' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "治理豁免4不复活") || !strings.Contains(note, "fh_owner@okx") {
		t.Fatalf("ops_event 证据行缺豁免列名: %s", note)
	}
}

// O-70070 锚桩：扩面暂停全局闸下 venue 推进零新请托、抑制说明行在案，
// Note 不得把 recommended 误报成零候选；重跑说明行 24h 幂等。
func TestVenueAdvanceExpansionPausedSuppression(t *testing.T) {
	s, pool := hungerFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO app_config(key,value) VALUES('venue.expansion.paused','true')
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fin_venue_candidate(venue,kind,state,kyc_ok)
		VALUES('pausev70070','cex-perp','recommended',true)
		ON CONFLICT (venue) DO UPDATE SET state='recommended',kyc_ok=true`); err != nil {
		t.Fatal(err)
	}
	var step StepResult
	for i := 0; i < 2; i++ {
		var err error
		step, err = s.stepVenueAdvance(ctx, &Report{})
		if err != nil {
			t.Fatalf("venue推进拍%d: %v", i+1, err)
		}
	}
	var gaps int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM fin_condition_gap
		WHERE kind='credential' AND venue='pausev70070'`).Scan(&gaps); err != nil || gaps != 0 {
		t.Fatalf("扩面暂停应零请托: n=%d err=%v", gaps, err)
	}
	if !strings.Contains(step.Note, "抑制1个") || !strings.Contains(step.Note, "全抑制=零推进") {
		t.Fatalf("步note应如实载抑制非零候选: %s", step.Note)
	}
	var notes int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM ops_event
		WHERE event='条件抑制' AND note LIKE 'venue=pausev70070 %'`).Scan(&notes); err != nil || notes != 1 {
		t.Fatalf("抑制说明行应在案且24h幂等: n=%d err=%v", notes, err)
	}
}

func TestRespondQuietWindowNoFalseAction(t *testing.T) {
	s, pool := hungerFixture(t)
	ctx := context.Background()
	// 无休眠族无 recommended——序列跑通零动作（检校照常落行）。
	rep := &Report{Triggered: true, WindowDays: 3, Reasons: []string{"zero_proposal:桩景"}}
	steps, err := s.Respond(ctx, rep)
	if err != nil {
		t.Fatalf("respond: %v", err)
	}
	for _, st := range steps {
		if st.Acted {
			t.Fatalf("净库不应有动作: %+v", st)
		}
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event='参数调整'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("零证据不得落参数调整行: %d", n)
	}
}

func TestDetectFailsClosedOnBadWindowKey(t *testing.T) {
	s, pool := hungerFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx,
		`UPDATE app_config SET value='0' WHERE key='dm.hunger.zero_proposal_days'`); err != nil {
		t.Fatal(err)
	}
	if err := s.cfg.Load(ctx); err != nil { // 热读快照重载——写后取值为准
		t.Fatal(err)
	}
	if _, err := s.Detect(ctx); err == nil {
		t.Fatal("窗键非正应 fail-closed 拒（检测器不带默认阈滑行）")
	}
}
