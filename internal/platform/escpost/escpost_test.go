package escpost

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"o/internal/platform/testutil"
)

func countEsc(t *testing.T, ctx context.Context, pool *pgxpool.Pool, scope string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event='候票' AND esc_scope=$1`,
		scope).Scan(&n); err != nil {
		t.Fatalf("count esc: %v", err)
	}
	return n
}

// TestInsertLandsNoTicket 无开工单在案→落行，esc_class/esc_scope 落列。
func TestInsertLandsNoTicket(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	ins, err := Insert(ctx, pool, "escpost对账", "escpost-t1", "note-x", 0)
	if err != nil || !ins {
		t.Fatalf("Insert: ins=%v err=%v", ins, err)
	}
	if n := countEsc(t, ctx, pool, "escpost-t1"); n != 1 {
		t.Fatalf("esc rows=%d want 1", n)
	}
	var class, scope string
	if err := pool.QueryRow(ctx,
		`SELECT esc_class,esc_scope FROM ops_event WHERE event='候票' AND esc_scope='escpost-t1'`,
	).Scan(&class, &scope); err != nil || class != "escpost对账" || scope != "escpost-t1" {
		t.Fatalf("row class=%q scope=%q err=%v", class, scope, err)
	}
}

// TestInsertTicketSuppressed 开工单在案（期限内未销未挂起）→抑；
// 销案（处置行 act='close'）后→放行落行。
func TestInsertTicketSuppressed(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	var tid int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工席','工单','','工单# escpost-t2 工单 期限=24h') RETURNING id`,
	).Scan(&tid); err != nil {
		t.Fatalf("ticket row: %v", err)
	}
	// scope 锚进工单 note——票抑正则 scope=<scope> 边界命中。
	if _, err := pool.Exec(ctx,
		`UPDATE ops_event SET note=note||' scope=escpost-t2' WHERE id=$1`, tid); err != nil {
		t.Fatalf("scope 注记: %v", err)
	}
	ins, err := Insert(ctx, pool, "escpost对账", "escpost-t2", "n", 0)
	if err != nil || ins {
		t.Fatalf("suppressed Insert: ins=%v err=%v", ins, err)
	}
	if n := countEsc(t, ctx, pool, "escpost-t2"); n != 0 {
		t.Fatalf("suppressed 仍落行 n=%d", n)
	}
	// 销案：处置行 rel=工单 id、note 含「工单#<id> 销——」（fin_0209
	// close 词位=工单#<rel> 后 ≤2 空格内 销案|已销|销票|销[——：:，,+$]|
	// 销$|裁定落+销——「验收销」中缀不入词位）→ act='close'。
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工席','处置','', $1)`,
		fmt.Sprintf("工单#%d 销——验收过", tid)); err != nil {
		t.Fatalf("close row: %v", err)
	}
	ins, err = Insert(ctx, pool, "escpost对账", "escpost-t2", "n2", 0)
	if err != nil || !ins {
		t.Fatalf("post-close Insert: ins=%v err=%v", ins, err)
	}
}

// TestInsertDedupWindowSameClassScope 窗内未销同 class+scope→去重抑；
// 销案引证行（升件#<id>）落后→重升放行。
func TestInsertDedupWindowSameClassScope(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	ins, err := Insert(ctx, pool, "escpost对账", "escpost-t3", "n", time.Hour)
	if err != nil || !ins {
		t.Fatalf("first Insert: ins=%v err=%v", ins, err)
	}
	var eid int64
	if err := pool.QueryRow(ctx,
		`SELECT id FROM ops_event WHERE event='候票' AND esc_scope='escpost-t3' ORDER BY id DESC LIMIT 1`,
	).Scan(&eid); err != nil {
		t.Fatalf("esc id: %v", err)
	}
	ins, err = Insert(ctx, pool, "escpost对账", "escpost-t3", "n2", time.Hour)
	if err != nil || ins {
		t.Fatalf("dedup Insert: ins=%v err=%v", ins, err)
	}
	if n := countEsc(t, ctx, pool, "escpost-t3"); n != 1 {
		t.Fatalf("dedup 后行数=%d want 1", n)
	}
	// 销案引证：note 含「升件#<id>」→该升件转已销→新差=新事证可重升。
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工席','处置','', $1)`,
		fmt.Sprintf("升件#%d 销——账实差定性豁免", eid)); err != nil {
		t.Fatalf("resolution row: %v", err)
	}
	ins, err = Insert(ctx, pool, "escpost对账", "escpost-t3", "n3", time.Hour)
	if err != nil || !ins {
		t.Fatalf("post-resolution Insert: ins=%v err=%v", ins, err)
	}
	if n := countEsc(t, ctx, pool, "escpost-t3"); n != 2 {
		t.Fatalf("重升后行数=%d want 2", n)
	}
}

// TestUndamagedExistsOtherClass异 class 不互抑——去重键=class+scope 双等值。
func TestUndamagedExistsOtherClass(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if _, err := Insert(ctx, pool, "死刑", "escpost-t4", "n", time.Hour); err != nil {
		t.Fatalf("死刑 Insert: %v", err)
	}
	ins, err := Insert(ctx, pool, "escpost对账", "escpost-t4", "n2", time.Hour)
	if err != nil || !ins {
		t.Fatalf("异class Insert: ins=%v err=%v", ins, err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM ops_event WHERE event='候票' AND esc_scope='escpost-t4'`,
	).Scan(&n); err != nil || n != 2 {
		t.Fatalf("行数=%d want 2 err=%v", n, err)
	}
}

// TestEscGateCooldown 复火冷却（O-69200）——esc.cooldown_seconds.<class>
// 键控：同 class+scope 未销升件窗内复火→降「观测」行不落升件；
// 销案后同 scope 复发=新事证放行（未销判据同 UndamagedExists）。
func TestEscGateCooldown(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	cls := "escpost冷却"
	if _, err := pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('esc.cooldown_seconds.'||$1,'3600')
		 ON CONFLICT (key) DO UPDATE SET value='3600'`, cls); err != nil {
		t.Fatalf("seed cooldown: %v", err)
	}
	defer pool.Exec(ctx, `DELETE FROM app_config WHERE key='esc.cooldown_seconds.'||$1`, cls)

	ins, err := Insert(ctx, pool, cls, "escpost-cd1", "n", 0)
	if err != nil || !ins {
		t.Fatalf("first Insert: ins=%v err=%v", ins, err)
	}
	// 复火——同 class+scope 未销升件窗内→经济闸降观测
	ins, err = Insert(ctx, pool, cls, "escpost-cd1", "n2", 0)
	if err != nil || ins {
		t.Fatalf("cooldown Insert: ins=%v err=%v", ins, err)
	}
	var ev string
	if err := pool.QueryRow(ctx, `SELECT event FROM ops_event
		WHERE esc_class=$1 AND esc_scope='escpost-cd1' ORDER BY id DESC LIMIT 1`,
		cls).Scan(&ev); err != nil || ev != "观测" {
		t.Fatalf("降级行 event=%q err=%v——应观测档", ev, err)
	}
	// 异 scope 不互抑
	ins, err = Insert(ctx, pool, cls, "escpost-cd2", "n3", 0)
	if err != nil || !ins {
		t.Fatalf("异scope Insert: ins=%v err=%v", ins, err)
	}
	// 销案后复发放行——取首升件 id 落引证行
	var eid int64
	if err := pool.QueryRow(ctx, `SELECT id FROM ops_event
		WHERE event='候票' AND esc_class=$1 AND esc_scope='escpost-cd1'`,
		cls).Scan(&eid); err != nil {
		t.Fatalf("esc id: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO ops_event(seat,event,ticket,note)
		 VALUES('施工席','处置','', $1)`,
		fmt.Sprintf("升件#%d 销——定性豁免", eid)); err != nil {
		t.Fatalf("resolution: %v", err)
	}
	ins, err = Insert(ctx, pool, cls, "escpost-cd1", "n4", 0)
	if err != nil || !ins {
		t.Fatalf("销后复发 Insert: ins=%v err=%v——已销复发应放行", ins, err)
	}
}

// TestEscGateBudget 日预算（O-69200）——esc.budget.<class> 键控：今日
// 同 class 升件数≥预算→降观测；未配键类不受闸。
func TestEscGateBudget(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	cls := "escpost预算"
	if _, err := pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('esc.budget.'||$1,'2')
		 ON CONFLICT (key) DO UPDATE SET value='2'`, cls); err != nil {
		t.Fatalf("seed budget: %v", err)
	}
	defer pool.Exec(ctx, `DELETE FROM app_config WHERE key='esc.budget.'||$1`, cls)

	for i, scope := range []string{"escpost-b1", "escpost-b2", "escpost-b3"} {
		ins, err := Insert(ctx, pool, cls, scope, "n", 0)
		if err != nil {
			t.Fatalf("Insert %d: %v", i, err)
		}
		if i < 2 && !ins {
			t.Fatalf("预算内 Insert %d 应落行", i)
		}
		if i == 2 && ins {
			t.Fatalf("预算外 Insert 应降观测不落升件")
		}
	}
	// 预算外降级行=观测档在案（信息不丢）
	var ev string
	if err := pool.QueryRow(ctx, `SELECT event FROM ops_event
		WHERE esc_class=$1 AND esc_scope='escpost-b3'`, cls).Scan(&ev); err != nil || ev != "观测" {
		t.Fatalf("预算降级行 event=%q err=%v", ev, err)
	}
	// 未配键类不受闸
	ins, err := Insert(ctx, pool, "escpost无键", "escpost-b4", "n", 0)
	if err != nil || !ins {
		t.Fatalf("无键类 Insert: ins=%v err=%v", ins, err)
	}
}

// TestEscGateDigestScope '*' 聚合档约定——冷却豁免（日预算仍计）：
// digest 行 scope='*' 不被同 class 冷却锁死。
func TestEscGateDigestScope(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	cls := "escpost冷dig"
	if _, err := pool.Exec(ctx,
		`INSERT INTO app_config(key,value) VALUES('esc.cooldown_seconds.'||$1,'3600')
		 ON CONFLICT (key) DO UPDATE SET value='3600'`, cls); err != nil {
		t.Fatalf("seed: %v", err)
	}
	defer pool.Exec(ctx, `DELETE FROM app_config WHERE key='esc.cooldown_seconds.'||$1`, cls)
	for i := 0; i < 2; i++ {
		ins, err := Insert(ctx, pool, cls, "*", "digest n", 0)
		if err != nil || !ins {
			t.Fatalf("digest Insert %d: ins=%v err=%v——'*'档冷却应豁免", i, ins, err)
		}
	}
}

// TestInsertTriageBuckets O-70750 分诊三桶（fin_0380 ops_triage_event
// 单源）：业主桶=物理动作词→升件照现径；机器桶=经济循环族→观测静默；
// 工程桶=默认→候票。三桶皆不丢行——只分流不丢告警。
func TestInsertTriageBuckets(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()
	if ins, err := Insert(ctx, pool, "condreq", "tri-owner", "凭据待业主提供", 0); err != nil || !ins {
		t.Fatalf("owner Insert: ins=%v err=%v", ins, err)
	}
	if ins, err := Insert(ctx, pool, "新闻黑天鹅", "新闻黑天鹅/exploit", "黑天鹅帧", 0); err != nil || !ins {
		t.Fatalf("machine Insert: ins=%v err=%v", ins, err)
	}
	if ins, err := Insert(ctx, pool, "unit_state_drift", "tri-eng", "工程缺陷", 0); err != nil || !ins {
		t.Fatalf("eng Insert: ins=%v err=%v", ins, err)
	}
	assertEvent := func(scope, want string) {
		t.Helper()
		var ev string
		if err := pool.QueryRow(ctx,
			`SELECT event FROM ops_event WHERE esc_scope=$1 ORDER BY id DESC LIMIT 1`,
			scope).Scan(&ev); err != nil || ev != want {
			t.Fatalf("scope=%s event=%q want %q err=%v", scope, ev, want, err)
		}
	}
	assertEvent("tri-owner", "升件")
	assertEvent("新闻黑天鹅/exploit", "观测")
	assertEvent("tri-eng", "候票")
	// 机器桶窗内去重：同 class+scope 24h 内第二件静默让位
	ins, err := Insert(ctx, pool, "新闻黑天鹅", "新闻黑天鹅/exploit", "黑天鹅帧2", 0)
	if err != nil || ins {
		t.Fatalf("machine dedup: ins=%v err=%v——窗内已录应静默", ins, err)
	}
}
