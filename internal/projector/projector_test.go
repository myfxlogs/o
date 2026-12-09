// projector_test.go —— T-0168 桩锚（O_TEST_PG_DSN 5434 独立实例）：
// 活跃集外零投影/内投影、signal 谓词、双向回写+state 列组禁投影覆盖、
// 杀连全表对账自愈、macro 全列覆写 diff、跨库切序守卫、镜像陈→sizing fail-closed。
// 双链并集前置：md 池=Migrate(md)、sg 池=Migrate(fin)（独立 schema=独立库语义）。
package projector

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
	"o/internal/store/pgstore"
	"o/internal/trading/execution"
)

func runner(t *testing.T) (*Runner, *pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	md := testutil.Pool(t)
	sg := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, md, "md"); err != nil {
		t.Fatalf("migrate md: %v", err)
	}
	if err := pgstore.Migrate(ctx, sg, "fin"); err != nil {
		t.Fatal(err)
	}
	if err := pgstore.Migrate(ctx, sg, "md"); err != nil { // T-0214：SG 单侧库双链（earn 写 md_earn_rate 实证）——反向桥正本面须含 md 域
		t.Fatalf("migrate md: %v", err)
	}
	r, err := New(md, sg, nil, "serve")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	r.tsMinPass = nil // 桩零化过拍闸——连拍召唤语义同现态（节拍=现测锚非产闸）
	return r, md, sg
}

func runnerDual(t *testing.T) (*Runner, *pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	md := testutil.Pool(t)
	sg := testutil.Pool(t)
	if err := pgstore.Migrate(ctx, md, "md"); err != nil {
		t.Fatalf("migrate md: %v", err)
	}
	if err := pgstore.Migrate(ctx, sg, "fin"); err != nil {
		t.Fatalf("migrate fin: %v", err)
	}
	if err := pgstore.Migrate(ctx, sg, "md"); err != nil { // T-0214：SG 单侧库双链
		t.Fatalf("migrate md: %v", err)
	}
	r, err := New(md, sg, nil, "dualwrite")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	r.tsMinPass = nil // 同 runner——桩零化过拍闸
	return r, md, sg
}

// seedActive SG 侧造活跃集（live 策略 BTC；ETH 无任何证据行=集外）。
func seedActive(t *testing.T, sg *pgxpool.Pool) {
	t.Helper()
	_, err := sg.Exec(context.Background(), `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd)
		VALUES ('BTC-USDT-SWAP','funding-hedge','live',1000)`)
	if err != nil {
		t.Fatal(err)
	}
}

func seedMdFacts(t *testing.T, md *pgxpool.Pool) {
	t.Helper()
	_, err := md.Exec(context.Background(), `INSERT INTO md_ticks(ts,venue,inst_id,last,recv_ts) VALUES
		(now(),'okx','BTC-USDT-SWAP',50000,now()),
		(now(),'okx','ETH-USDT-SWAP',3000,now())`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = md.Exec(context.Background(), `INSERT INTO md_mark_index(ts,venue,inst_id,channel,px,recv_ts) VALUES
		(now(),'okx','BTC-USDT-SWAP','mark-price',50001,now()),
		(now(),'okx','ETH-USDT-SWAP','mark-price',3001,now())`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = md.Exec(context.Background(), `INSERT INTO md_signal(kind,key,val,ts) VALUES
		('carry_diff','X-PAIR',0.004,now()),
		('xvenue_spread','Y-PAIR',0.002,now()),
		('funding_view','BTC-USDT-SWAP',0.0001,now()),
		('funding_view','ETH-USDT-SWAP',0.0002,now()),
		('basis_ann','BTC-USDT-270626',0.03,now())`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = md.Exec(context.Background(), `INSERT INTO md_dcd_product(ts,venue,surface,uly,product_id,direction,annualized_yield,expiry,raw)
		VALUES (now(),'okx','dcd','ETH-USD','DCD-1','C',0.11,now()+interval '30 days','{}'),
		       (now(),'okx','dcd','BTC-USD','DCD-BTC-1','C',0.12,now()+interval '30 days','{}'),
		       (now(),'okx','dcd','BTC-USD','DCD-P-USDT','P',0.13,now()+interval '30 days','{"notionalCcy":"USDT"}'),
		       (now(),'okx','dcd','BTC-USD','DCD-P-BTC','P',0.14,now()+interval '30 days','{"notionalCcy":"BTC"}'),
		       (now(),'okx','dcd','BTC-USD','DCD-P-NORAW','P',0.15,now()+interval '30 days','{}')`)
	if err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, q string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestActiveSetPredicate 活跃集外零投影/集内投影（ticks/mark_index/signal 三谓词形）。
func TestActiveSetPredicate(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	seedActive(t, sg)
	seedMdFacts(t, md)
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_ticks WHERE inst_id='BTC-USDT-SWAP'"); n != 1 {
		t.Fatalf("集内 BTC tick 应投影 1 行: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_ticks WHERE inst_id='ETH-USDT-SWAP'"); n != 0 {
		t.Fatalf("集外 ETH tick 零投影: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_mark_index WHERE inst_id='BTC-USDT-SWAP'"); n != 1 {
		t.Fatalf("集内 mark 行应投影: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_mark_index WHERE inst_id='ETH-USDT-SWAP'"); n != 0 {
		t.Fatalf("集外 mark 零投影: %d", n)
	}
	// signal T-0272 全量镜像（撤 ts 水印+kind 谓词）：五行全落——集外键与
	// 谓词面外 kind（funding_view@ETH/basis_ann）同样镜像。
	if n := count(t, sg, "SELECT count(*) FROM md_signal"); n != 5 {
		t.Fatalf("signal 全量镜像应 5 行（全 kind 全键）: %d", n)
	}
	// dcd 谓词（O-60920 双臂+O-70570 P 向臂）：BTC-USD C 消费臂无策略
	// 亦投（btcdisp 全集消费面）；P 向 tier2 消费臂=notionalCcy=USDT
	// 单投（异锁币/缺键不投——消费域同 tier_pick lockCcy 判据）；
	// ETH-USD 策略臂无 dcd_call 活策略→零投影；补活策略→投影。
	if n := count(t, sg, "SELECT count(*) FROM md_dcd_product WHERE product_id='DCD-BTC-1'"); n != 1 {
		t.Fatalf("BTC-USD C 消费臂应无策略投影: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_dcd_product WHERE product_id='DCD-P-USDT'"); n != 1 {
		t.Fatalf("P 向 USDT 锁仓消费臂应无策略投影: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_dcd_product WHERE product_id IN ('DCD-P-BTC','DCD-P-NORAW')"); n != 0 {
		t.Fatalf("P 向非 USDT 锁仓/缺键应零投影（消费域外）: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_dcd_product WHERE product_id='DCD-1'"); n != 0 {
		t.Fatal("无 dcd_call 活策略应零投影（ETH-USD 非消费臂）")
	}
	if _, err := sg.Exec(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd)
		VALUES ('DCD-1','dcd_call','paper',500)`); err != nil {
		t.Fatal(err)
	}
	// full 重对账：策略集变更后旧行 ts<水印，增量径不可见——boot/杀连
	// 自愈径（resetWm）才是集变更收敛面。
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatalf("reconcile2: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_dcd_product WHERE product_id='DCD-1'"); n != 1 {
		t.Fatalf("dcd_call 活策略 product 行应投影: %d", n)
	}
}

// seedProposal md 正本侧造评估+提案（funding-hedge 判例形）。
func seedProposal(t *testing.T, md *pgxpool.Pool, id, evalID int64, inst string) {
	t.Helper()
	_, err := md.Exec(context.Background(), `INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES ($1,now(),$2,'funding-hedge','short_perp_long_spot',0.08,'proposed','[]','{}')`, evalID, inst)
	if err != nil {
		t.Fatal(err)
	}
	_, err = md.Exec(context.Background(), `INSERT INTO fin_proposal(id,eval_id,inst_id,direction,net_apr,created_at)
		VALUES ($1,$2,$3,'short_perp_long_spot',0.08,now())`, id, evalID, inst)
	if err != nil {
		t.Fatal(err)
	}
}

// TestProposalBidirectional 正向投影→SG 回写三列→md 收敛；前向 SQL 不触 state 列组。
func TestProposalBidirectional(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	seedProposal(t, md, 1, 100, "SOL-USDT-SWAP")
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_proposal WHERE id=1 AND inst_id='SOL-USDT-SWAP'"); n != 1 {
		t.Fatalf("提案应投影: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_opp_eval WHERE id=100"); n != 1 {
		t.Fatalf("引用 eval 应随件投影: %d", n)
	}
	// SG lifecycle 改态（armed——ev_proposal_sg 触发器在位由迁移保证；此处直调回写径）。
	if _, err := sg.Exec(ctx, "UPDATE fin_proposal SET state='fin_armed' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if err := r.repairProposalStates(ctx); err != nil {
		t.Fatalf("回写: %v", err)
	}
	var state string
	if err := md.QueryRow(ctx, "SELECT state FROM fin_proposal WHERE id=1").Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "fin_armed" {
		t.Fatalf("SG 改态应回写 md: %s", state)
	}
	// state 列组归属断言：全量对账重跑（补投影径）后——SG armed 不被任何
	// 正向径覆盖、md armed 不被前向径改写（前向 SQL 无 state 列组——构造性）。
	// 注：同 id 前向重投影在产线不存在（提案 insert-only+SG dedupe 闸），
	// 补投影仅对 SG 缺行 id 生效。
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatal(err)
	}
	var sgState, mdState string
	if err := sg.QueryRow(ctx, "SELECT state FROM fin_proposal WHERE id=1").Scan(&sgState); err != nil {
		t.Fatal(err)
	}
	if err := md.QueryRow(ctx, "SELECT state FROM fin_proposal WHERE id=1").Scan(&mdState); err != nil {
		t.Fatal(err)
	}
	if sgState != "fin_armed" || mdState != "fin_armed" {
		t.Fatalf("对账重跑后 state 列组应各自持正本: sg=%s md=%s", sgState, mdState)
	}
	// 退役三列回写（retire_reason/retired_at——D-0030 state 列组全组）。
	if _, err := sg.Exec(ctx, `UPDATE fin_proposal SET state='fin_retired',
		retire_reason='armed_ttl_expired', retired_at=now() WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if err := r.repairProposalStates(ctx); err != nil {
		t.Fatal(err)
	}
	var reason *string
	var at *time.Time
	if err := md.QueryRow(ctx, "SELECT state,retire_reason,retired_at FROM fin_proposal WHERE id=1").
		Scan(&state, &reason, &at); err != nil {
		t.Fatal(err)
	}
	if state != "fin_retired" || reason == nil || *reason != "armed_ttl_expired" || at == nil {
		t.Fatalf("退役三列回写未达: %s %v %v", state, reason, at)
	}
}

// TestEvalNaturalKeyCrossWriter T-0211 验收锚①+②：跨写者同键异 id（宿主
// 迁移/重灌重演）——对账不崩、SG 行按 ts 新鲜赢、提案 eval_id 译 SG 发号。
func TestEvalNaturalKeyCrossWriter(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runnerDual(t)
	// SG 存 dev 时代行：同键旧 id=100、旧判词。
	if _, err := sg.Exec(ctx, `INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES (100,now()-interval '1 hour','SOL-USDT-SWAP','funding-hedge','short_perp_long_spot',0.05,'rejected','[]','{}')`); err != nil {
		t.Fatal(err)
	}
	// md 新宿主同键发新 id=200+提案引用（迁期实案形）。
	seedProposal(t, md, 1, 200, "SOL-USDT-SWAP")
	if err := r.projectEvals(ctx); err != nil {
		t.Fatalf("同键异 id eval 投影应过（旧形此处撞 fin_opp_eval_key 崩）: %v", err)
	}
	var id int64
	var verdict string
	if err := sg.QueryRow(ctx, `SELECT id,verdict FROM fin_opp_eval
		WHERE inst_id='SOL-USDT-SWAP'`).Scan(&id, &verdict); err != nil {
		t.Fatal(err)
	}
	if id != 100 || verdict != "proposed" {
		t.Fatalf("SG 行应持自有 id=100 按 ts 新鲜赢（verdict 翻 proposed）: id=%d verdict=%s", id, verdict)
	}
	// 提案投影：eval_id 译 SG 发号 100（不可落 md 发号 200——FK 指 SG 行）。
	if err := r.projectNewProposals(ctx); err != nil {
		t.Fatalf("提案投影: %v", err)
	}
	var evalID int64
	if err := sg.QueryRow(ctx, "SELECT eval_id FROM fin_proposal WHERE id=1").Scan(&evalID); err != nil {
		t.Fatal(err)
	}
	if evalID != 100 {
		t.Fatalf("提案 eval_id 应译 SG 发号=100（md 发号 200 不落）: %d", evalID)
	}
	// 幂等重演：重复投影/对账不炸不漂（重启回环语义锚）。
	if err := r.projectEvals(ctx); err != nil {
		t.Fatalf("重演应幂等: %v", err)
	}
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatalf("全量对账重演应过: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_opp_eval WHERE inst_id='SOL-USDT-SWAP'"); n != 1 {
		t.Fatalf("同键恒一行: %d", n)
	}
}

// TestEvalPKCollisionSeqRewind T-0211 验收锚③：md 发号撞 SG 异键行 id
// （重灌序列回掷场景）——pick CTE 另发号落行，PK 不炸、异键行不被覆写。
func TestEvalPKCollisionSeqRewind(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runnerDual(t)
	if _, err := sg.Exec(ctx, `INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES (300,now(),'AAA-USDT-SWAP','funding-hedge','short_perp_long_spot',0.05,'rejected','[]','{}')`); err != nil {
		t.Fatal(err)
	}
	// md 重灌后发号回掷：id=300 被 SG AAA 行占用，但本行键=BBB。
	seedProposal(t, md, 1, 300, "BBB-USDT-SWAP")
	if err := r.projectNewProposals(ctx); err != nil {
		t.Fatalf("异键撞号应另发号落行（旧形 PK 违例崩）: %v", err)
	}
	var verdict string
	if err := sg.QueryRow(ctx, `SELECT verdict FROM fin_opp_eval WHERE id=300`).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != "rejected" {
		t.Fatalf("SG id=300 的 AAA 行不得被覆写: %s", verdict)
	}
	var newID int64
	if err := sg.QueryRow(ctx, `SELECT id FROM fin_opp_eval WHERE inst_id='BBB-USDT-SWAP'`).Scan(&newID); err != nil {
		t.Fatal(err)
	}
	if newID == 300 {
		t.Fatalf("撞号行应另发号（≠300）: %d", newID)
	}
	var evalID int64
	if err := sg.QueryRow(ctx, "SELECT eval_id FROM fin_proposal WHERE id=1").Scan(&evalID); err != nil {
		t.Fatal(err)
	}
	if evalID != newID {
		t.Fatalf("提案 eval_id 应指另发号行 %d: %d", newID, evalID)
	}
}

// TestEvalStrategyKeyProjection O-36961：serve 谓词第二臂——在册策略
// （state<>'retired'）自然键命中的 eval 行无提案引用亦须投影（dirEntryGate
// 毕业闸读面）；孤儿键/退役策略键仍不投影（谓词收窄不外扩）。
func TestEvalStrategyKeyProjection(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t) // serve 模式=qEvalFresh 谓词面
	// md 正本侧三行：在册策略键 / 孤儿键 / 退役策略键。
	for _, e := range []struct {
		id                       int64
		inst, tmpl, dir, verdict string
	}{
		{500, "STRAT-USDT-SWAP", "dir_perp_mom", "long_perp", "proposed"},
		{501, "ORPHAN-USDT-SWAP", "dir_perp_mom", "long_perp", "proposed"},
		{502, "DEAD-USDT-SWAP", "dir_perp_mom", "short_perp", "proposed"},
	} {
		if _, err := md.Exec(ctx, `INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,net_apr,verdict,legs,evidence)
			VALUES ($1,now(),$2,$3,$4,0.08,$5,'[]','{}')`, e.id, e.inst, e.tmpl, e.dir, e.verdict); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []struct {
		inst, tmpl, dir, state string
	}{
		{"STRAT-USDT-SWAP", "dir_perp_mom", "long_perp", "paper"},
		{"DEAD-USDT-SWAP", "dir_perp_mom", "short_perp", "retired"},
	} {
		if _, err := md.Exec(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd,direction)
			VALUES ($1,$2,$3,100,$4)`, s.inst, s.tmpl, s.state, s.dir); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.projectEvals(ctx); err != nil {
		t.Fatalf("projectEvals: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_opp_eval WHERE inst_id='STRAT-USDT-SWAP'"); n != 1 {
		t.Fatalf("在册策略键 eval 应投影: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_opp_eval WHERE inst_id='ORPHAN-USDT-SWAP'"); n != 0 {
		t.Fatalf("孤儿键 eval 不应投影: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_opp_eval WHERE inst_id='DEAD-USDT-SWAP'"); n != 0 {
		t.Fatalf("退役策略键 eval 不应投影: %d", n)
	}
	// 续评新版（新 id 无提案引用）同键命中→SG 行按 ts 新鲜赢覆写。
	if _, err := md.Exec(ctx, `INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES (503,now()+interval '1 minute','STRAT-USDT-SWAP','dir_perp_mom','long_perp',0.09,'rejected','[]','{}')`); err != nil {
		t.Fatal(err)
	}
	if err := r.projectEvals(ctx); err != nil {
		t.Fatalf("projectEvals2: %v", err)
	}
	var verdict string
	if err := sg.QueryRow(ctx, `SELECT verdict FROM fin_opp_eval WHERE inst_id='STRAT-USDT-SWAP'`).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != "rejected" {
		t.Fatalf("续评新版应覆写 SG 行（verdict=rejected）: %s", verdict)
	}
}

// TestEvalTsNewerWins T-0211 验收锚④：同键异 id 陈帧不覆鲜行
// （WHERE EXCLUDED.ts>ts 单调语义在自然键下不动）。
func TestEvalTsNewerWins(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runnerDual(t)
	if _, err := sg.Exec(ctx, `INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES (100,now(),'SOL-USDT-SWAP','funding-hedge','short_perp_long_spot',0.08,'proposed','[]','{}')`); err != nil {
		t.Fatal(err)
	}
	// md 同键异 id 但 ts 更陈（乱序帧/旧宿主残帧形）。
	if _, err := md.Exec(ctx, `INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES (200,now()-interval '2 hours','SOL-USDT-SWAP','funding-hedge','short_perp_long_spot',0.05,'rejected','[]','{}')`); err != nil {
		t.Fatal(err)
	}
	if err := r.projectEvals(ctx); err != nil {
		t.Fatal(err)
	}
	var verdict string
	if err := sg.QueryRow(ctx, `SELECT verdict FROM fin_opp_eval WHERE id=100`).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != "proposed" {
		t.Fatalf("陈帧不得覆鲜行（verdict 应仍 proposed）: %s", verdict)
	}
}

// TestReconcileSelfHeal 杀连自愈：镜像行丢失+断窗新提案→全表对账集齐（验收锚）。
func TestReconcileSelfHeal(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	seedActive(t, sg)
	seedMdFacts(t, md)
	seedProposal(t, md, 1, 100, "AVAX-USDT-SWAP")
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	// 「杀连丢镜像」：proposal/eval/tick 行清掉+断窗内 md 新提案（异 inst 避 dedupe）。
	for _, q := range []string{
		"DELETE FROM fin_proposal", "DELETE FROM fin_opp_eval",
		"DELETE FROM md_ticks WHERE inst_id='BTC-USDT-SWAP'",
	} {
		if _, err := sg.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	seedProposal(t, md, 2, 101, "DOT-USDT-SWAP")
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatalf("reconcile2: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_proposal WHERE id IN (1,2)"); n != 2 {
		t.Fatalf("杀连丢行+断窗新提案应全数补齐: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_opp_eval WHERE id IN (100,101)"); n != 2 {
		t.Fatalf("引用 eval 应补齐: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_ticks WHERE inst_id='BTC-USDT-SWAP'"); n != 1 {
		t.Fatalf("ts 面重刷应回填: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_ticks WHERE inst_id='ETH-USDT-SWAP'"); n != 0 {
		t.Fatal("自愈不得越活跃集谓词")
	}
}

// TestMacroOverwriteDiff macro 无 ts 全列覆写 diff（变行才写）。
func TestMacroOverwriteDiff(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	if _, err := md.Exec(ctx, `INSERT INTO md_macro_event(event_date,kind,title) VALUES
		('2027-06-01','fomc','FOMC 特别会')`); err != nil {
		t.Fatal(err)
	}
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatal(err)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_macro_event WHERE event_date='2027-06-01'"); n != 1 {
		t.Fatalf("macro 应投影: %d", n)
	}
	if _, err := md.Exec(ctx, `UPDATE md_macro_event SET title='FOMC 利率决议（改期）' WHERE event_date='2027-06-01'`); err != nil {
		t.Fatal(err)
	}
	if err := r.Reconcile(ctx, false); err != nil {
		t.Fatal(err)
	}
	var title string
	if err := sg.QueryRow(ctx, "SELECT title FROM md_macro_event WHERE event_date='2027-06-01'").Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "FOMC 利率决议（改期）" {
		t.Fatalf("macro 变行应覆写: %s", title)
	}
}

// TestMacroTSDiff O-99585 精确时刻层桥面：全表 diff 投影+event_ts
// 变更覆写+received_ts 不参判（源恒刷非内容面）。
func TestMacroTSDiff(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	ets := time.Date(2026, 12, 9, 19, 0, 0, 0, time.UTC)
	if _, err := md.Exec(ctx, `INSERT INTO md_macro_event_ts
		(event_key,kind,title,ccy,impact,src_date,src_time,src_tz,event_ts,source)
		VALUES('ffcal|t1','fomc','FOMC 利率决议','USD','High','12-09-2026','7:00pm','UTC',$1,'ffcal'),
		      ('day|2099-01-01','cpi','CPI 月度发布','','','2099-01-01','','',NULL,'seed')`, ets); err != nil {
		t.Fatal(err)
	}
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatal(err)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_macro_event_ts WHERE event_key IN ('ffcal|t1','day|2099-01-01')"); n != 2 {
		t.Fatalf("macro_ts 应投影 2 行: %d", n)
	}
	var sgts time.Time
	if err := sg.QueryRow(ctx, `SELECT event_ts FROM md_macro_event_ts WHERE event_key='ffcal|t1'`).Scan(&sgts); err != nil {
		t.Fatal(err)
	}
	if !sgts.Equal(ets) {
		t.Fatalf("event_ts 应等值搬运: %v", sgts)
	}
	// event_ts 变更=内容面→覆写
	if _, err := md.Exec(ctx, `UPDATE md_macro_event_ts SET event_ts=$1 WHERE event_key='ffcal|t1'`,
		ets.Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := r.Reconcile(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := sg.QueryRow(ctx, `SELECT event_ts FROM md_macro_event_ts WHERE event_key='ffcal|t1'`).Scan(&sgts); err != nil {
		t.Fatal(err)
	}
	if !sgts.Equal(ets.Add(30 * time.Minute)) {
		t.Fatalf("event_ts 变更应覆写: %v", sgts)
	}
	// received_ts 源恒刷不参判——SG 侧旧值不阻覆写已在上证；再证幂等零写
	if err := r.Reconcile(ctx, false); err != nil {
		t.Fatal(err)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_macro_event_ts WHERE event_key IN ('ffcal|t1','day|2099-01-01')"); n != 2 {
		t.Fatalf("幂等重对账行数应稳: %d", n)
	}
}

// TestGuardSequenceCollision 跨库 id 键空间切序守卫（T-0169 setval 前置——
// md 新序列撞 SG legacy id=镜像覆写 legacy 行实害）。
func TestGuardSequenceCollision(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	_ = sg

	seedProposal(t, md, 1, 100, "LINK-USDT-SWAP")
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatal(err)
	}
	// md 序列 last_value=1（显式 id 插入不推进序）≤ sg max=1 →
	// T-0195 撞平自抬：md 正本域两序列钦定自抬径（重启掷骰崩环根修）。
	if err := r.guards(ctx); err != nil {
		t.Fatalf("撞平自抬后应过: %v", err)
	}
	var raised int64
	if err := md.QueryRow(ctx, "SELECT last_value FROM fin_proposal_id_seq").Scan(&raised); err != nil {
		t.Fatal(err)
	}
	if raised < 2 { // sg max=1→setval≥1001（自抬安全余量锚）
		t.Fatalf("自抬应 ≥sgMax+余量: %d", raised)
	}
	// setval 抬过 legacy max → 守卫过（T-0169 切换径同形）。
	if _, err := md.Exec(ctx, "SELECT setval('fin_proposal_id_seq', 1000000, false)"); err != nil {
		t.Fatal(err)
	}
	if _, err := md.Exec(ctx, "SELECT setval('fin_opp_eval_id_seq', 1000000, false)"); err != nil {
		t.Fatal(err)
	}
	if err := r.guards(ctx); err != nil {
		t.Fatalf("setval 后守卫应过: %v", err)
	}
}

// TestMirrorStaleSizingFailClosed 镜像陈→sizing 陈闸拒（T-0128 闸复用——
// projector 停=ts 停进=60s 阈即拒开仓，D-0030 §七失效语义实证）。
func TestMirrorStaleSizingFailClosed(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	seedActive(t, sg)
	if err := r.refreshSets(ctx); err != nil {
		t.Fatal(err)
	}
	seedMdFacts(t, md)
	if err := r.projectTsTable(ctx, "ev_ticks"); err != nil {
		t.Fatal(err)
	}
	if _, err := execution.LatestPx(ctx, sg, "BTC-USDT-SWAP"); err != nil {
		t.Fatalf("鲜镜像应可取价: %v", err)
	}
	if _, err := sg.Exec(ctx, "UPDATE md_ticks SET ts=now()-interval '120 seconds' WHERE inst_id='BTC-USDT-SWAP'"); err != nil {
		t.Fatal(err)
	}
	if _, err := execution.LatestPx(ctx, sg, "BTC-USDT-SWAP"); err == nil {
		t.Fatal("镜像 ts 陈>60s 应拒（sizing fail-closed）")
	}
}

// TestDualwriteBypassPredicate 对拍旁写泵：无谓词全量搬运（集外行也投影——
// SG 旧行为保真，对拍口径一致）。
func TestDualwriteBypassPredicate(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runnerDual(t)
	seedActive(t, sg) // BTC 集内；ETH 集外——dualwrite 不分
	seedMdFacts(t, md)
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_ticks"); n != 2 {
		t.Fatalf("dualwrite 集外也投影（应 2 行）: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_signal WHERE kind='basis_ann'"); n != 1 {
		t.Fatalf("dualwrite 全 kinds（basis_ann 应在）: %d", n)
	}
}

// TestSignalBackstampWmBypass T-0272 回归锚：md_signal 行 stamped ts 早于
// 当前 wm（T-0164 血统回戳形态——落地时 ts 已在水印后）+ serve 谓词面外
// kind——事件拍后仍须落 SG 镜像。旧实现（ts>$1 水印+kind 谓词）结构性
// 失明=本测必红。
func TestSignalBackstampWmBypass(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	seedActive(t, sg)
	// 首拍推 wm≈now（种子行 ts=now——回戳对照基线）。
	if _, err := md.Exec(ctx, `INSERT INTO md_signal(kind,key,val,ts)
		VALUES ('carry_diff','WARM',0.001,now())`); err != nil {
		t.Fatal(err)
	}
	if err := r.projectTsTable(ctx, "ev_signal"); err != nil {
		t.Fatal(err)
	}
	// 回戳行落地：stamped ts=8h 前（血统 lag 上限形）<wm；mt5_swap=旧 serve
	// 谓词面外 kind——旧实现下两行结构性失明。
	if _, err := md.Exec(ctx, `INSERT INTO md_signal(kind,key,val,meta,ts) VALUES
		('carry_diff','BACKSTAMP',0.004,'{}'::jsonb,now()-interval '8 hours'),
		('mt5_swap','EXR-PAIR',0.0002,'{}'::jsonb,now()-interval '8 hours')`); err != nil {
		t.Fatal(err)
	}
	if err := r.projectTsTable(ctx, "ev_signal"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_signal WHERE key='BACKSTAMP'"); n != 1 {
		t.Fatalf("回戳行应镜像落地（旧水印谓词失明=本断言红）: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_signal WHERE kind='mt5_swap'"); n != 1 {
		t.Fatalf("serve 全 kind 镜像——mt5_swap（旧谓词面外 kind）应落地: %d", n)
	}
}

// TestConfigReplicaSync 第九桥副本：正本 diff 副本+删陈+热启帧回灌语义（行变才通知）。
func TestConfigReplicaSync(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	if _, err := sg.Exec(ctx, `INSERT INTO app_config(key,value) VALUES('probe.tick_age','90')`); err != nil {
		t.Fatal(err)
	}
	if err := r.syncConfig(ctx); err != nil {
		t.Fatal(err)
	}
	var v string
	if err := md.QueryRow(ctx, "SELECT value::text FROM app_config WHERE key='probe.tick_age'").Scan(&v); err != nil {
		t.Fatalf("副本应落: %v", err)
	}
	if v != "90" {
		t.Fatalf("副本值应 verbatim: %s", v)
	}
	// 正本改值→副本覆写；正本删键→副本删陈。
	if _, err := sg.Exec(ctx, `UPDATE app_config SET value='"120"' WHERE key='probe.tick_age'`); err != nil {
		t.Fatal(err)
	}
	if _, err := sg.Exec(ctx, `INSERT INTO app_config(key,value) VALUES('tmp.k','"x"')`); err != nil {
		t.Fatal(err)
	}
	if err := r.syncConfig(ctx); err != nil {
		t.Fatal(err)
	}
	if err := md.QueryRow(ctx, "SELECT value::text FROM app_config WHERE key='probe.tick_age'").Scan(&v); err != nil || v != `"`+"120"+`"` {
		t.Fatalf("副本应覆写（jsonb 文本形含引号）: %s %v", v, err)
	}
	if n := count(t, md, "SELECT count(*) FROM app_config WHERE key='tmp.k'"); n != 1 {
		t.Fatal("新键应副本")
	}
	if _, err := sg.Exec(ctx, "DELETE FROM app_config WHERE key='tmp.k'"); err != nil {
		t.Fatal(err)
	}
	if err := r.syncConfig(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, md, "SELECT count(*) FROM app_config WHERE key='tmp.k'"); n != 0 {
		t.Fatal("正本删键副本应删陈")
	}
}

// TestFundingRecvWatermark funding 水印=recv_ts（ts=未来结算拍非单调——
// 同结算键补写新 recv 行不得被 ts 水印吞，T-0169 对拍期实证修）。
func TestFundingRecvWatermark(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runnerDual(t)
	seedActive(t, sg)
	if err := r.refreshSets(ctx); err != nil {
		t.Fatal(err)
	}
	settle := time.Now().Add(time.Hour).Truncate(time.Second) // 未来结算拍键
	if _, err := md.Exec(ctx, `INSERT INTO md_funding(ts,inst_id,funding_rate,recv_ts)
		VALUES ($1,'BTC-USDT-SWAP',0.0001,$2)`, settle, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := r.projectTsTable(ctx, "ev_funding"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_funding WHERE inst_id='BTC-USDT-SWAP'"); n != 1 {
		t.Fatalf("首拍应投影: %d", n)
	}
	// 同结算键（ts 不变）以更新 recv_ts 补写——ts 水印形会吞；recv 水印形必达。
	if _, err := md.Exec(ctx, `INSERT INTO md_funding(ts,inst_id,funding_rate,recv_ts)
		VALUES (now()+interval '1 hour','BTC-USDT-SWAP',0.0002,now())
		ON CONFLICT (venue,inst_id,ts) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if n := count(t, md, "SELECT count(*) FROM md_funding WHERE inst_id='BTC-USDT-SWAP'"); n != 2 {
		t.Fatalf("md 侧应两行（追加形）: %d", n)
	}
	if err := r.projectTsTable(ctx, "ev_funding"); err != nil {
		t.Fatal(err)
	}
	var n int
	var rate *string
	if err := sg.QueryRow(ctx, `SELECT count(*), max(funding_rate::text) FROM md_funding
		WHERE inst_id='BTC-USDT-SWAP'`).Scan(&n, &rate); err != nil {
		t.Fatal(err)
	}
	if n < 2 || rate == nil || *rate != "0.0002" {
		t.Fatalf("recv 水印应达新补写行（SG 侧最新 0.0002）: n=%d rate=%v", n, rate)
	}
}

// TestReverseBridge fin_strategy/fin_venue_untradeable 反向桥（T-0172）：
// SG 正本→PG-md 副本全表 diff；行变再 diff 只搬差行（state 覆写实证）。
func TestReverseBridge(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	if _, err := sg.Exec(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,proposal_ref,state,notional_usd,venue,direction)
		VALUES ('BTC-USDT-SWAP','funding-hedge',NULL,'paper',100,'okx','short_perp_long_spot'),
		       ('ETH-USDT-SWAP','dcd_call',NULL,'live',200,'okx','short_dcd')`); err != nil {
		t.Fatal(err)
	}
	if _, err := sg.Exec(ctx, `INSERT INTO fin_venue_untradeable(inst_id,code,msg)
		VALUES ('FAKE-USDT-SWAP','51001',' region-blocked')`); err != nil {
		t.Fatal(err)
	}
	if err := r.reverseStrategies(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.reverseUntradeable(ctx); err != nil {
		t.Fatal(err)
	}
	// 计数域=夹具两行（迁移种子行如 fin_0358 earn_tier2 伞件同桥复制——
	// 绝对行数断言对种子面脆，按 inst_id 域钉夹具语义）。
	if n := count(t, md, "SELECT count(*) FROM fin_strategy WHERE inst_id IN ('BTC-USDT-SWAP','ETH-USDT-SWAP')"); n != 2 {
		t.Fatalf("策略副本应 2 行: %d", n)
	}
	if n := count(t, md, "SELECT count(*) FROM fin_venue_untradeable WHERE inst_id='FAKE-USDT-SWAP'"); n != 1 {
		t.Fatalf("黑名单副本应 1 行: %d", n)
	}
	// 正本行变（retire）→再 diff 副本覆写；未变行零重复不炸（幂等）。
	if _, err := sg.Exec(ctx, `UPDATE fin_strategy SET state='retired' WHERE inst_id='BTC-USDT-SWAP'`); err != nil {
		t.Fatal(err)
	}
	if err := r.reverseStrategies(ctx); err != nil {
		t.Fatal(err)
	}
	var state string
	if err := md.QueryRow(ctx, "SELECT state FROM fin_strategy WHERE inst_id='BTC-USDT-SWAP'").Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "retired" {
		t.Fatalf("副本应覆写 retired: %s", state)
	}
	// 副本零漂移：再 diff 后行数不变（upsert-only——正本无删径）。
	if err := r.reverseStrategies(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, md, "SELECT count(*) FROM fin_strategy WHERE inst_id IN ('BTC-USDT-SWAP','ETH-USDT-SWAP')"); n != 2 {
		t.Fatalf("幂等再 diff 应仍 2 行: %d", n)
	}
}

// TestReverseFinMirrors 五 fin 表反向桥（T-0326——stakeCarryScan 质押腿断供
// 根修）：SG 正本→PG-md 副本全表 diff；行变覆写+幂等零漂移三拍。
func TestReverseFinMirrors(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	if _, err := sg.Exec(ctx, `INSERT INTO fin_trx_vote_apr(fetched_at,current_rate,current_sr,max_rate,max_sr,spread,min_rate,min_sr)
		VALUES (now(),0.042,'SR-A',0.05,'SR-B',0.01,0.03,'SR-C')`); err != nil {
		t.Fatal(err)
	}
	if _, err := sg.Exec(ctx, `INSERT INTO fin_trx_account(address,votes_total,sr_address,balance_sun,allowance_sun,
		energy_delegated,bandwidth_staked,net_limit,unfrozen)
		VALUES ('TTESTADDR',100,'SR-A',5000000,0,700000,300000,9000000,'{"k":1}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := sg.Exec(ctx, `INSERT INTO fin_trx_txs(tx_id,ts,kind,amount_sun,counterparty)
		VALUES ('tx001',now(),'rental_income',123456,'TBtvnRBgrVE9zZWkWfPvDSiuo65es55555'),
		       ('tx002',now(),'vote',0,NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := sg.Exec(ctx, `INSERT INTO fin_cmc_history(account_id,transaction_id,transaction_type,amount,balance,currency,order_id,transaction_time)
		VALUES (38941616,'h001','OVERNIGHT_SETTLEMENT',1.23,100.5,'USD','o1',now()),
		       (38941616,'h002','DEPOSIT',10,110.5,'USD',NULL,now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := sg.Exec(ctx, `INSERT INTO fin_cmc_positions(account_id,instrument_id,direction,quantity,entry_price,unrealised_pnl,margin_amount,margin_percentage,evaluation_bid_price,evaluation_ask_price,opened_at,order_id)
		VALUES (38941616,'X-AFQUL','short',100,0.078,-1.5,7.8,10.0,0.077,0.079,now(),'p1')`); err != nil {
		t.Fatal(err)
	}
	if err := r.reverseFinMirrors(ctx); err != nil {
		t.Fatal(err)
	}
	for tbl, want := range map[string]int{
		"fin_trx_vote_apr": 1, "fin_trx_account": 1, "fin_trx_txs": 2,
		"fin_cmc_history": 2, "fin_cmc_positions": 1,
	} {
		if n := count(t, md, "SELECT count(*) FROM "+tbl); n != want {
			t.Fatalf("%s 副本应 %d 行: %d", tbl, want, n)
		}
	}
	var del int64
	if err := md.QueryRow(ctx, "SELECT energy_delegated FROM fin_trx_account").Scan(&del); err != nil || del != 700000 {
		t.Fatalf("副本 energy_delegated 应 700000: %d %v", del, err)
	}
	// 正本行变→再 diff 副本覆写；零变再 diff 幂等零漂移。
	if _, err := sg.Exec(ctx, `UPDATE fin_trx_vote_apr SET current_rate=0.055, min_sr=NULL`); err != nil {
		t.Fatal(err)
	}
	if err := r.reverseFinMirrors(ctx); err != nil {
		t.Fatal(err)
	}
	var rate float64
	var minSR *string
	if err := md.QueryRow(ctx, "SELECT current_rate, min_sr FROM fin_trx_vote_apr").Scan(&rate, &minSR); err != nil {
		t.Fatal(err)
	}
	if rate != 0.055 || minSR != nil {
		t.Fatalf("副本应覆写 rate=0.055/min_sr=NULL: %v %v", rate, minSR)
	}
	if err := r.reverseFinMirrors(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, md, "SELECT count(*) FROM fin_trx_txs"); n != 2 {
		t.Fatalf("幂等再 diff 应仍 2 行: %d", n)
	}
}

// TestTsPassThrottle T-0193 桩锚：ts 表族过拍最小间隔闸——两连拍第二拍
// 间隔内跳拍（串行 worker 挤兑根修语义锚；Elapsed 过闸后追平照常）。
func TestTsPassThrottle(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runnerDual(t)
	r.tsMinPass = map[string]time.Duration{"ev_funding": time.Hour} // 大阈=第二拍必跳
	seedActive(t, sg)
	if err := r.refreshSets(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := md.Exec(ctx, `INSERT INTO md_funding(ts,inst_id,funding_rate,recv_ts)
		VALUES (now(),'BTC-USDT-SWAP',0.0001,now())`); err != nil {
		t.Fatal(err)
	}
	if err := r.projectTsTable(ctx, "ev_funding"); err != nil {
		t.Fatal(err)
	}
	var n1 int
	if err := sg.QueryRow(ctx, "SELECT count(*) FROM md_funding").Scan(&n1); err != nil || n1 != 1 {
		t.Fatalf("首拍应投影 1 行: %d %v", n1, err)
	}
	if _, err := md.Exec(ctx, `INSERT INTO md_funding(ts,inst_id,funding_rate,recv_ts)
		VALUES (now()+interval '1 hour','ETH-USDT-SWAP',0.0002,now())`); err != nil {
		t.Fatal(err)
	}
	if err := r.projectTsTable(ctx, "ev_funding"); err != nil {
		t.Fatal(err)
	}
	var n2 int
	if err := sg.QueryRow(ctx, "SELECT count(*) FROM md_funding").Scan(&n2); err != nil || n2 != 1 {
		t.Fatalf("间隔内应跳拍（仍 1 行）: %d %v", n2, err)
	}
}

// TestActiveSetNormalizedLegs T-0250 桩锚（T-0216 根因②）：refreshSets 归一
// 双臂入集——basis 策略期货键剥 -YYMMDD→剥 -USD→-USDT 现货腿（paper/live
// 均含）；dcd 策略经 SG 镜像 md_dcd_product JOIN 取 uly 剥 -USD(G)→-USDT；
// retired 与非钦定模板不入归一臂；端到端现货 tick 落 SG 镜像。
func TestActiveSetNormalizedLegs(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	if _, err := sg.Exec(ctx, `INSERT INTO fin_strategy(inst_id,template_ref,state,notional_usd) VALUES
		('BTC-USD-270626','quarter_basis_long','paper',1000),
		('ETH-USD-270626','perp_quarter_spread','live',1000),
		('SOL-USD-270626','quarter_basis_long','retired',1000),
		('XRP-USD-270626','funding-hedge','live',1000),
		('DOGE-USDT-SWAP','funding-hedge','live',1000),
		('ADA-USDT-SWAP','funding-hedge','retired',1000),
		('DCD-AVAX-1','dcd_call','paper',500),
		('DCD-LTC-2','dcd_put','live',500),
		('DCD-DOT-3','dcd_call','retired',500)`); err != nil {
		t.Fatal(err)
	}
	// SG 镜像 md_dcd_product（投影落面——uly 方言 -USDG/-USD 两形各一）。
	if _, err := sg.Exec(ctx, `INSERT INTO md_dcd_product(ts,venue,surface,uly,product_id,direction,raw) VALUES
		(now(),'okx','dcd','AVAX-USDG','DCD-AVAX-1','C','{}'),
		(now(),'okx','dcd','LTC-USD','DCD-LTC-2','P','{}'),
		(now(),'okx','dcd','DOT-USD','DCD-DOT-3','C','{}')`); err != nil {
		t.Fatal(err)
	}
	// 现货腿 tick 实物：BTC-USDT 应落镜像（旧形裸键谓词滤桥外=T-0216 根因②），
	// SOL-USDT（retired 腿）零投影。
	if _, err := md.Exec(ctx, `INSERT INTO md_ticks(ts,venue,inst_id,last,recv_ts) VALUES
		(now(),'okx','BTC-USDT',66000,now()),(now(),'okx','SOL-USDT',150,now())`); err != nil {
		t.Fatal(err)
	}
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	have := map[string]bool{}
	for _, s := range r.activeList() {
		have[s] = true
	}
	for _, want := range []string{"BTC-USDT", "ETH-USDT", "AVAX-USDT", "LTC-USDT", "XRP-USD-270626",
		"DOGE-USDT"} { // T-0392：funding-hedge SWAP 键剥尾派生现货腿入镜像谓词
		if !have[want] {
			t.Fatalf("归一臂入集缺 %s", want)
		}
	}
	for _, reject := range []string{"SOL-USDT", "SOL-USD-270626", "XRP-USDT", "DOT-USDT",
		"ADA-USDT"} { // T-0392：retired funding-hedge 现货腿零投影
		if have[reject] {
			t.Fatalf("离集键误入 %s", reject)
		}
	}
	// dcd 喂集域=镜像覆盖面自洽（T-0250）：dcd% 族活策略 product_id 入集
	// （dcd_call+dcd_put——喂集窄于 JOIN 谓词域=覆盖面缺口同型静默滤）。
	dcdHave := map[string]bool{}
	for _, s := range r.dcdSet() {
		dcdHave[s] = true
	}
	for _, want := range []string{"DCD-AVAX-1", "DCD-LTC-2"} {
		if !dcdHave[want] {
			t.Fatalf("dcd 喂集缺 %s", want)
		}
	}
	if dcdHave["DCD-DOT-3"] {
		t.Fatal("retired 策略产品误入 dcd 喂集")
	}
	if n := count(t, sg, "SELECT count(*) FROM md_ticks WHERE inst_id='BTC-USDT'"); n != 1 {
		t.Fatalf("basis 现货腿 tick 应投影: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_ticks WHERE inst_id='SOL-USDT'"); n != 0 {
		t.Fatalf("retired 现货腿 tick 零投影: %d", n)
	}
}

// TestReverseSubRequests T-0412 意图晋级反向桥：SG 正本 user_intent 行→md
// 副本（collector SubRequestArm 拾取域）；正向桥豁免 user_intent 防双源互
// 覆——研究提名行照旧 md→SG 正向；幂等重拍零重写。
func TestReverseSubRequests(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	if _, err := sg.Exec(ctx, `INSERT INTO fin_sub_request(venue,inst_id,requester,state,reason)
		VALUES('okx','TRX-USDT-SWAP','user_intent','open','price_alert#1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := md.Exec(ctx, `INSERT INTO fin_sub_request(venue,inst_id,requester,state,reason)
		VALUES('okx','DOGE-USDT-SWAP','xvenue-carry','open','carry_diff_threshold')`); err != nil {
		t.Fatal(err)
	}
	if err := r.reverseSubRequests(ctx); err != nil {
		t.Fatalf("reverseSubRequests: %v", err)
	}
	if n := count(t, md, `SELECT count(*) FROM fin_sub_request
		WHERE inst_id='TRX-USDT-SWAP' AND requester='user_intent' AND state='open'`); n != 1 {
		t.Fatalf("md 副本 user_intent 行应 1: %d", n)
	}
	if n := count(t, md, `SELECT count(*) FROM fin_sub_request
		WHERE inst_id='TRX-USDT-SWAP' AND requester='user_intent' AND reason='price_alert#1'`); n != 1 {
		t.Fatal("md 副本 reason 应随正本")
	}
	if err := r.reverseSubRequests(ctx); err != nil { // 幂等重拍
		t.Fatal(err)
	}
	// 正向桥：研究提名 md→SG 投；user_intent md 副本不回写 SG（SG 正本保原值）
	if err := r.projectSubRequests(ctx); err != nil {
		t.Fatalf("projectSubRequests: %v", err)
	}
	if n := count(t, sg, `SELECT count(*) FROM fin_sub_request
		WHERE inst_id='DOGE-USDT-SWAP' AND requester='xvenue-carry'`); n != 1 {
		t.Fatalf("SG 镜像研究提名行应 1: %d", n)
	}
	var reason string
	if err := sg.QueryRow(ctx, `SELECT reason FROM fin_sub_request
		WHERE inst_id='TRX-USDT-SWAP' AND requester='user_intent'`).Scan(&reason); err != nil || reason != "price_alert#1" {
		t.Fatalf("SG 正本行应保持原值（正向豁免）: reason=%q err=%v", reason, err)
	}
	// 谓词集纳新提名符（refreshSets SubRequestArm 臂——tick 过桥前提）
	if err := r.refreshSets(ctx); err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, s := range r.activeList() {
		have[s] = true
	}
	if !have["TRX-USDT-SWAP"] {
		t.Fatal("活跃集谓词应纳 user_intent 提名符")
	}
}

// TestEvalPulseBridge T-0485 验收锚：md 正本 fin_opp_eval per-template 聚合
// →SG md_eval_pulse（rejected-only 谱形——镜像谓词域 SG fin_opp_eval 恒零
// 而脉冲行新鲜=族活，谓词域外活性判据面）。last_eval_ts/eval_n_24h 口径
// 钉 md 正本；对账顺带径同拍刷新。
func TestEvalPulseBridge(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	// md 正本 rejected-only 族：窗内 1 行+窗外 1 行（谓词下全不过桥）。
	if _, err := md.Exec(ctx, `INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,verdict,legs,evidence)
		VALUES (5001,now(),'BTC-USDT-SWAP','xvenue-carry','long_perp_short_cfd','rejected','[]','{}'),
		       (5002,now()-interval '48 hours','ETH-USDT-SWAP','xvenue-carry','long_perp_short_cfd','rejected','[]','{}'),
		       (5003,now(),'SOL-USDT-SWAP','funding-hedge','short_perp_long_spot','rejected','[]','{}')`); err != nil {
		t.Fatal(err)
	}
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_opp_eval"); n != 0 {
		t.Fatalf("rejected-only 谱形镜像应恒零: %d", n)
	}
	var last time.Time
	var n24 int
	if err := sg.QueryRow(ctx, `SELECT last_eval_ts,eval_n_24h FROM md_eval_pulse
		WHERE template='xvenue-carry'`).Scan(&last, &n24); err != nil {
		t.Fatalf("xvenue-carry 脉冲行缺: %v", err)
	}
	if n24 != 1 {
		t.Fatalf("eval_n_24h 应=1（48h 行窗外）: %d", n24)
	}
	if time.Since(last) > time.Minute {
		t.Fatalf("last_eval_ts 应=md max(ts) 窗内值: %v", last)
	}
	if n := count(t, sg, "SELECT count(*) FROM md_eval_pulse WHERE template='funding-hedge'"); n != 1 {
		t.Fatalf("funding-hedge 脉冲行缺: %d", n)
	}
}

// TestReverseKlines 日K反向桥（工单#13065 切片④——eval 消费径）：SG 正本
// →PG-md 副本复合键全表 diff；形成帧 confirm 翻转覆写+幂等零漂移三拍。
func TestReverseKlines(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	if _, err := sg.Exec(ctx, `INSERT INTO md_klines(venue,inst_id,bar,ts,o,h,l,c,vol,vol_ccy,confirm)
		VALUES ('okx','BTC-USDT-SWAP','1D','2026-11-12T16:00:00Z',100,110,95,105,1000,105000,false),
		       ('okx','ETH-USDT-SWAP','1D','2026-11-12T16:00:00Z',10,11,9,10.5,2000,21000,true)`); err != nil {
		t.Fatal(err)
	}
	if err := r.reverseKlines(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, md, "SELECT count(*) FROM md_klines"); n != 2 {
		t.Fatalf("日K副本应 2 行: %d", n)
	}
	// 正本形成帧收线（confirm 翻转+收价改写）→再 diff 副本同键覆写非新行。
	if _, err := sg.Exec(ctx, `UPDATE md_klines SET c=108, vol=1500, vol_ccy=162000, confirm=true
		WHERE inst_id='BTC-USDT-SWAP'`); err != nil {
		t.Fatal(err)
	}
	if err := r.reverseKlines(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, md, "SELECT count(*) FROM md_klines"); n != 2 {
		t.Fatalf("同键覆写应仍 2 行: %d", n)
	}
	var c float64
	var confirm bool
	if err := md.QueryRow(ctx, `SELECT c,confirm FROM md_klines WHERE inst_id='BTC-USDT-SWAP'`).Scan(&c, &confirm); err != nil {
		t.Fatal(err)
	}
	if !confirm || c != 108 {
		t.Fatalf("副本应收线覆写 c=108 confirm=t: c=%v confirm=%v", c, confirm)
	}
	// 副本零漂移：零变再 diff 行数不变（upsert-only 幂等）。
	if err := r.reverseKlines(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, md, "SELECT count(*) FROM md_klines"); n != 2 {
		t.Fatalf("幂等再 diff 应仍 2 行: %d", n)
	}
}

// TestProposalLateCommitOverlap O-30635 Marten 型并发提交重放锚：txA 取低 id
// 未提交、txB 高 id 先提交——水位越过 txB 后 txA 方提交；id 重叠窗复读须
// 兜回 txA 行（修前 id>水位=永跳，活性对账 max-id 径亦不可见内隙）。
func TestProposalLateCommitOverlap(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	txA, err := md.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer txA.Rollback(ctx)
	if _, err := txA.Exec(ctx, `INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES (900,now(),'AAA-USDT-SWAP','funding-hedge','short_perp_long_spot',0.08,'proposed','[]','{}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := txA.Exec(ctx, `INSERT INTO fin_proposal(id,eval_id,inst_id,direction,net_apr,created_at)
		VALUES (901,900,'AAA-USDT-SWAP','short_perp_long_spot',0.08,now())`); err != nil {
		t.Fatal(err)
	}
	seedProposal(t, md, 902, 903, "BBB-USDT-SWAP") // txB 高 id 先提交
	if err := r.projectNewProposals(ctx); err != nil {
		t.Fatalf("首拍: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_proposal WHERE id=902"); n != 1 {
		t.Fatalf("txB 提案应已投影: %d", n)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_proposal WHERE id=901"); n != 0 {
		t.Fatal("txA 未提交行不应可见")
	}
	if err := txA.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.projectNewProposals(ctx); err != nil {
		t.Fatalf("次拍: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_proposal WHERE id=901"); n != 1 {
		t.Fatalf("晚提交低 id 行应由重叠窗兜回: %d", n)
	}
}

// TestEvalLateCommitOverlap 同型 ts 面锚：txA eval 旧 ts 未提交、txB 新 ts
// 先提交——ts 水位越过后 txA 方提交；10min 重叠窗复读兜回（修前 ts>水位永跳）。
func TestEvalLateCommitOverlap(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	txA, err := md.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer txA.Rollback(ctx)
	if _, err := txA.Exec(ctx, `INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,net_apr,verdict,legs,evidence)
		VALUES (910,now()-interval '5 minutes','AAA-USDT-SWAP','funding-hedge','short_perp_long_spot',0.08,'proposed','[]','{}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := txA.Exec(ctx, `INSERT INTO fin_proposal(id,eval_id,inst_id,direction,net_apr,created_at)
		VALUES (911,910,'AAA-USDT-SWAP','short_perp_long_spot',0.08,now())`); err != nil {
		t.Fatal(err)
	}
	seedProposal(t, md, 912, 913, "BBB-USDT-SWAP") // txB 新 ts 先提交
	if err := r.projectEvals(ctx); err != nil {
		t.Fatalf("首拍: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_opp_eval WHERE inst_id='BBB-USDT-SWAP'"); n != 1 {
		t.Fatalf("txB eval 应已投影: %d", n)
	}
	if err := txA.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.projectEvals(ctx); err != nil {
		t.Fatalf("次拍: %v", err)
	}
	if n := count(t, sg, "SELECT count(*) FROM fin_opp_eval WHERE inst_id='AAA-USDT-SWAP'"); n != 1 {
		t.Fatalf("晚提交旧 ts eval 应由重叠窗兜回: %d", n)
	}
}

// TestReverseValuationCcy O-41395 件②锚：fin_valuation_ccy 反向桥——
// SG 正本→PG-md 副本 diff upsert + 出集 DELETE（状态集语义——在集币
// 入副本、退集币副本删=collector 退订面）。
func TestReverseValuationCcy(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	if _, err := sg.Exec(ctx, `INSERT INTO fin_valuation_ccy(ccy,src) VALUES
		('LWPVC1','fundccy'),('LWPVC2','view')`); err != nil {
		t.Fatal(err)
	}
	if err := r.reverseValuationCcy(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, md, "SELECT count(*) FROM fin_valuation_ccy WHERE ccy LIKE 'LWPVC%'"); n != 2 {
		t.Fatalf("副本应 2 行: %d", n)
	}
	// 正本行变（src 覆写+新增+退集）→再 diff：差行覆写、新行入、退集行删。
	if _, err := sg.Exec(ctx, `UPDATE fin_valuation_ccy SET src='fundccy+view' WHERE ccy='LWPVC1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := sg.Exec(ctx, `INSERT INTO fin_valuation_ccy(ccy,src) VALUES('LWPVC3','view')`); err != nil {
		t.Fatal(err)
	}
	if _, err := sg.Exec(ctx, `DELETE FROM fin_valuation_ccy WHERE ccy='LWPVC2'`); err != nil {
		t.Fatal(err)
	}
	if err := r.reverseValuationCcy(ctx); err != nil {
		t.Fatal(err)
	}
	var src string
	if err := md.QueryRow(ctx,
		`SELECT src FROM fin_valuation_ccy WHERE ccy='LWPVC1'`).Scan(&src); err != nil {
		t.Fatal(err)
	}
	if src != "fundccy+view" {
		t.Fatalf("副本 src 应覆写 fundccy+view: %s", src)
	}
	if n := count(t, md, "SELECT count(*) FROM fin_valuation_ccy WHERE ccy LIKE 'LWPVC%'"); n != 2 {
		t.Fatalf("出集删后副本应 2 行（LWPVC1+LWPVC3）: %d", n)
	}
	if n := count(t, md, "SELECT count(*) FROM fin_valuation_ccy WHERE ccy='LWPVC2'"); n != 0 {
		t.Fatalf("退集币 LWPVC2 副本应删: %d", n)
	}
}

// TestEvalBinanceExecCardBridge O-52778 投影缝根修锚：币安 DCI 执行卡
// （evidence.proposal_path='binance_exec_direct'——无提案引用无策略键，
// 原谓词结构性永不到 SG=执行件零卡可执实证断点）须投影；同自然键后续
// rejected 新版经 B 臂（7 日 exec_direct 血缘）同步翻拒——SG 单行镜像
// 不得残留陈旧 proposed 喂执行件；无 exec 血缘的 binance proposed 卡
// （名单外/无标记）与无关评估行仍不投影（谓词不外扩）。增量镜像
// （projectEvals/qEvalFresh）与对账补漏（repairForwardGap）共吃
// evalFreshArms 单源——两径同断言。旧码下 a 不出现=本测红。
func TestEvalBinanceExecCardBridge(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t) // serve 谓词面
	for _, e := range []struct {
		id       int64
		inst     string
		verdict  string
		evidence string
		ts       string
	}{
		{600, "bnd-dci-P9001", "proposed",
			`{"venue":"binance","surface":"dci","proposal_path":"binance_exec_direct"}`,
			"now()-interval '1 hour'"}, // a) exec_direct proposed 卡本体（臂A）
		{601, "bnd-dci-P9001", "rejected",
			`{"venue":"binance","surface":"dci","reason":"dist_thin"}`,
			"now()"}, // b) 同键转拒新版（臂B——a 的 exec_direct 血缘 7 日窗内）
		{602, "bnd-dci-P9002", "proposed",
			`{"venue":"binance","surface":"dci","proposal_path":"binance_exec_template_off"}`,
			"now()"}, // c) 名单外 binance proposed——无 direct 标记无血缘不投影
		{603, "OKX-DCD-1", "proposed", `{"venue":"okx","surface":"dcd"}`,
			"now()"}, // d) 无关 okx dcd 卡——零提案零策略零血缘不投影
	} {
		if _, err := md.Exec(ctx, `INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,
			gross_apr,net_apr,verdict,legs,evidence)
			VALUES ($1,`+e.ts+`,$2,'dcd_call','dcd_call',0.2,0.2,$3,'[]',$4::jsonb)`,
			e.id, e.inst, e.verdict, e.evidence); err != nil {
			t.Fatal(err)
		}
	}
	assertBridge := func(stage string) {
		t.Helper()
		if n := count(t, sg, "SELECT count(*) FROM fin_opp_eval WHERE inst_id='bnd-dci-P9001'"); n != 1 {
			t.Fatalf("%s: exec 卡键应恰 1 行（SG 单行镜像）: %d", stage, n)
		}
		var verdict string
		if err := sg.QueryRow(ctx, `SELECT verdict FROM fin_opp_eval
			WHERE inst_id='bnd-dci-P9001'`).Scan(&verdict); err != nil {
			t.Fatal(err)
		}
		if verdict != "rejected" {
			t.Fatalf("%s: 同键转拒新版应覆写 SG 行（verdict=rejected）: %s", stage, verdict)
		}
		if n := count(t, sg, "SELECT count(*) FROM fin_opp_eval WHERE inst_id IN ('bnd-dci-P9002','OKX-DCD-1')"); n != 0 {
			t.Fatalf("%s: 无 exec 血缘卡不得投影: %d", stage, n)
		}
	}
	if err := r.projectEvals(ctx); err != nil {
		t.Fatalf("projectEvals: %v", err)
	}
	assertBridge("增量镜像")
	// 对账补漏径同例：清 SG eval 行→repairForwardGap id 窗+同谓词臂补投。
	if _, err := sg.Exec(ctx, "DELETE FROM fin_opp_eval"); err != nil {
		t.Fatal(err)
	}
	if err := r.repairForwardGap(ctx, true); err != nil {
		t.Fatalf("repairForwardGap: %v", err)
	}
	assertBridge("对账补漏")
}

// TestEvalPulseScanBridge O-54603：md_eval_beat（md 正本扫描活性脉搏）
// →SG md_eval_pulse.last_scan_ts 桥写——指纹闸下 last_eval_ts 合法
// 冻结，活性判据改读 scan 面；beat-only 模板（零 eval 史）不产
// pulse 行（last_eval_ts NOT NULL 语义不动）。
func TestEvalPulseScanBridge(t *testing.T) {
	ctx := context.Background()
	r, md, sg := runner(t)
	beatTs := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	if _, err := md.Exec(ctx, `INSERT INTO fin_opp_eval(id,ts,inst_id,template,direction,verdict,legs,evidence)
		VALUES (6001,now()-interval '30 hours','BTC-USDT-SWAP','beat-carry','long_perp_short_cfd','rejected','[]','{}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := md.Exec(ctx, `INSERT INTO md_eval_beat(template,last_scan_ts,beat_n,updated_at)
		VALUES ('beat-carry',$1,7,now()), ('beat-orphan',$1,3,now())`, beatTs); err != nil {
		t.Fatal(err)
	}
	if err := r.Reconcile(ctx, true); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	var scan time.Time
	if err := sg.QueryRow(ctx, `SELECT last_scan_ts FROM md_eval_pulse WHERE template='beat-carry'`).Scan(&scan); err != nil {
		t.Fatalf("last_scan_ts 桥写缺: %v", err)
	}
	if scan.UTC().Truncate(time.Second) != beatTs.UTC() {
		t.Fatalf("last_scan_ts 应=md max(last_scan_ts): %v vs %v", scan, beatTs)
	}
	// beat-only 模板零 eval 史→不产 pulse 行。
	if n := count(t, sg, "SELECT count(*) FROM md_eval_pulse WHERE template='beat-orphan'"); n != 0 {
		t.Fatalf("beat-only 模板不应产 pulse 行: %d", n)
	}
}
